package core

import "fmt"

// Size writes a number of bytes for people, in the decimal units disks and
// downloads are sold in: "850 KB", "64 MB", "2.9 GB".
func Size(bytes int64) string {
	const kb, mb, gb = 1_000, 1_000_000, 1_000_000_000
	switch n := float64(bytes); {
	case bytes < kb:
		return fmt.Sprintf("%d bytes", bytes)
	case bytes < 999_500:
		return fmt.Sprintf("%.0f KB", n/kb)
	case bytes < 999_500_000:
		return fmt.Sprintf("%.0f MB", n/mb)
	default:
		return fmt.Sprintf("%.1f GB", n/gb)
	}
}
