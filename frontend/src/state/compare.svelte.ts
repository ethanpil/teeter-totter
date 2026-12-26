import { api } from '../lib/api'
import { comparisons, distinctNotes, freePlace, gainFor, isMadeFrom, lowest, maxChoices, otherTexts, samePlace, type Comparison, type Entry } from '../lib/compare'
import { debounce } from '../lib/debounce'
import { problem } from '../lib/errors'
import { fetchFile } from '../lib/fetch'
import { count } from '../lib/format'
import { maxWaveformSeconds, readPeaks } from '../lib/peaks'
import { requestFor, sameSetup, setupOf } from '../lib/setup'
import type { Clip, Job, Outlook, Setup } from '../lib/types'
import { history } from './history.svelte'
import { finished, jobs } from './jobs.svelte'
import { player } from './player.svelte'
import { ui, type Toast } from './ui.svelte'
import { workspace, type Names } from './workspace.svelte'

const peakCount = 300

const without = <T>(all: Record<number, T>, place: number): Record<number, T> => {
  const { [place]: _, ...rest } = all
  return rest
}

/** Up to four voices that read the same text. The list itself is kept by the workspace. */
export class Compare {
  open = $state(false)
  /** What Go says about each choice, by place. */
  looks = $state.raw<Record<number, Outlook>>({})
  /** Why the last try failed, by place. */
  errors = $state.raw<Record<number, string>>({})
  /** The clips being made and waiting, by place. */
  making = $state.raw<Record<number, Job>>({})
  /** The places of the present run, and those of them that are not finished. */
  run = $state.raw<number[]>([])
  waiting = $state.raw<number[]>([])
  /** Set while the clips are played one after another. */
  inTurn = $state(false)
  /** By the address of the clip, which changes when the file does. */
  peaks = $state.raw<Record<string, number[]>>({})
  loudness = $state.raw<Record<string, number>>({})
  unmeasured = $state.raw<string[]>([])

  entries = $derived(workspace.comparison.entries)
  busy = $derived(this.waiting.length > 0)
  clips = $derived(
    Object.fromEntries(
      this.entries.flatMap((e) => {
        const clip = history.clips.find((c) => c.id === e.clip)
        return clip ? [[e.place, clip]] : []
      }),
    ) as Record<number, Clip>,
  )
  /** The clips that can be heard, in order. */
  audible = $derived(this.entries.flatMap((e) => (this.clips[e.place] && !this.clips[e.place].missing ? [this.clips[e.place]] : [])))
  /** The choice that is heard or was heard last. */
  current = $derived(this.entries.find((e) => e.clip !== '' && e.clip === player.clip?.id)?.place ?? 0)
  notes = $derived(distinctNotes(this.looks))
  otherTexts = $derived(otherTexts(this.looks))

  /** What there is still to do for the present text. */
  pending = $derived(this.entries.filter((e) => !this.isMade(e) && !this.looks[e.place]?.trouble))
  able = $derived(this.entries.filter((e) => !this.looks[e.place]?.trouble))
  /** Why no clip can be made right now, or "". */
  blocker = $derived.by(() => {
    if (this.entries.length < 2) return 'Add at least two choices first.'
    if (!workspace.draft.text.trim()) return 'Type or paste some text first.'
    if (jobs.busy) return 'A clip is being made. Wait until it is finished.'
    return this.able.length ? '' : 'None of these choices can be made yet. Each one says what is missing.'
  })
  /** Seconds until everything is finished, or undefined when there is no telling. */
  remaining = $derived.by(() => {
    let sum = 0
    for (const place of this.waiting) {
      const job = this.making[place]
      const left = job?.state === 'running' && job.remainSecs >= 0 ? job.remainSecs : (this.looks[place]?.spentSecs ?? -1)
      if (left < 0) return undefined
      sum += left
    }
    return sum
  })
  /** Which clip of the run it is, for example "Clip 2 of 3". */
  progress = $derived(`Clip ${this.run.length - this.waiting.length + 1} of ${this.run.length}`)
  percent = $derived.by(() => {
    const weight = (place: number) => Math.max(this.looks[place]?.spentSecs ?? 1, 0.1)
    const all = this.run.reduce((n, place) => n + weight(place), 0)
    const done = this.run.reduce((n, place) => n + weight(place) * (this.waiting.includes(place) ? (this.making[place]?.percent ?? 0) / 100 : 1), 0)
    return all > 0 ? (100 * done) / all : 0
  })

  /** Which choice was made fastest, and which one with the least memory. Only full clips of the same text can be told apart. */
  fastest = $derived(lowest(this.#figures((c) => c.rtf), 0.95))
  // The memory of the same model differs by up to a third from run to run.
  smallest = $derived(lowest(this.#figures((c) => c.peakMemory), 0.6))

  /** How much to turn the clip that is heard down, so that all are equally loud. */
  gain = $derived.by(() => {
    if (!ui.layout.matchLoudness || !this.current) return 1
    const known = this.audible.map((c) => this.loudness[c.url]).filter((l) => l !== undefined)
    return gainFor(this.loudness[player.clip!.url], known)
  })

  #expecting = false // the id of a new comparison comes with its first news
  #inspected = new Set<string>()
  #latest = 0
  #news = 0 // the last message
  #look = debounce(() => void this.#examine(), 250)

  isMade(e: Entry): boolean {
    return isMadeFrom(this.clips[e.place], { text: workspace.draft.text, tidy: workspace.settings.tidy, keepTags: workspace.settings.keepTags })
  }

  #figures(of: (c: Clip) => number): Record<number, number> {
    return Object.fromEntries(this.entries.filter((e) => this.isMade(e)).map((e) => [e.place, of(this.clips[e.place])]))
  }

  // ---- the list ------------------------------------------------------------

  show() {
    this.open = true
    ui.dismiss(this.#news)
  }
  close() {
    this.open = false
  }

  #set(entries: Entry[], group = workspace.comparison.group) {
    workspace.comparison = { group, entries: [...entries].sort((a, b) => a.place - b.place) }
  }

  /** Puts a choice on the list and says so. Without any text yet, that of the clip is taken. */
  add(from: Setup, { modelName, voiceName }: Names, text = '') {
    const setup = setupOf(from)
    const twin = this.entries.find((e) => sameSetup(e.setup, setup))
    if (twin) return this.#say(`This is choice ${twin.place} in Compare already.`)
    const place = freePlace(this.entries)
    if (!place) return this.#say(`Compare has room for ${maxChoices} choices. Remove one to add another.`)
    ui.dismiss(this.#news) // its Undo could want the same place
    this.#forget(place)
    this.#set([...this.entries, { place, setup, modelName, voiceName, clip: '' }])
    if (text && !workspace.draft.text.trim()) workspace.edit({ text })
    if (!this.open) this.#say(`Added to Compare, ${this.entries.length} of ${maxChoices}.`)
  }

  /** One message about the list is enough, so the newest replaces the one before. */
  #say(text: string, action?: Toast['action']) {
    ui.dismiss(this.#news)
    this.#news = ui.toast(text, action ?? (this.open ? undefined : { label: 'Open', run: () => this.show() }))
  }

  /** Adds what is set on the main screen. */
  addPresent() {
    if (workspace.request) this.add(workspace.request, workspace.names)
  }

  #forget(place: number) {
    this.looks = without(this.looks, place)
    this.errors = without(this.errors, place)
  }

  remove(e: Entry) {
    const kept = e.clip ? ' Its clip stays in the history.' : ''
    this.#forget(e.place)
    this.#set(this.entries.filter((x) => x.place !== e.place))
    // Another clip may be finished before Undo, so only this choice is put back.
    this.#say(`Choice ${e.place} was removed.${kept}`, { label: 'Undo', run: () => this.#set([...this.entries, e]) })
  }

  clear() {
    this.#replace([], '', 'The list is empty. The clips stay in the history.')
  }

  /** Changes the list in a way that can be undone. */
  #replace(entries: Entry[], group: string, message: string, text?: string) {
    const { comparison, draft } = workspace
    this.errors = {}
    this.#set(entries, group)
    if (text !== undefined) workspace.edit({ text })
    const undo = () => {
      workspace.comparison = comparison
      if (text !== undefined && workspace.draft.text === text) workspace.edit({ text: draft.text })
    }
    this.#say(message, { label: 'Undo', run: undo })
  }

  /** Brings an earlier comparison back, with its text. */
  reopen({ group, clips }: Comparison) {
    this.show()
    const { text } = clips[0].request
    const shown = text === workspace.draft.text && clips.every((c) => this.entries.some((e) => e.clip === c.id))
    if (shown) return
    if (this.busy) return this.#say('Wait until the clips are finished.')
    const entries = clips.map((c) => ({ place: c.place!, setup: setupOf(c.request), modelName: c.modelName, voiceName: c.voiceName, clip: c.id }))
    this.#replace(entries, group, `This comparison has ${count(entries.length, 'choice')}. Its text is back too.`, text)
  }

  /** Finds the clips that Go rescued after the app was closed in the middle of a comparison. */
  adopt() {
    const mine = comparisons(history.clips).find((c) => c.group === workspace.comparison.group)
    if (!mine) return
    const found = (e: Entry) => mine.clips.find((c) => c.place === e.place && sameSetup(setupOf(c.request), e.setup))
    this.#set(this.entries.map((e) => (e.clip ? e : { ...e, clip: found(e)?.id ?? '' })))
  }

  /** Takes the settings of a choice over to the main screen. */
  choose(e: Entry) {
    if (workspace.apply(e.setup, e, `Choice ${e.place} from Compare`)) this.close()
  }

  // ---- before the start ----------------------------------------------------

  /** Asks Go again what it thinks about the choices, a moment after the last change. */
  look() {
    this.#look()
  }

  async #examine() {
    const mine = ++this.#latest
    const { entries } = this
    const looks = await Promise.all(entries.map((e) => this.#examineOne(e)))
    if (mine !== this.#latest || entries !== this.entries) return
    this.looks = Object.fromEntries(entries.map((e, i) => [e.place, looks[i]]))
    // An own voice may have a new name, which has to stay when the voice is gone.
    const name = (i: number) => looks[i].voiceName || entries[i].voiceName
    if (entries.some((e, i) => e.voiceName !== name(i))) this.#set(entries.map((e, i) => ({ ...e, voiceName: name(i) })))
  }

  async #examineOne(e: Entry): Promise<Outlook> {
    try {
      return await api.synth.outlook(requestFor(e.setup, workspace.draft.text, workspace.settings))
    } catch (err) {
      console.error('A choice could not be checked:', err)
      const { message, details } = problem(err, 'This choice could not be checked.')
      const nothing = { missingBytes: 0, modelName: '', voiceName: '', sent: '', audioSecs: 0, spentSecs: -1, measured: false }
      return { ...nothing, trouble: 'choice' as Outlook['trouble'], problem: `${message} ${details}`.trim(), notes: [] }
    }
  }

  // ---- making the clips ----------------------------------------------------

  /** Makes the clips that are missing, or all of them again when none is. */
  async start() {
    if (this.blocker) return
    ui.dismiss(this.#news) // its Undo would take the new clips off the list
    const before = workspace.comparison
    const again = !this.pending.length
    const fresh = again || !this.entries.some((e) => this.isMade(e))
    const todo = again ? this.able : this.pending
    const places = todo.map((e) => e.place)
    player.pause()
    this.inTurn = false
    this.errors = {}
    const choices = todo.map((e) => ({ place: e.place, request: requestFor(e.setup, workspace.draft.text, workspace.settings) }))
    // A fair comparison has one text, so clips of another one leave the list.
    const kept = (e: Entry) => this.isMade(e) && !places.includes(e.place)
    this.#set(this.entries.map((e) => (kept(e) ? e : { ...e, clip: '' })), fresh ? '' : undefined)
    this.run = this.waiting = places
    this.#expecting = true
    const group = await jobs.run('The comparison could not start', () => api.synth.compare(workspace.comparison.group, choices))
    this.#expecting = false
    if (group !== undefined) return this.#set(this.entries, group)
    this.run = this.waiting = []
    workspace.comparison = before
  }

  /** Leaves out one clip. What is finished of it is kept. */
  async skip(place: number) {
    const job = this.making[place]
    if (job) await ui.try('The work could not be stopped', () => api.synth.cancel(job.id))
  }

  onUpdate(j: Job) {
    if (this.#expecting) this.#set(this.entries, j.group)
    const mine = j.group === workspace.comparison.group
    if (finished(j)) {
      this.making = without(this.making, j.place)
      this.waiting = this.waiting.filter((p) => p !== j.place)
      this.#ended(j, mine)
      if (!this.busy) this.#allEnded()
      return
    }
    this.making = { ...this.making, [j.place]: j }
    if (!this.waiting.includes(j.place)) {
      // The page was loaded again while Go went on.
      this.waiting = [...this.waiting, j.place]
      this.run = [...new Set([...this.run, j.place])]
    }
    jobs.follow(this.#active())
  }

  #active = () => {
    const all = Object.values(this.making)
    return all.find((j) => j.state !== 'queued') ?? all[0]
  }

  #ended(j: Job, mine: boolean) {
    jobs.describe(j)
    if (j.clip) history.upsert(j.clip)
    if (!mine) return
    if (j.clip) this.#set(this.entries.map((e) => (e.place === j.place ? { ...e, clip: j.clip!.id } : e)))
    if (j.state === 'failed') this.errors = { ...this.errors, [j.place]: j.error }
  }

  #allEnded() {
    const stopped = jobs.cancelling
    const all = this.run.length
    const failed = this.run.filter((place) => this.errors[place]).length
    this.run = []
    jobs.follow(undefined)
    if (this.open) return
    const show = { label: 'Show', run: () => this.show() }
    const problem = failed && `Couldn't generate ${failed === all ? 'the clips' : `${failed} of ${all} clips`}.`
    ui.toast(stopped ? 'Stopped. The finished clips were saved.' : problem || 'The comparison is ready.', show, 15_000)
  }

  // ---- listening -----------------------------------------------------------

  /** Plays a choice from about the place in the text where the last one is, or pauses it. */
  listen(place: number) {
    const clip = this.clips[place]
    if (!clip || clip.missing) return
    this.inTurn = false
    if (place === this.current) return player.toggle()
    const before = this.clips[this.current]
    const midway = before !== undefined && player.position > 0 && player.position < player.duration - 0.05
    void player.play(clip, midway ? samePlace(before.sections, clip.sections, player.position) : 0)
  }

  /** Goes to a second of a choice. */
  seek(place: number, seconds: number) {
    if (place === this.current) player.seek(seconds)
    else void player.play(this.clips[place], seconds)
  }

  toggle() {
    if (this.current) player.toggle()
    else this.playInTurn()
  }

  playInTurn() {
    if (!this.audible.length) return
    this.inTurn = true
    void player.play(this.audible[0], 0)
  }

  /** Called at the end of a clip. */
  next = () => {
    if (!this.inTurn) return
    const clip = this.audible[this.audible.findIndex((c) => c.id === player.clip?.id) + 1]
    if (clip) void player.play(clip, 0)
    else this.inTurn = false
  }

  /** Reads what the pictures and the equal loudness need, once for each file. */
  inspect() {
    const once = (what: string, { url }: Clip) => {
      const key = `${what} ${url}`
      const first = !this.#inspected.has(key)
      this.#inspected.add(key)
      return first
    }
    for (const clip of this.audible) {
      if (once('peaks', clip)) void this.#outline(clip)
      if (ui.layout.matchLoudness && once('loudness', clip)) void this.#measure(clip)
    }
  }

  async #outline({ url, seconds }: Clip) {
    if (seconds > maxWaveformSeconds) return
    try {
      const peaks = await readPeaks(await fetchFile(url), peakCount)
      this.peaks = { ...this.peaks, [url]: peaks }
    } catch (e) {
      console.warn('No waveform for this clip:', e) // playing reports its own errors
    }
  }

  async #measure({ id, url }: Clip) {
    try {
      const lufs = await api.history.loudness(id)
      this.loudness = { ...this.loudness, [url]: lufs }
    } catch (e) {
      console.warn('The loudness of a clip is not known:', e)
      this.unmeasured = [...this.unmeasured, url]
    }
  }
}

export const compare = new Compare()
