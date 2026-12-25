import { capital, sentenceList } from './format'
import {
  closestVoice,
  controlDefault,
  designsVoice,
  findVariant,
  findVoice,
  fitToControl,
  languageName,
  matchLanguage,
  missingBytes,
  personalUseOnly,
  recommendedVariant,
  speaks,
  variantsDiffer,
  variantsFor,
} from './spec'
import type { Choice, Control, Model, Request, Settings, Setup, Spec, Variant, Voice, VoiceMix } from './types'

/** What the app remembers for one model while others are in use. */
export interface Memory {
  variant: string // "" = the recommended one
  language: string
  voices: Record<string, string> // last voice for each language
  speakers: Record<string, number> // last speaker for each voice
  controls: Record<string, number> // only what the person changed
  blending: boolean
  blend: VoiceMix[]
  unblended: string // the cloned voice from before the blend, which comes back after it
  instruction: string // how to speak
  description: string // of the voice, for a version that makes one
  seed: number | null // null = a new one every time
}

/** What is in the text box and the file name box. Apart from the session, because it changes with every key. */
export interface Draft {
  text: string
  filename: string
}

/** Everything the person has chosen. Language, speed and the cloned voice belong to all models. */
export interface Session {
  model: string
  language: string
  speed: number | null // null = the model's own default
  gender: string // of the last chosen voice, to find a similar one elsewhere
  clone: string // id of a cloned voice, "" = a ready-made one
  memories: Record<string, Memory>
}

export const newMemory = (): Memory => ({
  variant: '',
  language: '',
  voices: {},
  speakers: {},
  controls: {},
  blending: false,
  blend: [],
  unblended: '',
  instruction: '',
  description: '',
  seed: null,
})

export const newSession = (): Session => ({
  model: '',
  language: 'en-US',
  speed: null,
  gender: '',
  clone: '',
  memories: {},
})

export const memoryOf = (s: Session, model: string): Memory => s.memories[model] ?? newMemory()

const withMemory = (s: Session, model: string, change: Partial<Memory>): Session => ({
  ...s,
  memories: { ...s.memories, [model]: { ...memoryOf(s, model), ...change } },
})

/** The cloned voice that speaks with this model, or "". */
export const cloneOf = (s: Session, spec: Spec) => (spec.capabilities.cloning ? s.clone : '')

/** The choices in force for one model, always valid for its spec. */
export interface Selection {
  choice: Choice
  clone: string // id of the cloned voice in use, or ""
  voice?: Voice // the ready-made voice in use
  speaker: number
  settings: Record<string, number>
}

export function select(s: Session, m: Model, hideNonCommercial: boolean): Selection {
  const { spec } = m
  const mem = memoryOf(s, spec.id)
  const language = matchLanguage(spec, s.language, mem.language) ?? spec.defaultLanguage
  const variant = variantsFor(spec, language).some((v) => v.id === mem.variant) ? mem.variant : recommendedVariant(m, language)
  const clone = cloneOf(s, spec)
  const voice = clone || designsVoice(spec, variant) ? undefined : presetVoice(s, m, variant, language, hideNonCommercial)
  const speakers = voice?.speakers ?? []
  const wanted = voice ? mem.speakers[voice.id] : undefined
  return {
    choice: { variant, language, voice: voice?.id ?? '', cloning: clone !== '' },
    clone,
    voice,
    speaker: speakers.some((x) => x.id === wanted) ? wanted! : (speakers[0]?.id ?? 0),
    settings: Object.fromEntries(spec.controls.map((c) => [c.id, controlSetting(s, mem, c, voice, findVariant(spec, variant))])),
  }
}

/** The last voice used for the language, or the closest one. */
function presetVoice(s: Session, m: Model, variant: string, language: string, hideNonCommercial: boolean): Voice | undefined {
  const { spec } = m
  const remembered = findVoice(spec, memoryOf(s, spec.id).voices[language] ?? '')
  const usable = remembered && speaks(remembered, language) && !(hideNonCommercial && personalUseOnly(remembered))
  if (usable) return remembered
  const ready = (v: Voice) => missingBytes(m, { variant, language, voice: v.id }) === 0
  return closestVoice(spec, language, { gender: s.gender, hideNonCommercial, ready })
}

function controlSetting(s: Session, mem: Memory, c: Control, voice?: Voice, variant?: Variant): number {
  const chosen = c.shared === 'speed' ? s.speed : mem.controls[c.id]
  // A default may lie between two steps and is passed on exactly.
  return chosen === undefined || chosen === null ? controlDefault(c, voice, variant) : fitToControl(c, chosen)
}

/** Writes down the voice in use, so that a later download or filter cannot change it silently. */
export function settle(s: Session, m: Model, hideNonCommercial: boolean): Session {
  const { choice, voice } = select(s, m, hideNonCommercial)
  const mem = memoryOf(s, m.spec.id)
  return withMemory({ ...s, model: m.spec.id, gender: voice?.gender || s.gender }, m.spec.id, {
    language: choice.language,
    voices: voice ? { ...mem.voices, [choice.language]: voice.id } : mem.voices,
    blend: voice && mem.blending && mem.blend.length === 1 ? [{ ...mem.blend[0], voice: voice.id }] : mem.blend,
  })
}

export function pickLanguage(s: Session, m: Model, language: string, hideNonCommercial: boolean): Session {
  return settle({ ...s, language }, m, hideNonCommercial)
}

/** Choosing a voice that does not speak the current language changes the language too. */
export function pickVoice(s: Session, m: Model, voice: Voice, hideNonCommercial: boolean): Session {
  const { language } = select(s, m, hideNonCommercial).choice
  const next = speaks(voice, language) ? language : voice.languages[0]
  const mem = memoryOf(s, m.spec.id)
  return withMemory(
    { ...s, language: next === language ? s.language : next, gender: voice.gender || s.gender, clone: '' },
    m.spec.id,
    { language: next, voices: { ...mem.voices, [next]: voice.id } },
  )
}

/** The ready-made voice stays remembered. */
export function pickClone(s: Session, m: Model, clone: string): Session {
  return withMemory({ ...s, clone }, m.spec.id, { blending: false, unblended: '' })
}

/**
 * Changes the voices of the blend. One voice alone becomes the chosen voice, so
 * that the voice on the screen is always the one that speaks. Without any, the
 * blend is off.
 */
export function setBlend(s: Session, m: Model, blend: VoiceMix[], hideNonCommercial: boolean): Session {
  if (!blend.length) return withMemory(stopBlend(s, m), m.spec.id, { blend })
  const next = withMemory(s, m.spec.id, { blending: true, blend })
  const only = blend.length === 1 ? findVoice(m.spec, blend[0].voice) : undefined
  return only ? pickVoice(next, m, only, hideNonCommercial) : next
}

/** Brings the cloned voice from before the blend back. */
function stopBlend(s: Session, m: Model): Session {
  const { unblended } = memoryOf(s, m.spec.id)
  return withMemory({ ...s, clone: unblended || s.clone }, m.spec.id, { blending: false, unblended: '' })
}

/** Starts with the chosen voice, or with the blend that was used before. */
export function switchBlend(s: Session, m: Model, on: boolean, hideNonCommercial: boolean): Session {
  if (!on) return stopBlend(s, m)
  const { blend } = memoryOf(s, m.spec.id)
  const next = withMemory({ ...s, clone: '' }, m.spec.id, { blending: true, unblended: s.clone })
  if (blend.length > 1) return next
  const { voice } = select(next, m, hideNonCommercial).choice
  return voice ? setBlend(next, m, [{ voice, weight: 0.5 }], hideNonCommercial) : s
}

export function setControl(s: Session, model: string, c: Control, value: number): Session {
  if (c.shared === 'speed') return { ...s, speed: value }
  return withMemory(s, model, { controls: { ...memoryOf(s, model).controls, [c.id]: value } })
}

/** Back to the default, which may differ between voices. */
export function resetControl(s: Session, model: string, c: Control): Session {
  if (c.shared === 'speed') return { ...s, speed: null }
  const { [c.id]: _, ...controls } = memoryOf(s, model).controls
  return withMemory(s, model, { controls })
}

export const setMemory = withMemory

/** Back to the model's defaults. The voice, language and text stay, and so does a version that does something else. */
export function resetControls(s: Session, spec: Spec): Session {
  const variant = variantsDiffer(spec) ? memoryOf(s, spec.id).variant : ''
  const next = withMemory(s, spec.id, { controls: {}, seed: null, variant })
  return spec.controls.some((c) => c.shared === 'speed') ? { ...next, speed: null } : next
}

export function isChanged(s: Session, spec: Spec): boolean {
  const mem = memoryOf(s, spec.id)
  const speed = s.speed !== null && spec.controls.some((c) => c.shared === 'speed')
  const variant = mem.variant !== '' && !variantsDiffer(spec)
  return speed || mem.seed !== null || variant || Object.keys(mem.controls).length > 0
}

/** True when voices are picked for a blend, even if there is only one so far. */
export const isMixing = (spec: Spec, mem: Memory) => spec.capabilities.blend && mem.blending && mem.blend.length > 0

/** True when the blend is on and has something to mix. */
export const isBlending = (spec: Spec, mem: Memory) => spec.capabilities.blend && mem.blending && mem.blend.length > 1

/** Blend weights as fractions that add up to 1. */
export function shares(blend: VoiceMix[]): VoiceMix[] {
  const sum = blend.reduce((n, v) => n + v.weight, 0)
  return blend.map((v) => ({ voice: v.voice, weight: sum > 0 ? v.weight / sum : 1 / blend.length }))
}

/**
 * Short sentences about what the person had set that the new model cannot use.
 * Nothing is lost: it all comes back with a model that can.
 */
export function switchNotes(s: Session, from: Spec, to: Spec, cloneName = ''): string[] {
  const notes: string[] = []
  const mem = memoryOf(s, from.id)
  const kept: string[] = []
  if (cloneOf(s, from) && !to.capabilities.cloning) kept.push(`your voice ${cloneName}`.trim())
  if (designsVoice(from, mem.variant)) {
    if (mem.description.trim() && !to.variants.some((v) => designsVoice(to, v.id))) kept.push('voice description')
  } else if (mem.instruction.trim() && from.capabilities.instructions && !to.capabilities.instructions) kept.push('instructions')
  if (isBlending(from, mem) && !to.capabilities.blend) kept.push('voice blend')
  const controls = from.controls.filter((c) => (c.shared === 'speed' ? s.speed !== null : mem.controls[c.id] !== undefined))
  for (const c of controls) if (!to.controls.some((t) => t.id === c.id || (c.shared && t.shared === c.shared))) kept.push(c.label.toLowerCase())
  if (mem.seed !== null && from.capabilities.seed && !to.capabilities.seed) kept.push('seed')
  if (kept.length) notes.push(keptNote(kept, to.name))

  if (matchLanguage(to, s.language, '') === undefined) {
    const wanted = languageName(from, s.language)
    notes.push(`${wanted}: not available in ${to.name}, so ${languageName(to, to.defaultLanguage)} is used.`)
  }
  return notes
}

function keptNote(kept: string[], user: string): string {
  const it = kept.length > 1 || kept[0] === 'instructions' ? 'them' : 'it'
  return `${capital(sentenceList(kept))}: kept, but ${user} does not use ${it}.`
}

/** The same as switchNotes for two versions of a model. A style is not a voice, so neither takes over the words of the other. */
export function variantNotes(s: Session, spec: Spec, from: string, to: string): string[] {
  const designs = designsVoice(spec, to)
  if (designsVoice(spec, from) === designs) return []
  const { instruction, description } = memoryOf(s, spec.id)
  const label = findVariant(spec, to)?.label ?? to
  if (designs) return instruction.trim() ? [keptNote(['instructions'], label)] : []
  return description.trim() ? [keptNote(['voice description'], label)] : []
}

/** Names the voice or voices that will speak. */
export function speakerNames(s: Session, m: Model, hideNonCommercial: boolean): string {
  const mem = memoryOf(s, m.spec.id)
  if (!isBlending(m.spec, mem)) {
    const { voice, choice } = select(s, m, hideNonCommercial)
    return voice?.name ?? (designsVoice(m.spec, choice.variant) ? 'Described voice' : '')
  }
  return sentenceList(mem.blend.map((v) => findVoice(m.spec, v.voice)?.name ?? v.voice))
}

/** The voices of a blend that were made for other languages than the one they are to speak. */
export function foreignVoices(spec: Spec, mem: Memory, language: string): Voice[] {
  if (!isBlending(spec, mem)) return []
  return mem.blend.map((v) => findVoice(spec, v.voice)).filter((v) => v !== undefined && !speaks(v, language)) as Voice[]
}

/** The words that go with the text: how to speak, or what the voice is like. */
function wordsFor(spec: Spec, variant: string, mem: Memory): string {
  if (designsVoice(spec, variant)) return mem.description.trim()
  return spec.capabilities.instructions ? mem.instruction.trim() : ''
}

export function buildRequest(s: Session, draft: Draft, m: Model, settings: Settings): Request {
  const { spec } = m
  const mem = memoryOf(s, spec.id)
  const { choice, clone, speaker, settings: controls } = select(s, m, settings.hideNonCommercial)
  const can = spec.capabilities
  return {
    model: spec.id,
    variant: choice.variant,
    language: choice.language,
    voice: choice.voice,
    speaker,
    blend: !clone && isBlending(spec, mem) ? shares(mem.blend) : [],
    clone,
    text: draft.text,
    instruction: wordsFor(spec, choice.variant, mem),
    settings: controls,
    seed: can.seed && mem.seed !== null ? mem.seed : -1,
    tidy: settings.tidy,
    keepTags: settings.keepTags,
    filename: draft.filename.trim(),
    format: settings.format,
    autoplay: settings.autoplay,
  }
}

/** Loads the settings a clip was made with, or those of a preset. */
export function reuse(s: Session, r: Setup, spec: Spec): Session {
  const speed = spec.controls.find((c) => c.shared === 'speed')
  const mem = memoryOf(s, spec.id)
  const voice = findVoice(spec, r.voice)
  const variant = findVariant(spec, r.variant)
  const designs = designsVoice(spec, r.variant)
  const changed = (c: Control) => {
    const value = r.settings[c.id]
    return value === undefined || value === controlDefault(c, voice, variant) ? null : value
  }
  const blend = r.blend.filter((v) => findVoice(spec, v.voice))
  const controls: Record<string, number> = {}
  for (const c of spec.controls) {
    const value = changed(c)
    if (c !== speed && value !== null) controls[c.id] = value
  }
  const next: Session = {
    ...s,
    model: spec.id,
    language: r.language || s.language,
    speed: speed ? changed(speed) : s.speed,
    gender: voice?.gender || s.gender,
    clone: spec.capabilities.cloning ? r.clone : s.clone,
  }
  return withMemory(next, spec.id, {
    variant: r.variant,
    language: r.language,
    voices: voice ? { ...mem.voices, [r.language]: voice.id } : mem.voices,
    speakers: voice ? { ...mem.speakers, [voice.id]: r.speaker } : mem.speakers,
    controls,
    blending: blend.length > 1,
    blend: blend.length > 1 ? blend : mem.blend,
    unblended: '',
    instruction: !designs && spec.capabilities.instructions ? r.instruction : mem.instruction,
    description: designs ? r.instruction : mem.description,
    seed: r.seed >= 0 ? r.seed : null,
  })
}

/** Reads a saved session back, ignoring anything of the wrong shape. */
export function restoreSession(saved: unknown): Session {
  const out = newSession()
  if (!isObject(saved)) return out
  copySame(out, saved)
  if (typeof saved.speed === 'number') out.speed = saved.speed
  out.memories = {}
  if (!isObject(saved.memories)) return out
  for (const [id, m] of Object.entries(saved.memories)) {
    if (!isObject(m)) continue
    const mem = newMemory()
    copySame(mem, m)
    if (typeof m.seed === 'number') mem.seed = m.seed
    if (Array.isArray(m.blend)) mem.blend = m.blend.filter((v) => typeof v?.voice === 'string' && typeof v?.weight === 'number')
    out.memories[id] = mem
  }
  return out
}

export function restoreDraft(saved: unknown): Draft {
  const out: Draft = { text: '', filename: '' }
  if (isObject(saved)) copySame(out, saved)
  return out
}

const isObject = (v: unknown): v is Record<string, unknown> => typeof v === 'object' && v !== null && !Array.isArray(v)

function copySame<T extends object>(to: T, from: Record<string, unknown>) {
  for (const key of Object.keys(to) as (keyof T & string)[]) {
    const value = from[key]
    const same = isObject(to[key]) ? isObject(value) : typeof value === typeof to[key] && !Array.isArray(value) && value !== null
    if (same && to[key] !== null) to[key] = value as T[typeof key]
  }
}
