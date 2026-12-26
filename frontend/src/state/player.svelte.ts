import { api } from '../lib/api'
import { fetchFile, soundType } from '../lib/fetch'
import { maxWaveformSeconds, readPeaks } from '../lib/peaks'
import type { Clip, Section } from '../lib/types'
import { ui } from './ui.svelte'

/** Sound that Go plays while the clip is still being made. */
interface Live {
  seconds: number
  peak: number
  paused: boolean
}

const peakCount = 600
const liveSilence = 800 // ms without a level before live sound counts as finished

class Player {
  clip = $state.raw<Clip>()
  playing = $state(false)
  position = $state(0)
  duration = $state(0)
  peaks = $state.raw<number[]>([])
  live = $state.raw<Live | null>(null)
  /** Set while a clip is being made: live sound may pause to wait for more. */
  making = false
  /** Called when a clip was played to its end. */
  onEnd: () => void = () => {}

  section = $derived.by<{ index: number; part: Section } | undefined>(() => {
    const parts = this.clip?.sections ?? []
    let index = parts.length - 1
    while (index > 0 && parts[index].start > this.position + 0.01) index--
    return index >= 0 ? { index, part: parts[index] } : undefined
  })

  #audio = new Audio()
  #volume = 1
  #gain = 1
  /** Address of the loaded clip. It changes when the file does. */
  #version = ''
  #blob = ''
  #liveTimer: ReturnType<typeof setTimeout> | undefined

  constructor() {
    const a = this.#audio
    a.preload = 'metadata'
    a.addEventListener('play', () => {
      this.playing = true
      this.#follow()
    })
    a.addEventListener('pause', () => (this.playing = false))
    a.addEventListener('ended', () => {
      this.playing = false
      this.onEnd()
    })
    a.addEventListener('timeupdate', () => this.#readPosition())
    a.addEventListener('loadedmetadata', () => {
      if (Number.isFinite(a.duration)) this.duration = a.duration
      if (this.position > 0) a.currentTime = this.position
    })
    a.addEventListener('error', () => void this.#onError())
  }

  /** timeupdate comes four times a second; the playhead should glide. */
  #follow = () => {
    if (!this.playing) return
    this.#readPosition()
    requestAnimationFrame(this.#follow)
  }

  /** Until a file is loaded, position says where it is going to start. */
  #readPosition() {
    if (this.#audio.readyState > 0) this.position = this.#audio.currentTime
  }

  /** Another version of the same clip starts at the part that was chosen. */
  load(clip: Clip | undefined) {
    const version = clip && !clip.missing ? clip.url : ''
    const part = clip?.id === this.clip?.id ? this.section?.index : undefined
    this.clip = clip
    if (version === this.#version) return
    this.#version = version
    this.#audio.pause()
    this.playing = false // the pause event gets lost when the source changes
    this.position = (part !== undefined && clip?.sections[part]?.start) || 0
    this.duration = clip?.seconds ?? 0
    this.peaks = []
    this.#dropBlob()
    if (!version) {
      this.#audio.removeAttribute('src')
      return
    }
    this.#audio.src = version
    if (clip!.seconds <= maxWaveformSeconds) void this.#loadPeaks(version)
  }

  async #loadPeaks(version: string) {
    try {
      const file = await fetchFile(version)
      const peaks = await readPeaks(file, peakCount)
      if (version === this.#version) this.peaks = peaks
    } catch (e) {
      // The plain bar stays; playing reports its own errors.
      console.warn('No waveform for this clip:', e)
    }
  }

  /**
   * Some webviews cannot stream media from the app's own address and answer
   * "not supported". Then the file is fetched once and played from memory.
   */
  async #onError() {
    const version = this.#version
    const { error } = this.#audio
    if (!version || !error) return
    if (this.#blob || error.code !== MediaError.MEDIA_ERR_SRC_NOT_SUPPORTED) {
      ui.showProblem("Couldn't play the clip", {
        message: 'The file may be damaged. Generate the clip again.',
        details: `${error.message} (media error ${error.code})`,
      })
      return
    }
    try {
      const file = await fetchFile(version)
      if (version !== this.#version) return
      this.#blob = URL.createObjectURL(new Blob([file], { type: soundType(version) }))
      const resume = this.playing
      this.#audio.src = this.#blob
      if (resume) await this.#audio.play()
    } catch (e) {
      ui.fail(e, "Couldn't play the clip")
    }
  }

  #dropBlob() {
    if (this.#blob) URL.revokeObjectURL(this.#blob)
    this.#blob = ''
  }

  toggle() {
    if (this.live) {
      const paused = !this.live.paused
      this.live = { ...this.live, paused }
      if (!paused) this.#watchLive()
      void ui.try(`Couldn't ${paused ? 'pause' : 'play'} the clip`, () => api.synth.pauseLive(paused))
      return
    }
    if (this.playing) this.#audio.pause()
    else void this.play()
  }

  /** Goes on where it stopped, or begins at the given second. */
  async play(clip = this.clip, at?: number) {
    if (!clip || clip.missing) return
    this.stopLive()
    this.load(clip)
    if (at !== undefined) this.seek(at)
    const version = this.#version
    try {
      await this.#audio.play()
    } catch (e) {
      // Another clip was chosen, or the error event above deals with it.
      const expected = version !== this.#version || (e instanceof DOMException && (e.name === 'AbortError' || e.name === 'NotSupportedError'))
      if (!expected) ui.fail(e, "Couldn't play the clip")
    }
  }

  /** Goes to the start of a part of a clip. */
  show(clip: Clip, part: number) {
    if (this.clip?.id !== clip.id) this.load(clip)
    this.seek(clip.sections[part].start)
  }

  seek(seconds: number) {
    if (!this.clip || this.clip.missing) return
    this.stopLive()
    this.position = Math.min(Math.max(0, seconds), this.duration)
    this.#audio.currentTime = this.position
  }

  pause() {
    this.#audio.pause()
  }

  setVolume(v: number) {
    this.#volume = v
    this.#audio.volume = v * this.#gain
  }

  /** Turns finished clips down, from 1 for as they are to 0. Live sound stays as it is. */
  setGain(gain: number) {
    this.#gain = gain
    this.#audio.volume = this.#volume * gain
  }

  /** One level of the sound Go is playing. It gives way to a clip that was chosen meanwhile. */
  onLevel(seconds: number, peak: number) {
    if (this.live?.paused) return
    if (!this.#audio.paused) {
      this.#silenceLive()
      return
    }
    this.live = { seconds, peak, paused: false }
    this.#watchLive()
  }

  #watchLive() {
    clearTimeout(this.#liveTimer)
    this.#liveTimer = setTimeout(() => {
      if (this.live?.paused) return
      if (this.making) this.live = this.live && { ...this.live, peak: 0 }
      else this.live = null
    }, liveSilence)
  }

  /** Call when the clip is finished, so that live sound that already ended is noticed. */
  madeIt() {
    this.making = false
    if (this.live) this.#watchLive()
  }

  stopLive() {
    if (!this.live) return
    clearTimeout(this.#liveTimer)
    this.live = null
    this.#silenceLive()
  }
  #silenceLive() {
    void ui.try("Couldn't stop the clip", () => api.synth.stopLive())
  }
}

export const player = new Player()
