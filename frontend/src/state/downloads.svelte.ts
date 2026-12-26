import { api } from '../lib/api'
import type { Choice, DownloadUpdate } from '../lib/types'
import { history } from './history.svelte'
import { ui } from './ui.svelte'
import { workspace } from './workspace.svelte'

/** Told while nothing arrives. Go goes on trying for a few minutes. */
export const noServer = "Can't reach the server. Trying again…"

/** Downloads in progress, by model. */
class Downloads {
  active = $state.raw<Record<string, DownloadUpdate>>({})

  async start(model: string, choice: Choice) {
    this.#set(model, { model, choice, state: 'running', done: 0, total: 0, rate: 0, file: '', error: '' })
    try {
      await api.models.download(model, choice)
    } catch (e) {
      this.#set(model, undefined)
      ui.fail(e, "Couldn't start the download")
    }
  }

  async cancel(model: string) {
    await ui.try("Couldn't stop the download", () => api.models.cancelDownload(model))
  }

  onUpdate(u: DownloadUpdate) {
    if (['running', 'waiting', 'verifying'].includes(u.state)) {
      if (u.state === 'waiting' && this.active[u.model]?.state !== 'waiting') ui.toast(noServer, undefined, 10_000)
      this.#set(u.model, u)
      return
    }
    this.#set(u.model, undefined)
    void workspace.refreshModel(u.model)
    void history.refreshInfo()
    const name = workspace.models.find((m) => m.spec.id === u.model)?.spec.name ?? u.model
    if (u.state === 'done') ui.toast(`${name} downloaded`)
    if (u.state === 'failed') ui.showProblem(`Couldn't download ${name}`, { message: u.error, details: u.file })
  }

  #set(model: string, u: DownloadUpdate | undefined) {
    const { [model]: _, ...rest } = this.active
    this.active = u ? { ...rest, [model]: u } : rest
  }
}

export const downloads = new Downloads()
