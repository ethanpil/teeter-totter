package main

import "github.com/ethanpil/teeter-totter/internal/core"

const licenceURL = "https://huggingface.co/Supertone/supertonic-3/blob/3cadd1ee6394adea1bd021217a0e650ede09a323/LICENSE"

func licence() core.Licence {
	return core.Licence{
		Name: "BigScience Open RAIL-M",
		URL:  licenceURL,
		Attribution: "Supertonic 3, Copyright (c) 2026 Supertone Inc., https://huggingface.co/Supertone/supertonic-3. " +
			"Small size compressed to 4 bits by nadare, https://huggingface.co/nadare/supertonic-3-onnx-q4. " +
			"This app is not affiliated with or endorsed by Supertone Inc.",
		Summary: []string{
			"Free to use, also for paid work.",
			"Say clearly that shared speech is computer-made.",
			"Don't break the law, or exploit or harm children.",
			"Don't hurt people with false information or personal details.",
			"Don't defame, insult or harass anyone, or imitate anyone without permission.",
			"Don't discriminate or take advantage of vulnerable people.",
			"No medical advice, automatic decisions about people's rights, or court, police, immigration or asylum work.",
			"If you share the model, include these terms.",
			"You're responsible for what you generate.",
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
			Help: "Above about 1.3x, words may go missing",
			Min:  0.7, Max: 2, Step: 0.05, Default: 1.05, Unit: "x",
		},
		{
			ID: "steps", Label: "Steps", Type: "range",
			Help: "More steps take longer",
			Min:  5, Max: 12, Step: 1, Default: 8,
		},
		{
			ID: "section_silence", Label: "Pause between parts", Type: "range",
			Min: 0, Max: 2, Step: 0.05, Default: 0.3, Unit: "s",
		},
		{
			ID: "section_length", Label: "Longest part", Type: "range", Advanced: true,
			Min: 50, Max: 300, Step: 10, Default: 300, Unit: "characters",
		},
		{
			ID: "prepare", Label: "Prepare text", Type: "toggle", Advanced: true,
			Help: "Adapts punctuation to the model",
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
		},
		{
			ID: "breath", Text: "<breath>", Label: "Breath", Tested: true,
			Tip: "May be read as a word",
		},
		{
			ID: "sigh", Text: "<sigh>", Label: "Sigh",
		},
	}
}

func variants() []core.Variant {
	return []core.Variant{
		{ID: small, Label: "Small", PeakMemoryMB: 400, RTF: 0.35, Recommended: true},
		{ID: full, Label: "Full", PeakMemoryMB: 700, RTF: 0.38},
	}
}
