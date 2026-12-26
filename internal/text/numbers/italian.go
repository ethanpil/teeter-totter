package numbers

import (
	"regexp"
	"strings"
)

var italianSmall = strings.Fields(`zero uno due tre quattro cinque sei sette otto nove dieci undici dodici tredici
	quattordici quindici sedici diciassette diciotto diciannove`)

var italianTens = strings.Fields(`- - venti trenta quaranta cinquanta sessanta settanta ottanta novanta`)

func italianCardinal(n int, f form) string {
	switch {
	case n == 1 && f == masculine:
		return "un"
	case n == 1 && f == feminine:
		return "una"
	}
	words := italianNumber(n)
	if len(words) > 3 && n%10 == 3 && n%100 != 13 && !strings.HasSuffix(words, " tre") {
		return strings.TrimSuffix(words, "e") + "é" // ventitré
	}
	return words
}

func italianNumber(n int) string {
	for _, s := range []struct {
		size      int
		one, many string
	}{{1_000_000_000_000, "bilione", "bilioni"}, {1_000_000_000, "miliardo", "miliardi"}, {1_000_000, "milione", "milioni"}} {
		if n >= s.size {
			words := "un " + s.one
			if n/s.size > 1 {
				words = italianNumber(n/s.size) + " " + s.many
			}
			return follow(words, " ", n%s.size, italianNumber)
		}
	}
	switch {
	case n >= 2000:
		return follow(italianNumber(n/1000)+"mila", "", n%1000, italianNumber)
	case n >= 1000:
		return follow("mille", "", n%1000, italianNumber)
	case n >= 200:
		return follow(italianSmall[n/100]+"cento", "", n%100, italianNumber)
	case n >= 100:
		return follow("cento", "", n%100, italianNumber)
	case n < 20:
		return italianSmall[n]
	}
	tens, ones := italianTens[n/10], n%10
	if ones == 1 || ones == 8 { // ventuno, ventotto
		tens = tens[:len(tens)-1]
	}
	return follow(tens, "", ones, italianNumber)
}

var italianOrdinals = strings.Fields(`- primo secondo terzo quarto quinto sesto settimo ottavo nono decimo`)

func italianOrdinal(n int, suffix, _ string) string {
	last := "o"
	if strings.ContainsAny(suffix, "ªa") {
		last = "a"
	}
	if n > 0 && n < len(italianOrdinals) {
		return strings.TrimSuffix(italianOrdinals[n], "o") + last
	}
	words := italianNumber(n)
	if n%10 != 3 && n%10 != 6 || n%100 == 13 || n%100 == 16 { // ventitreesimo keeps its vowel
		words = words[:len(words)-1]
	}
	return words + "esim" + last
}

func italianClock(hour, minute int) string {
	return follow(italianCardinal(hour, feminine), " e ", minute, func(m int) string { return italianCardinal(m, counting) })
}

func italianDate(day int, month, year, _ string) string {
	d := italianCardinal(day, counting)
	if day == 1 {
		d = "primo"
	}
	return joinWords(d, month, year)
}

func italianNoun(word string) form {
	word = strings.ToLower(word)
	switch {
	case len(word) < 3 || has("con per che del della sono era come più non", word):
		return counting
	case hasSuffix(word, "ema", "amma") || has("cinema pianeta", word):
		return masculine
	case has("notte volta parte classe chiave moglie madre", word), hasSuffix(word, "a", "ione", "ità", "tù"):
		return feminine
	case strings.HasPrefix(word, "z"), strings.HasPrefix(word, "s") && !strings.ContainsRune("aeiou", rune(word[1])):
		return counting // uno studente
	}
	return masculine
}

var italian = &grammar{
	cardinal: italianCardinal, ordinal: italianOrdinal, clock: italianClock, date: italianDate, noun: italianNoun, decimal: pairDecimals,
	comma: "virgola", dot: "punto", minus: "meno", to: "a", ratio: "a", over: "su", per: "per", score: "a", percent: "per cento", permille: "per mille",
	months:      strings.Fields("gennaio febbraio marzo aprile maggio giugno luglio agosto settembre ottobre novembre dicembre"),
	firstOfMay:  true,
	dayMonth:    " ",
	dateWords:   "il del dal al",
	ordinalMark: regexp.MustCompile(`^(?:º|ª|°|a|o)`),
	hourMark:    regexp.MustCompile(`^ ?h`),
	clockWords:  "ore alle dalle le delle all",
	hours:       regexp.MustCompile(`^(\d{1,2}) ?h ?(\d{2})`),
	oneOClock:   "all",
	singular:    "il lo l al allo all del dello dell dal dallo dall nel nello nell sul",
	smallWords: "a ad ai agli al alla alle allo all c che ci circa con da dal dalla di durante e ed è fa fino fra gli i il in la le ma " +
		"nel nella nelle nell non o oggi ieri domani per più se si sopra sotto su tra un una verso min max statico ventilato centigradi celsius nord sud est ovest",
	labels: "numero articolo art comma linea capitolo pagina gruppo formula livello fase parte sala canale",
	phones: regexp.MustCompile(`^(?:3\d\d[ /-]?\d{3} ?\d{3,4}|800[ -]?\d{3} ?\d{3})`),
	currencies: currencies(`€|euro|euro|centesimo|centesimi
		$|dollaro|dollari|centesimo|centesimi
		£|sterlina|sterline|penny|pence|f
		¥|yen|yen|-|-
		R$|real|real|centavo|centavos
		CHF|franco|franchi|centesimo|centesimi`),
	cents: " e ", nameCents: true,
	scales: units(`milione|milione|milione
		milioni|milioni|milioni
		miliardo|miliardo|miliardo
		miliardi|miliardi|miliardi
		mln|milione|milioni
		mld|miliardo|miliardi
		M|milione|milioni
		k|mille|mila`),
	scaleOf: "di",
	units: units(`km|chilometro|chilometri
		m|metro|metri
		cm|centimetro|centimetri
		mm|millimetro|millimetri
		m²|metro quadrato|metri quadrati
		km²|chilometro quadrato|chilometri quadrati
		km/h|chilometro all'ora|chilometri all'ora
		kg|chilo|chili
		g|grammo|grammi
		mg|milligrammo|milligrammi
		l|litro|litri
		L|litro|litri
		ml|millilitro|millilitri
		h|ora|ore|f
		cl|centilitro|centilitri
		dl|decilitro|decilitri
		cm²|centimetro quadrato|centimetri quadrati
		m³|metro cubo|metri cubi
		cm³|centimetro cubo|centimetri cubi
		m2|metro quadrato|metri quadrati
		mq|metro quadrato|metri quadrati
		km2|chilometro quadrato|chilometri quadrati
		m3|metro cubo|metri cubi
		mc|metro cubo|metri cubi
		t|tonnellata|tonnellate|f
		s|secondo|secondi
		m/s|metro al secondo|metri al secondo
		Hz|hertz|hertz
		kHz|chilohertz|chilohertz
		MHz|megahertz|megahertz
		GHz|gigahertz|gigahertz
		V|volt|volt
		W|watt|watt
		kW|chilowatt|chilowatt
		MW|megawatt|megawatt
		GW|gigawatt|gigawatt
		kWh|chilowattora|chilowattora
		KB|kilobyte|kilobyte
		MB|megabyte|megabyte
		GB|gigabyte|gigabyte
		TB|terabyte|terabyte
		Mbit|megabit|megabit
		min|minuto|minuti
		x|volta|volte|f
		°C|grado|gradi
		°F|grado Fahrenheit|gradi Fahrenheit
		°|grado|gradi`),
	halves:       pairs("1/2=mezzo, 1/3=un terzo, 2/3=due terzi, 1/4=un quarto, 3/4=tre quarti, 1/8=un ottavo, 24/7=ventiquattro sette"),
	partWords:    "di del dello della dell dei degli delle",
	halfFeminine: "mezza",
	shortForms:   pairs("n.=numero, N.=numero, nr.=numero, n°=numero, nº=numero, N°=numero, Nº=numero"),
	signs:        map[rune]string{'^': "alla", '±': "più o meno", '&': "e", '+': "più", '=': "uguale a", '@': "chiocciola", '#': "cancelletto", '×': "per"},
}
