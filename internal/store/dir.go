package store

import "os"

// mkdirAll makes dir and its parents.
func mkdirAll(dir string) error { return os.MkdirAll(dir, 0o755) }
