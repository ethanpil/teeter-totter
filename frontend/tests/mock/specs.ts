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

const kitten: ModelSpec = {
  ...common,
  id: 'kitten', name: 'Kitten TTS 2 Nano', engine: 'kitten', order: 10,
  tagline: 'Tiny and quick', description: 'A very small model with friendly voices. English comes with the app.',
  licence: { name: 'Apache 2.0', url: 'https://example.com/apache', nonCommercial: false },
  languages: [{ code: 'en-US', name: 'English (US)' }, { code: 'de', name: 'German' }, { code: 'es', name: 'Spanish' }, { code: 'fr', name: 'French' }],
  defaultLanguage: 'en-US',
  capabilities: { ...none, phonemes: true },
  controls: [speed(0.5, 2)],
  tips: ['Short sentences sound best.'],
  variants: [{ id: 'full', label: 'Full quality', help: 'The only version.', peakMemoryMB: 160, rtf: 0.25, recommended: true }],
  voices: ['Bella:female', 'Jasper:male', 'Luna:female', 'Bruno:male', 'Rosie:female', 'Hugo:male', 'Kiki:female', 'Leo:male'].map((v, i) => {
    const [name, gender] = v.split(':')
    return voice(name.toLowerCase(), name, gender, [], { default: i === 0, featured: i < 2 })
  }),
  files: ['en-US', 'de', 'es', 'fr'].map((l) => ({ path: `${l}/model.onnx`, bytes: 16_400_000, sha256: hash, languages: [l] })),
} // prettier-ignore

const kokoro: ModelSpec = {
  ...common,
  id: 'kokoro', name: 'Kokoro 82M', engine: 'kokoro', order: 30,
  tagline: 'Natural voices you can blend', description: 'Clear, natural speech with 54 voices. Two or more voices can be mixed into a new one.',
  licence: { name: 'Apache 2.0', url: 'https://example.com/apache', nonCommercial: false },
  languages: [{ code: 'en-US', name: 'English (US)' }, { code: 'en-GB', name: 'English (UK)' }, { code: 'fr', name: 'French' }, { code: 'ja', name: 'Japanese' }],
  defaultLanguage: 'en-US',
  capabilities: { ...none, phonemes: true, blend: true, fixed: true },
  controls: [speed(0.5, 2)],
  tips: ['Blend a clear voice with a warm one for a balanced sound.', 'Very short texts can sound rushed. Add a few words.'],
  variants: [
    { id: 'full', label: 'Full quality', help: 'Best sound. Larger download.', peakMemoryMB: 900, rtf: 0.55, recommended: true },
    { id: 'small', label: 'Smaller', help: 'Smaller download. The sound is nearly the same.', peakMemoryMB: 480, rtf: 0.7, recommended: false },
  ],
  voices: [
    voice('af_heart', 'Heart', 'female', ['en-US'], { default: true, featured: true, quality: 'A' }),
    voice('af_bella', 'Bella', 'female', ['en-US'], { featured: true, quality: 'A-' }),
    voice('am_michael', 'Michael', 'male', ['en-US'], { quality: 'C+' }),
    voice('am_fenrir', 'Fenrir', 'male', ['en-US'], { quality: 'C+' }),
    voice('af_nicole', 'Nicole', 'female', ['en-US'], { quality: 'B-', description: 'Whispers softly.' }),
    voice('af_sarah', 'Sarah', 'female', ['en-US'], { quality: 'C+' }),
    voice('bf_emma', 'Emma', 'female', ['en-GB'], { default: true, featured: true, quality: 'B-' }),
    voice('bm_george', 'George', 'male', ['en-GB'], { quality: 'C' }),
    voice('ff_siwis', 'Siwis', 'female', ['fr'], { default: true, quality: 'B-' }),
    voice('jf_alpha', 'Alpha', 'female', ['ja'], { default: true, quality: 'C+' }),
  ],
  files: [
    { path: 'model.onnx', bytes: 325_600_000, sha256: hash, variants: ['full'] },
    { path: 'model_q8.onnx', bytes: 92_400_000, sha256: hash, variants: ['small'] },
    { path: 'voices.bin', bytes: 28_200_000, sha256: hash },
  ],
} // prettier-ignore

const supertonic: ModelSpec = {
  ...common,
  id: 'supertonic', name: 'Supertonic 3', engine: 'supertonic', order: 40,
  tagline: '31 languages and sound tags', description: 'Speaks many languages with the same voices, and can laugh, sigh and breathe.',
  licence: {
    name: 'OpenRAIL-M', url: 'https://example.com/openrail', nonCommercial: false,
    terms: 'You agree not to use the Model or Derivatives of the Model:\n\n(a) In any way that violates any applicable law or regulation;\n(b) To exploit or harm minors;\n(c) To make or spread information that is false and meant to harm others;\n(d) To imitate a person without their consent.\n\nAnyone you give the model or its output to must be told about these terms.',
  },
  languages: [['en', 'English'], ['de', 'German'], ['es', 'Spanish'], ['fr', 'French'], ['it', 'Italian'], ['ko', 'Korean'], ['pt', 'Portuguese']].map(([code, name]) => ({ code, name })),
  defaultLanguage: 'en',
  capabilities: { ...none, seed: true },
  controls: [speed(0.7, 2), { ...range('steps', 'Quality steps', 5, 12, 1, 8), help: 'More steps sound a little better and take longer.' }],
  tags: [['laugh', 'Laugh', 'A short laugh'], ['breath', 'Breath', 'A breath in'], ['sigh', 'Sigh', 'A tired or relieved sigh'], ['cough', 'Cough', 'Clearing the throat'], ['yawn', 'Yawn', 'A long yawn']].map(
    ([id, label, tip], i) => ({ id, text: `<${id}>`, label, tip, tested: true, sample: i < 2 ? `${id}.mp3` : '' }),
  ),
  tips: ['Put a tag where the sound should happen, not at the very start.'],
  variants: [{ id: 'full', label: 'Full quality', help: 'The only version.', peakMemoryMB: 2000, rtf: 0.9, recommended: true }],
  voices: ['M1', 'M2', 'M3', 'F1', 'F2', 'F3'].map((id) => voice(id, id, id[0] === 'M' ? 'male' : 'female', [], { default: id === 'F1' })),
  files: [{ path: 'model.onnx', bytes: 398_000_000, sha256: hash }],
  notice: 'The maker no longer develops this model.',
} // prettier-ignore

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

const pocket: ModelSpec = {
  ...common,
  id: 'pocket', name: 'Pocket TTS', engine: 'pocket', order: 50,
  tagline: 'Speaks with a voice you record', description: 'Copies a voice from a short recording.',
  licence: { name: 'CC BY-NC 4.0', url: 'https://example.com/cc', nonCommercial: true },
  languages: [['en', 'English'], ['fr', 'French'], ['de', 'German']].map(([code, name]) => ({ code, name })),
  defaultLanguage: 'en',
  capabilities: { ...none, cloning: true, seed: true },
  controls: [range('temperature', 'Temperature', 0.1, 1.5, 0.05, 0.7)],
  tips: ['A quiet room gives the best copy.'],
  variants: [{ id: 'full', label: 'Full quality', help: 'The only version.', peakMemoryMB: 700, rtf: 0.6, recommended: true }],
  voices: [voice('alba', 'Alba', 'female', [], { default: true }), voice('marius', 'Marius', 'male', [])],
  files: ['en', 'fr', 'de'].map((l) => ({ path: `${l}/model.onnx`, bytes: 146_000_000, sha256: hash, languages: [l] })),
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
  tags: [{ id: 'laugh', text: '[laugh]', label: 'Laugh', tip: 'A short laugh', tested: false }],
  tips: ['Less expression sounds calmer.'],
  variants: [{ id: 'full', label: 'Full quality', help: 'The only version.', peakMemoryMB: 2400, rtf: 2.1, recommended: true }],
  voices: [voice('standard', 'Standard', 'female', [], { default: true })],
  files: [{ path: 'model.onnx', bytes: 573_000_000, sha256: hash }],
} // prettier-ignore

const planned = [kitten, kokoro, supertonic, pocket, phonon, chatterbox, qwen]
const real = Object.values(import.meta.glob<ModelSpec>('../../../catalog/*.json', { eager: true, import: 'default' }))

export const specs: ModelSpec[] = [...real, ...planned.filter((s) => !real.some((r) => r.engine === s.engine || r.id === s.id))]
