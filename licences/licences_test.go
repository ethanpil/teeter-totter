package licences

import (
	"os"
	"regexp"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestText(t *testing.T) {
	text, err := Text()
	if err != nil {
		t.Fatal(err)
	}
	if !utf8.ValidString(text) || strings.Contains(text, "\r") {
		t.Error("not clean UTF-8 text")
	}
	notice, err := os.ReadFile("NOTICE.md")
	if err != nil {
		t.Fatal(err)
	}
	rows := regexp.MustCompile(`(?m)^\| (.+?)(?:<br>.*?)? \| .*\]\((.+?)\) \|$`).FindAllStringSubmatch(string(notice), -1)
	if len(rows) < 20 {
		t.Errorf("only %d parts listed", len(rows))
	}
	overview, texts, _ := strings.Cut(text, "____")
	for _, row := range rows {
		licence, err := os.ReadFile(row[2])
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(overview, "\n"+row[1]+"\n    Version: ") || !strings.Contains(texts, "_\n"+row[1]+"\n\n"+string(licence)) {
			t.Errorf("%s is not credited", row[1])
		}
	}
	if m := regexp.MustCompile(`<br>|\]\(|\|--|(?m)^#`).FindString(overview); m != "" {
		t.Errorf("markup in the overview: %q", m)
	}
}

// The overview must name the versions that scripts/native.sh builds.
func TestNativeVersions(t *testing.T) {
	script, err := os.ReadFile("../scripts/native.sh")
	if err != nil {
		t.Fatal(err)
	}
	notice, err := os.ReadFile("NOTICE.md")
	if err != nil {
		t.Fatal(err)
	}
	pins := regexp.MustCompile(`(?m)^(?:ESPEAK_COMMIT|LAME_VERSION|DRMP3_COMMIT|ORT_VERSION|ORT_MAC_TAG)=(\S+)`).FindAllStringSubmatch(string(script), -1)
	if len(pins) != 5 {
		t.Fatalf("found %d of 5 versions in native.sh", len(pins))
	}
	for _, p := range pins {
		if !strings.Contains(string(notice), p[1]) {
			t.Errorf("NOTICE.md does not mention %s", p[0])
		}
	}
}
