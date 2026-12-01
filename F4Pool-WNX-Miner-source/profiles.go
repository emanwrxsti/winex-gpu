package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
)

type Profile struct {
	Name       string `json:"name"`
	Mode       string `json:"mode"`
	Wallet     string `json:"wallet"`
	Worker     string `json:"worker"`
	GPU        string `json:"gpu"`
	DeviceName string `json:"device_name,omitempty"`
}
type Settings struct {
	Last     string    `json:"last_profile"`
	Profiles []Profile `json:"profiles"`
}

func configPath() (string, error) {
	base, e := os.UserConfigDir()
	if e != nil {
		return "", e
	}
	if b := os.Getenv("LOCALAPPDATA"); runtime.GOOS == "windows" && b != "" {
		base = b
	}
	return filepath.Join(base, "F4Pool", "WNXMiner", "profiles.json"), nil
}
func (p Profile) port() int {
	if p.Mode == "SOLO" {
		return 4461
	}
	return 4460
}
func (p Profile) validate() error {
	if !nameRE.MatchString(p.Name) || !nameRE.MatchString(p.Worker) || !walletRE.MatchString(p.Wallet) || (p.Mode != "PPLNS" && p.Mode != "SOLO") {
		return fmt.Errorf("invalid saved profile (name, wallet, worker or mode)")
	}
	if p.GPU != "all" {
		n, e := strconv.Atoi(p.GPU)
		if e != nil || n < 0 {
			return fmt.Errorf("invalid saved GPU selection")
		}
	}
	return nil
}
func (s *Settings) find(name string) (Profile, bool) {
	for _, p := range s.Profiles {
		if strings.EqualFold(p.Name, name) {
			return p, true
		}
	}
	return Profile{}, false
}
func loadSettings(path string) (Settings, error) {
	var s Settings
	f, e := os.Open(path)
	if os.IsNotExist(e) {
		return s, nil
	}
	if e != nil {
		return s, e
	}
	defer f.Close()
	b, e := io.ReadAll(io.LimitReader(f, 1048577))
	if e != nil {
		return s, e
	}
	if len(b) > 1048576 {
		return s, fmt.Errorf("profile file too large")
	}
	if e = json.Unmarshal(b, &s); e != nil {
		return s, e
	}
	seen := map[string]bool{}
	for _, p := range s.Profiles {
		if e = p.validate(); e != nil {
			return s, e
		}
		k := strings.ToLower(p.Name)
		if seen[k] {
			return s, fmt.Errorf("duplicate saved profile %s", p.Name)
		}
		seen[k] = true
	}
	return s, nil
}
func saveSettings(path string, s Settings) error {
	if e := os.MkdirAll(filepath.Dir(path), 0700); e != nil {
		return e
	}
	b, e := json.MarshalIndent(s, "", "  ")
	if e != nil {
		return e
	}
	f, e := os.CreateTemp(filepath.Dir(path), "profiles-*.tmp")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	if _, e = f.Write(append(b, '\n')); e == nil {
		e = f.Sync()
	}
	ce := f.Close()
	if e != nil {
		return e
	}
	if ce != nil {
		return ce
	}
	return os.Rename(f.Name(), path)
}
func ask(r *bufio.Reader, q string) (string, error) {
	fmt.Print(q)
	s, e := r.ReadString('\n')
	if e != nil && len(s) == 0 {
		return "", e
	}
	return strings.TrimSpace(s), nil
}
func askValid(r *bufio.Reader, q string, valid func(string) bool) (string, error) {
	for {
		s, e := ask(r, q)
		if e != nil {
			return "", e
		}
		if valid(s) {
			return s, nil
		}
		fmt.Println("Invalid option. Please try again.")
	}
}
func selectGPU(r *bufio.Reader, ds []Device) (string, string, error) {
	if len(ds) == 1 {
		return "0", ds[0].Name, nil
	}
	fmt.Println("  A) All detected GPUs")
	for i, d := range ds {
		fmt.Printf("  %d) %s (%s)\n", i+1, d.Name, d.Vendor)
	}
	s, e := askValid(r, "GPU selection [A = all]: ", func(s string) bool {
		if s == "" || strings.EqualFold(s, "a") {
			return true
		}
		n, e := strconv.Atoi(s)
		return e == nil && n >= 1 && n <= len(ds)
	})
	if e != nil {
		return "", "", e
	}
	if s == "" || strings.EqualFold(s, "a") {
		return "all", "", nil
	}
	n, _ := strconv.Atoi(s)
	return strconv.Itoa(n - 1), ds[n-1].Name, nil
}
func createProfile(r *bufio.Reader, s Settings, ds []Device) (Profile, error) {
	var p Profile
	var e error
	p.Name, e = askValid(r, "New profile name (letters/numbers/_/-): ", func(v string) bool { _, exists := s.find(v); return nameRE.MatchString(v) && !exists })
	if e != nil {
		return p, e
	}
	v, e := askValid(r, "Mining mode: 1) PPLNS  2) SOLO [1]: ", func(v string) bool {
		return v == "" || v == "1" || v == "2" || strings.EqualFold(v, "PPLNS") || strings.EqualFold(v, "SOLO")
	})
	if e != nil {
		return p, e
	}
	p.Mode = "PPLNS"
	if v == "2" || strings.EqualFold(v, "SOLO") {
		p.Mode = "SOLO"
	}
	v, e = askValid(r, "WINEX public wallet address (WNX...): ", func(v string) bool { return walletRE.MatchString(strings.ToUpper(v)) })
	if e != nil {
		return p, e
	}
	p.Wallet = strings.ToUpper(v)
	p.Worker, e = askValid(r, "Worker name [gpu01]: ", func(v string) bool { return v == "" || nameRE.MatchString(v) })
	if e != nil {
		return p, e
	}
	if p.Worker == "" {
		p.Worker = "gpu01"
	}
	p.GPU, p.DeviceName, e = selectGPU(r, ds)
	return p, e
}
func selectedDevices(p Profile, ds []Device) ([]int, error) {
	if p.GPU == "all" {
		out := make([]int, len(ds))
		for i := range ds {
			out[i] = i
		}
		return out, nil
	}
	n, e := strconv.Atoi(p.GPU)
	if e != nil || n < 0 || n >= len(ds) || p.DeviceName != ds[n].Name {
		return nil, fmt.Errorf("saved GPU changed or is missing; select a new GPU")
	}
	return []int{n}, nil
}
func chooseProfile(r *bufio.Reader, s *Settings, ds []Device, path, requested string) (Profile, []int, error) {
	var p Profile
	var e error
	if requested != "" {
		var ok bool
		p, ok = s.find(requested)
		if !ok {
			return p, nil, fmt.Errorf("profile %q not found", requested)
		}
	} else {
		for {
			fmt.Println("\nSaved mining profiles")
			for i, v := range s.Profiles {
				mark := ""
				if strings.EqualFold(v.Name, s.Last) {
					mark = " (last used)"
				}
				fmt.Printf("  %d) %s | %s | %s | %s%s\n", i+1, v.Name, v.Mode, v.Wallet, v.Worker, mark)
			}
			fmt.Println("  N) Create new profile\n  Q) Quit")
			v, err := ask(r, "Select profile (Enter = last used): ")
			if err != nil {
				return p, nil, err
			}
			if strings.EqualFold(v, "q") {
				return p, nil, io.EOF
			}
			if strings.EqualFold(v, "n") || (v == "" && len(s.Profiles) == 0) {
				p, e = createProfile(r, *s, ds)
				if e != nil {
					return p, nil, e
				}
				s.Profiles = append(s.Profiles, p)
				break
			}
			if v == "" {
				if last, ok := s.find(s.Last); ok {
					p = last
					break
				}
			}
			n, err := strconv.Atoi(v)
			if err == nil && n >= 1 && n <= len(s.Profiles) {
				p = s.Profiles[n-1]
				break
			}
			fmt.Println("Please select a saved profile or N.")
		}
	}
	ids, e := selectedDevices(p, ds)
	if e != nil {
		fmt.Println(e)
		p.GPU, p.DeviceName, e = selectGPU(r, ds)
		if e != nil {
			return p, nil, e
		}
		ids, e = selectedDevices(p, ds)
		if e != nil {
			return p, nil, e
		}
	}
	for i := range s.Profiles {
		if strings.EqualFold(s.Profiles[i].Name, p.Name) {
			s.Profiles[i] = p
		}
	}
	s.Last = p.Name
	if e = saveSettings(path, *s); e != nil {
		return p, nil, e
	}
	fmt.Printf("Profile saved: %s\n", path)
	return p, ids, nil
}
