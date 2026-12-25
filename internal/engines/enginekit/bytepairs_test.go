package enginekit

import (
	"slices"
	"testing"
)

func TestBytePairs(t *testing.T) {
	ids := map[string]int64{"ab": 300, "abc": 301, "bc": 302, "Ġa": 303}
	for b, letter := range byteLetters() {
		ids[letter] = int64(b)
	}
	merges := [][2]string{{"b", "c"}, {"a", "b"}, {"ab", "c"}, {"Ġ", "a"}}
	p, err := NewBytePairs(ids, merges)
	if err != nil {
		t.Fatal(err)
	}
	for word, want := range map[string][]int64{
		"": nil, "abab": {300, 300}, "abc": {'a', 302}, " a": {303}, "é\x00": {0xc3, 0xa9, 0}, "\xff": {0xff},
	} {
		if got := p.Append([]int64{7}, word); !slices.Equal(got, append([]int64{7}, want...)) {
			t.Errorf("%q: got %v, want %v", word, got, want)
		}
	}
	if _, err := NewBytePairs(ids, nil); err == nil {
		t.Error("no error without merges")
	}
	if _, err := NewBytePairs(ids, [][2]string{{"x", "y"}}); err == nil {
		t.Error("no error for a pair without a number")
	}
	delete(ids, "a")
	if _, err := NewBytePairs(ids, merges); err == nil {
		t.Error("no error for a byte without a number")
	}
}
