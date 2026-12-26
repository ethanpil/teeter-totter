import { describe, expect, it, vi } from 'vitest'
import { carryOver, closeGap, fixHint, placesOf } from '../../src/lib/issues'
import { findMarks, isDeadTag, tagMark, vocabulary } from '../../src/lib/markup'
import type { Edit, Issue, Model } from '../../src/lib/types'
import { kokoro, supertonic } from './fixtures'

describe('findMarks', () => {
  it.each<[string, string[], string[]]>([
    // text, with a model that has a laugh, with a model that reads phonemes
    ['Ha [laugh] <Laugh> [ LAUGH ] [Laughs] ha', ['tag', 'tag', 'tag', 'tag'], []],
    ['[pause] [pause 1s] [pause 500ms] [Pause: 0,5 sec]', ['pause', 'pause', 'pause', 'pause'], ['pause', 'pause', 'pause', 'pause']],
    ['[pause soon] [pauses] [cough]', [], []],
    ['[Yosemite](/joʊˈsɛmɪti/)', ['ipa-off'], ['ipa']],
    ['See [1] and [sic], x < y > z, a [link](page)', [], []],
    ['[laugh', [], []],
    ['[la\nugh]', [], []],
  ])('%s', (text, tagged, phonetic) => {
    const kinds = (m: Model) => findMarks(text, vocabulary(m)).map((m) => m.kind)
    expect(kinds(supertonic)).toEqual(tagged)
    expect(kinds(kokoro)).toEqual(phonetic)
  })

  it('gives positions the editor can use, also after emoji', () => {
    expect(findMarks('😀 [laugh]', vocabulary(supertonic), 100)).toEqual([{ kind: 'tag', from: 103, to: 110 }])
  })

  it('takes spaces, hyphens and underscores in a tag as the same', () => {
    const words = { tags: vocabulary(supertonic).tags.add('clear throat'), phonemes: false }
    expect(findMarks('[clear_throat] [Clear-Throat]', words)).toHaveLength(2)
    expect(['laugh', 'clear_throat'].map(tagMark)).toEqual(['[laugh]', '[clear throat]'])
  })
})

describe('issues', () => {
  const issue = (count: number, more: Edit[]): Issue => ({
    kind: '', severity: 'warning', message: '', start: 0, end: 2, fix: 'Fix', replace: 'a', count, more,
  }) // prettier-ignore
  const other = { start: 5, end: 7, replace: 'b' }

  it('finds every place that exists in the text', () => {
    expect(placesOf(issue(2, [other]), 7)).toEqual([{ start: 0, end: 2, replace: 'a' }, other])
    expect(placesOf(issue(2, [other]), 6)).toHaveLength(1)
    expect(placesOf({ ...issue(1, []), end: 0 }, 6)).toEqual([])
  })
  it.each([
    ['Ha [laugh] ha', {}, true],
    ['Ha <laugh> ha', {}, true],
    ['Ha [laugh] ha', { severity: 'info' }, false], // another sound stands in
    ['Ha [laugh] ha', { replace: '[laugh]' }, false],
    ['Ha [laugh] ha', { end: 4 }, false], // only a bracket
    ['Ha [laugh] ha', { kind: 'awkward' }, false],
  ])('isDeadTag(%s, %o)', (text, change, dead) =>
    expect(isDeadTag({ ...issue(1, []), kind: 'tag', replace: '', start: 3, end: 10, ...change }, text)).toBe(dead),
  )

  const cut = (start: number, end: number): Edit => ({ start, end, replace: '' })
  it.each([
    ['nothing changed', 'one two', 'one two', [4, 7]],
    ['changed before', 'one two', 'a one two', [6, 9]],
    ['changed after', 'one two x', 'one two', [4, 7]],
    ['removed itself', 'one two x', 'one  x', undefined],
    ['changed inside', 'one two x', 'one to x', undefined],
    ['another text', 'one two', 'something', undefined],
  ])('carryOver: %s', (_, checked, now, want) =>
    expect(carryOver([cut(4, 7)], checked, now)).toEqual(want ? [cut(want[0], want[1])] : []),
  )
  it('carryOver works in Safari 15.0, which has no String.at', () => {
    const at = vi.spyOn(String.prototype, 'at').mockImplementation(() => {
      throw new TypeError('at is not a function')
    })
    const moved = carryOver([cut(4, 7)], 'one two', 'and one two')
    at.mockRestore()
    expect(moved).toEqual([cut(8, 11)])
  })
  it.each([
    ['a X b', 'a b'],
    ['X b', 'b'],
    ['a X.', 'a.'],
    ['a X', 'a'],
    ['aX b', 'a b'],
    ['a Xb', 'a b'],
  ])('closeGap: %s', (text, want) => {
    const at = text.indexOf('X')
    const e = closeGap(cut(at, at + 1), text)
    expect(text.slice(0, e.start) + text.slice(e.end)).toBe(want)
  })

  it.each([[1, [], ''], [2, [other], 'Changes all 2 places'], [9, [other], 'Changes the first 2 places']])('%d places', (count, more, hint) =>
    expect(fixHint(issue(count, more))).toBe(hint),
  )
})
