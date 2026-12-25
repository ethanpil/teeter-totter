package text

import (
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"unicode"

	"github.com/ethanpil/teeter-totter/internal/core"
)

// tidied runs the same steps as Plan does on one line of text.
func tidied(s, language string) string {
	p := &planner{o: Options{Tidy: true, Language: language}, lang: newLanguage(language)}
	var b spanBuilder
	b.add(p.tidy(cleanHidden(s), true))
	var out strings.Builder
	for _, span := range b.finish("") {
		out.WriteString(span.Text)
	}
	return out.String()
}

type tidyCase struct{ in, want string }

func checkTidy(t *testing.T, language string, tests []tidyCase) {
	t.Helper()
	for _, tt := range tests {
		if got := tidied(tt.in, language); got != tt.want {
			t.Errorf("%s %q\n got %q\nwant %q", language, tt.in, got, tt.want)
		}
	}
}

func TestTidyMoney(t *testing.T) {
	checkTidy(t, "en-US", []tidyCase{
		{"$4.50", "four dollars and fifty cents"},
		{"$1", "one dollar"},
		{"$1.01", "one dollar and one cent"},
		{"$1,234.56", "one thousand two hundred thirty-four dollars and fifty-six cents"},
		{"$20.00", "twenty dollars"},
		{"$0.99", "ninety-nine cents"},
		{"$0.005", "zero point zero zero five dollars"},
		{"-$5", "minus five dollars"},
		{"$-7", "minus seven dollars"},
		{"£1.50", "one pound and fifty pence"},
		{"€99", "ninety-nine euros"},
		{"5€ or 5 €", "five euros or five euros"},
		{"¥500", "five hundred yen"},
		{"30¢", "thirty cents"},
		{"$3.5 billion", "three point five billion dollars"},
		{"$900m and €2bn and $12k and $2M", "nine hundred million dollars and two billion euros and twelve thousand dollars and two million dollars"},
		{"$5-10", "five to ten dollars"},
		{"$5m–$10m", "five million to ten million dollars"},
		{"a $20 bill", "a twenty dollar bill"},
		{"a $3 million-dollar home", "a three million-dollar home"},
		{"it costs $20 today", "it costs twenty dollars today"},
		{"USD 50, 50 USD, $50 USD", "fifty US dollars, fifty US dollars, fifty US dollars"},
		{"US$5 and C$20", "five US dollars and twenty Canadian dollars"},
		{"$4.50/hour", "four dollars and fifty cents per hour"},
		{"$1,234,567,890.50", "one billion two hundred thirty-four million five hundred sixty-seven thousand eight hundred ninety dollars and fifty cents"},
		{"$2500000000 and £1,000,000,000", "two billion five hundred million dollars and one billion pounds"},
		{"$4.50-$5.50", "four dollars and fifty cents to five dollars and fifty cents"},
		{"9.99 € and 5.5 EUR", "nine euros and ninety-nine cents and five point five euros"},
		{"$1,850/mo and $3.99/gal", "one thousand eight hundred fifty dollars per month and three dollars and ninety-nine cents per gallon"},
		{"the $ sign", "the dollars sign"},
	})
}

func TestTidyNumbers(t *testing.T) {
	checkTidy(t, "en-US", []tidyCase{
		{"0 1 13 21 100 105", "zero one thirteen twenty-one one hundred one hundred five"},
		{"1,000,000 and 12,345", "one million and twelve thousand three hundred forty-five"},
		{"1234567 widgets", "one million two hundred thirty-four thousand five hundred sixty-seven widgets"},
		{"3.14 and 0.5 and .5", "three point one four and zero point five and point five"},
		{"-2.5 degrees", "minus two point five degrees"},
		{"007 and 0042", "zero zero seven and zero zero four two"},
		{"order 12345678901", "order one two three four five six seven eight nine zero one"},
		{"1st, 2nd, 3rd, 21st, 40th, 101st, 1,000th", "first, second, third, twenty-first, fortieth, one hundred first, one thousandth"},
		{"10-20 people", "ten to twenty people"},
		{"1999–2004", "nineteen ninety-nine to two thousand four"},
		{"2019-21", "twenty nineteen to twenty-one"},
		{"1,2,3", "one, two, three"},
		{"10 - 5 = 5", "ten minus five equals five"},
		{"Pages 10 - 20 are missing, but nobody knows why E = 5.", "Pages ten to twenty are missing, but nobody knows why E equals five."},
		{"5 billion, 1.5M, 2bn", "five billion, one point five million, two billion"},
		{"10k users", "ten thousand users"},
		{"MP3, H2O, B2B, 4K, 3D", "MP three, H two O, B two B, four K, three D"},
		{"COVID-19 and GPT-4o", "Covid nineteen and GPT four o"},
		{"a 5-star, 100-year-old inn", "a five-star, one hundred-year-old inn"},
		{"#1 pick", "number one pick"},
		{"ZIP 90210", "ZIP nine zero two one zero"},
		{"50+ people", "fifty plus people"},
	})
	checkTidy(t, "en-GB", []tidyCase{
		{"105 and 1,234 and 2,005", "one hundred and five and one thousand two hundred and thirty-four and two thousand and five"},
	})
}

func TestTidyYears(t *testing.T) {
	checkTidy(t, "en-US", []tidyCase{
		{"in 1984", "in nineteen eighty-four"},
		{"in 1900, 1905, 2000, 2005, 2010 and 2024", "in nineteen hundred, nineteen oh five, two thousand, two thousand five, twenty ten and twenty twenty-four"},
		{"in 1066 and 2100", "in one thousand sixty-six and two thousand one hundred"},
		{"the 1990s, '80s, 70s and 1900s", "the nineteen nineties, eighties, seventies and nineteen hundreds"},
		{"in the 60s, 50s and 40s", "in the sixties, fifties and forties"},
		{"in his 30s and her mid-20s", "in his thirties and her mid twenties"},
		{"a 60s diner and 90s kids", "a sixties diner and nineties kids"},
		{"the low 40s, the '00s and the 100s", "the low forties, the two thousands and the hundreds"},
		{"10s of thousands of people and 100s of others", "tens of thousands of people and hundreds of others"},
		{"the 1920s-30s and the 50s-60s", "the nineteen twenties to thirties and the fifties to sixties"},
		{"a pair of 8s, two 5s and three 9s", "a pair of eights, two fives and three nines"},
		{"size 6s and 7s, B-52s, Boeing 747s and 737s", "size sixes and sevens, B fifty-twos, Boeing seven hundred forty-sevens and seven hundred thirty-sevens"},
	})
}

func TestTidySeconds(t *testing.T) {
	checkTidy(t, "en-US", []tidyCase{
		{"5s, 45s and 0.5s", "five seconds, forty-five seconds and zero point five seconds"},
		{"wait 30s", "wait thirty seconds"},
		{"from 60s to 20s", "from sixty seconds to twenty seconds"},
		{"rest for 90s or 60-80s", "rest for ninety seconds or sixty to eighty seconds"},
		{"the 30s timer and a 60s break", "the thirty second timer and a sixty second break"},
		{"the first 10s of the clip", "the first ten seconds of the clip"},
		{"an iPhone 5s", "an iPhone five s"},
		{"30s-60s, took 125s, two 5s pauses", "thirty seconds to sixty seconds, took one hundred twenty-five seconds, two five second pauses"},
	})
}

func TestTidyDates(t *testing.T) {
	checkTidy(t, "en-US", []tidyCase{
		{"March 5, 2024", "March fifth, twenty twenty-four"},
		{"March 5th and Mar. 3", "March fifth and March third"},
		{"March 5-10, 2024", "March fifth to tenth, twenty twenty-four"},
		{"5 March 2024", "the fifth of March twenty twenty-four"},
		{"the 5 March meeting", "the fifth of March meeting"},
		{"5 May have left", "five May have left"},
		{"2024-03-15", "March fifteenth, twenty twenty-four"},
		{"2024-03-15T10:30:00", "March fifteenth, twenty twenty-four at ten thirty"},
		{"03/04/2024", "March fourth, twenty twenty-four"},
		{"25/12/2024", "December twenty-fifth, twenty twenty-four"},
		{"1/2/24 and 1/2/85", "January second, twenty twenty-four and January second, nineteen eighty-five"},
		{"on 12/25", "on December twenty-fifth"},
		{"due on 1/2, RSVP by 3/4, Friday 1/5", "due on January second, RSVP by March fourth, Friday January fifth"},
		{"from 12/24 to 1/2", "from December twenty-fourth to January second"},
		{"from 1/5 to 1/20", "from January fifth to January twentieth"},
		{"by 1/15 and by 01/02", "by January fifteenth and by January second"},
		{"closed 12/24 through 1/2, sale ends 1/31", "closed December twenty-fourth through January second, sale ends January thirty-first"},
		{"effective 1/1 through 3/31, expires 4/30", "effective January first through March thirty-first, expires April thirtieth"},
		{"the deadline is 1/15, closed until 1/2", "the deadline is January fifteenth, closed until January second"},
		{"15.03.2024", "March fifteenth, twenty twenty-four"},
		{"Sept 2020", "September twenty twenty"},
		{"Mon-Fri and Sat.-Sun. off", "Monday to Friday and Saturday to Sunday off"},
		{"Sat, Jan 5", "Saturday, January fifth"},
		{"The sun sat. Mon ami", "The sun sat. Mon ami"},
	})
	checkTidy(t, "en-GB", []tidyCase{
		{"03/04/2024", "the third of April, twenty twenty-four"},
		{"2024-03-15", "the fifteenth of March, twenty twenty-four"},
	})
}

func TestTidyTimes(t *testing.T) {
	checkTidy(t, "en-US", []tidyCase{
		{"3:45pm and 3:45 p.m. sharp", "three forty-five PM and three forty-five PM sharp"},
		{"5:00 and 5:05 and 5:00 pm", "five o'clock and five oh five and five PM"},
		{"15:00 and 14:30 and 00:00", "fifteen hundred and fourteen thirty and midnight"},
		{"9am to 5 PM", "nine AM to five PM"},
		{"9am-5pm", "nine AM to five PM"},
		{"10:30-11:45", "ten thirty to eleven forty-five"},
		{"9:05:07", "nine oh five and seven seconds"},
		{"see you at 5 p.m.", "see you at five PM."},
		{"a 3:1 ratio, 16:9", "a three to one ratio, sixteen to nine"},
		{"7 o'clock", "seven o'clock"},
		{"3:43.13, 1:05.3 and 0:58.2", "three minutes and forty-three point one three seconds, one minute and five point three seconds and fifty-eight point two seconds"},
	})
}

func TestTidyUnits(t *testing.T) {
	checkTidy(t, "en-US", []tidyCase{
		{"5 km, 1 km, 0.5 km", "five kilometers, one kilometer, zero point five kilometers"},
		{"a 5 km run and a 10-km run", "a five kilometer run and a ten kilometer run"},
		{"60 km/h, 3 m/s, 100 ml/day", "sixty kilometers per hour, three meters per second, one hundred milliliters per day"},
		{"10 lbs. of sugar", "ten pounds of sugar"},
		{"It weighs 10 lbs.", "It weighs ten pounds."},
		{"50 m² or 50 m2 and 10 cm³", "fifty square meters or fifty square meters and ten cubic centimeters"},
		{"16GB RAM, 500 MB", "sixteen gigabytes RAM, five hundred megabytes"},
		{"3.5 GHz and 60 fps", "three point five gigahertz and sixty frames per second"},
		{"50%, 100 % and 5–10%", "fifty percent, one hundred percent and five to ten percent"},
		{"20°C, 98.6°F, -5 °C, 45°, 25℃", "twenty degrees Celsius, ninety-eight point six degrees Fahrenheit, minus five degrees Celsius, forty-five degrees, twenty-five degrees Celsius"},
		{"5 in the morning, a 5in pipe", "five in the morning, a five inch pipe"},
		{"1/8 in. thick, 72 bpm", "one eighth inch thick, seventy-two beats per minute"},
		{"a 30 min. lunch", "a thirty minute lunch"},
		{"5km-10km, 5%-10%", "five kilometers to ten kilometers, five percent to ten percent"},
		{"a 60 W bulb at 45 W. 34th St. or 120 W Main St.", "a sixty watt bulb at forty-five W thirty-fourth Street or one hundred twenty W Main Street."},
		{`He is 5'10" tall`, "He is five foot ten tall"},
		{"1920x1080, 3 x 4, 10x faster", "one thousand nine hundred twenty by one thousand eighty, three by four, ten times faster"},
	})
}

func TestTidyFractions(t *testing.T) {
	checkTidy(t, "en-US", []tidyCase{
		{"1/2, 3/4, 2/3, 1/8", "one half, three quarters, two thirds, one eighth"},
		{"1 1/2 cups and 2 3/4 miles", "one and a half cups and two and three quarters miles"},
		{"1½ cups, ½ cup", "one and a half cups, one half cup"},
		{"rated 7/10, open 24/7", "rated seven out of ten, open twenty-four seven"},
		{"reduced by 1/2, from 1/4 to 1/2 cup", "reduced by one half, from one quarter to one half cup"},
		{"after 1/2 hour, on 1/2 of it, on 1/4 acre", "after one half hour, on one half of it, on one quarter acre"},
		{"until 1/2 the water is gone, until 1/2 is left", "until one half the water is gone, until one half is left"},
		{`through 3/4" oak`, `through three quarters" oak`},
		{"50/50, 20/20 vision", "fifty fifty, twenty twenty vision"},
		{"1-1/2 cups, 1/2-3/4 cup, 1/2-inch", "one and a half cups, one half to three quarters cup, one half-inch"},
		{"120/80", "one hundred twenty over eighty"},
	})
}

func TestTidyCodes(t *testing.T) {
	checkTidy(t, "en-US", []tidyCase{
		{"555-867-5309", "five five five, eight six seven, five three zero nine"},
		{"(555) 867-5309, ext. 12", "five five five, eight six seven, five three zero nine, extension twelve"},
		{"+1 800 555 0199 now", "plus one, eight zero zero, five five five, zero one nine nine now"},
		{"020 7946 0958", "zero two zero, seven nine four six, zero nine five eight"},
		{"call 867-5309", "call eight six seven, five three zero nine"},
		{"200-1500 items", "two hundred to fifteen hundred items"},
		{"123-45-6789", "one two three, four five, six seven eight nine"},
		{"4111 1111 1111 1111", "four one one one, one one one one, one one one one, one one one one"},
		{"1.2.3 and v2.4 and v3", "one point two point three and version two point four and version three"},
		{"Version v2", "Version two"},
		{"a V8 engine", "a V eight engine"},
		{"a 12-4-1 record", "a twelve, four, one record"},
		{"sort code 12-34-56", "sort code one two, three four, five six"},
		{"a 401k, 401(k)s, a 403b, 501(c)(3), 501c3", "a four oh one k, four oh one k's, a four oh three b, five oh one c three, five oh one c three"},
		{"$401k and 1080p", "four hundred one thousand dollars and ten eighty p"},
		{"Springfield, IL 62704 and Reno, NV 89501-1234", "Springfield, IL six two seven zero four and Reno, NV eight nine five zero one, one two three four"},
		{"call 911 about 911 cars", "call nine one one about nine hundred eleven cars"},
		{"192.168.1.1", "one hundred ninety-two dot one hundred sixty-eight dot one dot one"},
	})
}

func TestTidyShortForms(t *testing.T) {
	checkTidy(t, "en-US", []tidyCase{
		{"Dr. Smith, Mr. Jones and Mrs. Lee", "Doctor Smith, Mister Jones and Missus Lee"},
		{"Dr Smith and Mr Jones", "Doctor Smith and Mister Jones"},
		{"He lives at 12 Elm Dr. now", "He lives at twelve Elm Drive now"},
		{"St. Paul and 5 Elm St. in Boston", "Saint Paul and five Elm Street in Boston"},
		{"Visit St. Mary, Mount St. Helens", "Visit Saint Mary, Mount Saint Helens"},
		{"He went to Oak St.", "He went to Oak Street."},
		{"Gen. Lee vs. Capt. Kirk", "General Lee versus Captain Kirk"},
		{"the gen. of it", "the gen. of it"},
		{"J. K. Rowling, George W. Bush, J.R.R. Tolkien", "J K Rowling, George W Bush, JRR Tolkien"},
		{"e.g. this, i.e. that, etc. and more", "for example this, that is that, et cetera and more"},
		{"the U.S. Army and the U.S.A.", "the US Army and the USA."},
		{"a Ph.D. student", "a PhD student"},
		{"No. 7, pp. 10-12, Fig. 2, p. 5", "Number seven, pages ten to twelve, Figure two, page five"},
		{"She said no. No", "She said no. No"},
		{"Acme Inc. is big", "Acme Incorporated is big"},
		{"est. 1999, est. 5 people", "established nineteen ninety-nine, estimated five people"},
		{"w/ milk, w/o sugar, N/A", "with milk, without sugar, not applicable"},
		{"Smith et al. 2019", "Smith et al twenty nineteen"},
	})
}

func TestTidyRomanNumerals(t *testing.T) {
	checkTidy(t, "en-US", []tidyCase{
		{"Chapter IV, World War II, Super Bowl LVIII", "Chapter four, World War two, Super Bowl fifty-eight"},
		{"Henry VIII, Louis XIV and John Smith III", "Henry the eighth, Louis the fourteenth and John Smith the third"},
		{"Queen Elizabeth I ruled", "Queen Elizabeth the first ruled"},
		{"Rocky II", "Rocky two"},
		{"When Henry I met", "When Henry I met"},
		{"I think Part I is good", "I think Part one is good"},
		{"Malcolm X, vitamin C, an XL shirt", "Malcolm X, vitamin C, an XL shirt"},
		{"Chapter I.", "Chapter one."},
		{"USB Type C, Appendix C, Section L", "USB Type C, Appendix C, Section L"},
		{"Vitamin D, Section D, Type X, Class X", "Vitamin D, Section D, Type X, Class X"},
		{"Class V, Chapter X, Title X, Appendix V", "Class five, Chapter ten, Title ten, Appendix V"},
		{"Type I diabetes and World War I veterans", "Type one diabetes and World War one veterans"},
		{"Phase I clinical trials", "Phase one clinical trials"},
		{"Henry V fought George V. Higgins", "Henry the fifth fought George V Higgins"},
	})
}

func TestTidyDrips(t *testing.T) {
	for _, s := range []string{"The IV was removed", "An IV drip", "Her IV", "After IV therapy", "Start IV fluids", "Mary's IV", "Nurses give IV iron", "Restart IV"} {
		checkTidy(t, "en-US", []tidyCase{{s, s}})
	}
	checkTidy(t, "en-US", []tidyCase{
		{"Rocky IV, Stage IV cancer, John Smith IV", "Rocky four, Stage four cancer, John Smith the fourth"},
	})
}

func TestTidyCapitals(t *testing.T) {
	checkTidy(t, "en-US", []tidyCase{
		{"THIS IS VERY IMPORTANT", "This is very important"},
		{"This is VERY good", "This is very good"},
		{"the FBI, the USA and IBM", "the FBI, the USA and IBM"},
		{"the IT team told US", "the IT team told US"},
		{"NOW THE FBI IS HERE", "Now the FBI is here"},
		{"NOW I'M HERE", "Now I'm here"},
		{"AC/DC and TCP/IP", "AC DC and TCP IP"},
	})
}

func TestTidyAddresses(t *testing.T) {
	checkTidy(t, "en-US", []tidyCase{
		{"https://www.example.com/docs/v2-beta", "example dot com slash docs slash v two dash beta"},
		{"See http://example.org.", "See example dot org."},
		{"https://example.com/a%20b?id=1&utm=x#top", "example dot com slash a b"},
		{"example.com, foo.bar", "example dot com, foo.bar"},
		{"jane.doe-smith+news@mail.example.co.uk", "jane dot doe dash smith plus news at mail dot example dot co dot uk"},
		{"Node.js and notes.txt", "Node dot js and notes dot txt"},
		{"#ThrowbackThursday #fun", "hashtag Throwback Thursday hashtag fun"},
		{"@jane_doe", "at jane doe"},
		{"mail john_doe@mail.co.uk now", "mail john underscore doe at mail dot co dot uk now"},
		{"https://example.com/a_b?x=1&y_z=2 or", "example dot com slash a underscore b or"},
		{"https://example.com/~ann/x--y", "example dot com slash tilde ann slash x dash dash y"},
		{"**https://example.com/a_b** and _me@example.com_", "example dot com slash a underscore b and me at example dot com"},
		{"`https://example.com/a_b`|<me@example.com>", "example dot com slash a underscore b, me at example dot com"},
		{"https://example.com&nbsp;now", "example dot com now"},
		{"my_file.txt", "my file dot txt"},
		{"(see example.com)", "(see example dot com)"},
	})
}

func TestTidySymbols(t *testing.T) {
	checkTidy(t, "en-US", []tidyCase{
		{"rock & roll, R&D, AT&T", "rock and roll, R and D, AT and T"},
		{"C++, C#, A+", "C plus plus, C sharp, A plus"},
		{"5 × 3 ÷ 2 ± 1", "five times three divided by two plus or minus one"},
		{"x² + y³ = z¹⁰", "x squared plus y cubed equals z to the power of ten"},
		{"a -> b", "a to b"},
		{"and/or", "and or"},
		{"cats / dogs", "cats, dogs"},
		{"~5 people", "about five people"},
		{"Wait -- what", "Wait — what"},
		{"yes - no", "yes — no"},
		{"Paris–London", "Paris-London"},
		{"What?! No!!!! Hmm.... ok..", "What? No! Hmm... ok."},
		{"I love it.It is great", "I love it. It is great"},
		{"“Curly” and ‘single’ don’t", `"Curly" and 'single' don't`},
		{"H₂O and １２", "H two O and twelve"},
		{"١٢٣ and ४५ and 𝟗", "one hundred twenty-three and forty-five and nine"},
		{"α decay", "alpha decay"},
		{"Trademark™ and Name®", "Trademark and Name"},
	})
}

func TestCleanEveryLanguage(t *testing.T) {
	checkTidy(t, "fr-FR", []tidyCase{
		{"Le 5 mai, 3,50 € & plus", "Le 5 mai, 3,50 € & plus"},
		{"**gras** et _penché_ et `code`", "gras et penché et code"},
		{"# Titre", "Titre"},
		{"- un\n", "un"},
		{"> cité", "cité"},
		{"- [ ] à faire", "à faire"},
		{"[lien](https://example.com/a) ici", "lien ici"},
		{"![photo](a.png)", "photo"},
		{"un <b>mot</b> et 1 < 2", "un mot et 1 < 2"},
		{"Tom &amp; Léa&nbsp;!", "Tom & Léa!"},
		{"Bravo 😀👍🏽 !", "Bravo!"},
		{"a\u200bb c\u00add\u00a0e\ufefff", "ab cd ef"},
		{"cafe\u0301 cafe\u200b\u0301", "café café"},
		{"snake_case_name", "snake case name"},
		{"| a | b |", "a, b"},
		{"mot--mot", "mot—mot"},
		{"5 * 3", "5 * 3"},
		{"10\u202f000", "10000"},
	})
	checkTidy(t, "fa-IR", []tidyCase{{"می\u200cخواهم", "می\u200cخواهم"}})
	checkTidy(t, "hi-IN", []tidyCase{{"क्\u200dष है।", "क्\u200dष है।"}})
}

// Whatever stands between two ordinary words, tidying must keep both words,
// once and in order.
func TestTidyKeepsWords(t *testing.T) {
	tricky := strings.Fields(`$5 $4.50 €3bn -$2 5€ 50% 5-10 5–10% 1/2 3/4 7/10 12/25 12/25/2024 2024-03-15 3:45pm 9am 5:00 1st 22nd
		1990s '80s 1,234 3.14 .5 v1.2.3 1.2.3.4 555-867-5309 +18005550199 10km 5kg 20°C 5'10" 10x 3D #1 #tag @me C++ C# A+ & && = + -
		-- — – / | * ** _ ~ < > ... !!! ?! Dr. St. Mr. J. e.g. U.S. No. pp. Jan. March May 5 7 2024 IV VIII I X Henry Chapter FBI WOW
		THIS IS LOUD https://a.com/x?y=1 me@x.org a.txt w/ w/o n/a ( ) [ ] [1] " “ ” ' ’ 😀 ½ ² ⁻ µ π § © ™ USD 50 $ € %`)
	random := rand.New(rand.NewPCG(1, 2))
	for range 3000 {
		var src strings.Builder
		var want []string
		for i := range 12 {
			word := "zq" + string(rune('a'+i)) + "word"
			want = append(want, word)
			src.WriteString(word + " ")
			for range random.IntN(3) {
				src.WriteString(tricky[random.IntN(len(tricky))])
				if random.IntN(4) > 0 {
					src.WriteByte(' ')
				}
			}
			src.WriteByte(' ')
		}
		var got []string
		for _, w := range strings.FieldsFunc(tidied(src.String(), "en-US"), func(r rune) bool { return !unicode.IsLetter(r) }) {
			if strings.HasPrefix(w, "zq") {
				got = append(got, w)
			}
		}
		if !slices.Equal(got, want) {
			t.Fatalf("%q\n became %q", src.String(), tidied(src.String(), "en-US"))
		}
	}
}

func TestFancyLetters(t *testing.T) {
	for in, want := range map[string]string{
		"𝓗𝓮𝓵𝓵𝓸 𝐰𝐨𝐫𝐥𝐝 𝟒𝟐":  "Hello world 42",
		"Ⓗⓔⓛⓛⓞ there":     "Hello there",
		"ʜᴇʟʟᴏ there":     "hello there",
		"Ｈｅｌｌｏ，３人":        "Hello，3人",
		"ℋello №5 25 ℃ ½": "Hello №5 25 ℃ ½",
	} {
		if got := cleanHidden(in); got != want {
			t.Errorf("%q became %q, want %q", in, got, want)
		}
	}
}

func TestPronunciationsIgnoreTheKindOfApostrophe(t *testing.T) {
	for _, c := range []struct{ listed, typed string }{{"O'Neil", "O’Neil"}, {"O’Neil", "O'Neil"}} {
		o := Options{Language: "en-US", Tidy: true, Pronunciations: []core.Pronunciation{{Word: c.listed, Say: "oh neel"}}}
		if got := Preview(Plan("Ask "+c.typed+" now.", o)); got != "Ask oh neel now." {
			t.Errorf("%s in the list, %s in the text: %q", c.listed, c.typed, got)
		}
	}
}
