//go:build linux

package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"syscall"
)

type check struct {
	Name   string `json:"name"`
	State  string `json:"state"`
	Detail string `json:"detail"`
}

func fileText(path string) string {
	b, err := readLimited(path, 1<<20)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}
func memBytes(raw, key string) uint64 {
	for _, line := range strings.Split(raw, "\n") {
		p := strings.Fields(line)
		if len(p) == 3 && p[0] == key+":" && p[2] == "kB" {
			n, e := strconv.ParseUint(p[1], 10, 64)
			if e == nil && n <= ^uint64(0)/1024 {
				return n * 1024
			}
		}
	}
	return 0
}
func cpuLimit(raw string, host float64) float64 {
	p := strings.Fields(raw)
	if len(p) != 2 || p[0] == "max" {
		return host
	}
	q, e := strconv.ParseFloat(p[0], 64)
	period, f := strconv.ParseFloat(p[1], 64)
	if e != nil || f != nil || q <= 0 || period <= 0 {
		return host
	}
	if q/period < host {
		return q / period
	}
	return host
}
func lowerMemory(raw string, host uint64) uint64 {
	n, e := strconv.ParseUint(strings.TrimSpace(raw), 10, 64)
	if e == nil && n > 0 && (host == 0 || n < host) {
		return n
	}
	return host
}
func listeners(raw string) map[uint64]bool {
	out := map[uint64]bool{}
	for _, line := range strings.Split(raw, "\n") {
		p := strings.Fields(line)
		if len(p) < 4 || p[3] != "0A" {
			continue
		}
		i := strings.LastIndex(p[1], ":")
		if i < 0 {
			continue
		}
		n, e := strconv.ParseUint(p[1][i+1:], 16, 16)
		if e == nil {
			out[n] = true
		}
	}
	return out
}
func doctor(args []string) error {
	fs := flag.NewFlagSet("doctor", flag.ContinueOnError)
	target := fs.String("path", "/", "existing target filesystem")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return errors.New("unexpected arguments")
	}
	checks := []check{}
	add := func(name, state, detail string) { checks = append(checks, check{name, state, detail}) }
	osrel := fileText("/etc/os-release")
	distro := map[string]string{}
	for _, line := range strings.Split(osrel, "\n") {
		k, v, ok := strings.Cut(line, "=")
		if ok {
			distro[k] = strings.Trim(v, "\"")
		}
	}
	state := "warn"
	if distro["ID"] == "ubuntu" && (distro["VERSION_ID"] == "22.04" || distro["VERSION_ID"] == "24.04") {
		state = "candidate"
	}
	add("os", state, distro["ID"]+" "+distro["VERSION_ID"]+"; compatibility test pending")
	cores := cpuLimit(fileText("/sys/fs/cgroup/cpu.max"), float64(runtime.NumCPU()))
	state = "candidate"
	if cores < 6 {
		state = "warn"
	}
	add("cpu", state, fmt.Sprintf("%.2f effective CPU estimate; target 6", cores))
	mem := fileText("/proc/meminfo")
	total := lowerMemory(fileText("/sys/fs/cgroup/memory.max"), memBytes(mem, "MemTotal"))
	state = "candidate"
	if total < 12_000_000_000 {
		state = "warn"
	}
	if total == 0 {
		state = "unknown"
	}
	add("memory", state, fmt.Sprintf("effective estimate %d bytes; host available %d; target 12 GB", total, memBytes(mem, "MemAvailable")))
	var stat syscall.Statfs_t
	if err := syscall.Statfs(*target, &stat); err != nil {
		add("disk", "unknown", err.Error())
	} else {
		free := stat.Bavail * uint64(stat.Bsize)
		state = "candidate"
		if free < 100_000_000_000 {
			state = "warn"
		}
		add("disk", state, fmt.Sprintf("%d free bytes; target profile 150 GB total", free))
	}
	for _, name := range []string{"docker", "wg", "nft"} {
		_, err := exec.LookPath(name)
		state = "candidate"
		if err != nil {
			state = "missing"
		}
		add(name, state, "binary presence only; version and behavior not validated")
	}
	v4, v6 := fileText("/proc/net/tcp"), fileText("/proc/net/tcp6")
	a, b := listeners(v4), listeners(v6)
	for _, port := range []uint64{80, 443, 5432, 9306, 9308} {
		state = "candidate"
		detail := "no listener observed"
		if a[port] || b[port] {
			state = "warn"
			detail = "existing listener; do not overwrite or stop automatically"
		} else if v4 == "" || v6 == "" {
			state = "unknown"
			detail = "incomplete listener inventory"
		}
		add(fmt.Sprintf("tcp_%d", port), state, detail)
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(map[string]any{"mode": "read_only_preflight", "installation_ready": false, "checks": checks, "note": "cgroup estimates are not a full VPS or nested cgroup audit; no network or production readiness test executed"})
}
