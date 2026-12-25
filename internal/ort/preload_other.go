//go:build !windows

package ort

func preload(string) error { return nil }
