package text

import (
	"slices"
	"strings"
	"testing"
)

func sentences(s, code string) []string {
	var out []string
	l := newLanguage(code)
	for _, p := range l.pieces(s, []Item{{Kind: KindText, to: len(s)}}) {
		out = append(out, s[p.from:p.to])
	}
	return out
}

// A bar in the input marks where a sentence must end. The space after it
// belongs to the test, not to the text.
func TestSentences(t *testing.T) {
	tests := []struct{ language, text string }{
		{"en-US", "One.| Two!| Three?| Four"},
		{"en-US", "Dr. Smith met Mr. Jones.| They left."},
		{"en-US", "J. K. Rowling wrote it.| It sold."},
		{"en-US", "We chose Plan B.| Then we left."},
		{"en-US", "So do I.| Bob does not."},
		{"en-US", "The U.S. Army came.| It left."},
		{"en-US", "He lives in the U.S.| He likes it."},
		{"en-US", "Meet at 5 p.m.| Bring food."},
		{"en-US", "Meet at 5 p.m. on Monday."},
		{"en-US", "It costs 3.50 now.| Cheap."},
		{"en-US", "In 2024.| Then more."},
		{"en-US", "See No. 7 and p. 5.| Done."},
		{"en-US", "She said no.| Then she left."},
		{"en-US", "Come on Tues. 3/14 at noon.| Bring food."},
		{"en-US", "Apples, pears, etc.| Next we eat."},
		{"en-US", "Fruit, e.g. apples, is good."},
		{"en-US", "Wait... what?| Yes..."},
		{"en-US", "Well…| Now then."},
		{"en-US", "“Really?” she asked.| “Yes.”| He nodded."},
		{"en-US", "(It rained.)| We stayed."},
		{"en-US", "Yahoo! is a company."},
		{"en-US", "What?!| No."},
		{"en-US", "Visit example.com today.| Or not."},
		{"en-US", "Mr. and Mrs. Smith vs. Dr. No."},
		{"de-DE", "Am 5. Mai kam Dr. Braun.| Er blieb z. B. lange."},
		{"de-DE", "Das ist z.B. Berlin.| Schön."},
		{"fr-FR", "M. Dupont et Mme. Petit.| Bonjour !| Ça va ?"},
		{"es-ES", "¿Qué tal?| ¡Bien!| El Sr. López."},
		{"ru-RU", "Это г. Москва.| Да."},
		{"hi-IN", "यह एक है।| यह दो है।"},
		{"ar", "كيف حالك؟| أنا بخير."},
		{"ur", "یہ ایک ہے۔| یہ دو ہے۔"},
	}
	for _, tt := range tests {
		want := strings.Split(tt.text, "| ")
		if got := sentences(strings.ReplaceAll(tt.text, "|", ""), tt.language); !slices.Equal(got, want) {
			t.Errorf("%s:\n got %q\nwant %q", tt.language, got, want)
		}
	}
}

func TestSentencesWithoutSpaces(t *testing.T) {
	tests := []struct {
		language, text string
		want           []string
	}{
		{"zh-CN", "你好。今天很好！走吧？好", []string{"你好。", "今天很好！", "走吧？", "好"}},
		{"ja", "「行く。」と言った。「はい。」「いいえ。」", []string{"「行く。」と言った。", "「はい。」", "「いいえ。」"}},
		{"zh-CN", "版本3.5很好。", []string{"版本3.5很好。"}},
	}
	for _, tt := range tests {
		if got := sentences(tt.text, tt.language); !slices.Equal(got, tt.want) {
			t.Errorf("%s: got %q, want %q", tt.text, got, tt.want)
		}
	}
}

func TestLines(t *testing.T) {
	wrapped := "The committee met on Tuesday to discuss the budget and the\n" +
		"staffing plan for the new building, which was already late and\n" +
		"London was mentioned twice. Then everyone went home for dinner\n" +
		"and slept."
	tests := []struct {
		name, text string
		want       int
	}{
		{"list", "Milk\nEggs\nBread", 3},
		{"wrapped at a width", wrapped, 2},
		{"unfinished line", "This is a line that was broken in the middle of a\nsentence by an e-mail program.", 1},
		{"poem", "The woods are lovely, dark and deep,\nBut I have promises to keep,\nAnd miles to go before I sleep,\nAnd miles to go before I sleep.", 4},
		{"paragraphs", "One\n\n\nTwo", 2},
		{"title and text", "A short title\nthe text begins in small letters.", 2},
		{"list with marks", "- the first thing on the list is quite a long thing to say\n- another thing", 2},
	}
	for _, tt := range tests {
		if got := sentences(tt.text, "en-US"); len(got) != tt.want {
			t.Errorf("%s: got %d pieces %q, want %d", tt.name, len(got), got, tt.want)
		}
	}
}
