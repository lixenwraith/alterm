//go:build alterm_gui && (linux || freebsd || windows) && !alterm_nogui

package main

// An alterm_gui build is the desktop's: it opens the window wherever it is
// started, unless -nested asks for the terminal
func init() { windowByDefault = true }
