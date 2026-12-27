import { describe, expect, it } from 'vitest'
import { buildRequest, newSession, reuse } from '../../src/lib/session'
import { changesOf, lostNotes, requestFor, sameSetup, setupOf } from '../../src/lib/setup'
import type { Setup } from '../../src/lib/types'
import { kokoro, model, qwen, settings, supertonic } from './fixtures'

const setup: Setup = {
  model: 'supertonic', variant: 'full', language: 'en', voice: 'F1', speaker: 0, blend: [], clone: '', instruction: '', settings: { speed: 1, steps: 8 }, seed: -1,
} // prettier-ignore

it('holds neither the text nor the switches of the app', () => {
  const kept = setupOf(buildRequest(newSession(), { text: 'Secret', filename: 'secret' }, kokoro, settings))
  expect(JSON.stringify(kept)).not.toContain('ecret')
  expect(Object.keys(kept)).not.toContain('tidy')
})

it('sends the switches of the app, an automatic name and no sound while it is made', () => {
  expect(requestFor(setup, 'Hi', { tidy: false, keepTags: true, format: 'wav' })).toEqual({
    ...setup, text: 'Hi', tidy: false, keepTags: true, format: 'wav', filename: '', autoplay: false,
  }) // prettier-ignore
})

describe('sameSetup', () => {
  const blend = [
    { voice: 'a', weight: 0.5 },
    { voice: 'b', weight: 0.5 },
  ]
  it.each<[string, Partial<Setup>, Partial<Setup>, boolean]>([
    ['nothing changed', {}, {}, true],
    ['order of the settings', { settings: { steps: 8, speed: 1 } }, {}, true],
    ['tiny rounding', { settings: { speed: 1.0000000001, steps: 8 } }, {}, true],
    ['any random seed', { seed: -5 }, {}, true],
    ['space around the instruction', { instruction: ' slowly ' }, { instruction: 'slowly' }, true],
    ['a remembered voice behind a blend', { blend, voice: 'a' }, { blend: [...blend].reverse(), voice: 'b' }, true],
    ['a remembered voice behind an own voice', { clone: 'x', voice: 'a' }, { clone: 'x', voice: '' }, true],
    ['another voice', { voice: 'M1' }, {}, false],
    ['another speed', { settings: { speed: 1.05, steps: 8 } }, {}, false],
    ['a fixed seed', { seed: 7 }, {}, false],
    ['other shares', { blend }, { blend: [{ voice: 'a', weight: 0.6 }, { voice: 'b', weight: 0.4 }] }, false],
  ])('%s', (_, a, b, same) => expect(sameSetup({ ...setup, ...a }, { ...setup, ...b })).toBe(same))
})

it('names only what differs from the defaults', () => {
  expect(changesOf(setup, supertonic.spec)).toEqual([])
  expect(changesOf({ ...setup, settings: { speed: 1.2, steps: 8 }, seed: 42 }, supertonic.spec)).toEqual(['Speed 1.20', 'Seed 42'])
  expect(changesOf({ ...setup, settings: {} }, supertonic.spec)).toEqual([])
})

it('names the size of a model, but not which kind of voice it is', () => {
  const [usual] = supertonic.spec.variants
  const small = { ...usual, id: 'small', label: 'Small' }
  const sizes = model('sizes', { ...supertonic.spec, variants: [usual, small] }).spec
  expect(changesOf({ ...setup, variant: 'small' }, sizes)).toEqual(['Small size'])
  const kinds = model('kinds', { ...supertonic.spec, variants: [usual, { ...small, voiceDesign: true }] }).spec
  expect(changesOf({ ...setup, variant: 'small' }, kinds)).toEqual([])
})

describe('what is lost', () => {
  it('is nothing when all is there', () => expect(lostNotes(setup, setup, supertonic.spec)).toEqual([]))
  it('is said for the version, the language and voices of a blend', () => {
    const wanted = { ...setup, variant: 'huge', language: 'xx', blend: ['F1', 'M1', 'gone'].map((voice) => ({ voice, weight: 1 })) } // prettier-ignore
    const notes = lostNotes(wanted, setup, supertonic.spec)
    expect(notes).toEqual([
      "The saved model size isn't available. Using Full.",
      "xx isn't available. Using English.",
      "gone isn't available. Blend changed.",
    ])
  })
  it('is a voice type when the choices differ in that', () => {
    const [usual] = supertonic.spec.variants
    const kinds = model('kinds', { ...supertonic.spec, variants: [usual, { ...usual, id: 'design', voiceDesign: true }] }).spec
    expect(lostNotes({ ...setup, variant: 'gone' }, setup, kinds)).toEqual(["The saved voice type isn't available. Using Full."])
  })
  it('names the voice that speaks when one is left of a blend', () => {
    const [first, second] = kokoro.spec.voices!
    const wanted = { ...setup, model: 'kokoro', variant: '', language: first.languages[0], voice: second.id, settings: {}, blend: [{ voice: first.id, weight: 0.5 }, { voice: 'gone', weight: 0.5 }] } // prettier-ignore
    const now = buildRequest(reuse(newSession(), wanted, kokoro.spec), { text: '', filename: '' }, kokoro, settings)
    expect(now).toMatchObject({ voice: first.id, blend: [] })
    expect(lostNotes(wanted, now, kokoro.spec)).toEqual([`gone isn't available. Using ${first.name}.`])
  })
})

describe('taking over a setup', () => {
  const instructed = { ...setup, model: 'qwen', voice: 'ryan', settings: {} }
  const words = (s: ReturnType<typeof newSession>, m = qwen) => buildRequest(s, { text: '', filename: '' }, m, settings).instruction

  it('takes the instruction too, also when it is empty', () => {
    const loud = reuse(newSession(), { ...instructed, instruction: 'loudly' }, qwen.spec)
    expect(words(loud)).toBe('loudly')
    expect(words(reuse(loud, instructed, qwen.spec))).toBe('')
  })
  it('gives back the same setup', () => {
    const wanted = { ...setup, voice: 'M1', settings: { speed: 1.2, steps: 10 }, seed: 5 }
    const back = buildRequest(reuse(newSession(), wanted, supertonic.spec), { text: '', filename: '' }, supertonic, settings)
    expect(sameSetup(back, wanted)).toBe(true)
  })
})
