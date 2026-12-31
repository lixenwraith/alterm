// Package alterm is the settings files at the root of the repository, which only a package there can embed. It has no
// code: cmd/alterm is the program, and config what reads these.
package alterm

import _ "embed"

// Defaults is alterm.toml.default: every setting at its default, and what each is
//
//go:embed alterm.toml.default
var Defaults string
