import { api } from '../lib/api'
import type { Choice, DownloadUpdate } from '../lib/types'
import { history } from './history.svelte'
import { ui } from './ui.svelte'
import { workspace } from './workspace.svelte'

/** Downloads in progress, by model. */
class Downloads {
  active = $state.raw<Record<string, DownloadUpdate>>({})

  async start(model: string, choice: Choice) {
    this.#set(model, { model, choice, state: 'running', done: 0, total: 0, rate: 0, file: '', error: '' })
    try {
      await api.models.download(model, choice)
    } catch (e) {
      this.#set(model, undefined)
      ui.fail(e, 'The download could not start')
    }
  }

  async cancel(model: string) {
    await ui.try('The download could not be stopped', () => api.models.cancelDownload(model))
  }

  onUpdate(u: DownloadUpdate) {
    if (u.state === 'running' || u.state === 'verifying') {
      this.#set(u.model, u)
      return
    }
    this.#set(u.model, undefined)
    void workspace.refreshModel(u.model)
    void history.refreshInfo()
    const name = workspace.models.find((m) => m.spec.id === u.model)?.spec.name ?? u.model
    if (u.state === 'done') ui.toast(`${name} is ready to use.`)
    if (u.state === 'failed') ui.showProblem(`${name} was not downloaded`, { message: u.error, details: u.file })
  }

  #set(model: string, u: DownloadUpdate | undefined) {
    const { [model]: _, ...rest } = this.active
    this.active = u ? { ...rest, [model]: u } : rest
  }
}

export const downloads = new Downloads()
