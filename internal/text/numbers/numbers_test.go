package numbers

import (
	"encoding/json"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
)

// TestCardinals compares with the num2words package for Python. Where usage or
// the official spelling differs from it, the difference is listed here.
func TestCardinals(t *testing.T) {
	b, err := os.ReadFile("testdata/cardinals.json")
	if err != nil {
		t.Fatal(err)
	}
	var all map[string]json.RawMessage
	if err := json.Unmarshal(b, &all); err != nil {
		t.Fatal(err)
	}
	better := map[string]string{
		"es 21000": "veintiún mil", "it 1234567": "un milione duecentotrentaquattromilacinquecentosessantasette",
		"it 3": "tre", "it 123456": "centoventitremilaquattrocentocinquantasei",
	}
	for name, g := range map[string]*grammar{
		"fr": french, "de": german, "es": spanish, "it": italian, "pt": europeanPortuguese, "pt_BR": portuguese, "nl": dutch,
	} {
		var want map[string]string
		if err := json.Unmarshal(all[name], &want); err != nil {
			t.Fatal(err)
		}
		for digits, words := range want {
			n, err := strconv.Atoi(digits)
			if err != nil {
				t.Fatal(err)
			}
			if b := better[name+" "+digits]; b != "" {
				words = b
			}
			got := g.cardinal(n, counting)
			if name == "nl" { // the official spelling has a space after "duizend"
				got = strings.ReplaceAll(got, "duizend ", "duizend")
			}
			if got != strings.ReplaceAll(words, ",", "") {
				t.Errorf("%s %d: got %q, want %q", name, n, got, words)
			}
		}
	}
}

type example struct{ in, want string }

func check(t *testing.T, language string, examples []example) {
	t.Helper()
	for _, e := range examples {
		if got := Spell(e.in, language); got != e.want {
			t.Errorf("%s %q:\n got %q\nwant %q", language, e.in, got, e.want)
		}
	}
}

func TestFrench(t *testing.T) {
	check(t, "fr-FR", []example{
		{"J'ai 25 ans.", "J'ai vingt-cinq ans."},
		{"1 livre, 1 semaine, 21 personnes, 81 voitures", "une livre, une semaine, vingt et une personnes, quatre-vingt-une voitures"},
		{"80 et 280 000 et 80 000 000", "quatre-vingts et deux cent quatre-vingt mille et quatre-vingts millions"},
		{"1 250,50", "mille deux cent cinquante virgule cinquante"},
		{"3,14 et 3,05 et 0,125", "trois virgule quatorze et trois virgule zéro cinq et zéro virgule un deux cinq"},
		{"-5 °C, 20°", "moins cinq degrés, vingt degrés"},
		{"15 % ou 15%", "quinze pour cent ou quinze pour cent"},
		{"5 €, 1 €, 5,50 €, 1,01 €, 0,99 €", "cinq euros, un euro, cinq euros cinquante, un euro un, quatre-vingt-dix-neuf centimes"},
		{"3 millions d'euros, 3 millions €", "trois millions d'euros, trois millions d'euros"},
		{"le 1er mai 2024, le 1 mai, le 25 décembre 1999", "le premier mai deux mille vingt-quatre, le premier mai, le vingt-cinq décembre mille neuf cent quatre-vingt-dix-neuf"},
		{"le 25/12/2024 et le 01/02", "le vingt-cinq décembre deux mille vingt-quatre et le premier février"},
		{"la 1re fois, la 1ère, le 2e, le 3ème, le 21e, le 5e, le 9e, les 100es", "la première fois, la première, le deuxième, le troisième, le vingt et unième, le cinquième, le neuvième, les centièmes"},
		{"14h30, 14 h 05, 1h, 0h15, 9h-12h", "quatorze heures trente, quatorze heures cinq, une heure, zéro heure quinze, neuf heures à douze heures"},
		{"à 14:30", "à quatorze heures trente"},
		{"10-20 pages, 1939–1945", "dix à vingt pages, mille neuf cent trente-neuf à mille neuf cent quarante-cinq"},
		{"06 12 34 56 78", "zéro six, douze, trente-quatre, cinquante-six, soixante-dix-huit"},
		{"+33 6 12 34 56 78", "plus trente-trois, six, douze, trente-quatre, cinquante-six, soixante-dix-huit"},
		{"1/2 litre, 2½, 5/8", "un demi litre, deux et demi, cinq sur huit"},
		{"2 000 000 €, 1 000 €, 3x par jour, 3 x 4 = 12", "deux millions d'euros, mille euros, trois fois par jour, trois fois quatre égale douze"},
		{"n° 5, A4, MP3, 5G", "numéro cinq, A quatre, MP trois, cinq G"},
		{"Dupont & Fils", "Dupont et Fils"},
		{"5 km, 1 km, 130 km/h, 2,5 kg", "cinq kilomètres, un kilomètre, cent trente kilomètres à l'heure, deux virgule cinq kilos"},
	})
}

func TestGerman(t *testing.T) {
	check(t, "de", []example{
		{"Ich bin 25 Jahre alt.", "Ich bin fünfundzwanzig Jahre alt."},
		{"1 Haus, 1 Stunde, 1 und 101", "ein Haus, eine Stunde, eins und einhunderteins"},
		{"1984, 1901, 2024, 1.984", "neunzehnhundertvierundachtzig, neunzehnhunderteins, zweitausendvierundzwanzig, eintausendneunhundertvierundachtzig"},
		{"3,14 und 1.250,5", "drei Komma eins vier und eintausendzweihundertfünfzig Komma fünf"},
		{"15 %, 5‰", "fünfzehn Prozent, fünf Promille"},
		{"5 €, 1 €, 5,50 €, € 3,20, 0,01 €", "fünf Euro, ein Euro, fünf Euro fünfzig, drei Euro zwanzig, ein Cent"},
		{"3 Mio. €, 2,5 Mrd. Euro", "drei Millionen Euro, zwei Komma fünf Milliarden Euro"},
		{"am 3. Mai, der 3. Mai, 3. Mai 1999", "am dritten Mai, der dritte Mai, dritter Mai neunzehnhundertneunundneunzig"},
		{"am 24.12.2024, am 24.12. abends", "am vierundzwanzigsten Dezember zweitausendvierundzwanzig, am vierundzwanzigsten Dezember abends"},
		{"auf dem 7. Platz, der 21. Versuch", "auf dem siebten Platz, der einundzwanzigste Versuch"},
		{"Er hat 3. Sie hat 4.", "Er hat drei. Sie hat vier."},
		{"14:30 Uhr, um 8:05, 14.30 Uhr, 1 Uhr", "vierzehn Uhr dreißig, um acht Uhr fünf, vierzehn Uhr dreißig, ein Uhr"},
		{"die 90er Jahre, 1980er", "die neunziger Jahre, neunzehnhundertachtziger"},
		{"3:2, 10-12 Tage, -5 Grad", "drei zu zwei, zehn bis zwölf Tage, minus fünf Grad"},
		{"0170 1234567", "null eins sieben null, eins zwei drei vier fünf sechs sieben"},
		{"Version 1.2.3", "Version eins Punkt zwei Punkt drei"},
		{"192.168.0.10, 1,2,3", "einhundertzweiundneunzig Punkt einhundertachtundsechzig Punkt null Punkt zehn, eins, zwei, drei"},
		{"3x täglich, § 5, 5,- Euro, 5,– €", "drei mal täglich, Paragraf fünf, fünf Euro, fünf Euro"},
		{"Nr. 7, 16-jährig, 1/4", "Nummer sieben, sechzehn-jährig, ein Viertel"},
	})
}

func TestSpanish(t *testing.T) {
	check(t, "es", []example{
		{"Tengo 21 años, 31 casas y 1 perro.", "Tengo veintiún años, treinta y una casas y un perro."},
		{"200 personas, 500 días, 1 de cada 3", "doscientas personas, quinientos días, uno de cada tres"},
		{"3,14 y 1.500", "tres coma catorce y mil quinientos"},
		{"5,50 €, 1 €, $20, £2", "cinco euros con cincuenta céntimos, un euro, veinte dólares, dos libras"},
		{"3 millones de euros, $3 millones", "tres millones de euros, tres millones de dólares"},
		{"el 1 de enero de 2025, 25/12/2024", "el primero de enero de dos mil veinticinco, veinticinco de diciembre de dos mil veinticuatro"},
		{"el 1º, la 2ª, el 3er piso, 25º aniversario", "el primero, la segunda, el tercer piso, vigésimo quinto aniversario"},
		{"a las 14:30, a la 1:15, 21:00 h", "a las catorce y treinta, a la una y quince, veintiuna horas"},
		{"50 %, 20 °C, nº 4", "cincuenta por ciento, veinte grados, número cuatro"},
		{"1.000.000 de euros, 2.000.000 €, 201 mujeres", "un millón de euros, dos millones de euros, doscientas una mujeres"},
	})
}

func TestItalian(t *testing.T) {
	check(t, "it", []example{
		{"Ho 28 anni, 1 casa, 1 libro e 1 studente", "Ho ventotto anni, una casa, un libro e uno studente"},
		{"23, 103, 1.003", "ventitré, centotré, milletré"},
		{"3,14", "tre virgola quattordici"},
		{"5,50 €, 1 €, 2 milioni €", "cinque euro e cinquanta centesimi, un euro, due milioni di euro"},
		{"il 1 maggio 2024, l'1/5, 25/12/2024", "il primo maggio duemilaventiquattro, l'uno su cinque, venticinque dicembre duemilaventiquattro"},
		{"il 3° posto, la 23ª volta, 1ª, 16°", "il terzo posto, la ventitreesima volta, prima, sedici gradi"},
		{"alle 14:30, alle 14.30, ore 15:00", "alle quattordici e trenta, alle quattordici e trenta, ore quindici"},
		{"50%, 100 km/h", "cinquanta per cento, cento chilometri all'ora"},
	})
}

func TestPortuguese(t *testing.T) {
	check(t, "pt", []example{
		{"Tenho 16 anos, 2 casas e 1 filha.", "Tenho dezesseis anos, duas casas e uma filha."},
		{"200 pessoas, 2.000 pessoas, 1.250", "duzentas pessoas, duas mil pessoas, mil duzentos e cinquenta"},
		{"R$ 5,50, R$ 1, R$ 3 milhões, R$ 3 mil", "cinco reais e cinquenta centavos, um real, três milhões de reais, três mil reais"},
		{"dia 1 de janeiro de 2025, 25/12/2024", "dia primeiro de janeiro de dois mil e vinte e cinco, vinte e cinco de dezembro de dois mil e vinte e quatro"},
		{"1º lugar, a 12ª vez", "primeiro lugar, a décima segunda vez"},
		{"às 14h30, 21:00, 1h", "às catorze horas e trinta, vinte e uma horas, uma hora"},
		{"3,5 e 7%", "três vírgula cinco e sete por cento"},
	})
	check(t, "pt-PT", []example{{"16, 2.000.000.000", "dezasseis, dois mil milhões"}})
}

func TestDutch(t *testing.T) {
	check(t, "nl", []example{
		{"Ik ben 23 jaar, 1 keer", "Ik ben drieëntwintig jaar, één keer"},
		{"1984, 2024, 1.500", "negentienhonderdvierentachtig, tweeduizend vierentwintig, duizend vijfhonderd"},
		{"€ 5,50, € 1, € 3 miljoen", "vijf euro vijftig, één euro, drie miljoen euro"},
		{"3 mei, de 3e, 8ste, 21ste, 1e", "drie mei, de derde, achtste, eenentwintigste, eerste"},
		{"om 14:30 uur, 9.05 uur", "om veertien uur dertig, negen uur vijf"},
		{"3,14 en 15%", "drie komma veertien en vijftien procent"},
		{"op 25-12-2024", "op vijfentwintig december tweeduizend vierentwintig"},
		{"€ 5,-, 2x per dag", "vijf euro, twee keer per dag"},
		{"nr. 5, 2024-12-01", "nummer vijf, één december tweeduizend vierentwintig"},
	})
}

func TestOthersStay(t *testing.T) {
	for language, text := range map[string]string{"en": "25 & 3", "": "25", "ja": "25", "de": "Ohne Zahlen, – nur Text.", "fr": "peut-être"} {
		if got := Spell(text, language); got != text {
			t.Errorf("%q: got %q", language, got)
		}
	}
}

// FuzzSpell looks for crashes and for digits that are left over.
func FuzzSpell(f *testing.F) {
	for _, s := range []string{"1.2.3", "99/99/9999", "€", "12:60", "1e", "00", "1 000 000 000 000 000 000", "½½", "-", "5-", "3.", "٣ 5"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		for language := range grammars {
			if got := Spell(s, language); strings.ContainsAny(got, "0123456789") {
				t.Errorf("%s %q: %q still has digits", language, s, got)
			}
		}
	})
}

func TestLongTextIsQuick(t *testing.T) {
	for _, s := range []string{"1", "1 ", "1 000 ", "+1 ", "0 1 ", "  ", "a", "1.", "-", "€"} {
		start := time.Now()
		Spell(strings.Repeat(s, 20_000), "de")
		if d := time.Since(start); d > 5*time.Second {
			t.Errorf("%q: %v", s, d)
		}
	}
}
