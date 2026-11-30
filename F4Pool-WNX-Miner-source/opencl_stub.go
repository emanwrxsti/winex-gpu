//go:build !windows && (!linux || !amd64 || !cgo)

package main

import "fmt"

func devices() ([]Device, error) {
	return nil, fmt.Errorf("GPU mining requires Windows x64 or Linux x64 with cgo enabled; offline CPU tests are supported here")
}
func openGPU(d Device) (GPU, error) { return nil, fmt.Errorf("supported OpenCL runtime required") }
