package main

import (
	"bufio"
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// pinner starts a program on one core
var pinner = []string{"taskset", "-c"}

// tick is a clock tick of /proc's times, USER_HZ, 100 on every Linux there is
const tick = 10 * time.Millisecond

// usageOf reads a process's CPU from its stat, which keeps the time of its
// threads that ended, its reads from its io, and each thread's sleeps from
// its status
func usageOf(pid int) (usage, error) {
	dir := filepath.Join("/proc", strconv.Itoa(pid))
	stat, err := os.ReadFile(filepath.Join(dir, "stat"))
	if err != nil {
		return usage{}, err
	}
	f := strings.Fields(string(stat[bytes.LastIndexByte(stat, ')')+1:]))
	var u usage
	if len(f) > 12 {
		utime, _ := strconv.ParseInt(f[11], 10, 64)
		stime, _ := strconv.ParseInt(f[12], 10, 64)
		u.user, u.sys = time.Duration(utime)*tick, time.Duration(stime)*tick
	}
	if io, err := os.ReadFile(filepath.Join(dir, "io")); err == nil {
		for _, l := range strings.Split(string(io), "\n") {
			k, v, _ := strings.Cut(l, ":")
			n, _ := strconv.ParseUint(strings.TrimSpace(v), 10, 64)
			switch k {
			case "syscr":
				u.reads = n
			case "rchar":
				u.read = n
			}
		}
	}
	tasks, _ := filepath.Glob(filepath.Join(dir, "task", "*", "status"))
	for _, t := range tasks {
		f, err := os.Open(t)
		if err != nil {
			continue
		}
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			k, v, _ := strings.Cut(sc.Text(), ":")
			n, _ := strconv.ParseUint(strings.TrimSpace(v), 10, 64)
			switch k {
			case "voluntary_ctxt_switches":
				u.slept += n
			}
		}
		f.Close()
	}
	return u, nil
}

// resident is the memory a process holds, in bytes: its statm's second figure, in pages
func resident(pid int) int {
	var all, held int
	data, _ := os.ReadFile(filepath.Join("/proc", strconv.Itoa(pid), "statm"))
	fmt.Sscan(string(data), &all, &held)
	return held * os.Getpagesize()
}

// machine is the processor's name and its count of cores
func machine() string {
	data, _ := os.ReadFile("/proc/cpuinfo")
	model, n := "unknown", 0
	for _, l := range strings.Split(string(data), "\n") {
		k, v, _ := strings.Cut(l, ":")
		switch strings.TrimSpace(k) {
		case "model name":
			model = strings.TrimSpace(v)
		case "processor":
			n++
		}
	}
	return fmt.Sprintf("%s, %d cores", model, n)
}
