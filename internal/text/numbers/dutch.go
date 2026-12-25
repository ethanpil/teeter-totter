package numbers

import (
	"regexp"
	"strings"
)

var dutchSmall = strings.Fields(`nul een twee drie vier vijf zes zeven acht negen tien elf twaalf dertien veertien vijftien
	zestien zeventien achttien negentien`)

var dutchTens = strings.Fields(`- - twintig dertig veertig vijftig zestig zeventig tachtig negentig`)

func dutchCardinal(n int, _ form) string {
	words := dutchNumber(n)
	if n%100 == 1 {
		words = strings.TrimSuffix(words, "een") + "één"
	}
	return words
}

func dutchNumber(n int) string {
	for _, s := range []struct {
		size int
		name string
	}{{1_000_000_000_000, "biljoen"}, {1_000_000_000, "miljard"}, {1_000_000, "miljoen"}} {
		if n >= s.size {
			return follow(dutchNumber(n/s.size)+" "+s.name, " ", n%s.size, dutchNumber)
		}
	}
	switch {
	case n >= 2000:
		return follow(dutchNumber(n/1000)+"duizend", " ", n%1000, dutchNumber)
	case n >= 1000:
		return follow("duizend", " ", n%1000, dutchNumber)
	case n >= 200:
		return follow(dutchSmall[n/100]+"honderd", "", n%100, dutchNumber)
	case n >= 100:
		return follow("honderd", "", n%100, dutchNumber)
	case n < 20:
		return dutchSmall[n]
	case n%10 == 0:
		return dutchTens[n/10]
	}
	and := "en"
	if n%10 == 2 || n%10 == 3 { // tweeëntwintig
		and = "ën"
	}
	return dutchSmall[n%10] + and + dutchTens[n/10]
}

func dutchYear(n int) string {
	words := follow(dutchNumber(n/100)+"honderd", "", n%100, dutchNumber)
	if n%100 == 1 {
		words = strings.TrimSuffix(words, "een") + "één"
	}
	return words
}

func dutchOrdinal(n int, _, _ string) string {
	irregular := map[int]string{1: "eerste", 3: "derde", 8: "achtste"}
	switch ones := n % 100; {
	case ones == 0 || ones >= 20:
		return dutchNumber(n) + "ste"
	case n > ones:
		return dutchNumber(n-ones) + dutchOrdinal(ones, "", "")
	case irregular[n] != "":
		return irregular[n]
	}
	return dutchSmall[n] + "de"
}

func dutchClock(hour, minute int) string {
	return follow(dutchCardinal(hour, counting)+" uur", " ", minute, func(m int) string { return dutchCardinal(m, counting) })
}

func dutchDate(day int, month, year, _ string) string {
	return joinWords(dutchCardinal(day, counting), month, year)
}

func dutchNoun(string) form { return counting }

var dutch = &grammar{
	cardinal: dutchCardinal, ordinal: dutchOrdinal, year: dutchYear, clock: dutchClock, date: dutchDate, noun: dutchNoun, decimal: pairDecimals,
	comma: "komma", dot: "punt", minus: "min", to: "tot", ratio: "op", over: "op", percent: "procent", permille: "promille",
	months:      strings.Fields("januari februari maart april mei juni juli augustus september oktober november december"),
	dayMonth:    " ",
	dateWords:   "op van tot vanaf",
	ordinalMark: regexp.MustCompile(`^(?:ste|de|e)`),
	hourMark:    regexp.MustCompile(`^ ?(?:uur|u)`),
	clockWords:  "om vanaf rond",
	currencies: currencies(`€|euro|euro|cent|cent
		$|dollar|dollar|cent|cent
		£|pond|pond|penny|pence
		¥|yen|yen|-|-
		R$|real|real|centavo|centavo
		CHF|frank|frank|rappen|rappen`),
	cents:  " ",
	scales: pairs("miljoen=miljoen, miljard=miljard, mln.=miljoen, mln=miljoen, mld.=miljard, mld=miljard"),
	units: units(`km|kilometer|kilometer
		m|meter|meter
		cm|centimeter|centimeter
		mm|millimeter|millimeter
		m²|vierkante meter|vierkante meter
		km²|vierkante kilometer|vierkante kilometer
		km/u|kilometer per uur|kilometer per uur
		km/h|kilometer per uur|kilometer per uur
		kg|kilo|kilo
		g|gram|gram
		mg|milligram|milligram
		l|liter|liter
		L|liter|liter
		ml|milliliter|milliliter
		min|minuut|minuten
		x|keer|keer
		°C|graden|graden
		°F|graden Fahrenheit|graden Fahrenheit
		°|graden|graden`),
	halves:     pairs("1/2=een half, 1/3=een derde, 2/3=twee derde, 1/4=een kwart, 3/4=driekwart"),
	shortForms: pairs("nr.=nummer, Nr.=nummer"),
	signs:      map[rune]string{'&': "en", '+': "plus", '=': "is", '@': "apenstaartje", '#': "hekje", '×': "keer"},
	bareEnding: regexp.MustCompile(`^(?:ers?|tigers?)`),
}
