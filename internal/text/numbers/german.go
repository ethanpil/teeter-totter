package numbers

import (
	"regexp"
	"strings"
)

var germanSmall = strings.Fields(`null ein zwei drei vier fünf sechs sieben acht neun zehn elf zwölf dreizehn vierzehn
	fünfzehn sechzehn siebzehn achtzehn neunzehn`)

var germanTens = strings.Fields(`- - zwanzig dreißig vierzig fünfzig sechzig siebzig achtzig neunzig`)

func germanCardinal(n int, f form) string {
	words := germanNumber(n)
	switch {
	case n%100 != 1 || f == masculine:
		return words
	case f == feminine && n == 1:
		return "eine"
	}
	return words + "s"
}

// germanNumber writes n as it stands before a noun: 1 is "ein".
func germanNumber(n int) string {
	for _, s := range []struct {
		size      int
		one, many string
	}{{1_000_000_000_000, "Billion", "Billionen"}, {1_000_000_000, "Milliarde", "Milliarden"}, {1_000_000, "Million", "Millionen"}} {
		if n >= s.size {
			words := "eine " + s.one
			if n/s.size > 1 {
				words = germanNumber(n/s.size) + " " + s.many
			}
			return follow(words, " ", n%s.size, germanNumber)
		}
	}
	switch {
	case n >= 1000:
		return follow(germanNumber(n/1000)+"tausend", "", n%1000, germanNumber)
	case n >= 100:
		return follow(germanSmall[n/100]+"hundert", "", n%100, germanNumber)
	case n < 20:
		return germanSmall[n]
	case n%10 == 0:
		return germanTens[n/10]
	}
	return germanSmall[n%10] + "und" + germanTens[n/10]
}

func germanYear(n int) string {
	words := follow(germanNumber(n/100)+"hundert", "", n%100, germanNumber)
	if n%100 == 1 {
		words += "s"
	}
	return words
}

// germanStem writes an ordinal without its ending: "dritt", "zwanzigst".
func germanStem(n int) string {
	irregular := map[int]string{1: "erst", 3: "dritt", 7: "siebt", 8: "acht"}
	switch ones := n % 100; {
	case ones == 0 || ones >= 20:
		return germanNumber(n) + "st"
	case n > ones:
		return germanNumber(n-ones) + germanStem(ones)
	case irregular[n] != "":
		return irregular[n]
	}
	return germanSmall[n] + "t"
}

// Words that decide the ending of an ordinal after them: "der dritte", but "am
// dritten". Without one it is "dritter".
const (
	germanArticles     = "der die das eine diese dieser dieses jede jeder jedes welche welcher"
	germanPrepositions = "dem den des am im vom zum zur beim ab bis seit nach vor von einem einen einer eines " +
		"diesem diesen jedem jeden seinem seinen seiner ihrem ihren ihrer unserem unseren unserer meinem meinen meiner"
)

func germanOrdinal(n int, _, before string) string {
	switch {
	case has(germanArticles, before):
		return germanStem(n) + "e"
	case has(germanPrepositions, before):
		return germanStem(n) + "en"
	}
	return germanStem(n) + "er"
}

func germanClock(hour, minute int) string {
	return follow(germanNumber(hour)+" Uhr", " ", minute, func(m int) string { return germanCardinal(m, counting) })
}

func germanDate(day int, month, year, before string) string {
	return joinWords(germanOrdinal(day, "", before), month, year)
}

func germanNoun(word string) form {
	switch {
	case !startsUpper(word):
		return counting
	case has("frau person stadt nacht hand", word),
		hasSuffix(word, "e", "ung", "heit", "keit", "schaft", "ion", "tät"):
		return feminine
	}
	return masculine
}

var german = &grammar{
	cardinal: germanCardinal, ordinal: germanOrdinal, year: germanYear, clock: germanClock, date: germanDate, noun: germanNoun, decimal: singleDecimals,
	comma: "Komma", dot: "Punkt", minus: "minus", to: "bis", ratio: "zu", over: "durch", percent: "Prozent", permille: "Promille",
	months:     strings.Fields("Januar Februar März April Mai Juni Juli August September Oktober November Dezember"),
	firstOfMay: true,
	dayMonth:   " ",
	dateWords:  "am vom zum bis ab dem den",
	hourMark:   regexp.MustCompile(`^ ?(?:Uhr|h)`),
	clockWords: "um ab gegen",
	currencies: currencies(`€|Euro|Euro|Cent|Cent
		$|Dollar|Dollar|Cent|Cent
		£|Pfund|Pfund|Penny|Pence
		¥|Yen|Yen|-|-
		R$|Real|Real|Centavo|Centavos
		CHF|Franken|Franken|Rappen|Rappen`),
	cents:  " ",
	scales: pairs("Million=Million, Millionen=Millionen, Mio.=Millionen, Mio=Millionen, Milliarde=Milliarde, Milliarden=Milliarden, Mrd.=Milliarden, Mrd=Milliarden"),
	units: units(`km|Kilometer|Kilometer
		m|Meter|Meter
		cm|Zentimeter|Zentimeter
		mm|Millimeter|Millimeter
		m²|Quadratmeter|Quadratmeter
		km²|Quadratkilometer|Quadratkilometer
		km/h|Kilometer pro Stunde|Kilometer pro Stunde
		kg|Kilogramm|Kilogramm
		g|Gramm|Gramm
		mg|Milligramm|Milligramm
		l|Liter|Liter
		L|Liter|Liter
		ml|Milliliter|Milliliter
		h|Stunde|Stunden|f
		min|Minute|Minuten|f
		x|mal|mal
		°C|Grad|Grad
		°F|Grad Fahrenheit|Grad Fahrenheit
		°|Grad|Grad`),
	halves:     pairs("1/2=ein halb, 1/3=ein Drittel, 2/3=zwei Drittel, 1/4=ein Viertel, 3/4=drei Viertel"),
	shortForms: pairs("Nr.=Nummer, nr.=Nummer, §=Paragraf"),
	signs:      map[rune]string{'&': "und", '+': "plus", '=': "gleich", '@': "at", '#': "Raute", '×': "mal"},
	bareEnding: regexp.MustCompile(`^ern?`),
}
