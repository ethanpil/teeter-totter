import { describe, expect, it } from 'vitest'
import {
  cloningDownload,
  closestVoice,
  filterVoices,
  findPronunciation,
  fitToControl,
  languageName,
  licencesOf,
  matchLanguage,
  missingBytes,
  missingFiles,
  neededBytes,
  ownName,
  recommendedVariant,
  speedOf,
  variantsFor,
  voiceBytes,
  voiceDownloads,
  voiceFacts,
} from '../../src/lib/spec'
import { file, kokoro, model, slider, speed, voice } from './fixtures'

it('marks the name of a copied voice when a ready-made one has it too', () => {
  const { spec } = model('m', { voices: [voice('v', '', [], { name: 'Zoë' })] })
  expect(['Zoë', 'zoe\u0308', 'Zoe'].map((name) => ownName(spec, name))).toEqual(['Zoë (my voice)', 'zoe\u0308 (my voice)', 'Zoe'])
})

it('names the licence of the model, and of a voice that has its own', () => {
  const free = voice('caro', '', [], { licence: 'CC0 1.0', licenceUrl: 'https://cc0' })
  const names = (s: Parameters<typeof licencesOf>[0], v: typeof free) => licencesOf(s, v).map((l) => [l.title, l.name, l.warning])
  const { spec } = model('m', { voices: [free, voice('plain', '', [])] })
  expect(names(spec, free)).toEqual([['Licence', 'MIT', ''], ['Voice licence', 'CC0 1.0', '']])
  expect(names(spec, spec.voices[1])).toEqual([['Licence', 'MIT', '']])
  expect(names(spec, { ...free, licenceUnsure: true })[1]).toEqual(['Voice licence', 'CC0 1.0', 'Licence unclear'])
  // Where every voice is a download of its own, the voice is what is downloaded.
  const { spec: separate } = model('p', { voices: [free], files: [file('caro.onnx', 1, { voices: ['caro'] })] })
  expect(names(separate, free)).toEqual([['Licence', 'CC0 1.0', '']])
}) // prettier-ignore

const piper = model(
  'piper',
  {
    languages: [{ code: 'pt-PT', name: 'Portuguese (Portugal)' }, { code: 'en-US', name: 'English (US)' }],
    voices: [
      voice('joe', 'male', ['en-US']),
      voice('tugao', 'male', ['pt-PT'], { name: 'Tugão', nonCommercial: true }),
      voice('kristin', 'female', ['en-US'], { featured: true, description: 'Calm reader' }),
      voice('amy', 'female', ['en-US'], { licenceUnsure: true }),
    ],
    files: [file('joe.onnx', 60, { voices: ['joe'] }), file('joe.json', 1, { voices: ['joe'] }), file('kristin.onnx', 70, { voices: ['kristin'] }), file('shared', 5)],
  },
  { installed: ['joe.json', 'shared'] },
) // prettier-ignore

describe('voiceFacts', () => {
  const { spec } = kokoro // its variant has the speed 0.5
  it.each([
    [voice('a', 'female', ['en-GB']), true, 'English (UK) · Female'],
    [voice('a', 'female', ['en-GB'], { quality: 'high' }), false, 'Female · High quality'],
    [voice('a', '', [], { quality: 'low', rtf: 0.6 }), true, 'Low quality'],
    [voice('a', 'male', [], { name: 'Ryan (high)', quality: 'high', rtf: 2.6 }), false, 'Male · Slow'],
    [voice('a', 'male', [], { quality: 'Chinese, Beijing' }), false, 'Male · Chinese, Beijing'],
  ])('%o', (v, withLanguage, text) => expect(voiceFacts(spec, v, 'full', withLanguage)).toBe(text))
}) // prettier-ignore

describe('findPronunciation', () => {
  const entry = (word: string, language: string) => ({ word, language, say: `${word} ${language}`, ipa: '' })
  const list = [entry('Paris', 'fr'), entry('Paris', 'en'), entry('Goethe', ''), entry('Rome', 'it')]
  it.each([
    ['paris', ['en', ''], 'Paris en'],
    ['Goethe', ['en', ''], 'Goethe '],
    ['Rome', ['en', ''], undefined], // the Italian entry stays as it is
    ['Paris', ['fr'], 'Paris fr'],
    ['Goethe', ['en'], undefined],
  ])('%s in %o', (word, languages, say) => expect(findPronunciation(list, word, languages)?.say).toBe(say))
})

describe('voices', () => {
  const none = { search: '', language: '', gender: '', hideNonCommercial: false }
  it.each([
    [none, ['kristin', 'joe', 'tugao', 'amy']],
    [{ ...none, search: 'tugao' }, ['tugao']],
    [{ ...none, search: 'calm KRI' }, ['kristin']],
    [{ ...none, search: 'portugal' }, ['tugao']],
    [{ ...none, language: 'en-US', gender: 'male' }, ['joe']],
    [{ ...none, hideNonCommercial: true }, ['kristin', 'joe']],
    [{ ...none, search: 'nobody' }, []],
  ])('filter %o', (filter, ids) => expect(filterVoices(piper.spec, filter).map((v) => v.id)).toEqual(ids))

  it.each([
    [{ gender: 'male', hideNonCommercial: false }, 'joe'],
    [{ gender: 'female', hideNonCommercial: false }, 'kristin'],
    [{ gender: '', hideNonCommercial: false, ready: (v: { id: string }) => v.id === 'amy' }, 'amy'],
    [{ gender: 'female', hideNonCommercial: true, ready: (v: { id: string }) => v.id === 'joe' }, 'kristin'],
  ])('closest to %o', (wish, id) => expect(closestVoice(piper.spec, 'en-US', wish)?.id).toBe(id))

  it('starts with the voice made for a language', () => {
    const m = model('m', { languages: [{ code: 'en', name: 'English' }, { code: 'fr', name: 'French', voice: 'lola' }], voices: [voice('alba', 'female', [], { default: true }), voice('lola', '', [])] })
    const wish = { gender: 'female', hideNonCommercial: false }
    expect(['en', 'fr'].map((l) => closestVoice(m.spec, l, wish)?.id)).toEqual(['alba', 'lola'])
  })

  it('offers a personal-use voice when a language has nothing else', () => {
    expect(closestVoice(piper.spec, 'pt-PT', { gender: '', hideNonCommercial: true })?.id).toBe('tugao')
  })
})

describe('files', () => {
  it('counts the part for cloned voices only when one is used', () => {
    const m = model('m', { files: [file('a', 1), file('b', 2, { cloning: true })] })
    const mine = { variant: 'full', language: 'en-US', voice: '' }
    expect([missingBytes(m, mine), missingBytes(m, { ...mine, cloning: true })]).toEqual([1, 3])
    expect(cloningDownload(m, mine)).toBe(2)
  })
  const choice = { variant: 'full', language: 'en-US', voice: 'joe' }
  it('counts what a choice needs and what is missing', () => {
    expect(neededBytes(piper, choice)).toBe(66)
    expect(missingBytes(piper, choice)).toBe(60)
    expect([...voiceDownloads(piper, 'full', 'en-US')]).toEqual([['joe', 60], ['kristin', 70]])
    const begun = { ...piper, partial: { [missingFiles(piper, choice)[0].path]: 20 } }
    expect(missingBytes(begun, choice), 'an interrupted download goes on').toBe(40)
    expect(voiceDownloads(begun, 'full', 'en-US').get('joe')).toBe(40)
  })
  it('counts what deleting a voice frees', () => {
    const voices = ['a', 'b', 'c'].map((id) => voice(id, '', []))
    const files = [...voices.map(({ id }, i) => file(id, 10 + i, { voices: [id] })), file('vowels', 5, { voices: ['a', 'b'] }), file('model', 100)]
    const freed = (...installed: string[]) => voiceBytes(model('m', { voices, files }, { installed }), 'a')
    expect(freed('model', 'a', 'vowels'), 'the model would go with the last voice').toBe(0)
    expect(freed('model', 'a', 'vowels', 'b')).toBe(10)
    expect(freed('model', 'a', 'vowels', 'c'), 'nobody else needs the vowels').toBe(15)
    expect(freed('model', 'c')).toBe(0)
  })
  it('respects every filter of a file', () => {
    const m = model('m', { files: [file('a', 1, { variants: ['small'] }), file('b', 2, { languages: ['fr'] }), file('c', 4, { variants: ['full'], languages: ['en-US'] })] })
    expect(neededBytes(m, choice)).toBe(4)
  })
})

describe('languages', () => {
  it.each([
    ['en-US', '', 'en-US'],
    ['en', '', 'en-US'],
    ['en', 'en-GB', 'en-GB'],
    ['en-AU', 'fr', 'en-US'],
    ['de', '', undefined],
  ])('%s with %s remembered', (wanted, remembered, code) => expect(matchLanguage(kokoro.spec, wanted, remembered)).toBe(code))

  it.each([['en-GB', 'English (UK)'], ['de', 'German'], ['not a code', 'not a code']])('name of %s', (code, name) =>
    expect(languageName(kokoro.spec, code)).toBe(name),
  )
})

it.each([
  [speed(), 3, 2],
  [speed(), 0, 0.5],
  [speed(), 1.234, 1.25],
  [speed(), NaN, 1],
  [slider('s', 'S', 0.5, 0.1), 0.7000000001, 0.7],
  [{ ...slider('s', 'S'), type: 'toggle' }, 5, 1],
  [{ ...slider('s', 'S', 2), type: 'select', options: [{ value: 1, label: '' }, { value: 2, label: '' }] }, 7, 2],
])('fitToControl(%o, %s)', (control, value, result) => expect(fitToControl(control, value)).toBe(result))

describe('variants', () => {
  const variant = (id: string, recommended = false) => ({ id, label: id, help: '', peakMemoryMB: 10, rtf: 0.5, recommended, languages: [] as string[], needs: [] as string[], defaults: {} })
  const variants = [variant('a'), variant('b', true), variant('c')]
  it('prefers what is best on this computer', () => {
    expect(recommendedVariant(model('m', { variants }, { bestVariant: 'c' }))).toBe('c')
    expect(recommendedVariant(model('m', { variants }))).toBe('b')
  })
  it('leaves out what a language does not have', () => {
    const limited = [{ ...variants[0], languages: ['fr'] }, variants[1], { ...variants[2], languages: ['en'] }]
    const m = model('m', { variants: limited }, { bestVariant: 'c' })
    expect(variantsFor(m.spec, 'fr').map((v) => v.id)).toEqual(['a', 'b'])
    expect(recommendedVariant(m, 'fr')).toBe('b')
    expect(recommendedVariant(m, 'en')).toBe('c')
  })
  it('prefers a measurement to the published figure', () => {
    const measured = { a: { rtf: 0.2, peakMemory: 7, loadSecs: 0, firstSound: 0, when: 0 } }
    const m = model('m', { variants }, { measured })
    expect(speedOf(m, variants[0], [])).toEqual({ rtf: 0.2, peakMemory: 7, measured: true })
    expect(speedOf(m, variants[1], [])).toEqual({ rtf: 0.5, peakMemory: 10 * 2 ** 20, measured: false })
    expect(speedOf(m, variants[1], [], voice('v', '', [], { rtf: 0.9 }))).toEqual({ rtf: 0.9, peakMemory: 10 * 2 ** 20, measured: false })
  })

  it('keeps a slow voice apart from the others', () => {
    const slow = voice('slow', '', [], { rtf: 0.9, peakMemoryMB: 20 })
    const result = (rtf: number) => ({ rtf, peakMemory: 7, loadSecs: 0, firstSound: 0, when: 0 })
    const m = model('m', { variants }, { measured: { a: result(0.2) } })
    expect(speedOf(m, variants[0], [], slow)).toEqual({ rtf: 0.9, peakMemory: 20 * 2 ** 20, measured: false })
    m.measured['a/slow'] = result(1.5)
    expect(speedOf(m, variants[0], [], slow)).toEqual({ rtf: 1.5, peakMemory: 7, measured: true })
    expect(speedOf(m, variants[0], [], voice('v', '', []))?.rtf).toBe(0.2)
  })

  it('has no published figure for a processor that a variant is not made for', () => {
    const [a, b] = variants.map((v) => ({ ...v, needs: ['AVX2', 'DOTPROD'] }))
    const m = model('m', { variants: [a, b] }, { measured: { a: { rtf: 9, peakMemory: 7, loadSecs: 0, firstSound: 0, when: 0 } } })
    expect([['AVX', 'AVX2'], ['DOTPROD'], ['AVX'], []].map((features) => speedOf(m, b, features)?.rtf)).toEqual([0.5, 0.5, 0, 0])
    expect(speedOf(m, a, [])?.rtf).toBe(9)
  })
})
