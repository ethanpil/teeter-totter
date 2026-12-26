package main

import (
	"slices"
	"strings"

	"github.com/ethanpil/teeter-totter/internal/core"
)

type voice struct {
	remote string // id at the makers
	name   string
	gender string // empty where the makers name none
	about  string // a summary of the makers' description
}

const (
	female = "female"
	male   = "male"
)

// voiceList has the voices that the makers list for English, and the characters.
var voiceList = []voice{
	{"NbpkqMVS3CJeq2j8", "Zoey", female, "American · Adult · Playful and upbeat"},
	{"NIWIOv5vTi5eRMj8", "Juniper", female, "American · Young adult · Cheerful"},
	{"vjFyp2BcCyTlUmYb", "Everly", female, "American · Middle-aged · Soft and relaxed"},
	{"4SZHfMpw-p46Ywgs", "Harper", female, "American · Adult · Confident and friendly"},
	{"bXwrkHhURL1VFJdG", "Hadley", female, "American · Middle-aged · Even and kind"},
	{"nGzMHMPAWGaJFHOo", "Delia", female, "American · Middle-aged · Low and calm"},
	{"LMDIYE0Oa377Qh6Z", "Easton", male, "American · Young adult · Punchy and crisp"},
	{"40QrMVgAxFiUnP9f", "Micah", male, "American · Young adult · Lively and playful"},
	{"0zLApsZfVLLNaEGl", "Trevor", male, "American · Middle-aged · Lively and fairly low"},
	{"_6Aslh2DxfmnRLmP", "Russell", male, "American · Adult · Energetic and encouraging"},
	{"qIxlZ7Ei8KvWlyQH", "Preston", male, "American · Middle-aged · Steady and low"},
	{"d9XCyhjo4JhkHF1d", "Miles", male, "American · Young adult · Full and decisive"},
	{"6MFfc37kq0sBjBjy", "Sterling", male, "American · Middle-aged · Warm and theatrical"},
	{"Bla6SbVMczYnOhfK", "Marlowe", female, "American · Young adult · Warm and bubbly"},
	{"D6COLz20Hw7uh3UK", "Brooklyn", female, "American · Young adult · Warm and very cheerful"},
	{"6PWnV0Nq4wu7RVBT", "Maeve", female, "British · Adult · Quick and attentive"},
	{"GgfEkEJtxZR7gnpy", "Freya", female, "British · Young · Confident and chatty"},
	{"uem82D50GRv2Dwma", "Pippa", female, "British · Adult · Confident and upbeat"},
	{"y9bQqIDnyxwqK01t", "Elodie-Rose", female, "British · Young · Bright and crisp"},
	{"gDT1nz7Ie36ZhL-C", "Imogen", female, "British · Adult · Bubbly and friendly"},
	{"m9MxpY6IUGXtWp76", "Lottie", female, "British · Young adult · Energetic and to the point"},
	{"X6NceqF285Gr04gb", "Alfie", male, "British · Young adult · Punchy and crisp"},
	{"YyKcxPG7iIgS3jsK", "Hugh", male, "British · Middle-aged · Soft and close"},
	{"zUCxzrOrugTSis03", "Edwin", male, "British · Middle-aged · Firm and tidy"},
	{"JOW0vchyswkQUMDS", "Spencer", male, "British · Middle-aged · Light and slow"},
	{"dME3IWyZBvmh1n1q", "Toby", male, "British · Adult · Quick and attentive"},
	{"Zn7g6NxLqXlJb7Qi", "Teddy", male, "British · Young adult · Lively and quick"},
	{"gfP44RlHwr2kEwk7", "Bryony", female, "British · Middle-aged · Rich and soft"},
	{"CF0NgaMwHMMrHZn0", "Reuben", male, "British · Middle-aged · Confident and upbeat"},
	{"4rdlkbxRv4m3UQTW", "Tilly", female, "British · Middle-aged · Bright and welcoming"},
	{"xPDpsV3F592srkjA", "Captain Silas Blackwater", "", "Old pirate · Deep and hearty"},
	{"nOykTmcH9ydsGGIc", "Morwenna of the Deep", "", "Siren · Low and almost whispering"},
	{"lX3LavMNdlIbgEHH", "Old Mortlake", "", "Old gravedigger · Raspy and sad"},
	{"dGyGDKo2osj7h3s7", "Azgorath", "", "Ancient demon · Very deep and slow"},
	{"cXoIXJ2llS8S0WOW", "Fennick the Young Elf", "", "Curious elf boy"},
	{"GXaSqMEmOg12OIYb", "The Thing Under the Stairs", "", "Monster · Quiet and growling"},
	{"xO8xQo3BrB8FuI6J", "Vyrmathrax the Ancient", "", "Dragon · Very low and slow"},
	{"cYtsRSxV5q9IMehn", "Grub the Ogre", "", "Ogre · Gruff and friendly"},
	{"gSgG5Tor0GPEnqzC", "Master Aldric", "", "Wise old wizard · Warm and calm"},
	{"NIWoEurJHMJjyUTe", "The Snow Queen", "", "Queen · Cold and elegant"},
	{"y2eiKxtQo2B67deU", "Sir Bramwell", "", "Pompous knight · Loud and theatrical"},
	{"QXNr0SvkukLB4wPq", "Fairy Godmother", "", "Kind older woman · Warm and slow"},
}

const defaultVoice = "marlowe"

var featured = []string{"marlowe", "harper", "russell", "delia", "pippa", "reuben", "hugh", "captain-silas-blackwater"}

// id is what the app calls a voice. The makers' ids can start with a "_" or
// differ only in capitals, which file names on Windows must not.
func (v voice) id() string { return strings.ReplaceAll(strings.ToLower(v.name), " ", "-") }

// voices returns all voices, the featured ones first.
func voices() []core.Voice {
	var first, others []core.Voice
	for _, v := range voiceList {
		out := core.Voice{
			ID: v.id(), Name: v.name, Gender: v.gender, Description: v.about,
			Default: v.id() == defaultVoice, Featured: slices.Contains(featured, v.id()),
		}
		if out.Featured {
			first = append(first, out)
		} else {
			others = append(others, out)
		}
	}
	slices.SortFunc(first, func(a, b core.Voice) int { return slices.Index(featured, a.ID) - slices.Index(featured, b.ID) })
	return append(first, others...)
}
