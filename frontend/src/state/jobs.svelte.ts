import { api } from '../lib/api'
import { incompleteParts } from '../lib/format'
import type { Clip, Job, Trace } from '../lib/types'
import { history } from './history.svelte'
import { player } from './player.svelte'
import { ui } from './ui.svelte'
import { workspace } from './workspace.svelte'

/** What the Debug tab shows. */
export interface Report {
  title: string
  trace: Trace | null
  error: string
}

export const finished = (j: Job) => j.state === 'done' || j.state === 'cancelled' || j.state === 'failed'

const redoFailed = 'This part could not be made again'

function stopped(j: Job): string {
  if (j.redo) return 'Stopped. The clip was not changed.'
  const parts = j.clip?.sections.length ?? 0
  if (parts === 0) return 'Stopped. Nothing was saved.'
  return parts === 1 ? 'Stopped. The finished part was saved.' : `Stopped. The ${parts} finished parts were saved.`
}

function sameAsBefore(clip: Clip) {
  const teach = { label: 'Teach a pronunciation', run: () => ui.open({ kind: 'pronounce', word: '' }) }
  ui.toast(`This part sounds the same as before, as it always does with ${clip.modelName}. Teach a pronunciation to change it.`, teach)
}

/** The model lost its way, so some of the text may not have been spoken. */
function wordsMissing(clip: Clip) {
  const first = clip.sections.findIndex((s) => s.incomplete)
  const show = { label: `Show part ${first + 1}`, run: () => player.show(clip, first) }
  const text = `Words may be missing ${incompleteParts(clip.sections)}. Listen to it, and make it again if they are.`
  ui.toast(text, clip.sections.length > 1 ? show : undefined)
}

/** The clip being made. */
class Jobs {
  current = $state.raw<Job>()
  /** The clip of which a part is made again. */
  changing = $state('')
  /** From the click until the first news from Go. */
  starting = $state(false)
  cancelling = $state(false)
  report = $state.raw<Report>()
  busy = $derived(this.starting || this.current !== undefined)
  /** Why a copied voice cannot say a few words right now, or "". */
  previewBlocker = $derived(workspace.cloneBlocker || (this.busy ? 'A clip is being made. Wait until it is finished.' : ''))

  async generate() {
    const request = workspace.request
    if (!request || this.busy) return
    player.stopLive()
    if (request.autoplay) player.pause()
    await this.run('The clip could not be made', () => api.synth.generate(request))
  }

  async redo(clip: Clip, section: number, newSeed = true) {
    if (this.busy) return
    player.pause()
    this.changing = clip.id
    await this.run(redoFailed, () => api.synth.redo(clip.id, section, newSeed))
  }

  /** Starts work on the Go side and returns its id, or undefined after an error. */
  async run(title: string, call: () => PromiseLike<string>): Promise<string | undefined> {
    this.starting = true
    this.cancelling = false
    player.making = true
    const id = await ui.try(title, call)
    if (id === undefined) {
      player.madeIt()
      this.changing = ''
    }
    this.starting = false
    return id
  }

  /** Stops the clip being made, or the whole comparison it belongs to. */
  async cancel() {
    const id = this.current?.group || this.current?.id
    if (!id) return
    this.cancelling = true
    player.stopLive()
    try {
      await api.synth.cancel(id)
    } catch (e) {
      this.cancelling = false
      ui.fail(e, 'The work could not be stopped')
    }
  }

  /** Shows the progress of a comparison. Without a job, it has ended. */
  follow(j: Job | undefined) {
    this.current = j
    if (j) return
    this.cancelling = false
    player.madeIt()
    void history.refreshInfo()
  }

  /** Keeps how a job went for the Debug tab. */
  describe(j: Job) {
    this.report = {
      title: j.clip?.name ?? workspace.models.find((m) => m.spec.id === j.model)?.spec.name ?? j.model,
      trace: j.trace ?? j.clip?.trace ?? null,
      error: j.trace?.errorDetail || j.error,
    }
  }

  onUpdate(j: Job) {
    if (!finished(j)) {
      this.current = j
      return
    }
    const deleted = j.redo && j.state === 'cancelled' && !history.clips.some((c) => c.id === this.changing)
    this.current = undefined
    this.changing = ''
    this.cancelling = false
    player.madeIt()
    void history.refreshInfo()
    if (deleted) return // whoever deleted the clip knows
    this.describe(j)
    if (j.clip) this.#take(j.clip, j.redo)
    if (j.clip && j.trace?.unchanged) sameAsBefore(j.clip)
    // Both, because a part that could not be saved is in the trace, but not in the clip.
    if (j.clip && j.trace?.sections.some((s) => s.incomplete) && incompleteParts(j.clip.sections)) wordsMissing(j.clip)
    if (j.state === 'cancelled') ui.toast(stopped(j))
    if (j.state === 'failed') {
      const message = j.redo ? `${j.error} The clip was not changed.` : j.error
      ui.showProblem(j.redo ? redoFailed : 'The clip could not be made', { message, details: j.trace?.errorDetail ?? '' })
    }
  }

  /** Puts a finished clip on the screen, unless another one is being heard. */
  #take(clip: Clip, redo: boolean) {
    history.upsert(clip)
    if (player.playing && player.clip?.id !== clip.id) ui.toast(`${clip.name} is ready.`, { label: 'Play', run: () => void player.play(clip) })
    else player.load(clip)
    // The name was for this clip. The next one would only get a number behind it.
    if (!redo && workspace.draft.filename.trim() === clip.request.filename) workspace.edit({ filename: '' })
  }

  /** Shows how an older clip was made. */
  async explain(clip: Clip) {
    const full = clip.trace ? clip : await ui.try('The details of this clip could not be read', () => api.history.get(clip.id))
    if (full) this.report = { title: full.name, trace: full.trace ?? null, error: '' }
  }
}

export const jobs = new Jobs()
