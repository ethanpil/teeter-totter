package core

import "testing"

func TestSize(t *testing.T) {
	for n, want := range map[int64]string{
		0: "0 bytes", 999: "999 bytes", 1_000: "1 KB", 999_499: "999 KB", 999_500: "1 MB",
		63_221_984: "63 MB", 999_499_999: "999 MB", 999_500_000: "1.0 GB", 2_900_000_000: "2.9 GB",
	} {
		if got := Size(n); got != want {
			t.Errorf("%d: got %q, want %q", n, got, want)
		}
	}
}
