package main

import "github.com/ethanpil/teeter-totter/internal/core"

const licenceURL = "https://huggingface.co/Supertone/supertonic-3/blob/3cadd1ee6394adea1bd021217a0e650ede09a323/LICENSE"

func licence() core.Licence {
	return core.Licence{
		Name: "BigScience Open RAIL-M",
		URL:  licenceURL,
		Attribution: "Supertonic 3, Copyright (c) 2026 Supertone Inc., https://huggingface.co/Supertone/supertonic-3. " +
			"The small version was compressed to 4 bits by nadare, https://huggingface.co/nadare/supertonic-3-onnx-q4. " +
			"This app is not affiliated with or endorsed by Supertone Inc.",
		Summary: []string{
			"You may use the model for free, also for paid work.",
			"Wherever you share the speech, say clearly that a computer made it.",
			"Do not use it to break the law, or to exploit or harm children.",
			"Do not use it to hurt people with false information or with their personal details.",
			"Do not use it to defame, insult or harass anyone, or to imitate a person who has not agreed.",
			"Do not use it to discriminate, or to take advantage of vulnerable people.",
			"Do not use it for medical advice, for automatic decisions about people's rights, or for the work of courts, police, immigration or asylum offices.",
			"If you pass the model on, pass on these rules with it.",
			"You are responsible for what you make.",
		},
		Terms: terms,
	}
}

// The restrictions are word for word those of the licence, which asks that
// everybody who gets the model agrees to them.
const terms = `Supertonic 3 is licensed under the BigScience Open RAIL-M licence. By accepting, you agree to that licence, including the use restrictions below. If you pass the model on, you must pass on the licence and these restrictions too.

The whole licence is saved with the model as LICENSE. You can also read it here:
` + licenceURL + `

Use restrictions (Attachment A of the licence)

You agree not to use the Model or Derivatives of the Model:

(a) In any way that violates any applicable national, federal, state, local or international law or regulation;

(b) For the purpose of exploiting, harming or attempting to exploit or harm minors in any way;

(c) To generate or disseminate verifiably false information and/or content with the purpose of harming others;

(d) To generate or disseminate personal identifiable information that can be used to harm an individual;

(e) To generate or disseminate information and/or content (e.g. images, code, posts, articles), and place the information and/or content in any context (e.g. bot generating tweets) without expressly and intelligibly disclaiming that the information and/or content is machine generated;

(f) To defame, disparage or otherwise harass others;

(g) To impersonate or attempt to impersonate (e.g. deepfakes) others without their consent;

(h) For fully automated decision making that adversely impacts an individual’s legal rights or otherwise creates or modifies a binding, enforceable obligation;

(i) For any use intended to or which has the effect of discriminating against or harming individuals or groups based on online or offline social behavior or known or predicted personal or personality characteristics;

(j) To exploit any of the vulnerabilities of a specific group of persons based on their age, social, physical or mental characteristics, in order to materially distort the behavior of a person pertaining to that group in a manner that causes or is likely to cause that person or another person physical or psychological harm;

(k) For any use intended to or which has the effect of discriminating against individuals or groups based on legally protected characteristics or categories;

(l) To provide medical advice and medical results interpretation;

(m) To generate or disseminate information for the purpose to be used for administration of justice, law enforcement, immigration or asylum processes, such as predicting an individual will commit fraud/crime commitment (e.g. by text profiling, drawing causal relationships between assertions made in documents, indiscriminate and arbitrarily-targeted use).`

func controls() []core.Control {
	return []core.Control{
		{
			ID: "speed", Label: "Speed", Type: "range", Shared: "speed",
			Help: "1 is the voice's normal pace, and 2 is twice as fast. Words go missing above about 1.3. At 2, nearly half of them did in our test.",
			Min:  0.7, Max: 2, Step: 0.05, Default: 1.05, Unit: "x",
		},
		{
			ID: "steps", Label: "Quality steps", Type: "range",
			Help: "How often the model improves the sound. The time to make it grows with every step, and above 6 the difference is small.",
			Min:  5, Max: 12, Step: 1, Default: 8,
		},
		{
			ID: "section_silence", Label: "Pause between parts", Type: "range",
			Help: "Silence between the parts of a long text. New paragraphs get twice as much.",
			Min:  0, Max: 2, Step: 0.05, Default: 0.3, Unit: "s",
		},
		{
			ID: "section_length", Label: "Longest part", Type: "range", Advanced: true,
			Help: "Longer text is divided into parts of at most this many letters, or 120 in Japanese and Korean. Short parts are ready sooner, and long ones flow better.",
			Min:  50, Max: 300, Step: 10, Default: 300, Unit: "letters",
		},
		{
			ID: "prepare", Label: "Prepare the text", Type: "toggle", Advanced: true,
			Help: "Changes symbols that the model cannot read, such as # and @, ends the text with a full stop, and starts anew after a sound tag so that it is heard. Off hands your text over as it is.",
			Min:  0, Max: 1, Step: 1, Default: 1,
		},
	}
}

// The tips give what a sound classifier and a speech recogniser found in clips
// of all ten voices.
func tags() []core.Tag {
	return []core.Tag{
		{
			ID: "laugh", Text: "<laugh>", Label: "Laugh", Tested: true,
			Tip: "A short laugh between two sentences. A program that recognises sounds found it in about 8 of 10 tries. It is weakest with voice M3.",
		},
		{
			ID: "breath", Text: "<breath>", Label: "Breath", Tested: true,
			Tip: "Weak. Put it after a sentence. A program that recognises sounds found a breath in 6 to 9 of 10 tries, but the model may say the word \"breath\" instead.",
		},
		{
			ID: "sigh", Text: "<sigh>", Label: "Sigh",
			Tip: "Experimental. Put it after a sentence. Works about half the time in Japanese and Korean. In other languages you will mostly hear nothing.",
		},
	}
}

func tips() []string {
	return []string{
		"If a part stops too suddenly or a word sounds wrong, make that part again with another seed. About 1 in 50 parts stops short.",
		"Very short sentences in a row, such as \"Yes. No.\", can lose a word. Join them with others, or make the part again.",
		"Every voice speaks every language. Choose the language of your text, or \"Not sure, or mixed\" for several at once.",
		"Digits are often misread in Arabic, Hindi, Hungarian, Finnish, Czech, Polish, Russian, Greek and Turkish. Write those numbers as words.",
		"In Japanese, some words in kanji are misread. Write those in hiragana.",
		"Words in Thai or Hebrew letters cannot be read, even inside another language.",
		"This model cannot copy your own voice, and it does not take phonetic spellings.",
	}
}

func variants() []core.Variant {
	return []core.Variant{
		{ID: small, Label: "Small", Help: "A third of the download and much less memory, with nearly the same sound and speed.", PeakMemoryMB: 400, RTF: 0.35, Recommended: true},
		{ID: full, Label: "Full quality", Help: "The makers' original.", PeakMemoryMB: 700, RTF: 0.38},
	}
}
