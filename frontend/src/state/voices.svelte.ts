import { api } from '../lib/api'
import { problem, type Problem } from '../lib/errors'
import type { ClonedVoice } from '../lib/types'
import { ui } from './ui.svelte'

/** The voices the person has recorded, by name. */
export class Voices {
  list = $state.raw<ClonedVoice[]>([])
  /** Why the list cannot be read right now. */
  problem = $state.raw<Problem>()

  async load() {
    try {
      this.list = await api.voices.list()
      this.problem = undefined
    } catch (e) {
      console.warn('The cloned voices could not be read:', e)
      this.problem = problem(e, 'Your voices could not be read.')
    }
  }

  find(id: string): ClonedVoice | undefined {
    return this.list.find((v) => v.id === id)
  }

  async rename(v: ClonedVoice, name: string): Promise<boolean> {
    const renamed = await ui.try('The voice could not be renamed', () => api.voices.rename(v.id, name))
    if (renamed) await this.load()
    return renamed !== undefined
  }

  async remove(v: ClonedVoice): Promise<boolean> {
    try {
      await api.voices.remove(v.id)
    } catch (e) {
      ui.fail(e, 'The voice could not be deleted')
      return false
    }
    await this.load()
    return true
  }
}

export const voices = new Voices()
