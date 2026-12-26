import { expect, it } from 'vitest'
import type { Job } from '../../src/lib/types'
import { bytes, clipLength, clipTitle, clock, controlHelp, controlValue, duration, incompleteParts, jobStep, memory, sentenceList, sentences, shortName, when } from '../../src/lib/format'
import { slider, speed } from './fixtures'

it.each([
  [0, '0 bytes'], [999, '999 bytes'], [1000, '1 KB'], [63_100_000, '63 MB'], [999_600_000, '1 GB'], [2_900_000_000, '2.9 GB'], [182e9, '182 GB'],
])('bytes(%d)', (n, text) => expect(bytes(n)).toBe(text)) // prettier-ignore

it.each([[8 * 2 ** 30, '8 GB'], [7.8 * 2 ** 30, '7.8 GB'], [350 * 2 ** 20, '350 MB']])('memory(%d)', (n, text) => expect(memory(n)).toBe(text))

it.each([
  [0, '0 s'], [1.24, '1.2 s'], [9.97, '10 s'], [59.6, '1 min'], [65, '1 min 5 s'], [3600, '1 h'], [7169, '1 h 59 min'], [7170, '2 h'], [7380, '2 h 3 min'],
])('duration(%d)', (s, text) => expect(duration(s)).toBe(text)) // prettier-ignore

it.each([[7.9, '0:07'], [750, '12:30'], [3723, '1:02:03']])('clock(%d)', (s, text) => expect(clock(s)).toBe(text))

it.each([[0, '0:00'], [0.6, '0:01'], [1.9, '0:01'], [61, '1:01']])('clipLength(%d)', (s, text) => expect(clipLength(s)).toBe(text))

it.each([
  ['Kitten TTS 2 Nano - Grace - Hello there (2).mp3', 'Hello there', ' (2).mp3'],
  ['Kitten TTS 2 Nano - Grace - Hello there.mp3', 'Hello there', '.mp3'],
  ['Kitten TTS 2 Nano - Hugo - Hello.wav', 'Kitten TTS 2 Nano - Hugo - Hello', '.wav'],
  ['my v1.2 (final).wav', 'my v1.2 (final)', '.wav'],
])('clipTitle(%s)', (name, start, end) => {
  expect(clipTitle({ name, modelName: 'Kitten TTS 2 Nano', voiceName: 'Grace' })).toEqual({ start, end })
})

it.each([
  ['...', ''], ['x', 'in this clip'], ['.x', 'in part 2'], ['x.x.x', 'in parts 1, 3 and 5'], ['xxxxxx.', 'in 6 parts'],
])('incompleteParts(%s)', (parts, text) => {
  expect(incompleteParts([...parts].map((c) => ({ text: '', start: 0, seconds: 1, seed: 1, canRedo: true, incomplete: c === 'x' })))).toBe(text)
}) // prettier-ignore

it('names today and yesterday', () => {
  const now = new Date(2026, 11, 25, 9, 0).getTime()
  expect(when(new Date(2026, 11, 25, 0, 5).getTime(), now)).toBe('Today 00:05')
  expect(when(new Date(2026, 11, 24, 23, 59).getTime(), now)).toBe('Yesterday 23:59')
  expect(when(new Date(2026, 11, 3).getTime(), now)).toBe('3 Dec 2026')
})

it('writes control values with the precision of their steps', () => {
  expect(controlValue({ ...speed(), unit: 'x' }, 1.2)).toBe('1.20x')
  expect(controlValue({ ...slider('s', 'S', 8, 1), unit: 'steps' }, 8)).toBe('8 steps')
})

it.each([
  [{ ...speed(), unit: 'x', help: 'How fast.' }, 'How fast. Normally 1.00x, from 0.50x to 2.00x.'],
  [{ ...slider('t', 'T', 0), type: 'toggle' }, 'Normally off.'],
  [{ ...slider('s', 'S', 2), type: 'select', options: [{ value: 2, label: 'Two' }] }, 'Normally Two.'],
])('controlHelp(%o)', (c, text) => expect(controlHelp(c, c.default)).toBe(text))

it.each([
  [{ state: 'queued' }, 'Waiting…'],
  [{ state: 'loading' }, 'Loading model…'],
  [{ state: 'running', section: 0, sections: 1 }, 'Generating…'],
  [{ state: 'running', section: 3, sections: 3 }, 'Generating part 3 of 3…'],
])('jobStep(%o)', (job, text) => expect(jobStep(job as Job)).toBe(text))

it.each([[['a'], 'a'], [['a', 'b'], 'a and b'], [['a', 'b', 'c'], 'a, b and c']])('sentenceList(%o)', (words, text) =>
  expect(sentenceList(words)).toBe(text),
)

it('puts a full stop between two texts, and leaves out what is empty', () => {
  expect(sentences('Choose a voice', 'Use it.')).toBe('Choose a voice. Use it.')
  expect(sentences('Choose a voice.', '', 'Use it')).toBe('Choose a voice. Use it')
})

it('cuts the middle of a long name', () => {
  expect(shortName('Harbour walk.mp3')).toBe('Harbour walk.mp3')
  const name = shortName(`${'🙂'.repeat(70)} part 2.mp3`)
  expect([...name]).toHaveLength(60)
  expect(name).toMatch(/^🙂+…🙂 part 2\.mp3$/u)
})
