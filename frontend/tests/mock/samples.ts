import type * as core from '$go/core/models.js'

interface ClipParts {
  id: string
  name: string
  request: core.SynthRequest
  parts: string[]
  partial: boolean
  created: number
  modelName: string
  voiceName: string
  group?: string
  place?: number
}

/** How fast each model speaks and works, and how much memory it takes. */
const figures: Record<string, { pace: number; rtf: number; memory: number }> = {
  kitten: { pace: 1, rtf: 0.24, memory: 171 },
  piper: { pace: 1.08, rtf: 0.11, memory: 290 },
  kokoro: { pace: 0.94, rtf: 0.6, memory: 585 },
}

/** In LUFS, by model. */
export const loudness: Record<string, number> = { kitten: -22, piper: -16, kokoro: -26 }

export function makeClip(p: ClipParts): core.Clip {
  const { pace, rtf, memory } = figures[p.request.model] ?? { pace: 1, rtf: 0.24, memory: 412 }
  let start = 0
  const sections = p.parts.map((text, i) => {
    const section = { text, start, seconds: Math.max(1, (text.length / 15) * pace), seed: 1000 + i, canRedo: true, incomplete: text.includes('STUCK') }
    start += section.seconds
    return section
  })
  const spent = start * rtf
  return {
    id: p.id, name: p.name, path: `C:\\Users\\Anna Müller\\Documents\\Teeter Totter\\${p.name}`, url: `/media/${start.toFixed(2)}-${p.id}.wav`,
    created: p.created, seconds: start, bytes: Math.round(start * 16000), spentSecs: spent, rtf, peakMemory: memory * 2 ** 20,
    modelName: p.modelName, voiceName: p.voiceName, partial: p.partial, missing: false, group: p.group, place: p.place, request: p.request, sections,
    trace: {
      sections: p.parts.map((text) => ({
        sent: text, source: text, incomplete: text.includes('STUCK'), phonemes: 'wˈɛlkəm tə tˈiːtɚ tˈɑːtɚ', tokens: text.length, notes: null, audioSecs: text.length / 15, spentSecs: text.length / 62,
      })),
      loadSecs: 0.62, firstSound: 0.38, peakMemory: 412 * 2 ** 20, threads: 4, settings: 'speed 1.00, expressiveness 0.67', errorDetail: '',
    },
  } // prettier-ignore
}

export function sampleClips(): core.Clip[] {
  const text = 'Welcome to Teeter Totter. This is a short clip with three parts. Each part can be made again on its own.'
  const rows = [
    ['Welcome take 2.mp3', 'kitten', 'Kitten TTS 2 Nano', 'Bella', 'bella', 8],
    ['Harbour walk.mp3', 'piper', 'Piper', 'Kristin', 'en_US-kristin-medium', 55],
    ['Kitten TTS 2 Nano - Jasper - Welcome to Teeter Totter. This is (2).wav', 'kitten', 'Kitten TTS 2 Nano', 'Jasper', 'jasper', 190],
    ['A very long file name that somebody typed to describe the clip in detail.mp3', 'piper', 'Piper', 'Alba', 'en_GB-alba-medium', 60 * 26],
    ['Bruno test.mp3', 'kitten', 'Kitten TTS 2 Nano', 'Bruno', 'bruno', 60 * 27],
    ['Kristin slow.mp3', 'piper', 'Piper', 'Kristin', 'en_US-kristin-medium', 60 * 80],
  ] as const
  return rows.map(([name, model, modelName, voiceName, voice, minutes], i) => {
    const request: core.SynthRequest = {
      model, variant: '', language: 'en-US', voice, speaker: 0, blend: null, clone: '', text, instruction: '', settings: { speed: i === 5 ? 0.8 : 1 },
      seed: -1, tidy: true, keepTags: false, filename: '', format: name.slice(-3), autoplay: true,
    } // prettier-ignore
    const clip = makeClip({
      id: `clip-${i}`, name, request, parts: text.match(/[^.]+\./g)!.map((s) => s.trim()), partial: i === 4,
      created: Date.now() - minutes * 60_000, modelName, voiceName,
    }) // prettier-ignore
    return i === 2 ? { ...clip, missing: true } : clip
  })
}

const setup: core.Setup = {
  model: 'kitten', variant: 'standard', language: 'en-US', voice: 'grace', speaker: 0, blend: null, clone: '', instruction: '', settings: { speed: 1 }, seed: -1,
} // prettier-ignore

/** A comparison of two clips, from an hour ago. */
export function sampleComparison(): core.Clip[] {
  const text = 'The ferry leaves at nine. Bring a warm coat, because the wind out there is cold.'
  const rows = [
    ['kitten', 'Kitten TTS 2 Nano', 'Grace', 'grace'],
    ['piper', 'Piper', 'Kristin', 'en_US-kristin-medium'],
  ]
  return rows.map(([model, modelName, voiceName, voice], i) =>
    makeClip({
      id: `compared-${i + 1}`, name: `${modelName} - ${voiceName} - The ferry leaves.mp3`, modelName, voiceName, group: 'group-old', place: i + 1,
      request: { ...setup, model, voice, text, tidy: true, keepTags: false, filename: '', format: 'mp3', autoplay: false },
      parts: text.match(/[^.]+\./g)!.map((s) => s.trim()), partial: false, created: Date.now() - 3_600_000 + i,
    }),
  ) // prettier-ignore
}

/** One that works, one with a copied voice that is gone, one of a model that is gone, and a damaged file. */
export function samplePresets(): core.Presets {
  const preset = (id: string, name: string, modelName: string, voiceName: string, s: Partial<core.Setup>): core.Preset => ({
    id, name, created: 1, changed: 1, modelName, voiceName, setup: { ...setup, ...s },
  }) // prettier-ignore
  return {
    list: [
      preset('p-anna', 'Anna reads the news', 'Pocket TTS', 'Anna', { model: 'pocket', variant: '', clone: 'voice-gone', voice: '', settings: {} }),
      preset('p-bedtime', 'Bedtime', 'Kitten TTS 2 Nano', 'Danny', { voice: 'danny', settings: { speed: 0.8, part_length: 350 } }),
      preset('p-old', 'From an old version', 'Dodo TTS', 'Dora', { model: 'dodo', voice: 'dora' }),
    ],
    damaged: ['20260301-1c2d'],
  }
}
