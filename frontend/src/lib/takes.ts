import type { Take } from './types'

/** More than this is hard to compare. */
export const maxTakes = 3

/** Sound files the app can read. */
export const isSoundFile = (path: string) => /\.(wav|mp3)$/i.test(path)

const weights: Record<string, number> = { error: 100, warning: 10, info: 1 }

/** The usable take with the mildest findings, the newest of equal ones. */
export function bestTake(takes: Take[]): Take | undefined {
  const faults = (t: Take) => t.findings.reduce((n, f) => n + (weights[f.severity] ?? 0), 0)
  return takes.filter((t) => t.usable).reduce<Take | undefined>((best, t) => (best && faults(best) < faults(t) ? best : t), undefined)
}

/** Nobody pauses for so many seconds while reading aloud. */
const tooQuietFor = 5

/** True when the microphone delivers nothing, as one that is muted or the wrong one does. */
export const hearsNothing = (silence: number) => silence >= tooQuietFor

/** What to do next, judged by the seconds recorded so far and the silence at their end. */
export function recordingAdvice(seconds: number, silence = 0): string {
  if (hearsNothing(silence)) return 'No sound arrives. Is the right microphone chosen, and is it switched on?'
  if (seconds < 10) return 'Read the text aloud. The copy needs at least 10 seconds.'
  if (seconds < 35) return 'Long enough. Finish the text if you can, more helps.'
  return 'More than enough. Stop after this sentence.'
}

/** The longest name a voice can have, in characters. */
export const maxName = 60

/** A name for a voice from the name of its file, cut between two words if possible. */
export function suggestName(file: string): string {
  const name = file.replace(/\.[^.]+$/, '').normalize('NFC').trim()
  const letters = [...name]
  if (letters.length <= maxName) return name
  const cut = letters.slice(0, maxName).join('')
  const words = letters[maxName] === ' ' ? cut : cut.replace(/\s+\S*$/, '')
  return words.trim()
}

/** What was filled in on the page "Name and save". It outlives the page. */
export interface VoiceForm {
  name?: string // undefined = the suggested one
  words?: string // for the preview, undefined = the usual ones
  level: boolean
  /** These two belong to a take: another one may be of another person. */
  languages: Record<string, string>
  agreed: Record<string, boolean>
}
export const newVoiceForm = (): VoiceForm => ({ level: true, languages: {}, agreed: {} })

const trials: Record<string, string> = {
  en: 'Hello. This is a short test, so that you can hear how I sound. Did you expect that?',
  fr: 'Bonjour. Voici un petit essai pour entendre ma voix. Vous vous attendiez à cela ?',
  de: 'Hallo. Das ist ein kurzer Test, damit du hörst, wie ich klinge. Hast du das erwartet?',
  es: 'Hola. Esta es una prueba breve para que oigas cómo sueno. ¿Te lo esperabas?',
  it: 'Ciao. Questa è una breve prova per sentire come suono. Te lo aspettavi?',
  pt: 'Olá. Este é um pequeno teste para ouvir como eu falo. Você esperava por isso?',
  nl: 'Hallo. Dit is een korte test, zodat je hoort hoe ik klink. Had je dit verwacht?',
}

/** A few words for trying a voice, in the language of the model if possible. */
export const trialText = (language: string) => trials[language.split('-')[0].toLowerCase()] ?? trials.en
