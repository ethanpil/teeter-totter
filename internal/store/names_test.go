package store

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func FuzzCleanName(f *testing.F) {
	for _, s := range []string{"con", "a/b", "..", "COM1.x", ". . nul", "e\u0301\u0302", strings.Repeat("你好 ", 100)} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, name string) {
		got := CleanName(name)
		if strings.ContainsAny(got, `<>:"/\|?*`+"\x00\n") || strings.HasSuffix(got, ".") || strings.HasSuffix(got, " ") ||
			len(got) > maxName+1 || !utf8.ValidString(got) || IsReservedName(got) || CleanName(got) != got {
			t.Fatalf("CleanName(%q) = %q", name, got)
		}
	})
}
