import { controlValue, sentenceList } from './format'
import { baseLanguage, controlDefault, findVariant, findVoice, languageName } from './spec'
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
  if (variant && spec.variants.length > 1) out.push(variant.label)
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
    notes.push(`The version “${wanted.variant}” of ${spec.name} is no longer available, so “${label}” was chosen.`)
  }
  if (wanted.language && baseLanguage(wanted.language) !== baseLanguage(now.language)) {
    notes.push(`${spec.name} no longer speaks ${languageName(spec, wanted.language)}, so ${languageName(spec, now.language)} was chosen.`)
  }
  const lost = wanted.blend.filter((v) => !findVoice(spec, v.voice)).map((v) => v.voice)
  if (lost.length) {
    const left = wanted.blend.length - lost.length
    const instead = left > 1 ? `the blend goes on without ${lost.length > 1 ? 'them' : 'it'}` : `${findVoice(spec, now.voice)?.name ?? now.voice} was chosen`
    notes.push(`${sentenceList(lost)}: no longer available, so ${instead}.`)
  }
  return notes
}
