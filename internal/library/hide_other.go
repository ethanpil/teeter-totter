//go:build !windows

package library

func hide(string) error { return nil } // the leading dot is enough
