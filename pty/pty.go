// Package pty runs a program on a pseudo-terminal: it opens the pair, starts the
// program as the leader of a session of its own with the terminal as its
// controlling one, and hands the server the side it reads and writes, the
// program's size to set and its end to wait for. doc/todo.md has what is owed.
package pty
