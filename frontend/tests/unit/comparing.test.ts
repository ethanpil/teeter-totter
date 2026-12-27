import { beforeEach, describe, expect, it, vi } from 'vitest'
import type { Clip, Job, Setup } from '../../src/lib/types'

const calls = vi.hoisted(() => ({ compare: vi.fn(), cancel: vi.fn(), outlook: vi.fn() }))
vi.mock('../../src/lib/api', () => ({ api: { synth: calls, history: {} } }))
vi.mock('../../src/state/player.svelte', () => ({ player: { pause: vi.fn(), play: vi.fn(), madeIt: vi.fn(), stopLive: vi.fn() } }))
vi.mock('../../src/state/history.svelte', () => {
  const history = { clips: [] as Clip[], upsert: (c: Clip) => history.clips.push(c), refreshInfo: vi.fn() }
  return { history }
})
vi.mock('../../src/state/workspace.svelte', () => {
  const workspace = {
    models: [], draft: { text: 'Hello', filename: '' }, settings: { tidy: true, keepTags: false, format: 'mp3' }, comparison: { group: '', entries: [] },
    edit: (d: object) => Object.assign(workspace.draft, d),
  } // prettier-ignore
  return { workspace }
})
const { Compare } = await import('../../src/state/compare.svelte')
const { jobs } = await import('../../src/state/jobs.svelte')
const { ui } = await import('../../src/state/ui.svelte')
const { workspace } = await import('../../src/state/workspace.svelte')
const { history } = await import('../../src/state/history.svelte')

const setup = (voice: string): Setup => ({ model: 'm', variant: '', language: 'en', voice, speaker: 0, blend: [], clone: '', instruction: '', settings: {}, seed: -1 })
const names = { modelName: 'M', voiceName: 'V' }
const said = () => ui.toasts.map((t) => t.text)
const news = (place: number, state: string, more: Partial<Job> = {}) => ({ id: `j${place}`, group: 'g', place, state, model: 'm', error: '', redo: false, ...more }) as Job
const made = (place: number) =>
  ({ id: `c${place}`, name: 'c', group: 'g', place, created: place, sections: [], url: '', request: { ...setup('a'), text: 'Hello', tidy: true, keepTags: false } }) as unknown as Clip

beforeEach(() => {
  ui.toasts = []
  ui.error = null
  jobs.current = undefined
  workspace.comparison = { group: '', entries: [] }
  workspace.draft = { text: 'Hello', filename: '' }
  history.clips = []
  vi.clearAllMocks()
})

it('takes four different choices, and the text of a clip only when there is none', () => {
  const c = new Compare()
  c.add(setup('a'), names, 'Text of the clip')
  expect(workspace.draft.text).toBe('Hello')
  c.add(setup('a'), names)
  expect(said()).toEqual(['Already in Compare'])
  for (const v of ['b', 'c', 'd', 'e']) c.add(setup(v), names)
  expect(workspace.comparison.entries.map((e) => [e.place, e.setup.voice])).toEqual([[1, 'a'], [2, 'b'], [3, 'c'], [4, 'd']]) // prettier-ignore
  expect(said()).toEqual(['Compare holds 4 voices. Remove one first.'])
  workspace.draft = { text: ' ', filename: '' }
  c.remove(workspace.comparison.entries[1])
  c.add(setup('f'), names, 'Text of the clip')
  expect(workspace.draft.text).toBe('Text of the clip')
  expect(workspace.comparison.entries[1].setup.voice).toBe('f')
})

it('brings a removed choice back', () => {
  const c = new Compare()
  c.add(setup('a'), names)
  c.add(setup('b'), names)
  const before = workspace.comparison
  c.remove(before.entries[0])
  expect(workspace.comparison.entries).toHaveLength(1)
  workspace.draft = { text: 'Typed since', filename: '' }
  ui.toasts[0].action!.run()
  expect(workspace.comparison).toEqual(before)
  expect(workspace.draft.text).toBe('Typed since')
})

it('keeps a clip that is finished before a removed choice comes back', async () => {
  const c = new Compare()
  for (const v of ['a', 'b', 'c']) c.add(setup(v), names)
  calls.compare.mockResolvedValue('g')
  await c.start()
  c.onUpdate(news(1, 'failed', { error: 'No memory.' }))
  c.onUpdate(news(2, 'failed', { error: 'No file.' }))
  c.remove(workspace.comparison.entries[0])
  expect(c.errors, 'the others stay').toEqual({ 2: 'No file.' })
  c.onUpdate(news(3, 'done', { clip: made(3) }))
  ui.toasts.find((t) => t.action?.label === 'Undo')!.action!.run()
  expect(workspace.comparison.entries.map((e) => [e.place, e.clip])).toEqual([[1, ''], [2, ''], [3, 'c3']]) // prettier-ignore
  expect(workspace.comparison.group).toBe('g')
})

it('offers no Undo for a removed choice when its place is taken', () => {
  const c = new Compare()
  for (const v of ['a', 'b']) c.add(setup(v), names)
  c.show()
  c.remove(workspace.comparison.entries[0])
  c.add(setup('c'), names)
  expect(ui.toasts).toEqual([])
})

describe('after a crash', () => {
  const list = (...clips: string[]) => ({ group: 'g', entries: clips.map((clip, i) => ({ place: i + 1, setup: setup('a'), ...names, clip })) })

  it('puts a rescued clip on its card', () => {
    history.clips = [made(1), made(2), { ...made(3), group: 'other' }]
    workspace.comparison = list('c1', '', '')
    workspace.comparison.entries[2].setup = setup('other')
    new Compare().adopt()
    expect(workspace.comparison.entries.map((e) => e.clip)).toEqual(['c1', 'c2', ''])
  })

  it('leaves a choice alone that was changed since', () => {
    history.clips = [made(1)]
    workspace.comparison = { group: 'g', entries: [{ ...list('').entries[0], setup: setup('b') }] }
    new Compare().adopt()
    expect(workspace.comparison.entries[0].clip).toBe('')
  })
})

it('brings back what is missing from the present comparison', () => {
  history.clips = [made(1), made(2)]
  const now = { group: 'g', entries: [{ place: 1, setup: setup('b'), ...names, clip: '' }] }
  workspace.comparison = now
  const c = new Compare()
  const earlier = { group: 'g', clips: [made(1), made(2)] }
  c.reopen(earlier)
  expect(workspace.comparison.entries.map((e) => e.clip)).toEqual(['c1', 'c2'])
  ui.toasts[0].action!.run()
  expect(workspace.comparison).toBe(now)
  c.reopen(earlier)
  const shown = workspace.comparison
  c.reopen(earlier)
  expect(workspace.comparison, 'it is there already').toBe(shown)
})

it('keeps the clips that are finished when one fails and the rest is stopped', async () => {
  const c = new Compare()
  for (const v of ['a', 'b', 'c']) c.add(setup(v), names)
  // The news can be here before the answer.
  calls.compare.mockImplementation(async () => {
    for (const place of [1, 2, 3]) c.onUpdate(news(place, 'queued'))
    return 'g'
  })
  await c.start()
  expect(calls.compare).toHaveBeenCalledWith('', [1, 2, 3].map((place) => ({ place, request: expect.objectContaining({ text: 'Hello', autoplay: false }) })))
  expect(workspace.comparison.group).toBe('g')

  c.onUpdate(news(1, 'running', { remainSecs: 1 }))
  expect(jobs.current?.place).toBe(1)
  c.onUpdate(news(1, 'done', { clip: made(1) }))
  c.onUpdate(news(2, 'failed', { error: 'No memory.' }))
  await jobs.cancel()
  expect(calls.cancel).toHaveBeenCalledWith('g')
  c.onUpdate(news(3, 'cancelled'))
  expect(jobs.current).toBeUndefined()
  expect(workspace.comparison.entries.map((e) => e.clip)).toEqual(['c1', '', ''])
  expect(c.errors).toEqual({ 2: 'No memory.' })
  expect(ui.error).toBeNull()
  expect(said()).toEqual(['Stopped. Finished clips saved.'])
})

it('makes only what is missing into the same comparison, and all of it for another text', async () => {
  calls.compare.mockResolvedValue('g')
  history.clips = [made(1)]
  workspace.comparison = { group: 'g', entries: [1, 2].map((place) => ({ place, setup: setup(`${place}`), ...names, clip: place === 1 ? 'c1' : '' })) }
  await new Compare().start()
  expect(calls.compare).toHaveBeenLastCalledWith('g', [expect.objectContaining({ place: 2 })])
  jobs.current = undefined

  workspace.draft = { text: 'Another text', filename: '' }
  await new Compare().start()
  expect(calls.compare).toHaveBeenLastCalledWith('', [expect.objectContaining({ place: 1 }), expect.objectContaining({ place: 2 })])
})

it('changes nothing when it cannot start', async () => {
  calls.compare.mockRejectedValue(new Error('no'))
  vi.spyOn(console, 'error').mockImplementation(() => {})
  history.clips = [made(1), made(2)]
  const before = { group: 'g', entries: [1, 2].map((place) => ({ place, setup: setup(`${place}`), ...names, clip: `c${place}` })) }
  workspace.comparison = before
  const c = new Compare()
  await c.start()
  expect(ui.error?.title).toBe("Couldn't start the comparison")
  expect(workspace.comparison).toBe(before)
  expect(c.busy).toBe(false)
})

it('says on the card that a check failed, and why', async () => {
  calls.outlook.mockRejectedValue(new Error('Out of paper'))
  vi.spyOn(console, 'error').mockImplementation(() => {})
  workspace.comparison = { group: '', entries: [{ place: 1, setup: setup('a'), ...names, clip: '' }] }
  const c = new Compare()
  c.look()
  await vi.waitFor(() => expect(c.looks[1]?.problem).toBe("Couldn't check this voice. Out of paper"))
})
