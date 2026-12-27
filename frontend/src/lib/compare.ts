import type { Clip, Outlook, Request, Section, Setup } from './types'

/** Same as core.MaxCompare. */
export const maxChoices = 4

/** One of the voices that stand side by side. */
export interface Entry {
  place: number // from 1
  setup: Setup
  // The names stay when the model or the voice is gone.
  modelName: string
  voiceName: string
  clip: string // id of the newest clip, or ""
}

/** The lowest number that is free, or 0. */
export function freePlace(entries: Entry[]): number {
  for (let place = 1; place <= maxChoices; place++) if (!entries.some((e) => e.place === place)) return place
  return 0
}

/** Whether a clip is complete and was made from this text in the same way. */
export function isMadeFrom(clip: Clip | undefined, r: Pick<Request, 'text' | 'tidy' | 'keepTags'>): boolean {
  if (!clip || clip.partial || clip.missing) return false
  const { text, tidy, keepTags } = clip.request
  return text === r.text && tidy === r.tidy && keepTags === r.keepTags
}

/** An earlier comparison, as it is found in the history. */
export interface Comparison {
  group: string
  clips: Clip[] // one for each place
}

/** All comparisons, newest first. Of clips that were made again only the newest counts. */
export function comparisons(clips: Clip[]): Comparison[] {
  const groups = new Map<string, Clip[]>()
  for (const c of [...clips].sort((a, b) => b.created - a.created)) {
    if (!c.group || !c.place) continue
    const known = groups.get(c.group) ?? []
    if (!known.some((k) => k.place === c.place)) groups.set(c.group, [...known, c])
  }
  return [...groups].map(([group, list]) => ({ group, clips: list.sort((a, b) => a.place! - b.place!) }))
}

const mayChange = 'Voice may change between parts' // same as in internal/text/check.go

const words = (s: string) => s.replace(/\s+/g, ' ').trim()

/**
 * What is worth knowing about each choice, by place. A note that all of them
 * share says nothing about the difference and is left out, except the warning
 * that a clip may be made for nothing.
 */
export function distinctNotes(looks: Record<number, Outlook>): Record<number, string[]> {
  const all = Object.values(looks)
  const everywhere = (note: string) => note !== mayChange && all.length > 1 && all.every((o) => o.notes.includes(note))
  return Object.fromEntries(Object.entries(looks).map(([place, o]) => [place, o.notes.filter((n) => !everywhere(n))]))
}

/** The places whose model is sent other words than the first one gets. */
export function otherTexts(looks: Record<number, Outlook>): number[] {
  const sent = Object.entries(looks).filter(([, o]) => o.sent)
  if (!sent.length) return []
  const first = words(sent[0][1].sent)
  return sent.filter(([, o]) => words(o.sent) !== first).map(([place]) => Number(place))
}

/** The same place in the text, in another clip. Models speak at their own pace, so seconds would not do. */
export function samePlace(from: Section[], to: Section[], position: number): number {
  const read = charactersAt(from, position)
  const all = lengthOf(from)
  // The two may split the text into different parts, with different spaces between them.
  return all > 0 ? secondsAt(to, (read / all) * lengthOf(to)) : 0
}

const size = (s: Section) => s.text.replace(/\s+/g, '').length
const lengthOf = (sections: Section[]) => sections.reduce((n, s) => n + size(s), 0)

function charactersAt(sections: Section[], position: number): number {
  let read = 0
  for (const s of sections) {
    if (position < s.start + s.seconds) return read + (s.seconds > 0 ? (Math.max(0, position - s.start) / s.seconds) * size(s) : 0)
    read += size(s)
  }
  return read
}

function secondsAt(sections: Section[], characters: number): number {
  for (const s of sections) {
    const n = size(s)
    if (characters < n) return s.start + (characters / n) * s.seconds
    characters -= n
  }
  const last = sections[sections.length - 1]
  return last ? last.start + last.seconds : 0
}

const maxCut = 20 // decibels. One very quiet clip must not make the others unhearable.

/** How much to turn a clip down so that it is as loud as the quietest one. */
export function gainFor(loudness: number | undefined, all: number[]): number {
  if (loudness === undefined || !all.length) return 1
  return 10 ** (Math.max(-maxCut, Math.min(...all) - loudness) / 20)
}

/** The place with the lowest value, when it is at most this share of the next one. */
export function lowest(values: Record<number, number>, share: number): number | undefined {
  const sorted = Object.entries(values).sort(([, a], [, b]) => a - b)
  if (sorted.length < 2 || sorted[0][1] > sorted[1][1] * share) return undefined
  return Number(sorted[0][0])
}

/** Reads the list back that was saved with the screen, ignoring anything of the wrong shape. */
export function restoreEntries(saved: unknown): Entry[] {
  if (!Array.isArray(saved)) return []
  const out: Entry[] = []
  for (const e of saved) {
    const s = e?.setup
    const whole =
      Number.isInteger(e?.place) && e.place >= 1 && e.place <= maxChoices && !out.some((o) => o.place === e.place) &&
      [e.modelName, e.voiceName, e.clip, s?.model, s?.variant, s?.language, s?.voice, s?.clone, s?.instruction].every((v) => typeof v === 'string') &&
      [s.speaker, s.seed].every((v) => typeof v === 'number') && Array.isArray(s.blend) && typeof s.settings === 'object' && s.settings !== null // prettier-ignore
    if (whole) out.push(e)
  }
  return out
}
