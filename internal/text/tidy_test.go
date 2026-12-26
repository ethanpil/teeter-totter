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
		{"the $5 million deal, his $50 shoes, the $20 bill", "the five million dollar deal, his fifty dollar shoes, the twenty dollar bill"},
		{"the $20 he owes, the $5 million raised, the $50 off", "the twenty dollars he owes, the five million dollars raised, the fifty dollars off"},
		{"my $50 today, the $300 soon, the $100 buys a lot", "my fifty dollars today, the three hundred dollars soon, the one hundred dollars buys a lot"},
		{"$10 000, $12 500, 12 500 €", "ten thousand dollars, twelve thousand five hundred dollars, twelve thousand five hundred euros"},
		{"Tea $5 250g", "Tea five dollars two hundred fifty grams"},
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
		{"10 000 people, 1 000 000 dollars and 1 000 to 2 000", "ten thousand people, one million dollars and one thousand to two thousand"},
		{"100 200 300, room 5 100 and On March 5 200 came", "one hundred two hundred three hundred, room five one hundred and On March fifth two hundred came"},
		{"3M makes tape, a 3M product, 3M's tape", "three M makes tape, a three M product, three M's tape"},
		{"made by 3M, 3M stock, he works at 3M", "made by three M, three M stock, he works at three M"},
		{"has 3M likes, need 3M more, 3M new users, the population is 3M", "has three million likes, need three million more, three million new users, the population is three million"},
		{"3M users, over 3M, 2-3M, from 2M to 3M, a 3M-parameter model, 3M€, 5M", "three million users, over three million, two to three million, from two million to three million, a three million-parameter model, three million euros, five million"},
		{"the 49ers and The 76ers, a 49er", "the forty-niners and The seventy-sixers, a forty-niner"},
		{"a 50-50 chance, a 60-40 split", "a fifty fifty chance, a sixty forty split"},
		{"ages 40-60 and 30-70 people", "ages forty to sixty and thirty to seventy people"},
		{"Ages 5-10 = $5, 1-2 = low, 9-5 = 4", "Ages five to ten equals five dollars, one to two equals low, nine minus five equals four"},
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
		{"10,000s of people, 100,000s of users, 20,000s of cars", "tens of thousands of people, hundreds of thousands of users, twenty thousands of cars"},
		{"the 2023/24 season, in 2023/2024, 1999/00", "the twenty twenty-three twenty-four season, in twenty twenty-three twenty twenty-four, nineteen ninety-nine two thousand"},
		{"the 2008-09 crisis, 2005–06, 2023-24", "the two thousand eight to two thousand nine crisis, two thousand five to two thousand six, twenty twenty-three to twenty-four"},
		{"2008-09-15 and 1500/1501", "September fifteenth, two thousand eight and one thousand five hundred over one thousand five hundred one"},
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
		{"Open Dec. 24–Jan. 2 only, Jan–Mar 2024, March 3–April 5", "Open December twenty-fourth to January second only, January to March twenty twenty-four, March third to April fifth"},
		{"May 5 - June 6, 2023 and Dec. 31, 2023–Jan. 2, 2024", "May fifth to June sixth, twenty twenty-three and December thirty-first, twenty twenty-three to January second, twenty twenty-four"},
		{"The March–Mayweather fight, Mar-a-Lago, Jan-Michael", "The March-Mayweather fight, Mar-a-Lago, Jan-Michael"},
		{"Light leaves the Sun 8 minutes before", "Light leaves the Sun eight minutes before"},
		{"Sat 3 hours in the rain, Wed 30 years ago, Sun 5 billion", "Sat three hours in the rain, Wed thirty years ago, Sun five billion"},
		{"See you Sun 8!", "See you Sunday eight!"},
		{"Dinner Sat 7 at mine, Wed 14 - lunch, Sat 9 in the morning", "Dinner Saturday seven at mine, Wednesday fourteen — lunch, Saturday nine in the morning"},
		{"Sat 24, Sun 25 and Mon 26 May", "Saturday twenty-four, Sunday twenty-five and Monday the twenty-sixth of May"},
		{"Sun 5 May, Sat 10am, Wed 9:30 and Sat Mar 5", "Sunday the fifth of May, Saturday ten AM, Wednesday nine thirty and Saturday March fifth"},
		{"Open Sat. 9-5 and Sun. 10-4, Fri. 5 pm", "Open Saturday nine to five and Sunday ten to four, Friday five PM"},
		{"Due 12.25.2024 at noon, 03.15.2024, 03.04.2024", "Due December twenty-fifth, twenty twenty-four at noon, March fifteenth, twenty twenty-four, April third, twenty twenty-four"},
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
		{"runs 2h 15m, 1h30m, 1 hr 5m, 1h0m5.5s", "runs two hours fifteen minutes, one hour thirty minutes, one hour five minutes, one hour zero minutes five point five seconds"},
		{"a 5m 30s video", "a five minute thirty second video"},
		{"5m tall, 2h 500m, 5 m 30 cm, 100m 10s", "five meters tall, two hours five hundred meters, five meters thirty centimeters, one hundred meters ten seconds"},
		{"at 5.30pm, 6.05 p.m. or 3.00 PM", "at five thirty PM, six oh five PM or three PM"},
		{"5.30-6.30pm, between 9.30 and 11.15 am", "five thirty to six thirty PM, between nine thirty and eleven fifteen AM"},
		{"5.30 amps, 5.75 pm, 7.45 pounds", "five point three zero amps, five point seven five pm, seven point four five pounds"},
		{"Genesis 1:1, Psalm 23:4, Matthew 5:3-12, Psalm 119:105", "Genesis one one, Psalm twenty-three four, Matthew five three to twelve, Psalm one hundred nineteen one hundred five"},
		{"John 3:16, 5:1 and Genesis 1:1-2:3", "John three sixteen, five one and Genesis one one to two three"},
		{"1 Kings 3:2, James 1:5, Numbers 6:24", "one Kings three two, James one five, Numbers six twenty-four"},
		{"Kings 3:2 Sharks, the score was James 6:4, Numbers 2:1 in favor", "Kings three to two Sharks, the score was James six to four, Numbers two to one in favor"},
		{"met John 10:30pm, Mark 5:00, odds of 4:1", "met John ten thirty PM, Mark five o'clock, odds of four to one"},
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
		{"A 10x15cm photo, a 2x2.5m rug, 5x1,000 people", "A ten by fifteen centimeter photo, a two by two point five meter rug, five by one thousand people"},
		{"The 4x100m relay, 2x3x4, 1024x2048", "The four by one hundred meter relay, two by three by four, one thousand twenty-four by two thousand forty-eight"},
		{"the 5 km run, a 5-10 km run", "the five kilometer run, a five to ten kilometer run"},
		{"the 5 km to the lake, the 5 km south of it, the 30 s needed", "the five kilometers to the lake, the five kilometers south of it, the thirty seconds needed"},
		{"the 100 m starts at 5, the 2 km slowly, the 12 oz contains", "the one hundred meters starts at five, the two kilometers slowly, the twelve ounces contains"},
		{"a 50 Ω resistor, 10 kΩ, 1 MΩ", "a fifty ohm resistor, ten kilohms, one megohm"},
		{"10 sq ft, a 1,500 sq. ft. house, 5 cu. ft. of it", "ten square feet, a one thousand five hundred square foot house, five cubic feet of it"},
		{"16 fl oz, 20 mpg, 12 pt font, 25 pts, 1 pt cream", "sixteen fluid ounces, twenty miles per gallon, twelve point font, twenty-five points, one pt cream"},
		{"He is 6ft2 tall, 5ft11, 8ft6 wide, 6'4 and 5 ft 11 in", "He is six foot two tall, five foot eleven, eight foot six wide, six foot four and five foot eleven"},
		{`5' 11" tall`, "five foot eleven tall"},
		{"6ft 2in, 100ft2, 12ft2", "six feet two inches, one hundred square feet, twelve square feet"},
		{`a 27" monitor, 8.5" x 11" paper, 5" by 7"`, "a twenty-seven inch monitor, eight point five inches by eleven inch paper, five inches by seven inches"},
		{`the 24" and 27" models, a 6 1/2" pipe`, "the twenty-four inches and twenty-seven inch models, a six and a half inch pipe"},
		{`"Read page 27" was all, "I am 27" he said`, `"Read page twenty-seven" was all, "I am twenty-seven" he said`},
		{`I was 27" he said, Python 3.12" warning`, `I was twenty-seven" he said, Python three point one two" warning`},
	})
	checkTidy(t, "en-GB", []tidyCase{
		{"12st 5lb, lost 2st, a 15st man, 11st", "twelve stone five pounds, lost two stone, a fifteen stone man, eleven stone"},
		{"1st, 21st, 31st, 42st, 2nd, 1st 5 lb", "first, twenty-first, thirty-first, forty-second, second, first five pounds"},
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
		{`through 3/4" oak`, `through three quarters inch oak`},
		{"50/50, 20/20 vision", "fifty fifty, twenty twenty vision"},
		{"1-1/2 cups, 1/2-3/4 cup, 1/2-inch", "one and a half cups, one half to three quarters cup, one half-inch"},
		{"120/80", "one hundred twenty over eighty"},
		{"8.5/10, 4.5/5 and 4/5 stars", "eight point five out of ten, four point five out of five and four out of five stars"},
		{"Windows 8.1/10, USB 3.0/3.1, 0.5/10 mg", "Windows eight point one ten, USB three point zero three point one, zero point five ten milligrams"},
		{"Norco 7.5/325, GPT 4.5/5 is out", "Norco seven point five three hundred twenty-five, GPT four point five five is out"},
		{"2/3rds, 3/4ths, 1/3rd, 5/7ths, 2 2/3rds", "two thirds, three quarters, one third, five sevenths, two and two thirds"},
		{"from 1/24th to 1/12th, by 2/3rds", "from one twenty-fourth to one twelfth, by two thirds"},
		{"the 80/20 rule, 70/30", "the eighty twenty rule, seventy thirty"},
		{"in 4/4 time, from 6/8 time, 3/4 times, 1/2 the time", "in four four time, from six eight time, three quarters times, one half the time"},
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
		{"Call 5551234 now, tel: 5551234", "Call five five five, one two three four now, tel: five five five, one two three four"},
		{"called 5000000 times, 5551234 calls", "called five million times, five million five hundred fifty-one thousand two hundred thirty-four calls"},
		{"Dial 1-800-FLOWERS or 1-800-555-0199", "Dial one, eight zero zero, flowers or one, eight zero zero, five five five, zero one nine nine"},
		{"2020 2021 2022 2023", "twenty twenty twenty twenty-one twenty twenty-two twenty twenty-three"},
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
		{"I live on Elm Dr.", "I live on Elm Drive."},
		{"I met John Smith Sr.", "I met John Smith Senior."},
		{"The comparison is apt.", "The comparison is apt."},
		{"an apt. 5 miles away, in apt. 5", "an apartment five miles away, in apartment five"},
		{"I gave it to Jan.", "I gave it to Jan."},
		{"Open until Jan.", "Open until January."},
		{"coffee w/milk, w/out sugar", "coffee with milk, without sugar"},
		{"M&Ms are sweet, Ms. Lee and Ms Lee", "M and M's are sweet, Miz Lee and Miz Lee"},
		{"The Ms are missing", "The M's are missing"},
		{"See Rev. 2 of it, Rev. Jackson, Rev. 3:20", "See Revision two of it, Reverend Jackson, Revelation three twenty"},
		{"Hwy. 61, Dept. 5, avg. 7", "Highway sixty-one, Department five, average seven"},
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
		{"CHAPTER IV", "Chapter four"},
		{"WORLD WAR II", "World war two"},
		{"HENRY VIII", "Henry the eighth"},
		{"I THINK THE PART I LIKE IS BAD", "I think the part I like is bad"},
		{"See Vol. II, Ch. IV and Fig. III of it", "See Volume two, Chapter four and Figure three of it"},
		{"The vol. I bought, Appendix. V", "The vol. I bought, Appendix. V"},
		{"Henry VIII's wives, World War II's end and Chapter IV's end", "Henry the eighth's wives, World War two's end and Chapter four's end"},
		{"Malcolm X's life, the IV's bag", "Malcolm X's life, the IV's bag"},
		{"The end—Chapter IV begins—Henry VIII", "The end—Chapter four begins—Henry the eighth"},
		{"He ran—a 5 km run", "He ran—a five kilometer run"},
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
		{"ÉCLAIR", "Éclair"},
		{"ÉCOLE NORMALE", "École NORMALE"},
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
		{"#Pokémon #ÀLaCarte #café", "hashtag Pokémon hashtag À La Carte hashtag café"},
		{"on x.com now, t.co/abc", "on x dot com now, t dot co slash abc"},
		{"x.y, a.m. and J.D. or v.2", "XY, AM and JD or v.two"},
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
		{"§ 5, §§ 5-6", "section five, sections five to six"},
		{"This is ==important== now", "This is important now"},
		{"a == b, x==y==z", "a equals b, x equals y equals z"},
		{"a 4* hotel, 3* or 4* hotels", "a four star hotel, three star or four star hotels"},
		{"**4** hotels, *4* hotels, $5* off", "four hotels, four hotels, five dollars off"},
	})
}

func TestTidyComparisons(t *testing.T) {
	checkTidy(t, "en-US", []tidyCase{
		{"Fever >= 38 is high", "Fever is at least thirty-eight is high"},
		{"x <= 5, a value != 0", "x is at most five, a value is not equal to zero"},
		{"a < b and p > .5", "a is less than b and p is greater than point five"},
		{"p<.05, < 5", "p is less than point zero five, is less than five"},
		{"I <3 you, we met <3", "I love you, we met"},
		{"File > Save As > Audio", "File Save As Audio"},
		{"< and >, the < key", "and, the key"},
		{"price < limit, x < Y", "price is less than limit, x is less than Y"},
		{"From: Bob < bob@example.com >", "From: Bob bob at example dot com"},
		{"Click < Back to return, hold < Shift > now", "Click Back to return, hold Shift now"},
		{"Wow != great, Wow! = 5", "Wow is not equal to great, Wow! equals five"},
	})
}

func TestTidyMinus(t *testing.T) {
	checkTidy(t, "en-US", []tidyCase{ // most of them have U+2212
		{"5 − 3 = 2, 20 − 5%", "five minus three equals two, twenty minus five percent"},
		{"−5 °C, x − 1, −x", "minus five degrees Celsius, x minus one, minus x"},
		{"He said − and I agree − that", "He said — and I agree — that"},
		{"$20 - $5 = $15, 5 km - 2 km = 3 km", "twenty dollars minus five dollars equals fifteen dollars, five kilometers minus two kilometers equals three kilometers"},
		{"$20 - $30, pages 5 - 9", "twenty to thirty dollars, pages five to nine"},
		{"(UTC-5), UTC−05:00, GMT-8, UTC+2", "(UTC minus five), UTC minus five, GMT minus eight, UTC plus two"},
		{"1e-5, 2.5e−3", "one e minus five, two point five e minus three"},
		{"COVID-19, F-16, UTC-2024", "Covid nineteen, F sixteen, UTC twenty twenty-four"},
	})
}

func TestTidySlashes(t *testing.T) {
	checkTidy(t, "en-US", []tidyCase{
		{"5/day, 10 miles/hour, $20 / hour", "five per day, ten miles per hour, twenty dollars per hour"},
		{"3 days/week, twice/day", "three days per week, twice per day"},
		{"day 5/month 6/year 7, student/year 4, a 6 month/year plan", "day five month six year seven, student year four, a six month year plan"},
		{"the 2024/year-end report, 5 pills/day.", "the twenty twenty-four year-end report, five pills per day."},
		{"10 / 2 = 5", "ten divided by two equals five"},
		{"day/night, 24 hours/7 days, his/her", "day night, twenty-four hours seven days, his her"},
		{"Node 8 / 7, npm >= 5", "Node eight, seven, npm is at least five"},
	})
}

// Chatbots and Word write U+2010 and U+2011.
func TestTidyOtherHyphens(t *testing.T) {
	checkTidy(t, "en-US", []tidyCase{
		{"2024‑05‑01, 10‑20 people", "May first, twenty twenty-four, ten to twenty people"},
		{"555‐867‐5309", "five five five, eight six seven, five three zero nine"},
		{"well‑known", "well-known"},
	})
	checkTidy(t, "de-DE", []tidyCase{{"E‑Mail", "E-Mail"}})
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
