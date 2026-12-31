package config

import "io/fs"

// trusted reports whether a file is its user's, of which its mode says nothing here
func trusted(fs.FileInfo) bool { return true }
