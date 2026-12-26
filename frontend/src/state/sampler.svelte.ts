import { api } from '../lib/api'
import { fetchFile, soundType } from '../lib/fetch'
import type { Request } from '../lib/types'
import { player } from './player.svelte'
import { ui } from './ui.svelte'

/** Plays recordings and previews of voices, one at a time. Clips have the player. */
class Sampler {
  /** What is being fetched or made, and what is heard: names chosen by the buttons. */
  loading = $state('')
  playing = $state('')
  /** How much was heard, 0 to 1. */
  progress = $state(0)

  #audio = new Audio()
  #blob = ''
  #turn = 0
  #making?: { cancel: () => void }

  constructor() {
    this.#audio.addEventListener('ended', () => this.stop())
  }

  /** Plays a recording, or stops it. */
  recording(name: string, url: string) {
    return this.#toggle(name, 'recording', () => url)
  }

  /** Speaks a text without keeping the clip, or stops doing so. */
  preview(name: string, request: Request) {
    return this.#toggle(name, 'preview', () => {
      const making = api.voices.preview(request)
      this.#making = { cancel: () => void making.cancel() }
      return making
    })
  }

  async #toggle(name: string, what: 'recording' | 'preview', find: () => string | PromiseLike<string>) {
    const again = this.playing === name || this.loading === name
    this.stop()
    if (again) return
    player.pause()
    player.stopLive()
    this.loading = name
    const mine = this.#turn
    try {
      const url = await find()
      const file = await fetchFile(url)
      if (mine !== this.#turn) return
      this.#making = undefined
      this.#blob = URL.createObjectURL(new Blob([file], { type: soundType(url) }))
      this.#audio.src = this.#blob
      this.#audio.volume = ui.layout.volume
      await this.#audio.play()
      if (mine !== this.#turn) return
      this.loading = ''
      this.playing = name
      this.#follow()
    } catch (e) {
      if (mine !== this.#turn) return // stopped on purpose
      this.stop()
      ui.fail(e, `Couldn't play the ${what}`)
    }
  }

  #follow = () => {
    if (!this.playing) return
    const { currentTime, duration } = this.#audio
    this.progress = duration > 0 ? currentTime / duration : 0
    requestAnimationFrame(this.#follow)
  }

  stop() {
    this.#turn++
    this.#making?.cancel()
    this.#making = undefined
    this.#audio.pause()
    this.loading = this.playing = ''
    this.progress = 0
    if (this.#blob) URL.revokeObjectURL(this.#blob)
    this.#blob = ''
  }
}

export const sampler = new Sampler()
