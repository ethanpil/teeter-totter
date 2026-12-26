import { beforeEach, describe, expect, it, vi } from 'vitest'
import { thinned } from '../../src/lib/peaks'
import { bestTake, isSoundFile, recordingAdvice, suggestName, trialText } from '../../src/lib/takes'
import { paragraphs } from '../../src/lib/terms'
import type { Take } from '../../src/lib/types'

const calls = vi.hoisted(() => ({
  record: vi.fn(), stopRecording: vi.fn(), cancelRecording: vi.fn(), addRecording: vi.fn(), create: vi.fn(), list: vi.fn(),
})) // prettier-ignore
vi.mock('../../src/lib/api', () => ({ api: { voices: calls } }))
vi.mock('../../src/state/sampler.svelte', () => ({ sampler: { stop: vi.fn() } }))
vi.mock('../../src/state/player.svelte', () => ({ player: { pause: vi.fn(), stopLive: vi.fn() } }))
const { Recorder } = await import('../../src/state/recorder.svelte')
const { ui } = await import('../../src/state/ui.svelte')
const { Voices } = await import('../../src/state/voices.svelte')

const take = (id: string, severities: string[] = []): Take => ({
  id, source: '', language: 'en', created: 0, seconds: 20, url: '', usable: !severities.includes('error'), peaks: [],
  findings: severities.map((severity) => ({ kind: severity, severity, message: '' })),
}) // prettier-ignore
const update = { active: true, seconds: 3, level: 0.4, loud: false, message: '' }

describe('takes', () => {
  it.each([
    [[take('a', ['warning']), take('b', ['info', 'info'])], 'b'],
    [[take('a'), take('b')], 'b'], // the newer one
    [[take('a', ['warning']), take('b', ['error'])], 'a'],
    [[take('a', ['error'])], undefined],
  ])('finds the best one', (takes, id) => expect(bestTake(takes)?.id).toBe(id))

  it('knows sound files and trial texts', () => {
    expect(['C:\\Übung\\a.WAV', 'a.mp3', 'a.wav.txt', 'wav'].map(isSoundFile)).toEqual([true, true, false, false])
    expect(trialText('pt-BR')).toMatch(/^Olá/)
    expect(trialText('ko')).toMatch(/^Hello/)
  })

  it.each([
    ['Tante Käthe.wav', 'Tante Käthe'],
    ['Jo\u0308rg.v2.mp3', 'Jörg.v2'], // as macOS writes it
    ['a'.repeat(80) + '.wav', 'a'.repeat(60)],
    [`${'word '.repeat(11)}another word.wav`, 'word '.repeat(11).trim()],
    [`${'word '.repeat(11)}ended and more.wav`, `${'word '.repeat(11)}ended`],
    ['😀'.repeat(61) + '.wav', '😀'.repeat(60)],
    ['', ''],
  ])('makes a name of %s', (file, name) => expect(suggestName(file)).toBe(name))

  it('gives advice while recording', () => {
    expect(recordingAdvice(4)).toMatch(/^Record at least/)
    expect(recordingAdvice(12, 2)).toMatch(/^Long enough/)
    expect(recordingAdvice(12, 5)).toMatch(/^No sound\./)
  })

  it('draws the peaks with any number of bars', () => {
    expect(thinned([0.1, 0.9, 0.2, 0.3], 2)).toEqual([0.9, 0.3])
    expect(thinned([0.5], 3)).toEqual([0.5, 0.5, 0.5])
    expect(thinned([], 3)).toEqual([])
  })
})

it('joins the wrapped lines of a licence and keeps its lists', () => {
  const line = 'This sentence was wrapped by whoever wrote the file, at about seventy'
  const found = paragraphs(`Some License\n\n${line}\n${line}\nletters.\n\n(a) first;\n(b) second.`)
  expect(found.map((p) => p.text)).toEqual(['Some License', `${line} ${line} letters.`, '(a) first;', '(b) second.'])
  expect(found.slice(2).map((p) => p.kind)).toEqual(['item', 'item'])
})

describe('Recorder', () => {
  beforeEach(() => {
    vi.resetAllMocks()
    ui.toasts = []
    ui.error = null
  })
  const started = async () => {
    const r = new Recorder()
    await r.start('usb', 'de')
    return r
  }

  it('keeps what it recorded', async () => {
    calls.stopRecording.mockResolvedValue(take('a'))
    const r = await started()
    r.onUpdate(update)
    expect(calls.record).toHaveBeenCalledWith('usb', 'de')
    expect([r.state, r.seconds, r.level]).toEqual(['on', 3, 0.4])
    await r.stop()
    expect([r.state, r.seconds]).toEqual(['off', 0])
    expect(r.takes.map((t) => t.id)).toEqual(['a'])
  })

  it('can be stopped while the microphone still opens', async () => {
    let opened = () => {}
    calls.record.mockReturnValue(new Promise<void>((done) => (opened = done)))
    calls.stopRecording.mockResolvedValue(take('a'))
    const r = new Recorder()
    void r.start('usb', 'de')
    const stopped = r.stop()
    opened()
    await stopped
    expect([r.state, r.takes.map((t) => t.id)]).toEqual(['off', ['a']])
  })

  it('does not start over when it is stopped meanwhile', async () => {
    let cancelled = () => {}
    calls.cancelRecording.mockReturnValue(new Promise<void>((done) => (cancelled = done)))
    const r = await started()
    const over = r.startOver('usb', 'de')
    void r.stop()
    cancelled()
    await over
    expect([r.state, calls.record.mock.calls.length]).toEqual(['off', 1])
    await r.start('usb', 'de')
    await r.startOver('usb', 'de')
    expect([r.state, calls.record.mock.calls.length]).toEqual(['on', 3])
  })

  it('counts the silence, and nothing after a recording that could not be kept', async () => {
    const r = await started()
    for (const [seconds, level] of [[2, 0], [4, 0.001], [5, 0.2], [8, 0.002]]) r.onUpdate({ ...update, seconds, level }) // prettier-ignore
    expect(r.silence).toBe(3)
    calls.stopRecording.mockRejectedValue(new Error('nothing was recorded'))
    await r.stop()
    expect([r.state, r.seconds, r.takes]).toEqual(['off', 0, []])
  })

  it('fetches a recording that ended by itself, and says why', async () => {
    calls.stopRecording.mockResolvedValue(take('a'))
    const r = await started()
    r.onUpdate(update)
    r.onUpdate({ ...update, active: false, message: 'The microphone was disconnected.' })
    await vi.waitFor(() => expect(r.takes).toHaveLength(1))
    expect(ui.toasts[0].text).toBe('The microphone was disconnected.')
  })

  it('ignores late news of the recording before', async () => {
    const r = await started()
    r.onUpdate({ ...update, active: false })
    expect(r.state).toBe('on')
    expect(calls.stopRecording).not.toHaveBeenCalled()
  })

  it('can be used again after a failure', async () => {
    calls.record.mockRejectedValueOnce(new Error('busy'))
    const r = new Recorder()
    expect(await r.start('', 'en')).toBe(false)
    expect([r.state, ui.error?.problem.details]).toEqual(['off', expect.stringContaining('busy')])
    expect(await r.start('', 'en')).toBe(true)
    calls.cancelRecording.mockRejectedValueOnce(new Error('gone'))
    await r.cancel()
    expect([r.state, r.takes]).toEqual(['off', []])
  })

  it('takes no more files than there is room for', async () => {
    calls.addRecording.mockImplementation(async (path: string) => take(path))
    const r = new Recorder()
    await r.addFiles(['1.wav', '2.wav', '3.wav', '4.wav'])
    expect(r.takes.map((t) => t.id)).toEqual(['1.wav', '2.wav', '3.wav'])
    expect(ui.toasts).toHaveLength(1)
  })

  it('turns a take into a voice', async () => {
    const r = new Recorder()
    r.takes = [take('a'), take('b')]
    calls.create.mockResolvedValue({ id: 'v' })
    calls.list.mockResolvedValue([])
    expect(await r.create({ take: 'a', name: 'Me', language: 'en', level: true, agreed: true })).toEqual({ id: 'v' })
    expect(r.takes.map((t) => t.id)).toEqual(['b'])
  })
})

it('says why the voices cannot be read, and recovers', async () => {
  const v = new Voices()
  calls.list.mockRejectedValueOnce(new Error('locked')).mockResolvedValueOnce([{ id: 'a', name: 'Anna' }])
  await v.load()
  expect(v.problem?.details).toContain('locked')
  await v.load()
  expect([v.problem, v.find('a')?.name]).toEqual([undefined, 'Anna'])
})
