import { beforeEach, describe, expect, it, vi } from 'vitest'
import type { Clip, DownloadUpdate, HistoryInfo, Preset, Settings } from '../../src/lib/types'
import { settings } from './fixtures'

const api = vi.hoisted(() => ({ settings: { save: vi.fn() }, history: { list: vi.fn(), info: vi.fn(), get: vi.fn() }, presets: { list: vi.fn(), save: vi.fn(), remove: vi.fn() } }))
vi.mock('../../src/lib/api', () => ({ api }))
vi.mock('../../src/state/theme.svelte', () => ({ theme: { set: vi.fn() } }))
const { SavedSettings } = await import('../../src/state/settings.svelte')
const { History } = await import('../../src/state/history.svelte')
const { Presets } = await import('../../src/state/presets.svelte')
const { downloads } = await import('../../src/state/downloads.svelte')
const { ui } = await import('../../src/state/ui.svelte')

beforeEach(() => {
  vi.resetAllMocks()
  vi.spyOn(console, 'error').mockImplementation(() => {})
  vi.spyOn(console, 'warn').mockImplementation(() => {})
  ui.error = null
})

describe('SavedSettings', () => {
  /** Calls that wait until the test answers them. */
  function slowly() {
    const calls: { sent: Settings; answer: (change?: Partial<Settings>) => Promise<void>; refuse: () => Promise<void> }[] = []
    const settled = () => new Promise<void>((done) => setTimeout(done))
    api.settings.save.mockImplementation(
      (sent: Settings) =>
        new Promise((done, failed) =>
          calls.push({
            sent,
            answer: (change) => (done({ ...sent, ...change }), settled()),
            refuse: () => (failed(new Error('disk full')), settled()),
          }),
        ),
    )
    return calls
  }
  function make() {
    const s = new SavedSettings()
    s.load(settings)
    return s
  }

  it('sends one call at a time and joins what came in between', async () => {
    const calls = slowly()
    const s = make()
    void s.save({ tidy: false })
    void s.save({ keepTags: true })
    void s.save({ mp3Bitrate: 64 })
    const all = s.save({ mp3Bitrate: 320 })
    expect(s.current).toMatchObject({ tidy: false, keepTags: true, mp3Bitrate: 320 })
    expect(calls).toHaveLength(1)

    await calls[0].answer()
    expect(s.current, 'an answer does not undo newer changes').toMatchObject({ tidy: false, keepTags: true, mp3Bitrate: 320 })
    expect(calls).toHaveLength(2)
    expect(calls[1].sent).toEqual({ ...settings, tidy: false, keepTags: true, mp3Bitrate: 320 })
    await calls[1].answer()
    await all
    expect(calls).toHaveLength(2)
  })

  it('shows what was really saved', async () => {
    const calls = slowly()
    const s = make()
    void s.save({ threads: 99 })
    await calls[0].answer({ threads: 8 })
    expect(s.current.threads).toBe(8)
  })

  it('takes back only what could not be saved', async () => {
    const calls = slowly()
    const s = make()
    void s.save({ tidy: false, format: 'wav' })
    void s.save({ keepTags: true, format: 'mp3' })
    await calls[0].refuse()
    expect(s.current).toMatchObject({ tidy: true, keepTags: true, format: 'mp3' })
    expect(ui.error?.title).toBe("Couldn't save the setting")
    expect(calls[1].sent).toEqual({ ...settings, keepTags: true, format: 'mp3' })
    await calls[1].answer()
    expect(s.current).toEqual({ ...settings, keepTags: true })
  })

  it('keeps earlier changes when a later one fails', async () => {
    const calls = slowly()
    const s = make()
    void s.save({ tidy: false })
    void s.save({ keepTags: true })
    await calls[0].answer()
    await calls[1].refuse()
    expect(s.current).toEqual({ ...settings, tidy: false })
  })

  it('takes a new folder while a change is on its way', async () => {
    const calls = slowly()
    const s = make()
    void s.save({ tidy: false })
    s.takeFolders({ ...settings, historyDir: 'D:\\Speech' })
    expect(s.current).toMatchObject({ tidy: false, historyDir: 'D:\\Speech' })
    void s.save({ keepTags: true })
    await calls[0].answer({ historyDir: 'D:\\Speech' })
    expect(calls[1].sent).toEqual({ ...settings, tidy: false, keepTags: true, historyDir: 'D:\\Speech' })
  })
})

describe('History', () => {
  const clip = (id: string, created = 0) => ({ id, name: id, created }) as Clip
  const info: HistoryInfo = { folder: 'E:\\', bytes: 1, clips: 1, freeBytes: 1e12 }
  const away = Object.assign(new Error('x'), { cause: { Message: "Can't open E:\\. Check that its drive is connected." } })

  it('says quietly that the folder is away and recovers with the next look', async () => {
    api.history.info.mockResolvedValue(info)
    api.history.list.mockResolvedValueOnce([clip('a', 1), clip('b', 2)]).mockRejectedValueOnce(away).mockResolvedValueOnce([clip('c')])
    const h = new History()
    await h.load()
    expect(h.clips.map((c) => c.id)).toEqual(['b', 'a'])
    await h.load()
    expect(h.problem?.message).toBe("Can't open E:\\. Check that its drive is connected.")
    expect(h.info, 'old numbers would mislead').toBeUndefined()
    expect(ui.error).toBeNull()
    await h.load()
    expect(h.problem).toBeUndefined()
    expect(h.clips.map((c) => c.id)).toEqual(['c'])
  })

  it('reads everything again when a clip changes after the folder was away', async () => {
    api.history.list.mockRejectedValueOnce(away).mockResolvedValue([clip('a'), clip('new')])
    api.history.info.mockResolvedValue(info)
    const h = new History()
    await h.load()
    await h.refresh('new')
    expect(h.problem).toBeUndefined()
    expect(h.clips).toHaveLength(2)
  })

  it('keeps what changed while an older list was on its way', async () => {
    const answers: ((clips: Clip[]) => void)[] = []
    api.history.list.mockImplementation(() => new Promise((done) => answers.push(done)))
    api.history.info.mockResolvedValue(info)
    const h = new History()
    const loading = h.load()
    h.upsert(clip('new', 2))
    answers[0]([clip('old', 1)])
    await vi.waitFor(() => expect(answers).toHaveLength(2))
    answers[1]([clip('old', 1), clip('new', 2)])
    await loading
    expect(h.clips.map((c) => c.id)).toEqual(['new', 'old'])
  })

  it('still lists the clips when the free space is unknown', async () => {
    api.history.list.mockResolvedValue([clip('a')])
    api.history.info.mockRejectedValue(new Error('no such call on this drive'))
    const h = new History()
    await h.load()
    expect(h.clips).toHaveLength(1)
    expect(h.problem).toBeUndefined()
    expect(h.space).toBe('fine')
    expect(ui.error).toBeNull()
  })
})

it('looks at the presets again when one could not be changed', async () => {
  const p = { id: 'a', name: 'A' } as Preset
  api.presets.list.mockResolvedValueOnce({ list: [p], damaged: [] }).mockResolvedValue({ list: [], damaged: [] })
  api.presets.save.mockRejectedValue(new Error('no such file'))
  const presets = new Presets()
  await presets.load()
  expect(await presets.rename(p, 'B')).toBe(false)
  expect(ui.error?.title).toBe('The preset could not be renamed')
  expect(presets.list, 'its file is gone').toEqual([])
})

it('says once that nothing arrives', () => {
  ui.toasts = []
  const news = (state: string) => downloads.onUpdate({ model: 'm', choice: {}, state, done: 5, total: 9, rate: 0, file: '', error: '' } as DownloadUpdate)
  for (const state of ['running', 'waiting', 'waiting']) news(state)
  expect(ui.toasts.map((t) => t.text)).toEqual(["Can't reach the server. Trying again…"])
  expect(downloads.active.m.state).toBe('waiting')
  news('running')
  news('waiting')
  expect(ui.toasts).toHaveLength(2)
})
