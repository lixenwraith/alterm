// Package server owns the sessions: each a program on a pseudo-terminal and the
// core that reads it. Clients reach it over a socket in the user's runtime
// directory, the user's alone, and speak package wire; it sends each client the
// rows that changed, one update in flight, and sends a session's program the
// input it is handed as the modes that program set ask. doc/todo.md has what is owed.
package server
