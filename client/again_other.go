//go:build !linux && !freebsd

package client

import "errors"

// follows is whether a client here can become another binary: there is no server here yet that would ask
const follows = false

// Exec makes this process the binary at b's path, on Linux and FreeBSD alone
func (b *Becomes) Exec(...string) error { return errors.ErrUnsupported }
