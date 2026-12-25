import { describe, expect, it } from 'vitest'
import {
  buildRequest,
  foreignVoices,
  isChanged,
  memoryOf,
  newSession,
  pickClone,
  pickLanguage,
  pickVoice,
  resetControl,
  resetControls,
  restoreDraft,
  restoreSession,
  reuse,
  select,
  setBlend,
  setControl,
  setMemory,
  settle,
  shares,
  speakerNames,
  switchBlend,
  switchNotes,
  variantNotes,
  type Session,
} from '../../src/lib/session'
import { findVoice } from '../../src/lib/spec'
import type { Model } from '../../src/lib/types'
import { kokoro, model, qwen, settings, slider, speed, supertonic, voice } from './fixtures'

const start = (m: Model) => settle(newSession(), m, false)
/** What the app does when another model is clicked. */
const go = (s: Session, from: Model, to: Model) => settle(settle(s, from, false), to, false)
const pick = (s: Session, m: Model, id: string) => pickVoice(s, m, findVoice(m.spec, id)!, false)
const chosen = (s: Session, m: Model) => select(s, m, false)
const draft = { text: ' Hello. ', filename: ' my file ' }
const control = (m: Model, id: string) => m.spec.controls.find((c) => c.id === id)!

describe('switching models', () => {
  it('restores the last voice of a model, for each language', () => {
    let s = pick(start(kokoro), kokoro, 'michael')
    s = pick(pickLanguage(s, kokoro, 'en-GB', false), kokoro, 'emma')
    s = go(go(s, kokoro, supertonic), supertonic, kokoro)
    expect(chosen(s, kokoro).choice).toMatchObject({ language: 'en-GB', voice: 'emma' })
    expect(chosen(pickLanguage(s, kokoro, 'en-US', false), kokoro).choice.voice).toBe('michael')
  })

  it('finds a similar voice the first time', () => {
    const s = go(pick(start(kokoro), kokoro, 'michael'), kokoro, supertonic)
    expect(chosen(s, supertonic).choice).toMatchObject({ variant: 'full', language: 'en', voice: 'M1' })
  })

  it('brings a language back after a model that lacks it', () => {
    let s = pickLanguage(start(supertonic), supertonic, 'de', false)
    s = go(s, supertonic, qwen)
    expect(chosen(s, qwen).choice.language).toBe('en')
    s = go(s, qwen, supertonic)
    expect(chosen(s, supertonic).choice.language).toBe('de')
  })

  it('keeps the regional language when a model only knows the general one', () => {
    let s = pickLanguage(start(kokoro), kokoro, 'en-GB', false)
    s = go(s, kokoro, supertonic)
    expect(chosen(s, supertonic).choice.language).toBe('en')
    expect(chosen(go(s, supertonic, kokoro), kokoro).choice.language).toBe('en-GB')
  })

  it('carries speed over within the limits of the new model, without losing it', () => {
    let s = setControl(start(kokoro), 'kokoro', speed(), 1.8)
    s = go(s, kokoro, supertonic)
    expect(chosen(s, supertonic).settings.speed).toBe(1.5)
    s = go(go(s, supertonic, qwen), qwen, kokoro)
    expect(chosen(s, kokoro).settings.speed).toBe(1.8)
  })

  it('keeps other settings with their own model', () => {
    let s = setControl(start(supertonic), 'supertonic', control(supertonic, 'steps'), 12)
    s = setMemory(s, 'supertonic', { seed: 7 })
    s = go(go(s, supertonic, qwen), qwen, supertonic)
    expect(chosen(s, supertonic).settings.steps).toBe(12)
    expect(memoryOf(s, 'supertonic').seed).toBe(7)
  })
})

describe('notes after switching', () => {
  const notes = (s: Session, from: Model, to: Model) => switchNotes(s, from.spec, to.spec)

  it('says nothing when nothing was set', () => {
    expect(notes(start(supertonic), supertonic, qwen)).toEqual([])
  })

  it.each([
    [{ instruction: 'Whisper.' }, 'Instructions: kept, but Kokoro does not use them.'],
    [{ controls: { temperature: 0.9 } }, 'Temperature: kept, but Kokoro does not use it.'],
    [{ instruction: 'Whisper.', controls: { temperature: 0.9 } }, 'Instructions and temperature: kept, but Kokoro does not use them.'],
  ])('lists what is kept: %o', (memory, note) => {
    expect(notes(setMemory(start(qwen), 'qwen', memory), qwen, kokoro)).toEqual([note])
  })

  it('mentions speed and blend only where they are not used', () => {
    const blend = [{ voice: 'heart', weight: 1 }, { voice: 'emma', weight: 1 }] // prettier-ignore
    const s = setMemory(setControl(start(kokoro), 'kokoro', speed(), 1.2), 'kokoro', { blending: true, blend })
    expect(notes(s, kokoro, supertonic)).toEqual(['Voice blend: kept, but Supertonic does not use it.'])
    expect(notes(s, kokoro, qwen)).toEqual(['Voice blend and speed: kept, but Qwen does not use them.'])
  })

  it('names a missing language', () => {
    const s = pickLanguage(start(supertonic), supertonic, 'de', false)
    expect(notes(s, supertonic, qwen)).toEqual(['German: not available in Qwen, so English is used.'])
  })
})

describe('choosing', () => {
  it('changes the language with the voice when it must', () => {
    const s = pick(start(kokoro), kokoro, 'siwis')
    expect(chosen(s, kokoro).choice).toMatchObject({ language: 'fr', voice: 'siwis' })
  })

  it('leaves out personal-use voices when asked, and brings the choice back later', () => {
    const m = model('m', { voices: [voice('nc', 'male', [], { nonCommercial: true }), voice('unsure', 'male', [], { licenceUnsure: true }), voice('free', 'female', [])] })
    const s = pick(start(m), m, 'nc')
    expect(select(s, m, true).choice.voice).toBe('free')
    expect(select(s, m, false).choice.voice).toBe('nc')
  })

  it('takes defaults from the voice until a control is moved', () => {
    const c = slider('noise', 'Noise', 0.667, 0.05)
    const m = model('m', { controls: [c], voices: [voice('a', '', [], { default: true }), voice('b', '', [], { defaults: { noise: 0.333 } })] })
    let s = start(m)
    expect(chosen(s, m).settings.noise).toBe(0.667)
    s = pick(s, m, 'b')
    expect(chosen(s, m).settings.noise).toBe(0.333)
    s = setControl(s, 'm', c, 0.9)
    expect(isChanged(s, m.spec)).toBe(true)
    expect(isChanged(resetControl(s, 'm', c), m.spec)).toBe(false)
    s = resetControls(s, m.spec)
    expect(chosen(s, m).settings.noise).toBe(0.333)
    expect(isChanged(s, m.spec)).toBe(false)
  })

  it('remembers the speaker of each voice and ignores one that is gone', () => {
    const speakers = [{ id: 3, name: 'x' }, { id: 5, name: 'y' }] // prettier-ignore
    const m = model('m', { voices: [voice('a', '', [], { speakers })] })
    const s = start(m)
    expect(chosen(s, m).speaker).toBe(3)
    expect(chosen(setMemory(s, 'm', { speakers: { a: 5 } }), m).speaker).toBe(5)
    expect(chosen(setMemory(s, 'm', { speakers: { a: 9 } }), m).speaker).toBe(3)
  })

  it('works for a model without voices', () => {
    const m = model('m', { voices: [] })
    expect(chosen(start(m), m)).toMatchObject({ choice: { voice: '' }, speaker: 0 })
  })
})

describe('blending', () => {
  const mix = (...voices: string[]) => voices.map((voice) => ({ voice, weight: 0.5 }))
  const blendOf = (s: Session) => memoryOf(s, 'kokoro').blend.map((v) => v.voice)
  const spoken = (s: Session) => {
    const r = buildRequest(s, draft, kokoro, settings)
    return r.blend.length ? r.blend.map((v) => v.voice) : r.voice
  }

  it('starts with the chosen voice and goes on with the last blend', () => {
    let s = switchBlend(pick(start(kokoro), kokoro, 'michael'), kokoro, true, false)
    expect(blendOf(s)).toEqual(['michael'])
    s = setBlend(s, kokoro, mix('michael', 'heart'), false)
    s = switchBlend(s, kokoro, false, false)
    expect(spoken(s)).toBe('michael')
    s = switchBlend(s, kokoro, true, false)
    expect(spoken(s)).toEqual(['michael', 'heart'])
  })

  it('takes over from a cloned voice', () => {
    let s = setBlend(start(kokoro), kokoro, mix('michael', 'heart'), false)
    s = switchBlend(pickClone(s, kokoro, 'mine'), kokoro, true, false)
    expect(s.clone).toBe('')
    expect(spoken(s)).toEqual(['michael', 'heart'])
  })

  it('gives the cloned voice back at the end', () => {
    const both = model('both', { ...kokoro.spec, id: 'both', capabilities: { ...kokoro.spec.capabilities, cloning: true } })
    const mine = pickClone(start(both), both, 'mine')
    const blended = setBlend(switchBlend(mine, both, true, false), both, mix('michael', 'heart'), false)
    expect(blended.clone).toBe('')
    expect(switchBlend(blended, both, false, false).clone).toBe('mine')
    expect(setBlend(blended, both, [], false).clone).toBe('mine')
    expect(switchBlend(switchBlend(blended, both, false, false), both, true, false).clone).toBe('')
    const other = pick(pickClone(blended, both, 'other'), both, 'heart')
    expect(switchBlend(switchBlend(other, both, true, false), both, false, false).clone, 'the voice chosen last').toBe('')
  })

  it('lets the last voice speak when the others are removed', () => {
    let s = switchBlend(start(kokoro), kokoro, true, false)
    s = setBlend(s, kokoro, mix('heart', 'emma'), false)
    s = setBlend(s, kokoro, mix('emma'), false)
    expect(spoken(s)).toBe('emma')
    expect(chosen(s, kokoro).choice.language).toBe('en-GB')
    s = setBlend(s, kokoro, [], false)
    expect(memoryOf(s, 'kokoro').blending).toBe(false)
    expect(spoken(s)).toBe('emma')
  })

  it('shows the voice that speaks after the language changed', () => {
    const one = pickLanguage(switchBlend(start(kokoro), kokoro, true, false), kokoro, 'fr', false)
    expect(blendOf(one)).toEqual(['siwis'])
    expect(spoken(one)).toBe('siwis')
    const two = pickLanguage(setBlend(start(kokoro), kokoro, mix('heart', 'siwis'), false), kokoro, 'fr', false)
    expect(spoken(two)).toEqual(['heart', 'siwis'])
    expect(foreignVoices(kokoro.spec, memoryOf(two, 'kokoro'), 'fr').map((v) => v.id)).toEqual(['heart'])
    expect(speakerNames(two, kokoro, false)).toBe('heart and siwis')
    expect(speakerNames(one, kokoro, false)).toBe('siwis')
  })
})

describe('requests', () => {
  it('sends every control and only what the model can use', () => {
    const s = setMemory(start(supertonic), 'supertonic', { seed: 42, instruction: 'x', blending: true, blend: [{ voice: 'F1', weight: 1 }, { voice: 'M1', weight: 1 }] })
    expect(buildRequest(s, draft, supertonic, settings)).toEqual({
      model: 'supertonic', variant: 'full', language: 'en', voice: 'F1', speaker: 0, blend: [], clone: '',
      text: ' Hello. ', instruction: '', settings: { speed: 1, steps: 8 }, seed: 42, tidy: true, keepTags: false, filename: 'my file', format: 'mp3', autoplay: false,
    }) // prettier-ignore
  })

  it('asks for a new seed when none is fixed or the model has none', () => {
    expect(buildRequest(start(supertonic), draft, supertonic, settings).seed).toBe(-1)
    expect(buildRequest(setMemory(start(kokoro), 'kokoro', { seed: 1 }), draft, kokoro, settings).seed).toBe(-1)
  })

  it('sends a blend of two or more voices as fractions', () => {
    const blend = [{ voice: 'heart', weight: 0.3 }, { voice: 'emma', weight: 0.1 }] // prettier-ignore
    const on = setMemory(start(kokoro), 'kokoro', { blending: true, blend })
    expect(buildRequest(on, draft, kokoro, settings).blend.map((v) => v.weight)).toEqual([expect.closeTo(0.75), expect.closeTo(0.25)])
    const single = setMemory(on, 'kokoro', { blend: blend.slice(0, 1) })
    expect(buildRequest(single, draft, kokoro, settings).blend).toEqual([])
    expect(shares([{ voice: 'a', weight: 0 }, { voice: 'b', weight: 0 }]).map((v) => v.weight)).toEqual([0.5, 0.5])
  })

  it('gives the same request again after reusing a clip', () => {
    let s = pick(pickLanguage(start(kokoro), kokoro, 'en-GB', false), kokoro, 'george')
    s = setControl(s, 'kokoro', speed(), 0.8)
    const made = buildRequest(s, draft, kokoro, settings)
    const elsewhere = go(resetControls(pick(s, kokoro, 'heart'), kokoro.spec), kokoro, supertonic)
    const back = settle(reuse(elsewhere, made, kokoro.spec), kokoro, false)
    expect(buildRequest(back, draft, kokoro, settings)).toEqual(made)
  })
})

describe('restoring', () => {
  it('reads back what was saved', () => {
    const s = setMemory(setControl(start(supertonic), 'supertonic', speed(), 1.2), 'supertonic', { seed: 3, blend: [{ voice: 'F1', weight: 1 }] })
    expect(restoreSession(JSON.parse(JSON.stringify(s)))).toEqual(s)
  })

  it.each([
    [undefined], [null], ['text'], [[1, 2]],
    [{ model: 5, speed: 'fast', memories: [] }],
  ])('starts fresh from %o', (saved) => expect(restoreSession(saved)).toEqual(newSession())) // prettier-ignore

  it('drops only the damaged parts', () => {
    const s = restoreSession({ model: 'kokoro', memories: { kokoro: { variant: 'small', voices: null, seed: 'x', blend: [{ voice: 1 }, { voice: 'a', weight: 1 }] }, bad: 3 } })
    expect(s.model).toBe('kokoro')
    expect(Object.keys(s.memories)).toEqual(['kokoro'])
    expect(s.memories.kokoro).toMatchObject({ variant: 'small', voices: {}, seed: null, blend: [{ voice: 'a', weight: 1 }] })
    expect(restoreDraft({ text: 'a', filename: 4 })).toEqual({ text: 'a', filename: '' })
  })
})

describe('versions that do different things', () => {
  const [ready] = qwen.spec.variants
  const both = model('both', {
    ...qwen.spec, id: 'both', name: 'Both', controls: [slider('length', 'Length', 0.5)],
    variants: [{ ...ready, id: 'ready', label: 'Ready' }, { ...ready, id: 'design', label: 'Design', recommended: false, voiceDesign: true, defaults: { length: 0.8 } }],
  }) // prettier-ignore
  const words = { instruction: ' Angry. ', description: ' An old man. ' }
  const styled = setMemory(start(both), 'both', words)
  const designed = setMemory(styled, 'both', { variant: 'design' })
  const request = (s: Session) => buildRequest(s, draft, both, settings)

  it('send their own words, voice and defaults', () => {
    expect(request(styled)).toMatchObject({ variant: 'ready', voice: 'ryan', instruction: 'Angry.', settings: { length: 0.5 } })
    expect(request(designed)).toMatchObject({ variant: 'design', voice: '', instruction: 'An old man.', settings: { length: 0.8 } })
    expect(speakerNames(designed, both, false)).toBe('Described voice')
    expect(request(settle(designed, both, false)).voice).toBe('')
    expect(request(setMemory(settle(designed, both, false), 'both', { variant: 'ready' })).voice).toBe('ryan')
  })

  it('get their words back with a clip, and the others stay', () => {
    const back = reuse(setMemory(start(both), 'both', { instruction: 'Sad.' }), request(designed), both.spec)
    expect(memoryOf(back, 'both')).toMatchObject({ variant: 'design', instruction: 'Sad.', description: 'An old man.', controls: {} })
    const plain = reuse(designed, { ...request(styled), instruction: '' }, both.spec)
    expect(memoryOf(plain, 'both')).toMatchObject({ variant: 'ready', instruction: '', description: ' An old man. ' })
  })

  it('stay when the settings are reset', () => {
    expect(isChanged(designed, both.spec)).toBe(false)
    const s = resetControls(setMemory(designed, 'both', { seed: 1 }), both.spec)
    expect(memoryOf(s, 'both')).toMatchObject({ variant: 'design', seed: null })
  })

  it('tell what they do not use', () => {
    expect(variantNotes(styled, both.spec, 'ready', 'design')).toEqual(['Instructions: kept, but Design does not use them.'])
    expect(variantNotes(designed, both.spec, 'design', 'ready')).toEqual(['Voice description: kept, but Ready does not use it.'])
    expect(variantNotes(styled, both.spec, 'ready', 'ready')).toEqual([])
    expect(variantNotes(start(both), both.spec, 'ready', 'design')).toEqual([])
    expect(switchNotes(designed, both.spec, qwen.spec)).toEqual(['Voice description: kept, but Qwen does not use it.'])
  })
})

describe('cloned voices', () => {
  const cloning = (id: string) =>
    model(id, {
      capabilities: { ...supertonic.spec.capabilities, cloning: true },
      voices: [voice('alba', 'female', [], { default: true }), voice('marius', 'male', [])],
    })
  const pocket = cloning('pocket')
  const chatterbox = cloning('chatterbox')
  const cloned = pickClone(pick(start(pocket), pocket, 'marius'), pocket, 'anna')

  it('are sent instead of a voice, which is remembered', () => {
    expect(chosen(cloned, pocket)).toMatchObject({ clone: 'anna', choice: { voice: '', cloning: true } })
    expect(buildRequest(cloned, draft, pocket, settings)).toMatchObject({ clone: 'anna', voice: '', blend: [] })
    const back = chosen({ ...cloned, clone: '' }, pocket)
    expect(back).toMatchObject({ clone: '', choice: { voice: 'marius', cloning: false } })
    expect(chosen(pick(cloned, pocket, 'alba'), pocket)).toMatchObject({ clone: '', choice: { voice: 'alba' } })
  })

  it('go with the person from model to model, past one that cannot copy', () => {
    expect(chosen(go(cloned, pocket, chatterbox), chatterbox).clone).toBe('anna')
    const past = go(cloned, pocket, supertonic)
    expect(buildRequest(past, draft, supertonic, settings)).toMatchObject({ clone: '', voice: expect.stringMatching(/./) })
    expect(chosen(go(past, supertonic, pocket), pocket).clone).toBe('anna')
    expect(switchNotes(cloned, pocket.spec, supertonic.spec, 'Anna').join()).toContain('Your voice Anna: kept')
    expect(switchNotes(cloned, pocket.spec, chatterbox.spec, 'Anna').join()).not.toContain('Anna')
  })

  it('come back with a clip and after a restart', () => {
    const request = buildRequest(cloned, draft, pocket, settings)
    expect(chosen(reuse(start(pocket), request, pocket.spec), pocket).clone).toBe('anna')
    expect(restoreSession(JSON.parse(JSON.stringify(cloned))).clone).toBe('anna')
  })
})
