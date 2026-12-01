//go:build windows && !amd64

package main

import "fmt"

func devices() ([]Device, error)    { return nil, fmt.Errorf("Windows x64 required") }
func openGPU(d Device) (GPU, error) { return nil, fmt.Errorf("Windows x64 required") }
