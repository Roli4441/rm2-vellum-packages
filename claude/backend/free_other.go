//go:build !linux

package main

import "errors"

// Only the tablet needs the real number.
func freeBytes(string) (int64, error) { return 0, errors.New("unknown") }
