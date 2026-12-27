import { controlValue, sentenceList } from './format'
import { baseLanguage, controlDefault, findVariant, findVoice, languageName, variantsDiffer } from './spec'
import type { Request, Settings, Setup, Spec } from './types'

/** Who speaks and how, without the text and the switches of the app. */
export function setupOf(r: Setup): Setup {
  const { model, variant, language, voice, speaker, blend, clone, instruction, settings, seed } = r
  return { model, variant, language, voice, speaker, blend, clone, instruction, settings, seed }
}

/** What to send to have a text spoken. The file gets an automatic name and is not played while it is made. */
export function requestFor(s: Setup, text: string, app: Pick<Settings, 'tidy' | 'keepTags' | 'format'>): Request {
  return { ...s, text, tidy: app.tidy, keepTags: app.keepTags, format: app.format, filename: '', autoplay: false }
}

/** Whether two setups sound the same. A seed below 0 means a new one every time. */
export function sameSetup(a: Setup, b: Setup): boolean {
  return JSON.stringify(ordered(a)) === JSON.stringify(ordered(b))
}

function ordered(s: Setup) {
  // The voice of a blend, or behind a copied voice, is only remembered.
  const voice = s.clone || s.blend.length ? '' : s.voice
  const round = (n: number) => Number(n.toFixed(6))
  return [
    s.model, s.variant, s.language, voice, voice && s.speaker, s.clone, s.instruction.trim(), Math.max(-1, s.seed),
    s.blend.map((v) => [v.voice, round(v.weight)]).sort(),
    Object.entries(s.settings).map(([id, value]) => [id, round(value)]).sort(),
  ] // prettier-ignore
}

/** What a setup changes from the model's own defaults, for example "Speed 1.20". */
export function changesOf(s: Setup, spec: Spec): string[] {
  const voice = findVoice(spec, s.voice)
  const out: string[] = []
  const variant = findVariant(spec, s.variant)
  // The name of the voice tells already whether it is a ready-made one.
  if (variant && spec.variants.length > 1 && !variantsDiffer(spec)) out.push(`${variant.label} size`)
  for (const c of spec.controls) {
    const value = s.settings[c.id]
    if (value === undefined || Math.abs(value - controlDefault(c, voice, variant)) < 1e-6) continue
    const shown = c.type === 'range' ? controlValue(c, value) : c.type === 'toggle' ? (value ? 'on' : 'off') : c.options.find((o) => o.value === value)?.label
    out.push(`${c.label} ${shown ?? value}`)
  }
  if (s.seed >= 0) out.push(`Seed ${s.seed}`)
  return out
}

/** Says what of a setup the model no longer has, so that something else was chosen. */
export function lostNotes(wanted: Setup, now: Setup, spec: Spec): string[] {
  const notes: string[] = []
  if (wanted.variant && wanted.variant !== now.variant) {
    const label = findVariant(spec, now.variant)?.label ?? now.variant
    notes.push(`The saved ${variantsDiffer(spec) ? 'voice type' : 'model size'} isn't available. Using ${label}.`)
  }
  if (wanted.language && baseLanguage(wanted.language) !== baseLanguage(now.language)) {
    notes.push(`${languageName(spec, wanted.language)} isn't available. Using ${languageName(spec, now.language)}.`)
  }
  const lost = wanted.blend.filter((v) => !findVoice(spec, v.voice)).map((v) => v.voice)
  if (lost.length) {
    const blended = wanted.blend.length - lost.length > 1
    const instead = blended ? 'Blend changed.' : `Using ${findVoice(spec, now.voice)?.name ?? now.voice}.`
    notes.push(`${sentenceList(lost)} ${lost.length > 1 ? "aren't" : "isn't"} available. ${instead}`)
  }
  return notes
}
