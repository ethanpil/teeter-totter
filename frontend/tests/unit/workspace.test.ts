import { expect, it, vi } from 'vitest'
import type { Model } from '../../src/lib/types'
import { kokoro, settings, supertonic } from './fixtures'

const status = vi.fn()
const list = vi.fn()
vi.mock('../../src/lib/api', () => ({
  api: {
    models: { list, status },
    settings: { get: async () => settings, uiState: async () => '' },
    system: { info: async () => ({}), machine: async () => ({}) },
    voices: { list: async () => [] },
  },
}))
vi.mock('../../src/state/theme.svelte', () => ({ theme: { set: () => {} } }))
const { workspace } = await import('../../src/state/workspace.svelte')

const having = (...installed: string[]): Model => ({ ...kokoro, installed })

it('hears of files that are found while it starts, and keeps the newest answer', async () => {
  let started = (_: Model[]) => {}
  list.mockReturnValue(new Promise<Model[]>((done) => (started = done)))
  status.mockResolvedValue(having('a'))
  const loading = workspace.load()
  void workspace.refreshModel(kokoro.spec.id)
  await new Promise((done) => setTimeout(done)) // the list was read before, but arrives after the news
  started([having()])
  await loading
  await vi.waitFor(() => expect(workspace.models[0].installed).toEqual(['a']))

  const answers: ((m: Model) => void)[] = []
  status.mockImplementation(() => new Promise((done) => answers.push(done)))
  void workspace.refreshModel(kokoro.spec.id)
  const last = workspace.refreshModel(kokoro.spec.id)
  await vi.waitFor(() => expect(answers).toHaveLength(1))
  answers[0](having('a', 'b'))
  await vi.waitFor(() => expect(answers).toHaveLength(2))
  answers[1](having('a', 'b', 'c'))
  await last
  expect(workspace.models[0].installed).toEqual(['a', 'b', 'c'])
})

it('chooses another model when the chosen one is gone after reloading', async () => {
  list.mockResolvedValue([kokoro, supertonic])
  await workspace.refreshModel('')
  workspace.chooseModel('supertonic')
  list.mockResolvedValue([kokoro])
  await workspace.refreshModel('')
  expect([workspace.model?.spec.id, workspace.selection?.choice.voice]).toEqual(['kokoro', 'heart'])
})
