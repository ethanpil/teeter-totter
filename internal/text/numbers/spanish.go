package numbers

import (
	"regexp"
	"strings"
)

var spanishSmall = strings.Fields(`cero uno dos tres cuatro cinco seis siete ocho nueve diez once doce trece catorce quince
	dieciséis diecisiete dieciocho diecinueve veinte veintiuno veintidós veintitrés veinticuatro veinticinco veintiséis
	veintisiete veintiocho veintinueve`)

var spanishTens = strings.Fields(`- - - treinta cuarenta cincuenta sesenta setenta ochenta noventa`)

var spanishHundreds = strings.Fields(`- ciento doscientos trescientos cuatrocientos quinientos seiscientos setecientos
	ochocientos novecientos`)

func spanishCardinal(n int, f form) string {
	switch {
	case n >= 1_000_000_000_000:
		return spanishMillions(n, 1_000_000_000_000, "billón", "billones", f)
	case n >= 1_000_000:
		return spanishMillions(n, 1_000_000, "millón", "millones", f)
	case n >= 2000:
		before := f
		if f == counting {
			before = masculine
		}
		return follow(spanishCardinal(n/1000, before)+" mil", " ", n%1000, func(r int) string { return spanishCardinal(r, f) })
	case n >= 1000:
		return follow("mil", " ", n%1000, func(r int) string { return spanishCardinal(r, f) })
	case n == 100:
		return "cien"
	case n > 100:
		words := spanishHundreds[n/100]
		if f == feminine {
			words = strings.Replace(words, "ientos", "ientas", 1)
		}
		return follow(words, " ", n%100, func(r int) string { return spanishCardinal(r, f) })
	case n >= 30:
		return follow(spanishTens[n/10], " y ", n%10, func(r int) string { return spanishCardinal(r, f) })
	}
	switch words := spanishSmall[n]; {
	case n%10 != 1 || n == 11 || f == counting:
		return words
	case f == feminine:
		return strings.TrimSuffix(words, "o") + "a"
	case n == 21:
		return "veintiún"
	}
	return "un"
}

func spanishMillions(n, size int, one, many string, f form) string {
	words := "un " + one
	if n/size > 1 {
		words = spanishCardinal(n/size, masculine) + " " + many
	}
	return follow(words, " ", n%size, func(r int) string { return spanishCardinal(r, f) })
}

var spanishOrdinals = strings.Fields(`- primero segundo tercero cuarto quinto sexto séptimo octavo noveno décimo undécimo
	duodécimo decimotercero decimocuarto decimoquinto decimosexto decimoséptimo decimoctavo decimonoveno`)

var spanishTenths = strings.Fields(`- - vigésimo trigésimo cuadragésimo quincuagésimo sexagésimo septuagésimo octogésimo
	nonagésimo centésimo`)

func spanishOrdinal(n int, suffix, _ string) string {
	return latinOrdinal(n, suffix, spanishOrdinals, spanishTenths, spanishCardinal)
}

// latinOrdinal writes a Spanish or Portuguese ordinal. Above 100 people use the
// ordinary number.
func latinOrdinal(n int, suffix string, small, tens []string, cardinal func(int, form) string) string {
	f, last := masculine, "o"
	if strings.ContainsAny(suffix, "ªa") {
		f, last = feminine, "a"
	}
	var words []string
	switch {
	case n == 0 || n > 100:
		return cardinal(n, f)
	case n < len(small):
		words = []string{small[n]}
	case n%10 == 0:
		words = []string{tens[n/10]}
	default:
		words = []string{tens[n/10], small[n%10]}
	}
	for i := range words {
		words[i] = strings.TrimSuffix(words[i], "o") + last
	}
	out := strings.Join(words, " ")
	if strings.HasSuffix(suffix, "er") { // primer, tercer
		out = strings.TrimSuffix(out, "o")
	}
	return out
}

func spanishClock(hour, minute int) string {
	words := spanishCardinal(hour, feminine)
	if minute > 0 {
		return words + " y " + spanishCardinal(minute, counting)
	}
	if hour == 1 {
		return words + " hora"
	}
	return words + " horas"
}

func spanishDate(day int, month, year, _ string) string {
	d := spanishCardinal(day, counting)
	if year == "" {
		return d + " de " + month
	}
	return d + " de " + month + " de " + year
}

func spanishNoun(word string) form {
	word = strings.TrimSuffix(strings.ToLower(word), "s")
	switch {
	case len(word) < 3 || has("con por para que pero más como del son era fue", word):
		return counting
	case has("día mapa tranvía planeta cometa", word), hasSuffix(word, "ema", "ama", "oma"):
		return masculine
	case has("noche vez clase calle llave parte gente mujer mujere serie ley red luz pared flor", word), hasSuffix(word, "a", "ción", "cione", "sión", "sione", "dad", "dade", "tud", "vece"):
		return feminine
	}
	return masculine
}

var spanish = &grammar{
	cardinal: spanishCardinal, ordinal: spanishOrdinal, clock: spanishClock, date: spanishDate, noun: spanishNoun, decimal: pairDecimals,
	comma: "coma", dot: "punto", minus: "menos", to: "a", ratio: "a", over: "sobre", per: "por", score: "a", percent: "por ciento", permille: "por mil",
	months:      strings.Fields("enero febrero marzo abril mayo junio julio agosto septiembre octubre noviembre diciembre"),
	firstOfMay:  true,
	dayMonth:    " de ",
	dateWords:   "el del al día",
	ordinalMark: regexp.MustCompile(`^\.?(?:º|ª|°|er|ro|ra|do|da|to|ta|mo|ma|vo|va|no|na|a|o)`),
	hourMark:    regexp.MustCompile(`^ ?(?:horas|hs|h)`),
	clockWords:  "las la",
	oneOClock:   "la",
	singular:    "el al del",
	smallWords: "a al con de del desde durante e en entre y o u por para pero que según sin sobre hasta hacia el la los las un una " +
		"es se ya hoy ayer mañana centígrados celsius bajo norte sur este oeste",
	labels: "número artículo art línea capítulo página tema grupo fórmula nivel fase parte sala canal puesto",
	phones: regexp.MustCompile(`^(?:[6-9]\d\d ?\d{3} ?\d{3}|9\d[ -]\d{3} \d\d \d\d|[6-9]\d\d \d\d \d\d \d\d)`),
	hours:  regexp.MustCompile(`^(\d{1,2}) ?[hH] ?(\d{2})`),
	currencies: currencies(`€|euro|euros|céntimo|céntimos
		$|dólar|dólares|centavo|centavos
		£|libra|libras|penique|peniques|f
		¥|yen|yenes|-|-
		R$|real|reales|centavo|centavos
		CHF|franco|francos|céntimo|céntimos`),
	cents: " con ", nameCents: true,
	scales: units(`millón|millón|millón
		millones|millones|millones
		mill|millón|millones
		mil millones|mil millones|mil millones
		mil|mil|mil
		M|millón|millones
		k|mil|mil`),
	scaleOf: "de",
	units: units(`km|kilómetro|kilómetros
		m|metro|metros
		cm|centímetro|centímetros
		mm|milímetro|milímetros
		m²|metro cuadrado|metros cuadrados
		km²|kilómetro cuadrado|kilómetros cuadrados
		km/h|kilómetro por hora|kilómetros por hora
		kg|kilo|kilos
		g|gramo|gramos
		mg|miligramo|miligramos
		l|litro|litros
		L|litro|litros
		ml|mililitro|mililitros
		cl|centilitro|centilitros
		dl|decilitro|decilitros
		cm²|centímetro cuadrado|centímetros cuadrados
		m³|metro cúbico|metros cúbicos
		cm³|centímetro cúbico|centímetros cúbicos
		m2|metro cuadrado|metros cuadrados
		km2|kilómetro cuadrado|kilómetros cuadrados
		m3|metro cúbico|metros cúbicos
		t|tonelada|toneladas|f
		h|hora|horas|f
		s|segundo|segundos
		cda|cucharada|cucharadas|f
		cdas|cucharada|cucharadas|f
		cdta|cucharadita|cucharaditas|f
		cdtas|cucharadita|cucharaditas|f
		Hz|hercio|hercios
		kHz|kilohercio|kilohercios
		MHz|megahercio|megahercios
		GHz|gigahercio|gigahercios
		V|voltio|voltios
		W|vatio|vatios
		kW|kilovatio|kilovatios
		MW|megavatio|megavatios
		GW|gigavatio|gigavatios
		kWh|kilovatio hora|kilovatios hora
		KB|kilobyte|kilobytes
		MB|megabyte|megabytes
		GB|gigabyte|gigabytes
		TB|terabyte|terabytes
		cts|céntimo|céntimos
		H|hora|horas|f
		Mbit|megabit|megabits
		min|minuto|minutos
		x|vez|veces|f
		°C|grado|grados
		°F|grado Fahrenheit|grados Fahrenheit
		°|grado|grados`),
	halves:       pairs("1/2=medio, 1/3=un tercio, 2/3=dos tercios, 1/4=un cuarto, 3/4=tres cuartos, 1/8=un octavo, 24/7=veinticuatro siete"),
	partWords:    "de del",
	halfFeminine: "media",
	shortForms:   pairs("n.º=número, nº=número, n°=número, N.º=número, Nº=número, N°=número, núm.=número"),
	signs:        map[rune]string{'^': "elevado a", '±': "más menos", '&': "y", '+': "más", '=': "igual a", '@': "arroba", '#': "almohadilla", '×': "por"},
}
