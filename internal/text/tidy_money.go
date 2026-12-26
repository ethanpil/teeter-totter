package text

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

type currency struct {
	one, many   string
	cent, cents string // empty when the currency has no small coins in use
}

func (c *currency) name(single bool) string {
	if single {
		return c.one
	}
	return c.many
}

var (
	dollar = currency{"dollar", "dollars", "cent", "cents"}
	pound  = currency{"pound", "pounds", "penny", "pence"}
	euro   = currency{"euro", "euros", "cent", "cents"}
	yen    = currency{"yen", "yen", "", ""}
)

var currencies = map[rune]*currency{
	'$': &dollar, '£': &pound, '€': &euro, '¥': &yen,
	'₹': {"rupee", "rupees", "paisa", "paise"},
	'₩': {"won", "won", "", ""},
	'₽': {"ruble", "rubles", "kopeck", "kopecks"},
	'₺': {"lira", "lira", "kurus", "kurus"},
	'₴': {"hryvnia", "hryvnias", "kopiyka", "kopiykas"},
	'₪': {"shekel", "shekels", "agora", "agorot"},
	'₫': {"dong", "dong", "", ""},
	'฿': {"baht", "baht", "satang", "satang"},
	'₱': {"peso", "pesos", "centavo", "centavos"},
	'₿': {"bitcoin", "bitcoins", "", ""},
	'¢': {"cent", "cents", "", ""},
}

func isCurrency(r rune) bool { return r == '$' || r > 0x7F && currencies[r] != nil }

// currencyPrefixes are letters before "$", as in "US$5".
var currencyPrefixes = map[string]string{
	"US": "US ", "C": "Canadian ", "CA": "Canadian ", "A": "Australian ", "AU": "Australian ", "NZ": "New Zealand ",
	"HK": "Hong Kong ", "S": "Singapore ",
}

var currencyCodes = map[string]*currency{
	"USD": prefixed("US ", dollar), "CAD": prefixed("Canadian ", dollar), "AUD": prefixed("Australian ", dollar),
	"NZD": prefixed("New Zealand ", dollar), "EUR": &euro, "GBP": &pound, "JPY": &yen,
	"CHF": {"Swiss franc", "Swiss francs", "", ""}, "INR": {"rupee", "rupees", "paisa", "paise"},
	"CNY": {"yuan", "yuan", "", ""}, "SEK": {"Swedish krona", "Swedish kronor", "", ""},
	"NOK": {"Norwegian krone", "Norwegian kroner", "", ""}, "DKK": {"Danish krone", "Danish kroner", "", ""},
	"PLN": {"zloty", "zlotys", "", ""}, "MXN": {"Mexican peso", "Mexican pesos", "centavo", "centavos"},
}

func prefixed(country string, c currency) *currency {
	return &currency{country + c.one, country + c.many, c.cent, c.cents}
}

var reMoneyScale = regexp.MustCompile(`^(?: ?(?i:(thousand|million|billion|trillion|mn|bn|tn))| ?([mM])|([kKbBtT]))\b`)

var moneyScales = map[string]string{
	"k": "thousand", "m": "million", "mn": "million", "b": "billion", "bn": "billion", "t": "trillion", "tn": "trillion",
}

// moneyScale reads "million", "m" or "bn" at j.
func moneyScale(s string, j int) (words string, end int) {
	m := reMoneyScale.FindStringSubmatch(s[j:])
	if m == nil {
		return "", j
	}
	word := strings.ToLower(m[1] + m[2] + m[3])
	if long, ok := moneyScales[word]; ok {
		word = long
	}
	return " " + word, j + len(m[0])
}

// money says a price whose number starts at or just after j, behind the
// currency mark. It reports false when there is no number.
func (t *tidier) money(c *currency, j int) bool {
	sign := ""
	if t.at(j) == ' ' {
		j++
	}
	if t.at(j) == '-' {
		sign = "minus "
		j++
	}
	if !isDigit(t.at(j)) && !(t.at(j) == '.' && isDigit(t.at(j+1))) {
		return false
	}
	n := scanNumber(t.s, j)
	n.grouped = true // a price is never a code, however long it is
	scale, end := moneyScale(t.s, n.end)
	if words, next, ok := t.moneyRange(n, scale, c, end); ok {
		t.say(sign+words, next)
		t.per()
		return true
	}
	if word, after := t.wordAfterSpace(end); currencyCodes[word] != nil { // $50 USD
		c, end = currencyCodes[word], after
	}
	if scale != "" && strings.HasPrefix(t.s[end:], "-dollar") { // a $3 million-dollar home
		t.say(sign+t.words(n)+scale, end)
		return true
	}
	t.say(sign+t.price(n, scale, c, t.describes(end) || t.isNote(end)), end)
	t.per()
	return true
}

// moneyRange says "$5-10", "$5m–$10m" and "$4.50-$5".
func (t *tidier) moneyRange(n amount, scale string, c *currency, end int) (words string, next int, ok bool) {
	m := reMoneyRange.FindString(t.s[end:])
	if m == "" || strings.HasPrefix(m, " ") && t.isSum(end) { // $20 - $5 = $15
		return "", 0, false
	}
	second := scanNumber(t.s, end+len(m)-1)
	second.grouped = true
	secondScale, next := moneyScale(t.s, second.end)
	first := t.words(n) + scale
	if len(n.frac) == 2 || len(second.frac) == 2 {
		first = t.price(n, scale, c, false)
	}
	return first + " to " + t.price(second, secondScale, c, false), next, true
}

var reMoneyRange = regexp.MustCompile(`^ ?[-–—] ?[$£€¥]?\d`)

func (t *tidier) price(n amount, scale string, c *currency, single bool) string {
	if scale != "" {
		return t.words(n) + scale + " " + c.name(single)
	}
	if len(n.frac) == 2 && c.cent != "" {
		cents := t.grouped(n.frac) + " " + c.cents
		if n.frac == "01" {
			cents = "one " + c.cent
		}
		whole := strings.Trim(n.whole, "0")
		switch {
		case n.frac == "00":
		case whole == "":
			return cents
		default:
			return t.words(amount{whole: n.whole, grouped: n.grouped}) + " " + c.name(n.whole == "1") + " and " + cents
		}
		n.frac = ""
	}
	return t.words(n) + " " + c.name(n.isOne() || single)
}

// isNote spots "$20 bill", which is a twenty dollar bill.
func (t *tidier) isNote(j int) bool {
	switch word, _ := t.wordAfterSpace(j); word {
	case "bill", "bills", "note", "notes", "coin", "coins":
		return true
	}
	return false
}

// currencyAfter finds a currency behind a number: "5 €", "50 USD", "30¢".
func (t *tidier) currencyAfter(j int) (end int, c *currency) {
	if t.at(j) == ' ' {
		j++
	}
	r, n := utf8.DecodeRuneInString(t.s[j:])
	if isCurrency(r) && !isDigit(t.at(j+n)) {
		return j + n, currencies[r]
	}
	end = wordEnd(t.s, j)
	return end, currencyCodes[t.s[j:end]]
}
