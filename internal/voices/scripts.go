package voices

import (
	"slices"

	"github.com/ethanpil/teeter-totter/internal/core"
)

// scripts say the same in every language: everyday words, a question, many
// different sounds, and a friendly mood that is easy to put into the voice.
// The Portuguese one is right in Brazil and in Portugal.
var scripts = []core.ReadingScript{
	{Language: "en", Name: "English", Seconds: 25, Text: "Every morning I walk down to the harbor with a hot coffee and watch the fishing boats come in. " +
		"The air is usually cool, and the gulls make quite a noise. Do I ever get tired of it? Not really. " +
		"There's something joyful about a small, ordinary routine, and I think you'd enjoy it too. " +
		"Come along next week, and I'll show you."},
	{Language: "fr", Name: "French", Seconds: 25, Text: "Chaque matin, je descends à pied jusqu'au port, un café bien chaud à la main, et je regarde rentrer les bateaux de pêche. " +
		"L'air est souvent frais, et les mouettes font un sacré vacarme. Est-ce que je m'en lasse ? Pas vraiment. " +
		"Il y a quelque chose de joyeux dans une petite habitude toute simple, et je crois que ça te plairait aussi. " +
		"Viens donc la semaine prochaine, je te montrerai mon coin préféré."},
	{Language: "de", Name: "German", Seconds: 25, Text: "Jeden Morgen gehe ich mit einem heißen Kaffee zum Hafen hinunter und schaue zu, wie die Fischerboote zurückkommen. " +
		"Die Luft ist meistens kühl, und die Möwen machen einen ganz schönen Lärm. Wird mir das nie langweilig? Eigentlich nicht. " +
		"So eine kleine, alltägliche Gewohnheit hat etwas Fröhliches, und ich glaube, dir würde sie auch gefallen. " +
		"Komm doch nächste Woche mit, dann zeige ich dir alles."},
	{Language: "es", Name: "Spanish", Seconds: 25, Text: "Todas las mañanas bajo caminando al puerto con un café bien caliente y miro cómo llegan los barcos de pesca. " +
		"Suele hacer fresco, y las gaviotas hacen muchísimo ruido. ¿Me aburro alguna vez? La verdad es que no. " +
		"Las pequeñas costumbres de cada día tienen algo alegre, y creo que a ti también te gustaría. " +
		"Ven conmigo la próxima semana y te lo enseño todo."},
	{Language: "it", Name: "Italian", Seconds: 25, Text: "Ogni mattina scendo a piedi fino al porto con un caffè bollente e guardo rientrare le barche dei pescatori. " +
		"L'aria di solito è fresca, e i gabbiani fanno un gran baccano. Mi annoio mai? Direi proprio di no. " +
		"C'è qualcosa di allegro in una piccola abitudine di tutti i giorni, e secondo me piacerebbe anche a te. " +
		"Vieni con me la settimana prossima, così ti faccio vedere."},
	{Language: "pt", Name: "Portuguese", Seconds: 25, Text: "Todas as manhãs vou a pé ao porto, com um café bem quente na mão, e vejo chegar os barcos de pesca. " +
		"O ar costuma ser fresco, e as gaivotas fazem muito barulho. Será que um dia me canso? Acho que não. " +
		"Há algo de alegre numa rotina pequena e simples, e penso que vale a pena experimentar. " +
		"Venha comigo na próxima semana, e eu mostro o caminho."},
	{Language: "nl", Name: "Dutch", Seconds: 25, Text: "Elke ochtend loop ik met een kop hete koffie naar de haven om de vissersboten binnen te zien komen. " +
		"Het is er meestal fris, en de meeuwen maken flink wat geluid. Gaat dat me ooit vervelen? Eigenlijk niet. " +
		"Zo'n klein, alledaags ritueel heeft iets vrolijks, en ik denk dat jij het ook leuk zou vinden. " +
		"Ga volgende week gezellig mee, dan laat ik je alles zien."},
}

// Scripts returns the texts to read aloud, English first.
func Scripts() []core.ReadingScript { return slices.Clone(scripts) }
