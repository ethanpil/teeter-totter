import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { debounce } from '../../src/lib/debounce'
import { problem } from '../../src/lib/errors'
import { peaksOf } from '../../src/lib/peaks'
import type { Check, Request } from '../../src/lib/types'

const check = vi.hoisted(() => vi.fn())
vi.mock('../../src/lib/api', () => ({ api: { synth: { check } } }))
const { Checker } = await import('../../src/state/checker.svelte')

beforeEach(() => vi.useFakeTimers())
afterEach(() => vi.useRealTimers())

describe('Checker', () => {
  const ask = (text: string) => ({ text }) as Request
  const answer = (preview: string) => ({ preview, issues: [] }) as unknown as Check

  it('waits for a pause in typing and drops late answers', async () => {
    const waiting: ((c: Check) => void)[] = []
    check.mockImplementation(() => new Promise((done) => waiting.push(done)))
    const c = new Checker()
    c.update(ask('a'))
    await vi.advanceTimersByTimeAsync(100)
    c.update(ask('ab'))
    await vi.advanceTimersByTimeAsync(250)
    expect(check).toHaveBeenCalledTimes(1)
    c.update(ask('abc'))
    await vi.advanceTimersByTimeAsync(250)

    waiting[1](answer('new'))
    waiting[0](answer('old'))
    await vi.advanceTimersByTimeAsync(0)
    expect(c.result?.preview).toBe('new')
    expect(c.text).toBe('abc')
    expect(c.pending).toBe(false)
  })

  it('shows a failure and recovers with the next answer', async () => {
    check.mockRejectedValueOnce(new Error('boom')).mockResolvedValueOnce(answer('fine'))
    const c = new Checker()
    c.update(ask('a'))
    await vi.advanceTimersByTimeAsync(250)
    expect(c.error).toBe("Couldn't check the text. Change it to try again.")
    c.update(ask('b'))
    await vi.advanceTimersByTimeAsync(250)
    expect(c.error).toBe('')
    expect(c.result?.preview).toBe('fine')
  })
})

it('flushes a waiting call once and does nothing when idle', () => {
  const run = vi.fn()
  const later = debounce(run, 100)
  later.flush()
  expect(run).not.toHaveBeenCalled()
  later()
  later.flush()
  vi.advanceTimersByTime(200)
  expect(run).toHaveBeenCalledTimes(1)
})

describe('problem', () => {
  const fromGo = (message: string, cause: unknown) => Object.assign(new Error(message), { cause })
  it.each([
    [fromGo('Disk is full.: write a: no space', { Message: 'Disk is full.', Cause: {} }), 'Disk is full.', 'Disk is full.: write a: no space'],
    [fromGo('Disk is full.', { Message: 'Disk is full.', Cause: null }), 'Disk is full.', ''],
    [fromGo('open x: denied', {}), 'Try again. If it keeps failing, see the details.', 'open x: denied'],
    ['odd', 'Try again. If it keeps failing, see the details.', 'odd'],
  ])('%s', (e, message, details) => expect(problem(e)).toEqual({ message, details }))
})

it.each([
  [[0, 0.5, -1, 0.25], 2, [0.5, 1]],
  [[0, 0, 0], 3, [0, 0, 0]],
  [[0.5], 3, [0, 0, 1]],
])('peaksOf(%o, %d)', (samples, n, peaks) => expect(peaksOf(new Float32Array(samples), n)).toEqual(peaks))
