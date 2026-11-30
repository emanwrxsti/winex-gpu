package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"
)

type message struct {
	ID     json.RawMessage   `json:"id"`
	Method string            `json:"method"`
	Params []json.RawMessage `json:"params"`
	Result json.RawMessage   `json:"result"`
	Error  json.RawMessage   `json:"error"`
	Block  *blockAck         `json:"wnx_block"`
}
type blockAck struct {
	State  string `json:"state"`
	Height uint64 `json:"height"`
	Hash   string `json:"hash"`
}
type wireEvent struct {
	m   message
	err error
}
type permanentError struct{ msg string }

func (e permanentError) Error() string { return e.msg }

type Stratum struct {
	conn       net.Conn
	ctx        context.Context
	cancel     context.CancelFunc
	events     chan wireEvent
	seq        uint64
	diff       uint64
	job        *Job
	lastParams []json.RawMessage
	jobAt      time.Time
	known      map[string]*Job
	order      []string
	log        func(string, ...any)
}

func connect(ctx context.Context, host string, port int, log func(string, ...any)) (*Stratum, error) {
	dial := net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}
	c, e := dial.DialContext(ctx, "tcp", net.JoinHostPort(host, strconv.Itoa(port)))
	if e != nil {
		return nil, e
	}
	if tcp, ok := c.(*net.TCPConn); ok {
		_ = tcp.SetNoDelay(true)
	}
	cx, cancel := context.WithCancel(ctx)
	s := &Stratum{conn: c, ctx: cx, cancel: cancel, events: make(chan wireEvent, 128), known: map[string]*Job{}, log: log}
	go func() {
		defer close(s.events)
		scan := bufio.NewScanner(c)
		scan.Buffer(make([]byte, 4096), 65536)
		for scan.Scan() {
			var m message
			if len(strings.TrimSpace(scan.Text())) == 0 {
				continue
			}
			e := json.Unmarshal(scan.Bytes(), &m)
			select {
			case s.events <- wireEvent{m, e}:
			case <-cx.Done():
				return
			}
			if e != nil {
				return
			}
		}
		e := scan.Err()
		if e == nil {
			e = errors.New("pool closed the connection")
		}
		select {
		case s.events <- wireEvent{err: e}:
		case <-cx.Done():
		}
	}()
	go func() { <-cx.Done(); _ = c.Close() }()
	return s, nil
}
func (s *Stratum) close()            { s.cancel(); _ = s.conn.Close() }
func (s *Stratum) valid(j *Job) bool { return j != nil && s.known[j.ID] == j && sameHeader(j, s.job) }
func (s *Stratum) handle(m message) error {
	switch m.Method {
	case "mining.set_difficulty":
		if len(m.Params) != 1 {
			return errors.New("invalid difficulty notification")
		}
		var d float64
		if e := json.Unmarshal(m.Params[0], &d); e != nil || d < 1 || d > 65536 || d != float64(uint64(d)) {
			return permanentError{"unsupported WINEX difficulty"}
		}
		if _, e := difficultyBits(uint64(d)); e != nil {
			return permanentError{e.Error()}
		}
		s.diff = uint64(d)
		s.log("DIFFICULTY | %d", s.diff)
		if s.job == nil && s.lastParams != nil {
			return s.handle(message{Method: "mining.notify", Params: s.lastParams})
		}
	case "mining.notify":
		if s.diff == 0 {
			s.lastParams = m.Params
			return nil
		}
		j, e := parseJob(m.Params, s.diff)
		if e != nil {
			return permanentError{e.Error()}
		}
		if old := s.known[j.ID]; old != nil {
			if *old != *j {
				return permanentError{"pool reused a job ID with different contents"}
			}
			return nil
		}
		if j.Clean || !sameHeader(j, s.job) {
			s.known = map[string]*Job{}
			s.order = nil
		}
		for len(s.order) >= 4 {
			delete(s.known, s.order[0])
			s.order = s.order[1:]
		}
		s.known[j.ID] = j
		s.order = append(s.order, j.ID)
		s.job = j
		s.jobAt = time.Now()
		s.log("NEW JOB | height #%d | difficulty %d | %d share bits", j.Height, j.Difficulty, j.Bits)
	case "client.reconnect":
		return errors.New("pool requested reconnect; reconnecting only to saved F4Pool endpoint")
	}
	return nil
}
func (s *Stratum) next(wait time.Duration) (message, bool, error) {
	t := time.NewTimer(wait)
	defer t.Stop()
	select {
	case <-s.ctx.Done():
		return message{}, false, s.ctx.Err()
	case ev, ok := <-s.events:
		if !ok {
			return message{}, false, errors.New("pool disconnected")
		}
		return ev.m, true, ev.err
	case <-t.C:
		return message{}, false, nil
	}
}
func (s *Stratum) drain() error {
	for i := 0; i < 128; i++ {
		select {
		case <-s.ctx.Done():
			return s.ctx.Err()
		case ev, ok := <-s.events:
			if !ok {
				return errors.New("pool disconnected")
			}
			if ev.err != nil {
				return ev.err
			}
			if e := s.handle(ev.m); e != nil {
				return e
			}
		default:
			return nil
		}
	}
	return nil
}
func (s *Stratum) request(method string, params []string) (message, error) {
	s.seq++
	id := s.seq
	v := struct {
		ID     uint64   `json:"id"`
		Method string   `json:"method"`
		Params []string `json:"params"`
	}{id, method, params}
	b, e := json.Marshal(v)
	if e != nil {
		return message{}, e
	}
	b = append(b, '\n')
	_ = s.conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
	if _, e = s.conn.Write(b); e != nil {
		return message{}, e
	}
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		m, ok, e := s.next(time.Until(deadline))
		if e != nil {
			return m, e
		}
		if !ok {
			break
		}
		if m.Method != "" {
			if e = s.handle(m); e != nil {
				return m, e
			}
			continue
		}
		if string(m.ID) == strconv.FormatUint(id, 10) || string(m.ID) == strconv.Quote(strconv.FormatUint(id, 10)) {
			return m, nil
		}
	}
	return message{}, fmt.Errorf("no response to %s (not retried)", method)
}
func trueResult(m message) bool {
	return string(m.Result) == "true" && (len(m.Error) == 0 || string(m.Error) == "null")
}
func rpcError(m message) (string, string) {
	var o struct {
		Code    json.RawMessage `json:"code"`
		Message string          `json:"message"`
	}
	if json.Unmarshal(m.Error, &o) == nil && len(o.Code) > 0 {
		return strings.Trim(string(o.Code), "\""), o.Message
	}
	var a []json.RawMessage
	if json.Unmarshal(m.Error, &a) == nil && len(a) > 0 {
		var text string
		if len(a) > 1 {
			_ = json.Unmarshal(a[1], &text)
		}
		return strings.Trim(string(a[0]), "\""), text
	}
	return "?", string(m.Error)
}
func (s *Stratum) authorize(login string) error {
	m, e := s.request("mining.subscribe", []string{wireAgent})
	if e != nil {
		return e
	}
	if len(m.Result) == 0 || string(m.Result) == "null" || string(m.Result) == "false" || (len(m.Error) > 0 && string(m.Error) != "null") {
		return permanentError{fmt.Sprintf("subscribe refused: %s", m.Error)}
	}
	m, e = s.request("mining.authorize", []string{login, "x"})
	if e != nil {
		return e
	}
	if !trueResult(m) {
		return permanentError{fmt.Sprintf("authorization refused: %s. Pool may still be private; check wallet/selected port.", m.Error)}
	}
	s.log("AUTHORIZED | %s", login)
	end := time.Now().Add(30 * time.Second)
	for s.job == nil && time.Now().Before(end) {
		m, ok, e := s.next(time.Until(end))
		if e != nil {
			return e
		}
		if !ok {
			break
		}
		if e = s.handle(m); e != nil {
			return e
		}
	}
	if s.job == nil {
		return errors.New("pool did not send WINEX work")
	}
	return nil
}
