import { api } from '../lib/api'
import type { Clip, HistoryInfo } from '../lib/types'
import { ui } from './ui.svelte'

const GB = 1e9

export type SpaceLevel = 'fine' | 'low' | 'critical'

export function spaceLevel(free: number): SpaceLevel {
  if (free < GB / 2) return 'critical'
  return free < 3 * GB ? 'low' : 'fine'
}

class History {
  clips = $state.raw<Clip[]>([])
  info = $state.raw<HistoryInfo>()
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

  async load() {
    const clips = await ui.try('The history could not be read', () => api.history.list())
    if (clips) this.clips = newestFirst(clips)
    await this.refreshInfo()
  }

  async refreshInfo() {
    this.info = (await ui.try('The history folder could not be read', () => api.history.info())) ?? this.info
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
    this.clips = newestFirst([clip, ...this.clips.filter((c) => c.id !== clip.id)])
  }

  async rename(clip: Clip, name: string): Promise<Clip | undefined> {
    const renamed = await ui.try('The clip could not be renamed', () => api.history.rename(clip.id, name))
    if (renamed) this.upsert(renamed)
    return renamed
  }

  async remove(clip: Clip): Promise<boolean> {
    try {
      await api.history.remove([clip.id])
    } catch (e) {
      ui.fail(e, 'The clip could not be deleted')
      return false
    }
    this.clips = this.clips.filter((c) => c.id !== clip.id)
    void this.refreshInfo()
    return true
  }

  async saveCopy(clip: Clip) {
    const path = await ui.try('The copy could not be saved', () => api.history.saveCopy(clip.id))
    if (path) ui.toast(`Saved a copy as ${path}`)
  }

  showInFolder(clip: Clip) {
    return ui.try('The folder could not be opened', () => api.history.showInFolder(clip.id))
  }
}

const newestFirst = (clips: Clip[]) => [...clips].sort((a, b) => b.created - a.created)

export const history = new History()
