import { beforeEach, expect, it, vi } from 'vitest'
import type { Clip, Job } from '../../src/lib/types'

vi.mock('../../src/lib/api', () => ({ api: {} }))
vi.mock('../../src/state/history.svelte', () => ({ history: { clips: [], upsert: vi.fn(), refreshInfo: vi.fn() } }))
vi.mock('../../src/state/player.svelte', () => ({ player: { load: vi.fn(), madeIt: vi.fn(), show: vi.fn() } }))
vi.mock('../../src/state/workspace.svelte', () => ({ workspace: { models: [], draft: { filename: '' }, cloneBlocker: '', edit: vi.fn() } }))
const { jobs } = await import('../../src/state/jobs.svelte')
const { player } = await import('../../src/state/player.svelte')
const { ui } = await import('../../src/state/ui.svelte')

beforeEach(() => {
  ui.toasts = []
  ui.error = null
})

const parts = (...incomplete: boolean[]) => incomplete.map((i) => ({ incomplete: i }))
const finish = (state: string, saved: boolean[], spoken = saved) => {
  const clip = { id: 'c', name: 'c.wav', sections: parts(...saved), request: { filename: '' } } as unknown as Clip
  jobs.onUpdate({ id: 'j', state, model: 'm', redo: false, error: 'disk full', clip, trace: { sections: parts(...spoken) } } as unknown as Job)
  return clip
}

it('offers the first part that may lack words', () => {
  const clip = finish('done', [false, true, true])
  expect(ui.toasts.map((t) => t.text)).toEqual(['Words may be missing in parts 2 and 3. Listen to it, and make it again if they are.'])
  ui.toasts[0].action?.run()
  expect(player.show).toHaveBeenCalledWith(clip, 1)
})

it('says nothing about a part that could not be saved', () => {
  finish('failed', [false, false], [false, false, true])
  expect(ui.toasts).toEqual([])
  expect(ui.error?.problem.message).toBe('disk full')
})
