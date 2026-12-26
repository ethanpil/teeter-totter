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
	case f == feminine && n == 1:
		return "eine"
	case n%100 != 1 || f != counting:
		return words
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
	germanArticles     = "der die das eine diese dieser dieses jede jeder jedes welche welcher ihre seine meine unsere"
	germanPrepositions = "dem den des am im vom zum zur beim ab bis seit nach vor von einem einen einer eines " +
		"diesem diesen jedem jeden seinem seinen seiner ihrem ihren ihrer unserem unseren unserer meinem meinen meiner"
	germanOwners = "als ein kein ihr sein mein dein unser euer" // "ihr drittes Kind"
)

// germanCounted are nouns that make an ordinal of a number and a dot even without
// an article: "2. Bundesliga".
const germanCounted = "advent auflage bezirksliga bundesliga etage folge geburtstag generation halbjahr halbzeit hälfte jahrhundert " +
	"kind klasse kreisliga liga lesung mal mannschaft minute obergeschoss og person platz preis quartal rang reihe runde semester " +
	"spieltag staffel stelle stock stockwerk stufe tag versuch weihnachtstag weltkrieg"

const germanNeuter = "buch gebot halbjahr jahr jahrhundert jahrtausend kapitel kind mal obergeschoss og quartal rennen semester spiel stockwerk tor viertel"

// germanOrdinal takes the noun behind the number as the suffix, or "".
func germanOrdinal(n int, noun, before string) string {
	f := germanNoun(strings.TrimPrefix(noun, "."))
	switch {
	case before == "der" && f == feminine: // in der 5. Klasse
		return germanStem(n) + "en"
	case has(germanArticles, before):
		return germanStem(n) + "e"
	case has(germanPrepositions, before):
		return germanStem(n) + "en"
	case f == feminine:
		return germanStem(n) + "e"
	case has(germanNeuter, strings.TrimPrefix(noun, ".")):
		return germanStem(n) + "es"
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
	case has("auge buchstabe deutsche ende franzose gedanke getränk gebäude interesse junge kollege kunde name zeuge", word):
		return masculine
	case has("bundesliga frau hand halbzeit kartoffel liga mark mutter nacht nummer nuss paprika person schwester stadt tochter zahl zwiebel", word),
		hasSuffix(word, "e", "erin", "ung", "heit", "keit", "schaft", "ion", "tät"):
		return feminine
	}
	return masculine
}

var german = &grammar{
	cardinal: germanCardinal, ordinal: germanOrdinal, year: germanYear, clock: germanClock, date: germanDate, noun: germanNoun, decimal: singleDecimals,
	comma: "Komma", dot: "Punkt", minus: "minus", to: "bis", ratio: "zu", over: "durch", per: "pro", score: "zu", percent: "Prozent", permille: "Promille",
	months:     strings.Fields("Januar Februar März April Mai Juni Juli August September Oktober November Dezember"),
	firstOfMay: true,
	dayMonth:   " ",
	dateWords:  "am vom zum bis ab dem den mo di mi do fr sa so montag dienstag mittwoch donnerstag freitag samstag sonntag",
	hourMark:   regexp.MustCompile(`^ ?(?:Uhr|h)`),
	clockWords: "um ab bis gegen",
	labels:     "paragraf abs absatz art artikel satz nr nummer kapitel seite teil band klasse liga gruppe platz gleis zimmer linie stufe phase option version typ tag",
	currencies: currencies(`€|Euro|Euro|Cent|Cent
		$|Dollar|Dollar|Cent|Cent
		£|Pfund|Pfund|Penny|Pence
		¥|Yen|Yen|-|-
		R$|Real|Real|Centavo|Centavos
		CHF|Franken|Franken|Rappen|Rappen`),
	cents: " ",
	scales: units(`Million|Million|Million|f
		Millionen|Millionen|Millionen
		Milliarde|Milliarde|Milliarde|f
		Milliarden|Milliarden|Milliarden
		Mio.|Million|Millionen|f
		Mio|Million|Millionen|f
		Mrd.|Milliarde|Milliarden|f
		Mrd|Milliarde|Milliarden|f
		Tsd.|Tausend|Tausend
		M|Million|Millionen|f
		k|tausend|tausend`),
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
		cl|Zentiliter|Zentiliter
		dl|Deziliter|Deziliter
		cm²|Quadratzentimeter|Quadratzentimeter
		m³|Kubikmeter|Kubikmeter
		cm³|Kubikzentimeter|Kubikzentimeter
		m2|Quadratmeter|Quadratmeter
		qm|Quadratmeter|Quadratmeter
		km2|Quadratkilometer|Quadratkilometer
		m3|Kubikmeter|Kubikmeter
		ha|Hektar|Hektar
		t|Tonne|Tonnen|f
		s|Sekunde|Sekunden|f
		Std.|Stunde|Stunden|f
		Std|Stunde|Stunden|f
		Min.|Minute|Minuten|f
		Min|Minute|Minuten|f
		Sek.|Sekunde|Sekunden|f
		EL|Esslöffel|Esslöffel
		TL|Teelöffel|Teelöffel
		Hz|Hertz|Hertz
		kHz|Kilohertz|Kilohertz
		MHz|Megahertz|Megahertz
		GHz|Gigahertz|Gigahertz
		V|Volt|Volt
		W|Watt|Watt
		kW|Kilowatt|Kilowatt
		MW|Megawatt|Megawatt
		GW|Gigawatt|Gigawatt
		kWh|Kilowattstunde|Kilowattstunden|f
		KB|Kilobyte|Kilobyte
		MB|Megabyte|Megabyte
		GB|Gigabyte|Gigabyte
		TB|Terabyte|Terabyte
		ct|Cent|Cent
		Mbit|Megabit|Megabit
		min|Minute|Minuten|f
		x|mal|mal
		°C|Grad|Grad
		°F|Grad Fahrenheit|Grad Fahrenheit
		°|Grad|Grad`),
	halves:       pairs("1/2=ein halb, 1/3=ein Drittel, 2/3=zwei Drittel, 1/4=ein Viertel, 3/4=drei Viertel, 1/8=ein Achtel, 24/7=vierundzwanzig sieben"),
	partWords:    "der des vom von aller voll tasse becher pfund stunde",
	halfFeminine: "eine halbe",
	shortForms:   pairs("Nr.=Nummer, nr.=Nummer, §=Paragraf, §§=Paragrafen"),
	signs:        map[rune]string{'^': "hoch", '±': "plus minus", '&': "und", '+': "plus", '=': "gleich", '@': "at", '#': "Raute", '×': "mal"},
	bareEnding:   regexp.MustCompile(`^(?:ern?|%ige?[mnrs]?)`),
}
