import { api } from '../lib/api'
import { maxTakes } from '../lib/takes'
import type { ClonedVoice, Microphones, NewVoice, ReadingScript, RecordingUpdate, Take } from '../lib/types'
import { player } from './player.svelte'
import { sampler } from './sampler.svelte'
import { ui } from './ui.svelte'
import { voices } from './voices.svelte'

const loudFor = 1500 // ms the warning stays, so that it can be read
const faint = 0.005 // the hiss of a microphone stays below this level, speech does not

/** The microphone and the recordings that are not a voice yet. */
export class Recorder {
  state = $state<'off' | 'starting' | 'on' | 'stopping'>('off')
  seconds = $state(0)
  level = $state(0)
  loud = $state(false)
  /** Seconds since the microphone last heard something. */
  silence = $state(0)

  /** Undefined until they were looked up. */
  microphones = $state.raw<Microphones>()
  scripts = $state.raw<ReadingScript[]>([])
  takes = $state.raw<Take[]>([])
  /** Set while a sound file is read and checked. */
  adding = $state(false)

  room = $derived(maxTakes - this.takes.length)

  #soundAt = 0 // when the microphone last heard something, in seconds of the recording
  #heard = false // the present recording has sent news
  #quiet: ReturnType<typeof setTimeout> | undefined

  /** Reads what is there. Takes outlive the dialog and the app. */
  async open() {
    await Promise.all([
      this.findTakes(),
      ui.try('The texts to read aloud could not be loaded', async () => (this.scripts = await api.voices.scripts())),
    ])
  }

  async findTakes() {
    await ui.try('Your recordings could not be read', async () => (this.takes = await api.voices.takes()))
  }

  async findMicrophones() {
    const found = await ui.try('The microphones could not be listed', () => api.voices.microphones())
    if (found) this.microphones = found
  }

  /** The system shows its own question. */
  async askPermission() {
    const found = await ui.try('The permission could not be asked for', () => api.voices.askMicrophone())
    if (found) this.microphones = found
  }

  async start(microphone: string, language: string): Promise<boolean> {
    if (this.state !== 'off') return false
    // or the microphone would hear it
    sampler.stop()
    player.pause()
    player.stopLive()
    this.state = 'starting'
    this.#heard = false
    this.level = this.silence = this.#soundAt = 0
    this.loud = false
    try {
      await api.voices.record(microphone, language)
    } catch (e) {
      this.state = 'off'
      ui.fail(e, 'The recording could not start')
      return false
    }
    this.state = 'on'
    return true
  }

  onUpdate(u: RecordingUpdate) {
    if (this.state !== 'on') return
    if (!u.active) {
      // The microphone went away or the time is up. Late news of an earlier recording is ignored.
      if (!this.#heard) return
      if (u.message) ui.toast(u.message, undefined, 15_000)
      void this.stop()
      return
    }
    this.#heard = true
    this.seconds = u.seconds
    this.level = u.level
    if (u.level > faint) this.#soundAt = u.seconds
    this.silence = u.seconds - this.#soundAt
    if (!u.loud) return
    this.loud = true
    clearTimeout(this.#quiet)
    this.#quiet = setTimeout(() => (this.loud = false), loudFor)
  }

  /** Ends the recording and keeps it as a take. */
  async stop() {
    if (this.state !== 'on') return
    this.state = 'stopping'
    const take = await ui.try('The recording could not be kept', () => api.voices.stopRecording())
    this.#ended()
    if (take) this.#add(take)
  }

  /** Ends the recording and forgets it. */
  async cancel() {
    if (this.state !== 'on') return
    this.state = 'stopping'
    await ui.try('The recording could not be stopped', () => api.voices.cancelRecording())
    this.#ended()
  }

  #ended() {
    this.state = 'off'
    this.seconds = 0
  }

  async openFile() {
    await this.#read(() => api.voices.openRecording())
  }
  /** Takes dropped files, as many as there is room for. */
  async addFiles(paths: string[]) {
    if (paths.length > this.room) ui.toast(`There is room for ${maxTakes} takes. Discard one to add another.`)
    for (const path of paths.slice(0, this.room)) await this.#read(() => api.voices.addRecording(path))
  }
  async #read(call: () => PromiseLike<Take | null>) {
    this.adding = true
    const take = await ui.try('The recording could not be opened', call)
    this.adding = false
    if (take) this.#add(take)
  }

  #add(take: Take) {
    this.takes = [...this.takes.filter((t) => t.id !== take.id), take]
  }

  async discard(take: Take) {
    sampler.stop()
    const gone = await ui.try('The take could not be discarded', async () => {
      await api.voices.discard(take.id)
      return true
    })
    if (gone) this.takes = this.takes.filter((t) => t.id !== take.id)
  }

  /** Makes a voice of a take. */
  async create(v: NewVoice): Promise<ClonedVoice | undefined> {
    sampler.stop()
    const voice = await ui.try('The voice could not be saved', () => api.voices.create(v))
    if (!voice) return undefined
    this.takes = this.takes.filter((t) => t.id !== v.take)
    await voices.load()
    return voice
  }
}

export const recorder = new Recorder()

/** Looks for takes that were not made into a voice yet, then opens the dialog. */
export async function openVoiceDialog() {
  await recorder.open()
  ui.open({ kind: 'add-voice' })
}
