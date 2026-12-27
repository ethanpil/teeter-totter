import { api } from '../lib/api'
import { problem, type Problem } from '../lib/errors'
import { sameSetup, setupOf } from '../lib/setup'
import type { Preset, Setup } from '../lib/types'
import { ui } from './ui.svelte'
import { workspace, type Names } from './workspace.svelte'

/** Models, voices and settings that were saved under a name. */
export class Presets {
  list = $state.raw<Preset[]>([])
  /** Ids of files that cannot be read. */
  damaged = $state.raw<string[]>([])
  /** Why the list cannot be read right now. */
  problem = $state.raw<Problem>()

  /** What is set on the main screen. */
  present = $derived(workspace.request && setupOf(workspace.request))
  /** The preset that is in use without a change. */
  active = $derived(this.present && this.list.find((p) => sameSetup(p.setup, this.present!)))

  async load() {
    try {
      const { list, damaged } = await api.presets.list()
      this.list = list
      this.damaged = damaged
      this.problem = undefined
    } catch (e) {
      console.warn('The presets could not be read:', e)
      this.problem = problem(e, "Couldn't load your presets")
    }
  }

  async create(name: string, setup: Setup, names: Names): Promise<boolean> {
    const { modelName, voiceName } = names
    const made = await this.#save({ id: '', name, created: 0, changed: 0, modelName, voiceName, setup }, "Couldn't save the preset")
    if (made) ui.toast('Preset saved')
    return made !== undefined
  }

  async rename(p: Preset, name: string): Promise<boolean> {
    return (await this.#save({ ...p, name }, "Couldn't rename the preset")) !== undefined
  }

  /** Replaces what a preset holds with what is set on the main screen. */
  async update(p: Preset) {
    if (!this.present) return
    const undo = () => void this.#save(p, "Couldn't undo the update")
    const done = await this.#save({ ...p, ...workspace.names, setup: this.present }, "Couldn't update the preset")
    if (done) ui.toast('Preset updated', { label: 'Undo', run: undo })
  }

  async #save(p: Preset, title: string): Promise<Preset | undefined> {
    const saved = await ui.try(title, () => api.presets.save(p))
    await this.load() // after a failure too: perhaps its file is gone
    return saved
  }

  /** Takes a preset, or the id of a file that cannot be read. */
  async remove(id: string): Promise<boolean> {
    try {
      await api.presets.remove(id)
    } catch (e) {
      ui.fail(e, "Couldn't delete the preset")
      return false
    } finally {
      await this.load()
    }
    return true
  }

  apply(p: Preset): boolean {
    return workspace.apply(p.setup, p, `“${p.name}”`)
  }

  /** The presets that speak with a copied voice. */
  using(clone: string): Preset[] {
    return this.list.filter((p) => p.setup.clone === clone)
  }
}

export const presets = new Presets()
