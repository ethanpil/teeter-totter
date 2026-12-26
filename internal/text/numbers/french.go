package numbers

import (
	"regexp"
	"strings"
)

var frenchSmall = strings.Fields(`zéro un deux trois quatre cinq six sept huit neuf dix onze douze treize quatorze quinze
	seize dix-sept dix-huit dix-neuf`)

var frenchTens = strings.Fields(`- - vingt trente quarante cinquante soixante soixante quatre-vingt quatre-vingt`)

func frenchCardinal(n int, f form) string {
	words := frenchNumber(n, true)
	if f == feminine && strings.HasSuffix(words, "un") {
		words += "e"
	}
	return words
}

// frenchNumber writes n. last tells that nothing follows, so that 80 and 200
// take their plural.
func frenchNumber(n int, last bool) string {
	for _, s := range []struct {
		size int
		name string
	}{{1_000_000_000_000, "billion"}, {1_000_000_000, "milliard"}, {1_000_000, "million"}} {
		if n >= s.size {
			words := frenchNumber(n/s.size, true) + " " + s.name
			if n/s.size > 1 {
				words += "s"
			}
			return follow(words, " ", n%s.size, func(rest int) string { return frenchNumber(rest, last) })
		}
	}
	rest := func(r int) string { return frenchNumber(r, last) }
	switch {
	case n >= 2000:
		return follow(frenchNumber(n/1000, false)+" mille", " ", n%1000, rest)
	case n >= 1000:
		return follow("mille", " ", n%1000, rest)
	case n >= 200:
		words := frenchSmall[n/100] + " cent"
		if n%100 == 0 && last {
			words += "s"
		}
		return follow(words, " ", n%100, rest)
	case n >= 100:
		return follow("cent", " ", n%100, rest)
	case n < 20:
		return frenchSmall[n]
	}
	return frenchTen(n, last)
}

func frenchTen(n int, last bool) string {
	tens, ones := frenchTens[n/10], n%10
	if n/10 == 7 || n/10 == 9 {
		ones += 10
	}
	switch {
	case n == 80 && last:
		return tens + "s"
	case ones == 0:
		return tens
	case ones%10 == 1 && n < 80:
		return tens + " et " + frenchSmall[ones]
	}
	return tens + "-" + frenchSmall[ones]
}

// follow adds the words for rest, unless it is 0.
func follow(words, space string, rest int, write func(int) string) string {
	if rest == 0 {
		return words
	}
	return words + space + write(rest)
}

func frenchOrdinal(n int, suffix, _ string) string {
	switch {
	case n == 1 && strings.Contains(suffix, "re"): // 1re, 1ère
		return "première" + plural(suffix)
	case n == 1:
		return "premier" + plural(suffix)
	case strings.HasPrefix(suffix, "nde"):
		return "seconde" + plural(suffix)
	case strings.HasPrefix(suffix, "nd"):
		return "second" + plural(suffix)
	}
	words := strings.TrimSuffix(frenchNumber(n, false), "e")
	switch {
	case strings.HasSuffix(words, "neuf"):
		words = strings.TrimSuffix(words, "f") + "v"
	case strings.HasSuffix(words, "cinq"):
		words += "u"
	}
	return words + "ième" + plural(suffix)
}

func plural(suffix string) string {
	if strings.HasSuffix(suffix, "s") {
		return "s"
	}
	return ""
}

func frenchClock(hour, minute int) string {
	words := frenchCardinal(hour, feminine) + " heure"
	if hour > 1 {
		words += "s"
	}
	return follow(words, " ", minute, func(m int) string { return frenchCardinal(m, feminine) })
}

func frenchDate(day int, month, year, _ string) string {
	d := frenchCardinal(day, counting)
	if day == 1 {
		d = "premier"
	}
	return joinWords(d, month, year)
}

func joinWords(words ...string) string {
	return strings.TrimSpace(strings.Join(words, " "))
}

func frenchNoun(word string) form {
	word = strings.TrimSuffix(strings.ToLower(word), "s")
	if has("heure minute seconde journée foi semaine personne page livre tonne femme fille maison voiture ville place carte table "+
		"chose partie bouteille tasse nuit part voix école équipe main île langue phrase cuillère tomate gousse pomme tranche chaise fleur boîte bière goutte botte noix lettre clé classe étape image fenêtre branche "+
		"feuille chambre porte étoile guerre douzaine centaine dizaine victoire défaite pièce ligne demande œuvre mère sœur chance", word) ||
		hasSuffix(word, "tion", "sion", "té", "ée", "ette", "ance", "ence", "ure", "ie", "ine", "elle") {
		return feminine
	}
	return masculine
}

var french = &grammar{
	cardinal: frenchCardinal, ordinal: frenchOrdinal, clock: frenchClock, date: frenchDate, noun: frenchNoun, decimal: pairDecimals,
	comma: "virgule", dot: "point", minus: "moins", to: "à", ratio: "à", over: "sur", per: "par", score: "à", percent: "pour cent", permille: "pour mille",
	months:      strings.Fields("janvier février mars avril mai juin juillet août septembre octobre novembre décembre"),
	firstOfMay:  true,
	dayMonth:    " ",
	dateWords:   "le du au",
	ordinalMark: regexp.MustCompile(`^(?:ère|ere|er|re|nde|nd|ième|ieme|ème|eme|e|ᵉ)s?`),
	hourMark:    regexp.MustCompile(`^ ?(?:heures?|h)`),
	hours:       regexp.MustCompile(`^(\d{1,2}) ?[hH] ?(\d{2})`),
	currencies: currencies(`€|euro|euros|centime|centimes
		$|dollar|dollars|cent|cents
		£|livre|livres|penny|pence|f
		¥|yen|yens|-|-
		R$|réal|réaux|centavo|centavos
		CHF|franc|francs|centime|centimes`),
	cents: " ",
	scales: units(`million|million|million
		millions|millions|millions
		milliard|milliard|milliard
		milliards|milliards|milliards
		M|million|millions
		Md|milliard|milliards
		Mds|milliard|milliards
		k|mille|mille
		K|mille|mille`),
	scaleOf: "de",
	units: units(`km|kilomètre|kilomètres
		m|mètre|mètres
		cm|centimètre|centimètres
		mm|millimètre|millimètres
		m²|mètre carré|mètres carrés
		km²|kilomètre carré|kilomètres carrés
		km/h|kilomètre à l'heure|kilomètres à l'heure
		kg|kilo|kilos
		g|gramme|grammes
		mg|milligramme|milligrammes
		l|litre|litres
		L|litre|litres
		ml|millilitre|millilitres
		cl|centilitre|centilitres
		dl|décilitre|décilitres
		cm²|centimètre carré|centimètres carrés
		m³|mètre cube|mètres cubes
		cm³|centimètre cube|centimètres cubes
		m2|mètre carré|mètres carrés
		km2|kilomètre carré|kilomètres carrés
		m3|mètre cube|mètres cubes
		ha|hectare|hectares
		t|tonne|tonnes|f
		h|heure|heures|f
		s|seconde|secondes|f
		j|jour|jours
		Hz|hertz|hertz
		kHz|kilohertz|kilohertz
		MHz|mégahertz|mégahertz
		GHz|gigahertz|gigahertz
		V|volt|volts
		W|watt|watts
		kW|kilowatt|kilowatts
		MW|mégawatt|mégawatts
		GW|gigawatt|gigawatts
		kWh|kilowattheure|kilowattheures
		Ko|kilooctet|kilooctets
		Mo|mégaoctet|mégaoctets
		Go|gigaoctet|gigaoctets
		To|téraoctet|téraoctets
		ch|cheval|chevaux
		c. à soupe|cuillère à soupe|cuillères à soupe|f
		c. à café|cuillère à café|cuillères à café|f
		H|heure|heures|f
		Mbit|mégabit|mégabits
		min|minute|minutes|f
		x|fois|fois|f
		°C|degré|degrés
		°F|degré Fahrenheit|degrés Fahrenheit
		°|degré|degrés`),
	halves:       pairs("1/2=un demi, 1/3=un tiers, 2/3=deux tiers, 1/4=un quart, 3/4=trois quarts, 1/8=un huitième, 24/7=vingt-quatre sept"),
	partWords:    "de des du d",
	halfFeminine: "une demi",
	shortForms:   pairs("n°=numéro, nº=numéro, no.=numéro, N°=numéro, Nº=numéro, No.=numéro"),
	signs:        map[rune]string{'^': "puissance", '±': "plus ou moins", '&': "et", '+': "plus", '=': "égale", '@': "arobase", '#': "dièse", '×': "fois"},
}
