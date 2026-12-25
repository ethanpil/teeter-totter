import type { Control, ModelSpec, Voice } from '$go/core/models.js'

// Descriptions for the mock. Real ones from /catalog are used when they exist;
// these fill in for models that are not there yet, so that every control the
// description format allows can be tried.

const speed = (min: number, max: number): Control => ({
  id: 'speed', label: 'Speed', help: '1 is the normal pace.', type: 'range',
  min, max, step: 0.05, default: 1, unit: 'x', advanced: false, shared: 'speed',
}) // prettier-ignore

const range = (id: string, label: string, min: number, max: number, step: number, def: number, advanced = false): Control => ({
  id, label, help: `Changes the ${label.toLowerCase()}.`, type: 'range', min, max, step, default: def, advanced,
}) // prettier-ignore

const voice = (id: string, name: string, gender: string, languages: string[], more: Partial<Voice> = {}): Voice => ({
  id, name, gender, languages, nonCommercial: false, licenceUnsure: false, default: false, featured: false, ...more,
}) // prettier-ignore

const none = { cloning: false, instructions: false, voiceDesign: false, phonemes: false, blend: false, seed: false, fixed: false, streaming: false }

const hash = '0'.repeat(64)

const common = {
  homepage: 'https://example.com',
  sampleRate: 24000,
  preferMirror: false,
  tags: [],
  sources: {},
  chunk: { target: 300, max: 400, gap: 0.2 },
  custom: false,
}

const qwen: ModelSpec = {
  ...common,
  id: 'qwen-custom', name: 'Qwen3-TTS', engine: 'qwen', order: 80,
  tagline: 'Follows written instructions', description: 'Nine voices that follow instructions such as "whisper" or "sound excited".',
  licence: { name: 'Apache 2.0', url: 'https://example.com/apache', nonCommercial: false },
  languages: [['en', 'English'], ['zh', 'Chinese'], ['de', 'German'], ['fr', 'French'], ['ja', 'Japanese']].map(([code, name]) => ({ code, name })),
  defaultLanguage: 'en',
  capabilities: { ...none, instructions: true, seed: true },
  controls: [range('temperature', 'Temperature', 0.1, 1.5, 0.05, 0.9), range('top_k', 'Top K', 1, 100, 1, 50, true)],
  tips: ['Keep instructions short and concrete.'],
  variants: [{ id: 'small', label: 'Smaller', help: 'The only version.', peakMemoryMB: 6100, rtf: 2.4, recommended: true }],
  voices: [voice('vivian', 'Vivian', 'female', []), voice('ryan', 'Ryan', 'male', [], { default: true, featured: true })],
  files: [{ path: 'model.onnx', bytes: 2_900_000_000, sha256: hash }],
} // prettier-ignore

const phonon: ModelSpec = {
  ...common,
  id: 'phonon', name: 'Phonon 31M', engine: 'phonon', order: 60,
  tagline: 'Starts to speak at once', description: 'A small English model that starts very quickly.',
  licence: { name: 'MIT', url: 'https://example.com/mit', nonCommercial: false },
  languages: [{ code: 'en', name: 'English' }],
  defaultLanguage: 'en',
  capabilities: { ...none, seed: true },
  controls: [speed(0.9, 1.1)],
  tips: ['Good for short announcements.'],
  variants: [{ id: 'full', label: 'Full quality', help: 'The only version.', peakMemoryMB: 300, rtf: 0.3, recommended: true }],
  voices: [voice('nova', 'Nova', 'female', [], { default: true })],
  files: [{ path: 'model.onnx', bytes: 63_000_000, sha256: hash }],
} // prettier-ignore

const chatterbox: ModelSpec = {
  ...common,
  id: 'chatterbox', name: 'Chatterbox Nano', engine: 'chatterbox', order: 70,
  tagline: 'Laughs, sighs and copies voices', description: 'An English model with sound tags that can copy a voice.',
  licence: { name: 'MIT', url: 'https://example.com/mit', nonCommercial: false },
  languages: [{ code: 'en', name: 'English' }],
  defaultLanguage: 'en',
  capabilities: { ...none, cloning: true, seed: true },
  controls: [range('exaggeration', 'Expression', 0, 1, 0.05, 0.5)],
  tags: [{ id: 'laugh', text: '[laugh]', label: 'Laugh', tip: 'A short laugh', tested: true }],
  tips: ['Less expression sounds calmer.'],
  variants: [{ id: 'full', label: 'Full quality', help: 'The only version.', peakMemoryMB: 2400, rtf: 2.1, recommended: true }],
  voices: [voice('standard', 'Standard', 'female', [], { default: true })],
  files: [{ path: 'model.onnx', bytes: 573_000_000, sha256: hash }],
} // prettier-ignore

const planned = [phonon, chatterbox, qwen]
const real = Object.values(import.meta.glob<ModelSpec>('../../../catalog/*.json', { eager: true, import: 'default' }))

export const specs: ModelSpec[] = [...real, ...planned.filter((s) => !real.some((r) => r.engine === s.engine || r.id === s.id))]
