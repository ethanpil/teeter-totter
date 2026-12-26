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
		{"48 h, 24h/24 et 7j/7, 18H", "quarante-huit heures, vingt-quatre heures sur vingt-quatre et sept jours sur sept, dix-huit heures"},
		{"1 h 30 min, 2 h 3 min 15 s", "une heure trente minutes, deux heures trois minutes quinze secondes"},
		{"1 M€, 1,5 M€, 1 Md d'euros, 45 k€, un 3M", "un million d'euros, un virgule cinq millions d'euros, un milliard d'euros, quarante-cinq mille euros, un trois M"},
		{"+10 000 000 €, 0.1234567", "plus dix millions d'euros, zéro point un deux trois quatre cinq six sept"},
		{"01.23.45.67.89, +33 (0)6 12 34 56 78", "zéro un, vingt-trois, quarante-cinq, soixante-sept, quatre-vingt-neuf, plus trente-trois, zéro, six, douze, trente-quatre, cinquante-six, soixante-dix-huit"},
		{"3-0, la loi n° 78-17, 10 - 5 = 5", "trois à zéro, la loi numéro soixante-dix-huit dix-sept, dix moins cinq égale cinq"},
		{"du 1 au 15 août, la saison 2023/24", "du premier au quinze août, la saison deux mille vingt-trois vingt-quatre"},
		{"12,50 €/m², 5,4 l/100 km, 7,5/10", "douze euros cinquante par mètre carré, cinq virgule quatre litres par cent kilomètres, sept virgule cinq sur dix"},
		{"1/4 l, 1/2 cuillère, 1m85", "un quart de litre, une demi cuillère, un mètre quatre-vingt-cinq"},
		{"le 1/4 d'heure, le 1/2 litre, au 1/3 du total", "le un quart d'heure, le un demi litre, au un tiers du total"},
		{"le 1/4 à 14h, du 1/2 au 1/4, le 3/5 des amis", "le premier avril à quatorze heures, du premier février au premier avril, le trois mai des amis"},
		{"3.14 est le nombre pi, Chanel nº5", "trois point quatorze est le nombre pi, Chanel numéro cinq"},
		{"le 1/2 s'est tenu, la v3 s'exécute, 3 s", "le premier février s'est tenu, la v trois s'exécute, trois secondes"},
		{"14.30 : départ du train", "quatorze heures trente : départ du train"},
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
		{"100 − 1, 100−1, 5 € − 3 €", "einhundert minus eins, einhundert minus eins, fünf Euro minus drei Euro"}, // U+2212
		{"Das Ergebnis von 5 − 3 ist 2.", "Das Ergebnis von fünf minus drei ist zwei."},
		{"−5 Grad, bis −10 °C, 10^−3", "minus fünf Grad, bis minus zehn Grad, zehn hoch minus drei"},
		{"Er kam − wie immer − zu spät, x−y, x−1", "Er kam - wie immer - zu spät, x-y, x minus eins"},
		{"Es stand 5 - 3, nach 100 - 200 Tagen", "Es stand fünf zu drei, nach einhundert bis zweihundert Tagen"},
		{"0170 1234567", "null eins sieben null, eins zwei drei vier fünf sechs sieben"},
		{"Version 1.2.3", "Version eins Punkt zwei Punkt drei"},
		{"192.168.0.10, 1,2,3", "einhundertzweiundneunzig Punkt einhundertachtundsechzig Punkt null Punkt zehn, eins, zwei, drei"},
		{"3x täglich, § 5, 5,- Euro, 5,– €", "drei mal täglich, Paragraf fünf, fünf Euro, fünf Euro"},
		{"Nr. 7, 16-jährig, 1/4", "Nummer sieben, sechzehn-jährig, ein Viertel"},
		{"1 Million Euro, 1 Mio. €, 1 Mrd. Menschen, 21 Mio. €", "eine Million Euro, eine Million Euro, eine Milliarde Menschen, einundzwanzig Millionen Euro"},
		{"iPhone 6s", "iPhone sechs s"},
		{"Es kostet 3 Mio.", "Es kostet drei Millionen."},
		{"von 14.00 bis 18.00 Uhr, 08.30-12.30 Uhr", "von vierzehn Uhr bis achtzehn Uhr, acht Uhr dreißig bis zwölf Uhr dreißig"},
		{"von 9.30 bis 18.00, 9.30-18 Uhr, von 22-6 Uhr", "von neun Uhr dreißig bis achtzehn Uhr, neun Uhr dreißig bis achtzehn Uhr, von zweiundzwanzig bis sechs Uhr"},
		{"Version 3.10 bis 3.12, Maßstab 1:25.000", "Version drei Punkt zehn bis drei Punkt zwölf, Maßstab eins zu fünfundzwanzigtausend"},
		{"ab 4.50 €, um 12.50 %, ab 2.50 Mio. Euro", "ab vier Euro fünfzig, um zwölf Komma fünf null Prozent, ab zwei Komma fünf null Millionen Euro"},
		{"zwischen 4.50 und 6.50 €, ab 18.30", "zwischen vier Komma fünf null und sechs Euro fünfzig, ab achtzehn Uhr dreißig"},
		{"+1.500.000 €, 0.1234567", "plus eine Million fünfhunderttausend Euro, null Punkt eins zwei drei vier fünf sechs sieben"},
		{"vom 1.-3. Mai, am 5. und 6. Juni, vom 24.-26.12.", "vom ersten bis dritten Mai, am fünften und sechsten Juni, vom vierundzwanzigsten bis sechsundzwanzigsten Dezember"},
		{"am 14.6., 18.6. und 22.6. sowie", "am vierzehnten Juni, achtzehnten Juni und zweiundzwanzigsten Juni sowie"},
		{"die 5. Klasse, in der 5. Klasse, 2. Bundesliga, ihr 3. Kind", "die fünfte Klasse, in der fünften Klasse, zweite Bundesliga, ihr drittes Kind"},
		{"Satz 1 BGB, § 1 Abs. 1 Nr. 1 GG, 1 %", "Satz eins BGB, Paragraf eins Abs. eins Nummer eins GG, ein Prozent"},
		{"30 Min. backen, 1/2 l, 2 1/2 Stunden, 100%ig", "dreißig Minuten backen, ein halb Liter, zwei einhalb Stunden, einhundertprozentig"},
		{"ISBN 978-3-446-20000-5, 10 cm x 20 cm", "ISBN neun sieben acht, drei, vier vier sechs, zwei null null null null, fünf, zehn Zentimeter mal zwanzig Zentimeter"},
		{"(030) 12 34 56 78, 1500 €, 9,58 s", "(null drei null) zwölf, vierunddreißig, sechsundfünfzig, achtundsiebzig, fünfzehnhundert Euro, neun Komma fünf acht Sekunden"},
		{"bis 1/3 der Menge, ab 1/4 Tasse, am 1/2, am 1.2. der Chef", "bis ein Drittel der Menge, ab ein Viertel Tasse, am ersten Februar, am ersten Februar der Chef"},
		{"3.50 war zu viel", "drei Punkt fünfzig war zu viel"},
		{"3.50 Uhr", "drei Uhr fünfzig"},
		{"9.00 Begrüßung\n8.30 Frühstück", "neun Uhr Begrüßung\nacht Uhr dreißig Frühstück"},
		{"Ab 1/4 Abendkurse, am 1/4 der Kurs", "Ab ersten April Abendkurse, am ersten April der Kurs"},
		{"Klassen 5-10 = 5 €, 10-5=5", "Klassen fünf bis zehn gleich fünf Euro, zehn minus fünf gleich fünf"},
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
		{"el 3º piso, el 1º puesto, el 11º día, el 5º piso, el 3º.", "el tercer piso, el primer puesto, el undécimo día, el quinto piso, el tercero."},
		{"50 %, 20 °C, nº 4", "cincuenta por ciento, veinte grados, número cuatro"},
		{"1.000.000 de euros, 2.000.000 €, 201 mujeres", "un millón de euros, dos millones de euros, doscientas una mujeres"},
		{"20° C, 20º C, 25º a la sombra, a 180° durante 1 h", "veinte grados, veinte grados, veinticinco grados a la sombra, a ciento ochenta grados durante una hora"},
		{"el 5° lugar, 3º de ESO, 1° y 2° de primaria, entre 15° y 20°", "el quinto lugar, tercero de ESO, primero y segundo de primaria, entre quince grados y veinte grados"},
		{"72 h, 1 h 30 min, 14h30", "setenta y dos horas, una hora treinta minutos, catorce y treinta"},
		{"1 M€, 200 mil personas, $3 mil millones", "un millón de euros, doscientas mil personas, tres mil millones de dólares"},
		{"a las 14.30, de 10.00 a 18.00 h, a las 4.50 €", "a las catorce y treinta, de diez horas a dieciocho horas, a las cuatro euros con cincuenta céntimos"},
		{"912 345 678, 300 000 000 de euros", "nueve uno dos, tres cuatro cinco, seis siete ocho, trescientos millones de euros"},
		{"$1,250.50, $1,200, 1,599 €", "mil doscientos cincuenta dólares con cincuenta centavos, mil doscientos dólares, uno coma cinco nueve nueve euros"},
		{"Ley 39/2015, a la 1, 1/2 taza, 3x al día", "Ley treinta y nueve dos mil quince, a la una, media taza, tres veces al día"},
		{"3.14 es el número pi, nº5, 5ºB", "tres punto catorce es el número pi, número cinco, cinco ºB"},
		{"el 1/3 de la población, el 1/3 a las 5, el 1/3 de 2024", "el un tercio de la población, el uno de marzo a las cinco, el uno de marzo de dos mil veinticuatro"},
		{"el 3/4 de las 10 a las 12", "el tres de abril de las diez a las doce"},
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
		{"Oggi ci sono 20° C, 30° all'ombra, tra 15° e 20°", "Oggi ci sono venti gradi, trenta gradi all'ombra, tra quindici gradi e venti gradi"},
		{"a 180° ventilato, 45° N, -1°", "a centoottanta gradi ventilato, quarantacinque gradi N, meno un grado"},
		{"il 5° e il 6° mese, 3° e 4° posto, l'8°, 1° in classifica", "il quinto e il sesto mese, terzo e quarto posto, l'ottavo, primo in classifica"},
		{"1 mln, 1 mln €, 1 mld di euro", "un milione, un milione di euro, un miliardo di euro"},
		{"9.00-13.00, dalle 8.30-12.30, dalle 4.50 €", "nove a tredici, dalle otto e trenta a dodici e trenta, dalle quattro euro e cinquanta centesimi"},
		{"dal 1 al 15 agosto, dall'1 all'8 marzo", "dal primo al quindici agosto, dall'uno all'otto marzo"},
		{"1 ora, 1h30, la 1a volta, Via Roma 1a", "un'ora, una e trenta, la prima volta, Via Roma uno a"},
		{"tel. 333 1234567, 10 000 000 €", "tel. tre tre tre, uno due tre quattro cinque sei sette, dieci milioni di euro"},
		{"3.50 è troppo, il 1/3 della torta, il 1/3 al mare", "tre punto cinquanta è troppo, il un terzo della torta, il primo marzo al mare"},
		{"9.30 Registrazione, il 2/3 di sera, dal 1/3 del prossimo anno", "nove e trenta Registrazione, il due marzo di sera, dal primo marzo del prossimo anno"},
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
		{"20° C, 30° à sombra, 5° lugar, § 1º O prazo", "vinte graus, trinta graus à sombra, quinto lugar, parágrafo primeiro O prazo"},
		{"72 h, 1h30min, às 14.30, à 1 da manhã", "setenta e duas horas, uma hora trinta minutos, às catorze horas e trinta, à uma da manhã"},
		{"R$ 1 mi, R$ 3 bi, 1 M€, 200 mil pessoas", "um milhão de reais, três bilhões de reais, um milhão de euros, duzentas mil pessoas"},
		{"venceu por 3x1, 2 x 2 Santos, 3 x 4 = 12, 10x20 cm", "venceu por três a um, dois a dois Santos, três vezes quatro é igual a doze, dez vezes vinte centímetros"},
		{"(11) 3456-7890, Lei nº 8.078/1990", "(onze) três quatro cinco seis, sete oito nove zero, Lei número oito mil e setenta e oito mil novecentos e noventa"},
		{"Em 2/3 dos casos, em 3/5 dos casos, no 3/5 dos pais, em 1/2 de 2024", "Em dois terços dos casos, em três sobre cinco dos casos, no três de maio dos pais, em primeiro de fevereiro de dois mil e vinte e quatro"},
		{"no dia 1/3 da próxima semana", "no dia primeiro de março da próxima semana"},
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
		{"24 u, 48 h, 14u30, 1 u", "vierentwintig uur, achtenveertig uur, veertien uur dertig, één uur"},
		{"van 9.00 tot 17.00 uur, 9.30-12.00, tussen 9.00 en 17.00 uur", "van negen uur tot zeventien uur, negen uur dertig tot twaalf uur, tussen negen uur en zeventien uur"},
		{"vanaf 4.50 euro, vanaf 9.30", "vanaf vier euro vijftig, vanaf negen uur dertig"},
		{"€ 1 mln, 1 mld. euro, € 5-10", "één miljoen euro, één miljard euro, vijf tot tien euro"},
		{"3-0, 1 t/m 15 mei, 1 °C, 1500 euro", "drie nul, één tot en met vijftien mei, één graad, vijftienhonderd euro"},
		{"van 1/2 liter, op 1/3 van de weg, van 1/2 tot 1/3, op 3/5 de bakker", "van een half liter, op een derde van de weg, van één februari tot één maart, op drie mei de bakker"},
		{"3.50 is veel", "drie punt vijftig is veel"},
		{"9.00 Ontvangst\n10.30: pauze", "negen uur Ontvangst\ntien uur dertig: pauze"},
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
	for _, s := range []string{"1", "1 ", "1 000 ", "+1 ", "0 1 ", "  ", "a", "1.", "-", "€", "1-", "1/", "1:", "1° e ", "1. und ", "14.00-", "1 x ", "1^", "(1) "} {
		start := time.Now()
		Spell(strings.Repeat(s, 20_000), "de")
		if d := time.Since(start); d > 5*time.Second {
			t.Errorf("%q: %v", s, d)
		}
	}
}
