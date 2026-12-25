package hebrew

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Upstream leaves numbers out. Here they become words with niqqud, in the
// feminine form that Hebrew uses for counting, reading and bare numbers. The noun
// that follows may want the masculine form; that is a mistake of grammar, but
// the number is understood.

// numberPattern finds either a dotted date or version (group 1) or a number with
// the sign that belongs to it: sign before, whole part, decimals, sign after.
var numberPattern = regexp.MustCompile(`(\d+(?:\.\d+){2,})|([₪$€£]\s?)?(\d{1,3}(?:,\d{3})+|\d+)(?:\.(\d+))?(\s?[%₪$€£])?`)

var signs = map[rune]string{
	'%': "אָחוּז", '₪': "שֶׁקֶל", '$': "דּוֹלָר", '€': "אֵירוֹ", '£': "פָּאוּנְד",
}

const (
	maxNumberDigits = 12 // longer ones are read digit by digit
	pointWord       = "נְקוּדָה"
	oneMasculine    = "אֶחָד"
)

var (
	units = []string{"אֶפֶס", "אַחַת", "שְׁתַּיִים", "שָׁלוֹשׁ", "אַרְבַּע", "חָמֵשׁ", "שֵׁשׁ", "שֶׁבַע", "שְׁמוֹנֶה", "תֵּשַׁע",
		"עֶשֶׂר", "אַחַת עֶשְׂרֵה", "שְׁתֵּים עֶשְׂרֵה", "שְׁלוֹשׁ עֶשְׂרֵה", "אַרְבַּע עֶשְׂרֵה", "חֲמֵשׁ עֶשְׂרֵה", "שֵׁשׁ עֶשְׂרֵה",
		"שְׁבַע עֶשְׂרֵה", "שְׁמוֹנֶה עֶשְׂרֵה", "תְּשַׁע עֶשְׂרֵה"}
	tens     = []string{"", "", "עֶשְׂרִים", "שְׁלוֹשִׁים", "אַרְבָּעִים", "חֲמִישִּׁים", "שִׁישִּׁים", "שִׁבְעִים", "שְׁמוֹנִים", "תִּשְׁעִים"}
	hundreds = []string{"", "מֵאָה", "מָאתַיִים", "שְׁלוֹשׁ מֵאוֹת", "אַרְבַּע מֵאוֹת", "חֲמֵשׁ מֵאוֹת", "שֵׁשׁ מֵאוֹת", "שְׁבַע מֵאוֹת",
		"שְׁמוֹנֶה מֵאוֹת", "תְּשַׁע מֵאוֹת"}
	// One to ten in front of "thousands" and, in the masculine, of "million".
	thousands = []string{"", "אֶלֶף", "אַלְפַּיִים", "שְׁלוֹשֶׁת אֲלָפִים", "אַרְבַּעַת אֲלָפִים", "חֲמֵשֶׁת אֲלָפִים", "שֵׁשֶׁת אֲלָפִים",
		"שִׁבְעַת אֲלָפִים", "שְׁמוֹנַת אֲלָפִים", "תִּשְׁעַת אֲלָפִים", "עֲשֶׂרֶת אֲלָפִים"}
	masculine = []string{"", "", "שְׁנֵי", "שְׁלוֹשָׁה", "אַרְבָּעָה", "חֲמִישָּׁה", "שִׁישָּׁה", "שִׁבְעָה", "שְׁמוֹנָה", "תִּשְׁעָה", "עֲשָׂרָה"}
)

// expandNumbers writes numbers as words. Digits that are part of a word in Latin
// letters (MP3) stay, because that word is not read at all.
func expandNumbers(text string) string {
	var b strings.Builder
	pos := 0
	for _, m := range numberPattern.FindAllStringSubmatchIndex(text, -1) {
		before, after := text[:m[0]], text[m[1]:]
		prev, _ := utf8.DecodeLastRuneInString(before)
		next, _ := utf8.DecodeRuneInString(after)
		if isForeignLetter(prev) || isForeignLetter(next) {
			continue
		}
		b.WriteString(text[pos:m[0]])
		if !endsWithPrefix(before) {
			b.WriteByte(' ')
		}
		b.WriteString(readMatch(text, m))
		if unicode.IsLetter(next) || unicode.IsDigit(next) {
			b.WriteByte(' ')
		}
		pos = m[1]
	}
	b.WriteString(text[pos:])
	return b.String()
}

func readMatch(text string, m []int) string {
	group := func(i int) string {
		if m[2*i] < 0 {
			return ""
		}
		return strings.TrimSpace(text[m[2*i]:m[2*i+1]])
	}
	if dotted := group(1); dotted != "" {
		var words []string
		for part := range strings.SplitSeq(dotted, ".") {
			words = append(words, readWhole(part))
		}
		return strings.Join(words, " ")
	}
	return readQuantity(strings.ReplaceAll(group(3), ",", ""), group(4), group(2)+group(5))
}

// endsWithPrefix reports whether a number that follows text is joined to a
// Hebrew prefix, as in "ב-1984" or "ב1984".
func endsWithPrefix(text string) bool {
	c, size := utf8.DecodeLastRuneInString(text)
	if inputID(c) == inputID('-') {
		c, _ = utf8.DecodeLastRuneInString(text[:len(text)-size])
	}
	return isLetter(c) || isNiqqud(c)
}

func isForeignLetter(c rune) bool { return unicode.IsLetter(c) && !isLetter(c) }

// readQuantity reads a number with decimals and signs, all as strings.
func readQuantity(whole, decimals, sign string) string {
	var names []string
	for _, c := range sign {
		names = append(names, signs[c])
	}
	unit := strings.Join(names, " ")
	if whole == "1" && decimals == "" && unit != "" {
		return unit + " " + oneMasculine
	}
	words := readWhole(whole)
	if decimals != "" {
		words += " " + pointWord + " " + readDecimals(decimals)
	}
	return strings.TrimSpace(words + " " + unit)
}

func readDecimals(digits string) string {
	if len(digits) > 2 {
		return readDigits(digits)
	}
	return readWhole(digits)
}

// readWhole reads a row of digits as one number, or digit by digit when it
// starts with zero (a telephone number) or is very long.
func readWhole(digits string) string {
	if len(digits) > maxNumberDigits || len(digits) > 1 && digits[0] == '0' {
		return readDigits(digits)
	}
	n := 0
	for _, c := range digits {
		n = n*10 + int(c-'0')
	}
	return joinParts(numberParts(n))
}

func readDigits(digits string) string {
	words := make([]string, len(digits))
	for i, c := range []byte(digits) {
		words[i] = units[c-'0']
	}
	return strings.Join(words, " ")
}

// joinParts puts "and" in front of the last part: מאה עשרים ושלוש.
func joinParts(parts []string) string {
	if last := len(parts) - 1; last > 0 {
		parts[last] = and(parts[last])
	}
	return strings.Join(parts, " ")
}

// and adds the prefix ve-, which is u- in front of a sheva and of b, m and p.
func and(word string) string {
	runes := []rune(word)
	if strings.ContainsRune("במפ", runes[0]) || slices.Contains(firstMarks(runes), sheva) {
		return "וּ" + word
	}
	return "וְ" + word
}

func firstMarks(word []rune) []rune {
	end := 1
	for end < len(word) && !isLetter(word[end]) {
		end++
	}
	return word[1:end]
}

func numberParts(n int) []string {
	if n < len(units) {
		return units[n : n+1 : n+1]
	}
	var parts []string
	for _, big := range []struct {
		size int
		name string
	}{{1e9, "מִילְיַארְד"}, {1e6, "מִילְיוֹן"}} {
		if k := n / big.size; k > 0 {
			parts = append(parts, millions(k, big.name))
			n %= big.size
		}
	}
	if k := n / 1000; k > 0 {
		parts = append(parts, readThousands(k))
		n %= 1000
	}
	if k := n / 100; k > 0 {
		parts = append(parts, hundreds[k])
		n %= 100
	}
	if n >= len(units) {
		parts = append(parts, tens[n/10])
		n %= 10
	}
	if n > 0 {
		parts = append(parts, units[n])
	}
	return parts
}

func millions(k int, name string) string {
	switch {
	case k == 1:
		return name
	case k < len(masculine):
		return masculine[k] + " " + name
	}
	return joinParts(numberParts(k)) + " " + name
}

func readThousands(k int) string {
	if k < len(thousands) {
		return thousands[k]
	}
	return joinParts(numberParts(k)) + " אֶלֶף"
}
