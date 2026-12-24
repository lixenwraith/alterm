package main

import (
	"encoding/binary"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

// pinner starts a program on one core
var pinner = []string{"cpuset", "-l"}

// usageOf reads a process's resource usage as procstat prints it, its threads'
// summed: times as hours:minutes:seconds to the microsecond, a thread's sleeps
// as its voluntary switches
func usageOf(pid int) (usage, error) {
	out, err := exec.Command("procstat", "-r", strconv.Itoa(pid)).Output()
	if err != nil {
		return usage{}, err
	}
	var u usage
	for _, l := range strings.Split(string(out), "\n") {
		f := strings.Fields(l)
		if len(f) == 0 {
			continue
		}
		v := f[len(f)-1]
		n, _ := strconv.ParseUint(v, 10, 64)
		switch {
		case strings.Contains(l, "user time"):
			u.user = clock(v)
		case strings.Contains(l, "system time"):
			u.sys = clock(v)
		case strings.Contains(l, "voluntary context switches") && !strings.Contains(l, "involuntary"):
			u.slept = n
		}
	}
	return u, nil
}

// resident is the memory a process holds, in bytes: ki_rssize of its struct kinfo_proc, in
// pages, which a fork of ps for each look would take the time of a hand-over to tell
func resident(pid int) int {
	const size, rssize = 1088, 264
	info, err := unix.SysctlRaw("kern.proc.pid", pid)
	if err != nil || len(info) != size {
		return 0
	}
	return int(binary.LittleEndian.Uint64(info[rssize:])) * os.Getpagesize()
}

// clock reads hh:mm:ss.ffffff
func clock(s string) time.Duration {
	var d time.Duration
	for _, part := range strings.Split(s, ":") {
		f, _ := strconv.ParseFloat(part, 64)
		d = d*60 + time.Duration(f*float64(time.Second))
	}
	return d
}

// machine is the processor's name and its count of cores
func machine() string {
	out, _ := exec.Command("sysctl", "-n", "hw.model", "hw.ncpu").Output()
	f := strings.Split(strings.TrimSpace(string(out)), "\n")
	return fmt.Sprintf("%s, %s cores", f[0], f[len(f)-1])
}
