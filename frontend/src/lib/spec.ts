import { capital } from './format'
import type { Choice, Control, Fit, Model, Pronunciation, Spec, SpecFile, Variant, Voice } from './types'

const allows = (filter: string[], value: string) => filter.length === 0 || filter.includes(value)

/** Whether a voice or a variant can be used for a language. */
export const speaks = (v: Voice | Variant, language: string) => allows(v.languages, language)

export const findVoice = (s: Spec, id: string) => s.voices.find((v) => v.id === id)

const names = new Intl.DisplayNames(['en'], { type: 'language' })

/** The model's name for a language, or the general English one when the model lacks it. */
export function languageName(s: Spec, code: string): string {
  const own = s.languages.find((l) => l.code === code)?.name
  if (own) return own
  try {
    return names.of(code) ?? code
  } catch {
    return code // not a valid language code
  }
}

/** "en-US" and "en" share a base language. */
export const baseLanguage = (code: string) => code.split('-')[0].toLowerCase()

/** The entry for a word in the first of the languages that has one. Other languages keep their own. */
export function findPronunciation(list: Pronunciation[], word: string, languages: string[]): Pronunciation | undefined {
  const same = list.filter((p) => p.word.toLowerCase() === word.toLowerCase())
  return languages.map((l) => same.find((p) => p.language === l)).find(Boolean)
}

/** The model's own code for a language asked for in another model's terms. */
export function matchLanguage(s: Spec, wanted: string, remembered: string): string | undefined {
  const codes = s.languages.map((l) => l.code)
  if (codes.includes(wanted)) return wanted
  const sameBase = codes.filter((c) => baseLanguage(c) === baseLanguage(wanted))
  return [remembered, s.defaultLanguage].find((c) => sameBase.includes(c)) ?? sameBase[0]
}

export const personalUseOnly = (v: Voice) => v.nonCommercial || v.licenceUnsure

/** Whether every voice is a download of its own, rather than a part of the model or the app. */
export const filePerVoice = (s: Spec) => s.files.some((f) => f.voices.length > 0)

export interface NamedLicence {
  title: string
  name: string
  url: string | undefined
  warning: string // or ""
}

/** The licences of a download with the chosen voice. */
export function licencesOf(s: Spec, v: Voice | undefined): NamedLicence[] {
  const warning = (personal: boolean, unsure: boolean) => (personal ? 'Personal use only' : unsure ? 'Licence unclear' : '')
  const ofModel = { title: 'Licence', name: s.licence.name, url: s.licence.url, warning: warning(s.licence.nonCommercial, false) }
  if (!v) return [ofModel]
  const ofVoice = { ...ofModel, ...(v.licence && { name: v.licence, url: v.licenceUrl }), warning: warning(s.licence.nonCommercial || v.nonCommercial, v.licenceUnsure) }
  if (filePerVoice(s)) return [ofVoice]
  return v.licence || ofVoice.warning !== ofModel.warning ? [ofModel, { ...ofVoice, title: 'Voice licence' }] : [ofModel]
}

export interface VoiceWish {
  gender: string
  hideNonCommercial: boolean
  /** Whether a voice can be used without a download. */
  ready?: (v: Voice) => boolean
}

/** The nearest voice by language, then gender, then what needs no download, then the model's first choice. */
export function closestVoice(s: Spec, language: string, wish: VoiceWish): Voice | undefined {
  // Where every voice speaks every language, one can still be the best for a language.
  const first = s.languages.find((l) => l.code === language)?.voice
  const able = s.voices.filter((v) => speaks(v, language))
  const allowed = wish.hideNonCommercial ? able.filter((v) => !personalUseOnly(v)) : able
  const score = (v: Voice) =>
    (v.id === first ? 16 : 0) + (wish.gender && v.gender === wish.gender ? 8 : 0) + (wish.ready?.(v) ? 4 : 0) + (v.default ? 2 : 0) + (v.featured ? 1 : 0)
  return (allowed.length ? allowed : able).reduce<Voice | undefined>((best, v) => (best && score(best) >= score(v) ? best : v), undefined)
}

/** Some variants exist for some languages only. */
export function variantsFor(s: Spec, language: string): Variant[] {
  const able = s.variants.filter((v) => speaks(v, language))
  return able.length ? able : s.variants
}

export const findVariant = (s: Spec, id: string) => s.variants.find((v) => v.id === id)

/** Whether a variant makes a voice from a description, and has no ready-made ones. Same rule as core.ModelSpec.DesignsVoice. */
export const designsVoice = (s: Spec, variant: string) => s.capabilities.voiceDesign || !!findVariant(s, variant)?.voiceDesign

/** Whether the variants do different things, rather than the same with more or less quality. */
export const variantsDiffer = (s: Spec) => new Set(s.variants.map((v) => designsVoice(s, v.id))).size > 1

export function recommendedVariant(m: Model, language = m.spec.defaultLanguage): string {
  const variants = variantsFor(m.spec, language)
  return (variants.find((v) => v.id === m.bestVariant) ?? variants.find((v) => v.recommended) ?? variants[0])?.id ?? ''
}

/** Same rule as core.ModelSpec.Needed. */
export function neededFiles(s: Spec, c: Choice): SpecFile[] {
  return s.files.filter(
    (f) => allows(f.variants, c.variant) && allows(f.languages, c.language) && allows(f.voices, c.voice) && (c.cloning || !f.cloning),
  )
}

const total = (files: SpecFile[]) => files.reduce((sum, f) => sum + f.bytes, 0)

export function missingFiles(m: Model, c: Choice): SpecFile[] {
  return neededFiles(m.spec, c).filter((f) => !m.installed.includes(f.path))
}

/** What a download would still fetch of a file. Same rule as catalog.Remaining. */
const remaining = (m: Model, f: SpecFile) => f.bytes - (m.partial[f.path] ?? 0)

export const missingBytes = (m: Model, c: Choice) => missingFiles(m, c).reduce((sum, f) => sum + remaining(m, f), 0)
export const neededBytes = (m: Model, c: Choice) => total(neededFiles(m.spec, c))

/**
 * What deleting a voice frees: its files, apart from those that another installed voice needs.
 * 0 when there is no other one, because then the files of the model would go as well.
 */
export function voiceBytes(m: Model, voice: string): number {
  const { variants, languages, voices, files } = m.spec
  const ready = (v: Voice) =>
    variants.some((x) => languages.some((l) => speaks(x, l.code) && speaks(v, l.code) && !missingFiles(m, { variant: x.id, language: l.code, voice: v.id }).length))
  const others = voices.filter((v) => v.id !== voice && ready(v))
  if (!others.length) return 0
  return total(files.filter((f) => f.voices.includes(voice) && m.installed.includes(f.path) && !others.some((v) => f.voices.includes(v.id))))
}

/** Bytes still to download for each voice, for models that keep files per voice. */
export function voiceDownloads(m: Model, variant: string, language: string): Map<string, number> {
  const out = new Map<string, number>()
  const installed = new Set(m.installed)
  const voices = new Map(m.spec.voices.map((v) => [v.id, v]))
  for (const f of m.spec.files) {
    if (!allows(f.variants, variant)) continue
    for (const id of f.voices) {
      const v = voices.get(id)
      // Choosing a voice that does not speak the language changes the language.
      const spoken = !v || speaks(v, language) ? language : v.languages[0]
      if (allows(f.languages, spoken)) out.set(id, (out.get(id) ?? 0) + (installed.has(f.path) ? 0 : remaining(m, f)))
    }
  }
  return out
}

/** The name of a copied voice, marked when a ready-made one is called the same. Clips are named like this too. */
export function ownName(spec: Spec, name: string): string {
  const plain = (s: string) => s.normalize('NFC').toLowerCase()
  return spec.voices.some((v) => plain(v.name) === plain(name)) ? `${name} (my voice)` : name
}

/** Bytes still to download before a cloned voice can speak, apart from what every voice needs. */
export const cloningDownload = (m: Model, c: Choice) =>
  m.spec.files.filter((f) => f.cloning && allows(f.variants, c.variant) && allows(f.languages, c.language) && !m.installed.includes(f.path)).reduce((n, f) => n + remaining(m, f), 0)

/** A control's value before the person has touched it. Same rule as core.ModelSpec.Default. */
export function controlDefault(c: Control, voice?: Voice, variant?: Variant): number {
  return voice?.defaults[c.id] ?? variant?.defaults[c.id] ?? c.default
}

/** Brings a value carried over from elsewhere into the control's own range and steps. */
export function fitToControl(c: Control, value: number): number {
  if (!Number.isFinite(value)) return c.default
  if (c.type === 'toggle') return value ? 1 : 0
  if (c.type === 'select') return c.options.some((o) => o.value === value) ? value : c.default
  const inside = Math.min(c.max, Math.max(c.min, value))
  if (c.step <= 0) return inside
  const steps = Math.round((inside - c.min) / c.step)
  // toFixed removes binary noise such as 0.7000000000000001.
  return Math.min(c.max, Number((c.min + steps * c.step).toFixed(6)))
}

export const fitLabels: Record<string, string> = {
  good: 'Runs well',
  slow: 'May be slow',
  busy: 'Low memory',
  blocked: "Won't run",
}

export const fitOf = (m: Model, variant: string): Fit | undefined => m.fit[variant] ?? Object.values(m.fit)[0]

/** Whether a processor with these features runs a variant as fast as the published figure says. Same rule as core.Variant.Suits. */
const suits = (v: Variant, features: string[]) => v.needs.length === 0 || v.needs.some((f) => features.includes(f))

export interface Speed {
  rtf: number // 0 = unknown
  peakMemory: number // bytes
  measured: boolean
}

/** Speed and memory of a variant: measured on this computer if possible, else published. Some voices have their own published figures. */
export function speedOf(m: Model, v: Variant | undefined, features: string[], voice?: Voice): Speed | undefined {
  if (!v) return undefined
  // A voice with figures of its own is also measured on its own. Same rule as fit.Checker.Measured.
  const apart = voice?.rtf || voice?.peakMemoryMB
  const here = m.measured[apart ? `${v.id}/${voice.id}` : v.id]
  if (here) return { rtf: here.rtf, peakMemory: here.peakMemory, measured: true }
  return { rtf: suits(v, features) ? voice?.rtf || v.rtf : 0, peakMemory: (voice?.peakMemoryMB || v.peakMemoryMB) * 2 ** 20, measured: false }
}

const qualities: Record<string, string> = { low: 'Low', medium: 'Medium', high: 'High' }
/** A voice that takes this many times as long as the others of its model is called slow. */
const slowVoice = 3

/** Short facts for the list, for example "Female · High quality · Slow". */
export function voiceFacts(s: Spec, v: Voice, variant: string, withLanguage: boolean): string {
  const named = /\((low|medium|high)\)$/.test(v.name)
  const quality = v.quality && qualities[v.quality] ? `${qualities[v.quality]} quality` : (v.quality ?? '')
  const usual = findVariant(s, variant)?.rtf ?? 0
  return [
    withLanguage && v.languages.length ? languageName(s, v.languages[0]) : '',
    capital(v.gender),
    named ? '' : quality,
    usual > 0 && (v.rtf ?? 0) >= slowVoice * usual ? 'Slow' : '',
  ]
    .filter(Boolean)
    .join(' · ')
}

export interface VoiceFilter {
  search: string
  language: string // "" = all
  gender: string // "" = any
  hideNonCommercial: boolean
}

const plain = (s: string) =>
  s
    .normalize('NFD')
    .replace(/[\u0300-\u036f]/g, '')
    .toLowerCase()

/** Voices to list, featured ones first, otherwise in the order of the description file. */
export function filterVoices(s: Spec, f: VoiceFilter): Voice[] {
  const words = plain(f.search).split(/\s+/).filter(Boolean)
  const found = s.voices.filter((v) => {
    if (f.language && !speaks(v, f.language)) return false
    if (f.gender && v.gender !== f.gender) return false
    if (f.hideNonCommercial && personalUseOnly(v)) return false
    const text = plain([v.name, v.description, v.quality, ...v.languages.map((l) => languageName(s, l))].join(' '))
    return words.every((w) => text.includes(w))
  })
  return [...found.filter((v) => v.featured), ...found.filter((v) => !v.featured)]
}
