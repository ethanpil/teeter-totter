package numbers

import (
	"regexp"
	"strings"
)

var portugueseSmall = strings.Fields(`zero um dois três quatro cinco seis sete oito nove dez onze doze treze catorze quinze
	dezesseis dezessete dezoito dezenove`)

var portugueseTens = strings.Fields(`- - vinte trinta quarenta cinquenta sessenta setenta oitenta noventa`)

var portugueseHundreds = strings.Fields(`- cento duzentos trezentos quatrocentos quinhentos seiscentos setecentos oitocentos
	novecentos`)

// europeanTeens are the numbers that Portugal spells and says in its own way.
var europeanTeens = strings.NewReplacer("dezesseis", "dezasseis", "dezessete", "dezassete", "dezenove", "dezanove")

func portugueseCardinal(n int, f form) string {
	for _, s := range []struct {
		size      int
		one, many string
	}{{1_000_000_000_000, "trilhão", "trilhões"}, {1_000_000_000, "bilhão", "bilhões"}, {1_000_000, "milhão", "milhões"}} {
		if n >= s.size {
			words := "um " + s.one
			if n/s.size > 1 {
				words = portugueseCardinal(n/s.size, masculine) + " " + s.many
			}
			return portugueseRest(words, n%s.size, f)
		}
	}
	switch {
	case n >= 2000:
		return portugueseRest(portugueseCardinal(n/1000, f)+" mil", n%1000, f)
	case n >= 1000:
		return portugueseRest("mil", n%1000, f)
	case n == 100:
		return "cem"
	}
	return portugueseBelowThousand(n, f)
}

func europeanCardinal(n int, f form) string {
	if n >= 1_000_000_000 {
		words := follow(europeanCardinal(n/1_000_000, masculine)+" milhões", " ", n%1_000_000, func(r int) string { return portugueseCardinal(r, f) })
		return europeanTeens.Replace(words)
	}
	return europeanTeens.Replace(portugueseCardinal(n, f))
}

func portugueseBelowThousand(n int, f form) string {
	rest := func(r int) string { return portugueseBelowThousand(r, f) }
	switch {
	case n >= 100:
		words := portugueseHundreds[n/100]
		if f == feminine {
			words = strings.Replace(words, "entos", "entas", 1)
		}
		return follow(words, " e ", n%100, rest)
	case n >= 20:
		return follow(portugueseTens[n/10], " e ", n%10, rest)
	case f == feminine && n == 1:
		return "uma"
	case f == feminine && n == 2:
		return "duas"
	}
	return portugueseSmall[n]
}

// portugueseRest adds a smaller part. It is joined with "e" when it is a single
// word or below 100: "mil e cem", but "mil novecentos e dez".
func portugueseRest(words string, rest int, f form) string {
	space := " "
	if rest < 100 || rest < 1000 && rest%100 == 0 {
		space = " e "
	}
	return follow(words, space, rest, func(r int) string { return portugueseCardinal(r, f) })
}

var portugueseOrdinals = strings.Fields(`- primeiro segundo terceiro quarto quinto sexto sétimo oitavo nono`)

var portugueseTenths = strings.Fields(`- décimo vigésimo trigésimo quadragésimo quinquagésimo sexagésimo septuagésimo
	octogésimo nonagésimo centésimo`)

func portugueseOrdinal(n int, suffix, _ string) string {
	return latinOrdinal(n, suffix, portugueseOrdinals, portugueseTenths, portugueseCardinal)
}

func portugueseClock(hour, minute int) string {
	words := portugueseCardinal(hour, feminine) + " horas"
	if hour <= 1 {
		words = strings.TrimSuffix(words, "s")
	}
	return follow(words, " e ", minute, func(m int) string { return portugueseCardinal(m, counting) })
}

func portugueseDate(day int, month, year, _ string) string {
	d := portugueseCardinal(day, counting)
	if day == 1 {
		d = "primeiro"
	}
	if year == "" {
		return d + " de " + month
	}
	return d + " de " + month + " de " + year
}

func portugueseNoun(word string) form {
	word = strings.TrimSuffix(strings.ToLower(word), "s")
	switch {
	case len(word) < 3 || has("com por para que mas mai como são era foi", word):
		return counting
	case has("dia mapa planeta", word), hasSuffix(word, "ema", "ama", "oma"):
		return masculine
	case has("noite vez veze classe chave parte mulher mulhere", word), hasSuffix(word, "a", "ção", "çõe", "são", "sõe", "dade", "gem", "gen"):
		return feminine
	}
	return masculine
}

// portuguese is written as in Brazil.
var portuguese = &grammar{
	cardinal: portugueseCardinal, ordinal: portugueseOrdinal, clock: portugueseClock, date: portugueseDate, noun: portugueseNoun, decimal: pairDecimals,
	comma: "vírgula", dot: "ponto", minus: "menos", to: "a", ratio: "a", over: "sobre", percent: "por cento", permille: "por mil",
	months:      strings.Fields("janeiro fevereiro março abril maio junho julho agosto setembro outubro novembro dezembro"),
	firstOfMay:  true,
	dayMonth:    " de ",
	dateWords:   "em no do ao dia",
	ordinalMark: regexp.MustCompile(`^\.?(?:º|ª|°|o|a)`),
	hourMark:    regexp.MustCompile(`^ ?(?:horas|hs|h)`),
	hours:       regexp.MustCompile(`^(\d{1,2}) ?[hH](?: ?(\d{2}))?`),
	currencies: currencies(`€|euro|euros|cêntimo|cêntimos
		$|dólar|dólares|centavo|centavos
		£|libra|libras|penny|pence|f
		¥|iene|ienes|-|-
		R$|real|reais|centavo|centavos
		CHF|franco|francos|cêntimo|cêntimos`),
	cents: " e ", nameCents: true,
	scales:  pairs("milhão=milhão, milhões=milhões, bilhão=bilhão, bilhões=bilhões, mil=mil"),
	scaleOf: "de",
	units: units(`km|quilômetro|quilômetros
		m|metro|metros
		cm|centímetro|centímetros
		mm|milímetro|milímetros
		m²|metro quadrado|metros quadrados
		km²|quilômetro quadrado|quilômetros quadrados
		km/h|quilômetro por hora|quilômetros por hora
		kg|quilo|quilos
		g|grama|gramas
		mg|miligrama|miligramas
		l|litro|litros
		L|litro|litros
		ml|mililitro|mililitros
		min|minuto|minutos
		x|vez|vezes|f
		°C|grau|graus
		°F|grau Fahrenheit|graus Fahrenheit
		°|grau|graus`),
	halves:     pairs("1/2=meio, 1/3=um terço, 2/3=dois terços, 1/4=um quarto, 3/4=três quartos"),
	shortForms: pairs("n.º=número, nº=número, n°=número, N.º=número, Nº=número, N°=número"),
	signs:      map[rune]string{'&': "e", '+': "mais", '=': "é igual a", '@': "arroba", '#': "cerquilha", '×': "vezes"},
}

// europeanPortuguese differs in a few numbers only.
var europeanPortuguese = func() *grammar {
	g := *portuguese
	g.cardinal = europeanCardinal
	g.clock = func(hour, minute int) string { return europeanTeens.Replace(portugueseClock(hour, minute)) }
	g.date = func(day int, month, year, before string) string {
		return europeanTeens.Replace(portugueseDate(day, month, year, before))
	}
	return &g
}()
