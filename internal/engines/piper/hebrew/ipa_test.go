package hebrew

import "testing"

// The golden test compares whole texts with upstream; these are the rules that
// differ, and their limits.
func TestWordToIPA(t *testing.T) {
	for word, want := range map[string]string{
		// holam without vav
		"לֹא": "lˈo", "רֹאשׁ": "ʁˈoʃ", "עֲוֺן": "ˈavon", "חוֹל": "χˈol",
		// consonants after a silent sheva
		"פַּארְק": "pˈaʁk", "טוֹסְט": "tˈost",
		// kol, with prefixes, but not other words
		"כָּל": "kˈol", "וְשֶׁבְּכָל": "veʃebeχˈol", "אָכָל": "ˈaχal", "כָּלָה": "kalˈa",
		// furtive patah
		"רוּחַ": "ʁˈuaχ", "שׁוֹמֵעַ,": "ʃomˈea", "גָּבוֹהַּ": "gavˈoah", "פָּתַח": "pˈataχ", "בָּרֶגַע": "baʁegˈa", "חַ": "χˈa",
		// geresh and quotes
		"גִּ׳ינְס": "dʒˈins", "צִ'יפְּס": "tʃˈipes", "סֶנְדְּוִיץ’": "sendevˈitʃ", "זָ׳קֵט": "zˈaket", "'דָּג'": "dˈag", "'צִ'יפְּס'": "tʃˈipes", "גַב'": "gˈav",
		// nothing to say
		"": "", "–": "", "abc": "", "ק": "",
	} {
		if got := wordToIPA(word); got != want {
			t.Errorf("%s: got %s, want %s", word, got, want)
		}
	}
}
