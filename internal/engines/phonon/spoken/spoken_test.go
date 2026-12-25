package spoken

import (
	"bufio"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"unicode/utf8"
)

// TestMakers compares with the output of the makers' own program.
func TestMakers(t *testing.T) {
	f, err := os.Open("../testdata/text.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	rows := 0
	lines := bufio.NewScanner(f)
	lines.Buffer(nil, 1<<20)
	for lines.Scan() {
		var g struct{ Input, Normalized string }
		if err := json.Unmarshal(lines.Bytes(), &g); err != nil {
			t.Fatal(err)
		}
		rows++
		if got := English(g.Input); got != g.Normalized {
			t.Errorf("%q:\n got %q\nwant %q", g.Input, got, g.Normalized)
		}
	}
	if err := lines.Err(); err != nil || rows < 400 {
		t.Errorf("%d rows, %v", rows, err)
	}
}

// TestEnglish shows what the rules do. The odd ones are the makers'.
func TestEnglish(t *testing.T) {
	for text, want := range map[string]string{
		"":                                  "",
		"Nothing to do here.":               "Nothing to do here.",
		"1,234.56 and 1999":                 "1 thousand 234 point 56 and 1999",
		"It was $4.59, not $1.":             "It was 4 dollars and 59 cents, not 1 dollars.",
		"€2bn or $3.5 billion":              "2 billion euros or 3 point 5 billion dollars",
		"10-20 people, 3:1, v2.4":           "10 to 20 people, 3 to 1, V 2 point 4",
		"5 m² and 1 L":                      "5 square meters and 1 liter",
		"at 10:00, 15:00 EST, 5:00 pm":      "at 10 o'clock, 15 hundred E S T, 5 pm",
		"on 2024-03-15 or 03/04/2024":       "on the 15th of March 2024 or 03/04/2024",
		"write to jo.li@example.com":        "write to jo dot li at example dot com",
		"https://example.io/docs":           "H-T-T-P-S colon slash slash example dot I-O slash docs",
		"Dr. Lee, Lt. Col. Fox, Elm St.":    "Dr. Lee, Lieutenant Colonel Fox, Elm Street.",
		"Chapter IV, Mon-Fri, 3rd fl.":      "Chapter 4, Monday to Friday, 3rd floor",
		"★★★☆☆ and 20 °C":                   "3 out of 5 stars and 20 degrees Celsius",
		"Wait… (really) — yes; “ok”":        "Wait, really, yes, \"ok",
		"call +1 800 555 0199":              "call plus one, eight zero zero, five five five, zero one nine nine",
		"and/or 60 km/hr":                   "and or 60 km/hr",
		"yesss, a damn good fucking joke 😀": "yesss, a damn good fucking joke",
	} {
		if got := English(text); got != want {
			t.Errorf("%q:\n got %q\nwant %q", text, got, want)
		}
	}
}

func FuzzEnglish(f *testing.F) {
	for _, s := range []string{"", "$", "-$", "1:", "+", "° N°", "★½", "a@b.", "://.", "1/02 to 15/02", "x²³", "\u0660٫٥", "-", "0:0:0", "\xff"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		if got := English(s); utf8.ValidString(s) && !utf8.ValidString(got) || strings.HasSuffix(got, `"`) {
			t.Errorf("%q: got %q", s, got)
		}
	})
}
