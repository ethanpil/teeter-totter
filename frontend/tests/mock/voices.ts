import type { ClonedVoice, ReadingScript, Take, TakeCheck } from '$go/core/models.js'

export const scripts: ReadingScript[] = [
  {
    language: 'en', name: 'English', seconds: 25,
    text: "Every morning I walk down to the harbor with a hot coffee and watch the fishing boats come in. The air is usually cool, and the gulls make quite a noise. Do I ever get tired of it? Not really. There's something joyful about a small, ordinary routine, and I think you'd enjoy it too. Come along next week, and I'll show you.",
  },
  {
    language: 'fr', name: 'French', seconds: 25,
    text: "Chaque matin, je descends à pied jusqu'au port, un café bien chaud à la main, et je regarde rentrer les bateaux de pêche. L'air est souvent frais, et les mouettes font un sacré vacarme. Est-ce que je m'en lasse ? Pas vraiment. Il y a quelque chose de joyeux dans une petite habitude toute simple, et je crois que ça te plairait aussi. Viens donc la semaine prochaine, je te montrerai mon coin préféré.",
  },
  {
    language: 'de', name: 'German', seconds: 25,
    text: 'Jeden Morgen gehe ich mit einem heißen Kaffee zum Hafen hinunter und schaue zu, wie die Fischerboote zurückkommen. Die Luft ist meistens kühl, und die Möwen machen einen ganz schönen Lärm. Wird mir das nie langweilig? Eigentlich nicht. So eine kleine, alltägliche Gewohnheit hat etwas Fröhliches, und ich glaube, dir würde sie auch gefallen. Komm doch nächste Woche mit, dann zeige ich dir alles.',
  },
] // prettier-ignore

const short: TakeCheck = { kind: 'short', severity: 'error', message: 'This recording has only 2 seconds of speech, which is too little to copy a voice. Record again and read the whole text.' }
const noise: TakeCheck = { kind: 'noise', severity: 'warning', message: 'There is noise in the background, and the copy will have it too. Switch off fans and music, close the window, move closer to the microphone, and record again.' }
const cutStart: TakeCheck = { kind: 'cut', severity: 'warning', message: 'The recording begins in the middle of a sound. Record again, and wait a second before you begin to speak.' }
const cut: TakeCheck = { kind: 'cut', severity: 'warning', message: 'The recording ends in the middle of a sound, and the copy may stumble because of it. Record again, and wait a second before you stop.' }
const long: TakeCheck = { kind: 'long', severity: 'info', message: 'The models use no more than the first 30 seconds of speech, and some only 15. The rest is kept, but it changes nothing.' }

let made = 0

/** Every other recording has something to improve. */
export function takeOf(source: string, seconds: number, language: string): Take {
  const id = `take-${++made}`
  const findings = seconds < 3 ? [short] : seconds > 40 ? [long] : made % 2 ? [noise, cutStart, cut] : null
  return {
    id, source, language, created: Date.now(), seconds, url: `/media/${Math.max(1, seconds).toFixed(2)}-${id}.wav`, findings, usable: seconds >= 3,
    peaks: Array.from({ length: 400 }, (_, i) => Math.abs(Math.sin(i * 0.7 + made)) * Math.max(0.05, Math.sin(i * 0.04 + 0.5)) ** 0.4),
  } // prettier-ignore
}

export function sampleVoices(): ClonedVoice[] {
  const day = 86_400_000
  const voice = (id: string, name: string, language: string, days: number, missing = false): ClonedVoice => ({
    id, name, language, created: Date.now() - days * day, seconds: 24.2, url: `/media/24.2-${id}.wav`, level: true, agreed: Date.now() - days * day, missing,
  }) // prettier-ignore
  return [voice('hanna', 'Hanna', 'en', 0.01), voice('papa', 'Papa, telling a story', 'de', 9), voice('old', 'Old recording', 'en', 40, true)]
}
