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
	{"NbpkqMVS3CJeq2j8", "Zoey", female, "American, adult. Playful and upbeat"},
	{"NIWIOv5vTi5eRMj8", "Juniper", female, "American, young adult. Cheerful, with depth"},
	{"vjFyp2BcCyTlUmYb", "Everly", female, "American, middle-aged. Soft and relaxed"},
	{"4SZHfMpw-p46Ywgs", "Harper", female, "American, adult. Modern, confident and friendly"},
	{"bXwrkHhURL1VFJdG", "Hadley", female, "American, middle-aged. Even and kind"},
	{"nGzMHMPAWGaJFHOo", "Delia", female, "American, middle-aged. Low, calm and sincere"},
	{"LMDIYE0Oa377Qh6Z", "Easton", male, "American, young adult. Punchy and crisp"},
	{"40QrMVgAxFiUnP9f", "Micah", male, "American, young adult. Lively and playful"},
	{"0zLApsZfVLLNaEGl", "Trevor", male, "American, middle-aged. Lively, with a fairly low voice"},
	{"_6Aslh2DxfmnRLmP", "Russell", male, "American, adult. Energetic and encouraging"},
	{"qIxlZ7Ei8KvWlyQH", "Preston", male, "American, middle-aged. Focused, steady and low"},
	{"d9XCyhjo4JhkHF1d", "Miles", male, "American, young adult. Full and decisive"},
	{"6MFfc37kq0sBjBjy", "Sterling", male, "American, middle-aged. Warm and theatrical"},
	{"Bla6SbVMczYnOhfK", "Marlowe", female, "American, young adult. Warm and bubbly"},
	{"D6COLz20Hw7uh3UK", "Brooklyn", female, "American, young adult. Warm and very cheerful"},
	{"6PWnV0Nq4wu7RVBT", "Maeve", female, "British, adult. Quick and attentive"},
	{"GgfEkEJtxZR7gnpy", "Freya", female, "British, young. Confident and chatty"},
	{"uem82D50GRv2Dwma", "Pippa", female, "British, adult. Confident and upbeat"},
	{"y9bQqIDnyxwqK01t", "Elodie-Rose", female, "British, young. Bright and crisp"},
	{"gDT1nz7Ie36ZhL-C", "Imogen", female, "British, adult. Bubbly and friendly"},
	{"m9MxpY6IUGXtWp76", "Lottie", female, "British, young adult. Energetic and to the point"},
	{"X6NceqF285Gr04gb", "Alfie", male, "British, young adult. Punchy and crisp"},
	{"YyKcxPG7iIgS3jsK", "Hugh", male, "British, middle-aged. Soft, close and sincere"},
	{"zUCxzrOrugTSis03", "Edwin", male, "British, middle-aged. Firm and tidy"},
	{"JOW0vchyswkQUMDS", "Spencer", male, "British, middle-aged. Light, slow and patient"},
	{"dME3IWyZBvmh1n1q", "Toby", male, "British, adult. Quick and attentive"},
	{"Zn7g6NxLqXlJb7Qi", "Teddy", male, "British, young adult. Lively and quick"},
	{"gfP44RlHwr2kEwk7", "Bryony", female, "British, middle-aged. Rich, soft and close"},
	{"CF0NgaMwHMMrHZn0", "Reuben", male, "British, middle-aged. Confident and upbeat"},
	{"4rdlkbxRv4m3UQTW", "Tilly", female, "British, middle-aged. Bright and welcoming"},
	{"xPDpsV3F592srkjA", "Captain Silas Blackwater", "", "Character: an old pirate, deep and hearty"},
	{"nOykTmcH9ydsGGIc", "Morwenna of the Deep", "", "Character: a siren, low and almost whispering"},
	{"lX3LavMNdlIbgEHH", "Old Mortlake", "", "Character: an old gravedigger, raspy and sad"},
	{"dGyGDKo2osj7h3s7", "Azgorath", "", "Character: an ancient demon, very deep and slow"},
	{"cXoIXJ2llS8S0WOW", "Fennick the Young Elf", "", "Character: a curious elf boy"},
	{"GXaSqMEmOg12OIYb", "The Thing Under the Stairs", "", "Character: a quiet, growling monster"},
	{"xO8xQo3BrB8FuI6J", "Vyrmathrax the Ancient", "", "Character: a dragon, very low and slow"},
	{"cYtsRSxV5q9IMehn", "Grub the Ogre", "", "Character: a gruff, friendly ogre"},
	{"gSgG5Tor0GPEnqzC", "Master Aldric", "", "Character: a wise old wizard, warm and calm"},
	{"NIWoEurJHMJjyUTe", "The Snow Queen", "", "Character: a cold and elegant queen"},
	{"y2eiKxtQo2B67deU", "Sir Bramwell", "", "Character: a pompous knight, loud and theatrical"},
	{"QXNr0SvkukLB4wPq", "Fairy Godmother", "", "Character: a kind older woman, warm and slow"},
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
