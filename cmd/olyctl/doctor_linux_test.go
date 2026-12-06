//go:build linux

package main

import "testing"

func TestPreflightParsers(t *testing.T) {
	if memBytes("MemTotal: 1024 kB\nMemAvailable: 512 kB", "MemTotal") != 1048576 {
		t.Fatal("memory")
	}
	if cpuLimit("200000 100000", 8) != 2 || cpuLimit("max 100000", 8) != 8 {
		t.Fatal("CPU quota")
	}
	if lowerMemory("1024", 2048) != 1024 || lowerMemory("max", 2048) != 2048 {
		t.Fatal("memory quota")
	}
	p := listeners(" 0: 00000000:0050 00000000:0000 0A rest\n 1: 00000000:01BB 00000000:0000 01 rest")
	if !p[80] || p[443] {
		t.Fatal(p)
	}
}
