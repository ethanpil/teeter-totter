import type { Control, Model, Settings, Spec, SpecFile, Voice } from '../../src/lib/types'

export const speed = (min = 0.5, max = 2): Control => ({
  id: 'speed', label: 'Speed', help: '', type: 'range', min, max, step: 0.05, default: 1, options: [], advanced: false, shared: 'speed',
}) // prettier-ignore

export const slider = (id: string, label: string, def = 0.5, step = 0.1): Control => ({
  id, label, help: '', type: 'range', min: 0, max: 1, step, default: def, options: [], advanced: false,
}) // prettier-ignore

export const voice = (id: string, gender: string, languages: string[], more: Partial<Voice> = {}): Voice => ({
  id, name: id, gender, languages, nonCommercial: false, licenceUnsure: false, default: false, featured: false,
  speakers: [], defaults: {}, options: {}, ...more,
}) // prettier-ignore

export const file = (path: string, bytes: number, more: Partial<SpecFile> = {}): SpecFile => ({
  path, bytes, sha256: '', urls: [], variants: [], languages: [], voices: [], ...more,
}) // prettier-ignore

export function model(id: string, spec: Partial<Spec>, status: Partial<Model> = {}): Model {
  return {
    spec: {
      id, name: id, engine: id, order: 0, tagline: '', description: '', homepage: '',
      licence: { name: 'MIT', url: '', nonCommercial: false, summary: [] }, sampleRate: 24000, preferMirror: false,
      languages: [{ code: 'en-US', name: 'English (US)' }], defaultLanguage: 'en-US',
      capabilities: { cloning: false, instructions: false, voiceDesign: false, phonemes: false, blend: false, seed: false, fixed: false, streaming: false },
      controls: [], tags: [], tips: [], voices: [], sources: {}, files: [], options: {}, custom: false,
      variants: [{ id: 'full', label: 'Full', help: '', peakMemoryMB: 100, rtf: 0.5, recommended: true, languages: [], needs: [], defaults: {} }],
      chunk: { target: 300, max: 400, gap: 0.2 },
      ...spec,
    },
    fit: {}, measured: {}, bestVariant: '', installed: [], partial: {}, diskBytes: 0, bundled: false, termsAccepted: false, loaded: false, problem: '',
    tagNames: [],
    ...status,
  } // prettier-ignore
}

const can = model('x', {}).spec.capabilities

/** American and British voices, like Kokoro. */
export const kokoro = model('kokoro', {
  name: 'Kokoro',
  languages: [{ code: 'en-US', name: 'English (US)' }, { code: 'en-GB', name: 'English (UK)' }, { code: 'fr', name: 'French' }],
  capabilities: { ...can, blend: true, phonemes: true },
  controls: [speed()],
  voices: [
    voice('heart', 'female', ['en-US'], { default: true }),
    voice('michael', 'male', ['en-US']),
    voice('emma', 'female', ['en-GB'], { default: true }),
    voice('george', 'male', ['en-GB']),
    voice('siwis', 'female', ['fr']),
  ],
}) // prettier-ignore

/** Every voice speaks every language, with tags and a seed, like Supertonic. */
export const supertonic = model('supertonic', {
  name: 'Supertonic',
  languages: [{ code: 'en', name: 'English' }, { code: 'de', name: 'German' }],
  defaultLanguage: 'en',
  capabilities: { ...can, seed: true },
  controls: [speed(0.7, 1.5), { ...slider('steps', 'Steps', 8, 1), min: 5, max: 12 }],
  tags: [{ id: 'laugh', text: '<laugh>', label: 'Laugh', tip: '', tested: true }],
  voices: [voice('F1', 'female', [], { default: true }), voice('M1', 'male', [])],
}, { tagNames: ['laugh', 'laughs'] }) // prettier-ignore

/** Follows instructions and has no speed control, like Qwen. */
export const qwen = model('qwen', {
  name: 'Qwen',
  languages: [{ code: 'en', name: 'English' }],
  defaultLanguage: 'en',
  capabilities: { ...can, instructions: true },
  controls: [slider('temperature', 'Temperature')],
  voices: [voice('ryan', 'male', [], { default: true })],
})

export const settings: Settings = {
  theme: 'auto', modelsDir: '', historyDir: '', format: 'mp3', mp3Bitrate: 128, tidy: true, keepTags: false, autoplay: false, threads: 0,
  checkUpdates: false, hideNonCommercial: false, keepSections: true, keepSilence: false, noGaps: false, pronunciations: [], acceptedTerms: [], firstRunDone: true, debugTab: false,
} // prettier-ignore
