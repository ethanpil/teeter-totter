import { describe, expect, it } from 'vitest'
import { comparisons, distinctNotes, freePlace, gainFor, isMadeFrom, lowest, otherTexts, restoreEntries, samePlace, type Entry } from '../../src/lib/compare'
import type { Clip, Outlook, Section, Setup } from '../../src/lib/types'

const setup: Setup = { model: 'm', variant: 'v', language: 'en', voice: 'a', speaker: 0, blend: [], clone: '', instruction: '', settings: {}, seed: -1 }
const entry = (place: number): Entry => ({ place, setup, modelName: 'M', voiceName: 'A', clip: '' })
const clip = (c: Partial<Clip>) => ({ id: 'c', created: 1, partial: false, missing: false, request: { ...setup, text: 'Hi', tidy: true, keepTags: false }, ...c }) as Clip
const look = (o: Partial<Outlook>) => ({ sent: '', notes: [], ...o }) as Outlook
const sections = (...parts: [text: string, seconds: number][]) => {
  let start = 0
  return parts.map(([text, seconds]) => {
    const s = { text, seconds, start } as Section
    start += seconds
    return s
  })
}

it('gives the lowest free place, up to four', () => {
  expect(freePlace([])).toBe(1)
  expect(freePlace([entry(1), entry(3)])).toBe(2)
  expect(freePlace([1, 2, 3, 4].map(entry))).toBe(0)
})

it('knows which clips are complete and from the present text', () => {
  const now = { text: 'Hi', tidy: true, keepTags: false }
  expect(isMadeFrom(clip({}), now)).toBe(true)
  expect(isMadeFrom(undefined, now)).toBe(false)
  expect(isMadeFrom(clip({ partial: true }), now)).toBe(false)
  expect(isMadeFrom(clip({ missing: true }), now)).toBe(false)
  expect(isMadeFrom(clip({}), { ...now, text: 'Hi.' })).toBe(false)
  expect(isMadeFrom(clip({}), { ...now, tidy: false })).toBe(false)
})

it('finds the comparisons in the history, with the newest clip of each place', () => {
  const found = comparisons([
    clip({ id: 'old1', group: 'old', place: 1, created: 10 }),
    clip({ id: 'new2', group: 'new', place: 2, created: 30 }),
    clip({ id: 'alone', created: 99 }),
    clip({ id: 'new1', group: 'new', place: 1, created: 20 }),
    clip({ id: 'new1again', group: 'new', place: 1, created: 40 }),
  ])
  expect(found.map((c) => [c.group, c.clips.map((x) => x.id)])).toEqual([
    ['new', ['new1again', 'new2']],
    ['old', ['old1']],
  ])
})

describe('notes', () => {
  it('leaves out what is true for all', () => {
    expect(distinctNotes({ 1: look({ notes: ['all', 'one'] }), 3: look({ notes: ['all'] }) })).toEqual({ 1: ['one'], 3: [] })
    expect(distinctNotes({ 1: look({ notes: ['alone'] }) })).toEqual({ 1: ['alone'] })
  })
  it('keeps the warning about described voices, also when all are', () => {
    const notes = ['all', 'Voice may change between parts']
    expect(distinctNotes({ 1: look({ notes }), 2: look({ notes }) })).toEqual({ 1: [notes[1]], 2: [notes[1]] })
  })
  it('names the choices that get other words than the first', () => {
    expect(otherTexts({ 1: look({ sent: 'Hi  there\nyou' }), 2: look({ sent: 'Hi there you ' }), 3: look({ sent: 'Hi you' }), 4: look({}) })).toEqual([3])
    expect(otherTexts({})).toEqual([])
  })
})

describe('the same place in another clip', () => {
  const quick = sections(['aaaa', 2], ['bbbbbbbb', 2])
  const slow = sections(['aaaa', 4], ['bbbbbbbb', 8])
  it.each([
    [0, 0],
    [1, 2],
    [2, 4],
    [3, 8],
    [4, 12],
    [99, 12],
  ])('%f s is %f s', (at, there) => expect(samePlace(quick, slow, at)).toBeCloseTo(there))
  it('works when the text is split in other places', () => {
    expect(samePlace(quick, sections(['aaaa bbbb', 4], ['bbbb', 2]), 2)).toBeCloseTo(2)
  })
  it('starts at the beginning when there is no text', () => {
    expect(samePlace([], slow, 3)).toBe(0)
    expect(samePlace(quick, [], 3)).toBe(0)
  })
})

it('turns louder clips down to the quietest one, within reason', () => {
  const all = [-26, -16, -20]
  expect(gainFor(-26, all)).toBe(1)
  expect(gainFor(-16, all)).toBeCloseTo(0.316, 3)
  expect(gainFor(undefined, all)).toBe(1)
  expect(gainFor(-16, [-16, -70])).toBeCloseTo(0.1)
})

it('points out the lowest value only when it is clearly lower', () => {
  expect(lowest({ 1: 0.5, 2: 0.2, 4: 0.9 }, 0.95)).toBe(2)
  expect(lowest({ 1: 0.2, 2: 0.201 }, 0.95)).toBeUndefined()
  expect(lowest({ 1: 200, 2: 280 }, 0.6), 'memory that differs like that from run to run').toBeUndefined()
  expect(lowest({ 1: 0.2 }, 0.95)).toBeUndefined()
})

it('reads a saved list back and ignores what is broken', () => {
  const good = entry(2)
  expect(restoreEntries(JSON.parse(JSON.stringify([good, { place: 1 }, null, { ...good, place: 7 }, good, { ...entry(3), setup: { ...setup, blend: 'x' } }])))).toEqual([good])
  expect(restoreEntries({})).toEqual([])
  expect(restoreEntries(undefined)).toEqual([])
})
