import { api } from '../lib/api'
import { problem, type Problem } from '../lib/errors'
import type { Clip, HistoryInfo } from '../lib/types'
import { ui } from './ui.svelte'
import { workspace } from './workspace.svelte'

const GB = 1e9

export type SpaceLevel = 'fine' | 'low' | 'critical'

export function spaceLevel(free: number): SpaceLevel {
  if (free < GB / 2) return 'critical'
  return free < 3 * GB ? 'low' : 'fine'
}

export class History {
  clips = $state.raw<Clip[]>([])
  info = $state.raw<HistoryInfo>()
  /** Why the folder cannot be read right now. */
  problem = $state.raw<Problem>()
  search = $state('')
  space = $derived(spaceLevel(this.info?.freeBytes ?? Infinity))
  found = $derived.by(() => {
    const words = this.search.toLowerCase().split(/\s+/).filter(Boolean)
    if (!words.length) return this.clips
    return this.clips.filter((c) => {
      const text = `${c.name} ${c.modelName} ${c.voiceName} ${c.request.text}`.toLowerCase()
      return words.every((w) => text.includes(w))
    })
  })

  /** How often the list has changed. */
  #changes = 0
  #set(clips: Clip[]) {
    this.#changes++
    this.clips = newestFirst(clips)
  }

  /** Looks at the folder again. This happens unasked all the time, so a failure is shown in the history pane instead of a dialog. */
  async load() {
    try {
      let clips: Clip[]
      let before: number
      do {
        before = this.#changes
        clips = await api.history.list()
      } while (before !== this.#changes) // it may have been read before the change
      this.#set(clips)
      this.problem = undefined
    } catch (e) {
      console.warn('The history could not be read:', e)
      this.problem = problem(e, "Couldn't open the History folder")
      this.info = undefined
      return
    }
    await this.refreshInfo()
  }

  /** The figures are only shown when they are known. */
  async refreshInfo() {
    if (this.problem) return this.load() // perhaps the folder is back
    try {
      this.info = await api.history.info()
    } catch (e) {
      console.warn('The size of the history is not known:', e)
      this.info = undefined
    }
  }

  async chooseFolder() {
    await workspace.chooseFolder(api.settings.chooseHistoryFolder)
    await this.load()
  }

  /** A clip was added, changed or removed on the Go side. */
  async refresh(id: string) {
    if (!id) return this.load()
    try {
      this.upsert(await api.history.get(id))
      await this.refreshInfo()
    } catch {
      await this.load() // it is gone; the list says what is left
    }
  }

  upsert(clip: Clip) {
    this.#set([clip, ...this.clips.filter((c) => c.id !== clip.id)])
  }

  async rename(clip: Clip, name: string): Promise<Clip | undefined> {
    const renamed = await ui.try("Couldn't rename the clip", () => api.history.rename(clip.id, name))
    if (renamed) this.upsert(renamed)
    return renamed
  }

  async remove(clip: Clip): Promise<boolean> {
    try {
      await api.history.remove([clip.id])
    } catch (e) {
      ui.fail(e, "Couldn't delete the clip")
      return false
    }
    this.#set(this.clips.filter((c) => c.id !== clip.id))
    void this.refreshInfo()
    return true
  }

  async saveCopy(clip: Clip) {
    const path = await ui.try("Couldn't save the copy", () => api.history.saveCopy(clip.id))
    if (path) ui.toast('Copy saved')
  }

  showInFolder(clip: Clip) {
    return ui.try("Couldn't open the folder", () => api.history.showInFolder(clip.id))
  }
}

const newestFirst = (clips: Clip[]) => [...clips].sort((a, b) => b.created - a.created)

export const history = new History()
