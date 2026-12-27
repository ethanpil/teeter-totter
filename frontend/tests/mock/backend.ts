import type * as core from '$go/core/models.js'
import { JobState, Trouble } from '$go/core/models.js'
import type { DownloadPlan, HistoryInfo } from '$go/app/models.js'
import { specs } from './specs'
import type { Service } from './transport'
import { loudness, makeClip, sampleClips, sampleComparison, samplePresets } from './samples'
import { sampleVoices, scripts, takeOf } from './voices'

const wait = (ms: number) => new Promise((done) => setTimeout(done, ms))
const GB = 1e9

/** What a Go core.UserError looks like after it crossed over. */
function userError(message: string, cause = '') {
  const e = new Error(cause ? `${message}: ${cause}` : message)
  ;(e as { cause?: unknown }).cause = { Message: message, Cause: {} }
  return e
}

const fits: Record<string, core.Fit> = {
  good: { level: 'good', message: '', suggestion: '', needBytes: 0, measured: false },
  slow: { level: 'slow', message: '1 min of speech takes about 1.8 min', suggestion: '', needBytes: 0, measured: false },
  busy: { level: 'busy', message: 'Needs 1.5 GB of free memory, but 1.1 GB is free. Close some apps.', suggestion: '', needBytes: 0, measured: false },
  blocked: {
    level: 'blocked', message: 'Needs about 8 GB of memory, but this computer has 7.8 GB. Try Kokoro 82M.',
    suggestion: 'kokoro', needBytes: 8 * GB, measured: false,
  }, // prettier-ignore
}
const fitOf: Record<string, string> = { supertonic: 'slow', chatterbox: 'slow', qwen: 'blocked' }

const matches = (filter: string[] | null | undefined, v: string) => !filter?.length || filter.includes(v)

const designsVoice = (s: core.ModelSpec, variant: string) => s.capabilities.voiceDesign || !!s.variants?.find((v) => v.id === variant)?.voiceDesign

/** A clip on its way. */
interface Task {
  id: string
  request: core.SynthRequest
  redo: boolean
  group: string // of a comparison, or ""
  place: number
  finish: (parts: string[], partial: boolean) => core.Clip
}

/**
 * A stand-in for the Go side with believable timing. The address can ask for
 * special situations: ?first (first run), ?empty (no clips), ?full (disk almost
 * full), ?rescued (closed while working), ?update and ?source (new version), ?broken (the app cannot start), ?busy (little free
 * memory), ?pace=<ms>, ?ready=<model id> (downloaded, and not too large for this computer), ?nocloning (without the
 * file for copying voices), ?voices (some copied voices), ?mic=ask, denied or none, ?presets (some presets, two of
 * them with problems, and a damaged file), ?compared (a comparison in the history), ?fails=<model id> (its clips fail).
 */
export class Backend implements Service {
  emit: Service['emit'] = () => {}
  sendLevel: Service['sendLevel'] = () => {}
  calls: { name: string; args: unknown[] }[] = []
  /** Methods that fail for now, with the message for people. */
  failing = new Map<string, string>()

  models: core.ModelStatus[]
  clips: core.Clip[]
  settings: core.Settings
  uiState = sessionStorage.getItem('mock-ui') ?? ''
  free: number
  voices: core.ClonedVoice[]
  takes: core.Take[] = []
  access: string
  presets: core.Presets
  #recording?: { seconds: number; language: string; timer: ReturnType<typeof setInterval> }
  #jobs = 0
  #cancelled = new Set<string>()
  /** The clips of a comparison that wait for their turn. */
  #queue: Task[] = []
  #pace: number

  constructor(private options: URLSearchParams) {
    this.#pace = Number(options.get('pace') ?? 120)
    this.free = options.has('full') ? 0.4 * GB : 182 * GB
    this.models = specs.map((spec) => this.#status(spec))
    this.clips = options.has('empty') || options.has('first') ? [] : sampleClips()
    if (options.has('compared')) this.clips = [...sampleComparison(), ...this.clips]
    this.presets = options.has('presets') ? samplePresets() : { list: null, damaged: null }
    this.voices = options.has('voices') ? sampleVoices() : []
    this.access = { ask: 'ask', denied: 'denied' }[options.get('mic') ?? ''] ?? 'granted'
    this.settings = {
      theme: options.get('theme') ?? 'auto',
      modelsDir: 'C:\\Users\\Anna Müller\\AppData\\Local\\Teeter Totter\\models',
      historyDir: 'C:\\Users\\Anna Müller\\Documents\\Teeter Totter',
      format: 'mp3', mp3Bitrate: 128, tidy: true, keepTags: false, autoplay: true, threads: 0, checkUpdates: true,
      hideNonCommercial: false, keepSections: true, keepSilence: false, noGaps: false,
      pronunciations: [{ word: 'Yosemite', say: 'yoh-SEM-uh-tee', ipa: 'joʊˈsɛmɪti', language: 'en' }],
      acceptedTerms: null, firstRunDone: !options.has('first'), debugTab: options.has('debug'),
    } // prettier-ignore
  }

  #status(spec: core.ModelSpec): core.ModelStatus {
    const starter = spec.id.startsWith('kitten')
    const ready = this.options.get('ready') === spec.id
    const usual = ready && fitOf[spec.id] === 'blocked' ? 'slow' : (fitOf[spec.id] ?? 'good')
    const level = this.options.has('busy') ? 'busy' : usual
    const installed = (spec.files ?? [])
      .filter(
        (f) =>
          (starter && matches(f.languages, 'en-US')) ||
          (f.voices ?? []).includes('en_US-kristin-medium') ||
          (ready && !(f.cloning && this.options.has('nocloning'))),
      )
      .map((f) => f.path)
    return {
      spec,
      fit: Object.fromEntries((spec.variants ?? []).map((v) => [v.id, fits[level]])),
      measured: starter ? { [spec.variants![0].id]: { rtf: 0.21, peakMemory: 171 * 2 ** 20, loadSecs: 0.4, firstSound: 0.3, when: Date.now() } } : null,
      bestVariant: spec.variants?.find((v) => v.recommended)?.id ?? '',
      installed,
      partial: null,
      diskBytes: starter ? 0 : this.#bytes(spec, installed),
      bundled: starter,
      termsAccepted: false,
      loaded: false,
      problem: '',
      tagNames: (spec.tags ?? []).flatMap((t) => [t.id.replaceAll('_', ' '), `${t.id.replaceAll('_', ' ')}s`]),
    }
  }

  #bytes = (spec: core.ModelSpec, paths: string[]) =>
    (spec.files ?? []).filter((f) => paths.includes(f.path)).reduce((n, f) => n + f.bytes, 0)

  #model(id: string): core.ModelStatus {
    const m = this.models.find((x) => x.spec.id === id)
    if (!m) throw userError("This model isn't available. Choose another model.", id)
    return m
  }
  #missing(id: string, c: core.Choice) {
    const m = this.#model(id)
    return (m.spec.files ?? []).filter(
      (f) =>
        matches(f.variants, c.variant) && matches(f.languages, c.language) && matches(f.voices, c.voice) && (c.cloning || !f.cloning) && !m.installed?.includes(f.path),
    )
  }
  #clip(id: string): core.Clip {
    const c = this.clips.find((x) => x.id === id)
    if (!c) throw userError('This clip is no longer in History', id)
    return c
  }

  #check(r: core.SynthRequest): core.CheckResult {
    const spec = this.#model(r.model).spec
    const issues: core.Issue[] = []
    const add = (m: RegExpMatchArray, issue: Partial<core.Issue>) => {
      const place = { start: m.index!, end: m.index! + m[0].length, replace: issue.replace ?? '' }
      const first = issues.find((i) => i.message === issue.message)
      if (first) {
        first.count++
        first.more = [...(first.more ?? []), place]
      } else issues.push({ kind: 'awkward', severity: 'warning', message: '', fix: '', count: 1, more: null, ...issue, ...place })
    }
    const own = new Set((spec.tags ?? []).map((t) => t.id))
    const known = new Set(specs.flatMap((s) => (s.tags ?? []).map((t) => t.id)))
    for (const m of r.text.matchAll(/\[([^\]\n]+)\](?!\()/g)) {
      if (/^pause [\d.]+m?s$/.test(m[1]) || own.has(m[1])) continue
      add(m, {
        kind: 'tag', fix: 'Remove',
        message: known.has(m[1]) ? `This model skips ${m[0]}` : `${m[0]} is read aloud`,
      }) // prettier-ignore
    }
    for (const m of r.text.matchAll(/\p{Extended_Pictographic}/gu))
      add(m, { kind: 'character', message: 'Emoji may be read aloud', fix: 'Remove' })
    for (const m of r.text.matchAll(/\b[A-Z]{5,}\b/g))
      add(m, { message: 'Capitals may be spelled out', fix: 'Use small letters', replace: m[0].toLowerCase() })
    for (const m of r.text.matchAll(/\bquokka\b/gi)) add(m, { kind: 'pronunciation', severity: 'info', message: `“${m[0]}” may be mispronounced` })

    const sections = Math.ceil(r.text.length / 300)
    if (sections > 1 && designsVoice(spec, r.variant))
      issues.push({ kind: 'length', severity: 'warning', message: 'Voice may change between parts', fix: '', count: 1, more: null, start: 0, end: 0, replace: '' })

    const preview = r.text.replace(/\$5\.50/g, 'five dollars fifty').replace(/\[(?!pause)[^\]]+\](?!\()/g, (t) => (own.has(t.slice(1, -1)) ? t : '')).trim()
    const audioSecs = r.text.trim().length / 15 / (r.settings?.speed || 1)
    const measured = this.#model(r.model).measured?.[r.variant]
    const fileBytes = audioSecs * 16000
    const workBytes = fileBytes + audioSecs * 48000
    return {
      issues: issues.length ? issues : null, preview, sections, audioSecs,
      spentSecs: audioSecs * (measured?.rtf ?? spec.variants?.[0]?.rtf ?? 1), measured: Boolean(measured),
      fileBytes, workBytes, freeBytes: this.free, fits: workBytes < this.free,
    } // prettier-ignore
  }

  #tell({ id, group, place, request, redo }: Task, u: Partial<core.JobUpdate>) {
    this.emit('job', {
      id, group, place, model: request.model, redo, state: JobState.JobRunning, section: 0, sections: 1, percent: 0, audioSecs: 0,
      spentSecs: 0, remainSecs: -1, message: '', error: '', clip: null, trace: null, ...u,
    } satisfies core.JobUpdate) // prettier-ignore
  }

  async #run(task: Task) {
    const { id, group, request: r, redo, finish } = task
    const parts = r.text.match(/[^.!?]+[.!?]*\s*/g)?.map((s) => s.trim()).filter(Boolean) ?? [r.text]
    const update = (u: Partial<core.JobUpdate>) => this.#tell(task, { sections: parts.length, ...u })
    update({ state: JobState.JobLoading })
    await wait(this.#pace * 2)
    if (r.text.includes('FAIL') || this.options.get('fails') === r.model) {
      const trace = { sections: null, loadSecs: 0.4, firstSound: 0, peakMemory: 4e8, threads: 2, settings: 'speed 1', errorDetail: 'onnxruntime: Run failed: Non-zero status code while running Gather node' }
      update({ state: JobState.JobFailed, error: 'Try again or choose another model', trace })
      return
    }
    const steps = parts.length * 5
    for (let i = 0; i <= steps; i++) {
      const section = Math.floor(i / 5)
      if (this.#cancelled.has(id) || (group && this.#cancelled.has(group))) {
        const clip = section && !redo ? finish(parts.slice(0, section), true) : null
        update({ state: JobState.JobCancelled, section, clip, trace: clip?.trace ?? null })
        return
      }
      update({ section, percent: (100 * i) / steps, audioSecs: i * 0.5, spentSecs: i * 0.1, remainSecs: (steps - i) * 0.12 })
      if (r.autoplay) this.sendLevel(i * 0.12, 0.3 + 0.6 * Math.abs(Math.sin(i)))
      await wait(this.#pace)
    }
    const clip = finish(parts, false)
    const unchanged = redo && this.#model(r.model).spec.capabilities.fixed
    update({ state: JobState.JobDone, section: parts.length, percent: 100, clip, trace: clip.trace ? { ...clip.trace, unchanged } : null })
  }

  #start(r: core.SynthRequest, redo: boolean, finish: (id: string, parts: string[], partial: boolean) => core.Clip): string {
    const id = `job-${++this.#jobs}`
    void this.#run({ id, request: r, redo, group: '', place: 0, finish: (parts, partial) => finish(id, parts, partial) })
    return id
  }

  /** Clips of a comparison, one after another. One that cannot be made fails at once. */
  #compare(group: string, choices: core.CompareChoice[]): string {
    group ||= `group-${++this.#jobs}`
    this.#cancelled.delete(group)
    const tasks = choices.map(({ place, request }): Task => {
      const id = `job-${++this.#jobs}`
      const finish = (parts: string[], partial: boolean) => this.#finished(id, request, parts, partial, { group, place })
      return { id, request, redo: false, group, place, finish }
    })
    for (const t of tasks) {
      const { trouble, problem } = this.#outlook(t.request)
      if (trouble) this.#tell(t, { state: JobState.JobFailed, error: problem })
      else {
        this.#tell(t, { state: JobState.JobQueued })
        this.#queue.push(t)
      }
    }
    void this.#work()
    return group
  }
  async #work() {
    for (let t = this.#queue.shift(); t; t = this.#queue.shift()) await this.#run(t)
  }
  /** Takes a job or a whole comparison. */
  #cancel(id: string) {
    const mine = (t: Task) => t.id === id || t.group === id
    const gone = this.#queue.filter(mine)
    this.#queue = this.#queue.filter((t) => !mine(t))
    for (const t of gone) this.#tell(t, { state: JobState.JobCancelled })
    this.#cancelled.add(id)
  }

  #outlook(r: core.SynthRequest): core.Outlook {
    const nothing = { missingBytes: 0, modelName: '', voiceName: '', sent: '', notes: null, audioSecs: 0, spentSecs: -1 }
    const m = this.models.find((x) => x.spec.id === r.model)
    if (!m) return { ...nothing, trouble: Trouble.TroubleModel, problem: "This model isn't available. Choose another model." }
    const { spec } = m
    const voice = this.voices.find((v) => v.id === r.clone) ?? spec.voices?.find((v) => v.id === r.voice)
    const check = this.#check(r)
    const found: core.Outlook = {
      ...nothing, trouble: Trouble.$zero, problem: '', modelName: spec.name, voiceName: voice?.name ?? '', sent: check.preview,
      notes: (check.issues ?? []).filter((i) => /^(This model|Voice) /.test(i.message)).map((i) => i.message),
      audioSecs: check.audioSecs, spentSecs: check.spentSecs,
    } // prettier-ignore
    const fit = m.fit?.[r.variant]
    const missing = this.#missing(r.model, { variant: r.variant, language: r.language, voice: r.voice, cloning: r.clone !== '' })
    const designs = designsVoice(spec, r.variant)
    if (designs && !r.instruction) return { ...found, trouble: Trouble.TroubleDescribe, problem: 'Describe the voice' }
    if (!voice && !designs) {
      const problem = "This voice isn't available. Choose another voice."
      return { ...found, trouble: Trouble.TroubleChoice, problem }
    }
    if (fit?.level === 'blocked') return { ...found, trouble: Trouble.TroubleMemory, problem: fit.message }
    if (missing.length) {
      const missingBytes = missing.reduce((n, f) => n + f.bytes, 0)
      return { ...found, trouble: Trouble.TroubleDownload, problem: 'Not downloaded', missingBytes }
    }
    return r.text.trim() ? found : { ...found, trouble: Trouble.TroubleText, problem: "There's nothing to read aloud. Add some text." }
  }

  #finished(id: string, r: core.SynthRequest, parts: string[], partial: boolean, compared: Pick<core.Clip, 'group' | 'place'> = {}): core.Clip {
    const spec = this.#model(r.model).spec
    const voice = [...this.voices, ...(spec.voices ?? [])].find((v) => v.id === (r.clone || r.voice))
    const clip = makeClip({
      id, request: r, parts, partial, ...compared, created: Date.now(), modelName: spec.name, voiceName: voice?.name ?? '',
      name: `${r.filename || `${spec.name} - ${voice?.name} - ${r.text.split(/\s+/).slice(0, 3).join(' ')}`}.${r.format}`,
    }) // prettier-ignore
    this.clips = [clip, ...this.clips]
    return clip
  }

  async #download(id: string, c: core.Choice) {
    const missing = this.#missing(id, c)
    const total = missing.reduce((n, f) => n + f.bytes, 0)
    const update = (state: string, done: number) =>
      this.emit('download', { model: id, choice: c, state, done, total, rate: 8e6, file: missing[0]?.path ?? '', error: '' } satisfies core.DownloadUpdate)
    for (let i = 0; i < 20; i++) {
      if (this.#cancelled.delete(id)) return update('cancelled', 0)
      update('running', (total * i) / 20)
      await wait(this.#pace)
    }
    update('verifying', total)
    await wait(this.#pace)
    const m = this.#model(id)
    m.installed = [...(m.installed ?? []), ...missing.map((f) => f.path)]
    m.diskBytes = this.#bytes(m.spec, m.installed)
    update('done', total)
    this.emit('models', id)
  }

  #microphones = (): core.Microphones => ({
    access: this.access,
    list: this.access !== 'granted' || this.options.get('mic') === 'none' ? null : [
      { id: 'array', name: 'Microphone Array (Realtek Audio)', default: true },
      { id: 'usb', name: 'Samson Q2U', default: false },
    ],
  }) // prettier-ignore

  /** A recording runs faster when the pace is quicker. Near the third second it is too loud. */
  #record(language: string) {
    const deaf = this.options.get('mic') === 'deaf'
    const now = { seconds: 0, language, timer: setInterval(() => {
      now.seconds += 12 / this.#pace
      const loud = !deaf && Math.abs(now.seconds - 3) < 0.4
      const level = deaf ? 0 : loud ? 1 : 0.05 + 0.3 * Math.abs(Math.sin(now.seconds * 3))
      this.emit('recording', { active: true, seconds: now.seconds, level, loud, message: '' } satisfies core.RecordingUpdate)
    }, 100) } // prettier-ignore
    this.#recording = now
  }
  #stopRecording() {
    if (!this.#recording) throw userError('Nothing is being recorded')
    const { seconds, language, timer } = this.#recording
    clearInterval(timer)
    this.#recording = undefined
    this.emit('recording', { active: false, seconds, level: 0, loud: false, message: '' } satisfies core.RecordingUpdate)
    return { seconds, language }
  }
  /** The recording ends by itself and waits to be fetched. */
  unplug() {
    const { seconds, timer } = this.#recording!
    clearInterval(timer)
    const message = 'Microphone disconnected. Your recording was kept.'
    this.emit('recording', { active: false, seconds, level: 0, loud: false, message } satisfies core.RecordingUpdate)
  }
  #addTake(source: string, { seconds, language = '' }: { seconds: number; language?: string }): core.Take {
    const take = takeOf(source, seconds, language)
    this.takes = [...this.takes, take]
    return take
  }
  #voice(id: string): core.ClonedVoice {
    const v = this.voices.find((x) => x.id === id)
    if (!v) throw userError("This voice isn't available. Choose another voice.", id)
    return v
  }

  methods: Service['methods'] = this.#recorded({
    'ModelService.List': () => this.models,
    'ModelService.Status': (id: string) => this.#model(id),
    'ModelService.Plan': (id: string, c: core.Choice): DownloadPlan => {
      const missing = this.#missing(id, c)
      const bytes = missing.reduce((n, f) => n + f.bytes, 0)
      return { bytes, files: missing.length, freeBytes: this.free, fits: bytes < this.free, ready: !missing.length }
    },
    'ModelService.Download': (id: string, c: core.Choice) => void this.#download(id, c),
    'ModelService.CancelDownload': (id: string) => void this.#cancelled.add(id),
    'ModelService.AcceptTerms': (id: string) => void (this.#model(id).termsAccepted = true),
    'ModelService.Remove': (id: string, c: core.Choice) => {
      const m = this.#model(id)
      const gone = (m.spec.files ?? []).filter((f) => !c.voice || f.voices?.includes(c.voice)).map((f) => f.path)
      m.installed = (m.installed ?? []).filter((p) => !gone.includes(p))
      m.diskBytes = this.#bytes(m.spec, m.installed)
    },
    'ModelService.Measure': async (id: string, c: core.Choice): Promise<core.Measurement> => {
      await wait(this.#pace * 5)
      const result = { rtf: 0.31, peakMemory: 402 * 2 ** 20, loadSecs: 0.9, firstSound: 0.5, when: Date.now() }
      const m = this.#model(id)
      m.measured = { ...m.measured, [c.variant]: result }
      return result
    },
    'ModelService.Reload': () => null,
    'ModelService.OpenCatalogFolder': () => null,

    'SynthService.Check': (r: core.SynthRequest) => this.#check(r),
    'SynthService.Generate': (r: core.SynthRequest) => this.#start(r, false, (id, parts, partial) => this.#finished(id, r, parts, partial)),
    'SynthService.Outlook': (r: core.SynthRequest) => this.#outlook(r),
    'SynthService.Compare': (group: string, choices: core.CompareChoice[]) => this.#compare(group, choices),
    'SynthService.Cancel': (id: string) => this.#cancel(id),
    'SynthService.Redo': (id: string, section: number) => {
      const old = this.#clip(id)
      const text = old.sections![section].text
      return this.#start({ ...old.request, text }, true, () => {
        const sections = old.sections!.map((s, i) => (i === section ? { ...s, seed: s.seed + 1, incomplete: false } : s))
        const clip = { ...old, sections, url: old.url.replace('.wav', '+.wav') } // the file is another one now
        this.clips = this.clips.map((c) => (c.id === id ? clip : c))
        return clip
      })
    },
    'SynthService.Unload': () => null,
    'SynthService.PauseLive': () => null,
    'SynthService.StopLive': () => null,
    'SynthService.SetVolume': () => null,

    'HistoryService.List': () => (this.clips.length ? this.clips : null),
    'HistoryService.Info': (): HistoryInfo => ({
      folder: this.settings.historyDir, bytes: this.clips.reduce((n, c) => n + c.bytes, 0), clips: this.clips.length, freeBytes: this.free,
    }), // prettier-ignore
    'HistoryService.Get': (id: string) => this.#clip(id),
    'HistoryService.Rename': (id: string, name: string) => {
      const clip = { ...this.#clip(id), name }
      this.clips = this.clips.map((c) => (c.id === id ? clip : c))
      return clip
    },
    'HistoryService.Delete': (ids: string[]) => void (this.clips = this.clips.filter((c) => !ids.includes(c.id))),
    'HistoryService.SaveCopy': (id: string) => `C:\\Users\\Anna Müller\\Desktop\\${this.#clip(id).name}`,
    'HistoryService.Loudness': (id: string) => loudness[this.#clip(id).request.model] ?? -20,
    'HistoryService.ShowInFolder': () => null,
    'HistoryService.OpenFolder': () => null,

    'VoiceService.List': () => (this.voices.length ? this.voices : null),
    'VoiceService.Scripts': () => scripts,
    'VoiceService.Microphones': () => this.#microphones(),
    'VoiceService.AskMicrophone': async () => {
      await wait(this.#pace * 5)
      this.access = 'granted'
      return this.#microphones()
    },
    'VoiceService.OpenMicrophoneSettings': () => void (this.access = 'granted'),
    'VoiceService.Record': (_microphone: string, language: string) => this.#record(language),
    'VoiceService.StopRecording': () => this.#addTake('', this.#stopRecording()),
    'VoiceService.CancelRecording': () => void this.#stopRecording(),
    'VoiceService.OpenRecording': () => wait(this.#pace * 5).then(() => this.#addTake('Anna at the lake.wav', { seconds: 21.4 })),
    'VoiceService.AddRecording': (path: string) => {
      const name = path.split(/[\\/]/).pop()!
      if (!/\.(wav|mp3)$/i.test(name)) throw userError('Use a WAV or MP3 file')
      return this.#addTake(name, { seconds: 48 })
    },
    'VoiceService.Takes': () => (this.takes.length ? this.takes : null),
    'VoiceService.Discard': (id: string) => void (this.takes = this.takes.filter((t) => t.id !== id)),
    'VoiceService.Create': (v: core.NewVoice): core.ClonedVoice => {
      const take = this.takes.find((t) => t.id === v.take)!
      const voice = {
        id: `voice-${take.id}`, name: v.name, language: v.language, created: Date.now(), seconds: take.seconds, url: take.url,
        level: v.level, agreed: Date.now(), missing: false,
      } // prettier-ignore
      this.voices = [voice, ...this.voices]
      this.takes = this.takes.filter((t) => t !== take)
      this.emit('voices', voice.id)
      return voice
    },
    'VoiceService.Rename': (id: string, name: string) => {
      const renamed = { ...this.#voice(id), name }
      this.voices = this.voices.map((v) => (v.id === id ? renamed : v))
      this.presets = { ...this.presets, list: this.presets.list?.map((p) => (p.setup.clone === id ? { ...p, ...this.#namesOf(p) } : p)) ?? null }
      this.emit('voices', id)
      return renamed
    },
    'VoiceService.Delete': (id: string) => {
      this.#voice(id)
      this.voices = this.voices.filter((v) => v.id !== id)
      this.emit('voices', id)
    },
    'VoiceService.Preview': () => wait(this.#pace * 8).then(() => '/media/3-preview.wav'),

    'PresetService.List': () => this.presets,
    'PresetService.Save': (p: core.Preset): core.Preset => {
      const others = (this.presets.list ?? []).filter((x) => x.id !== p.id)
      if (others.some((x) => x.name.toLowerCase() === p.name.toLowerCase())) throw userError(`${p.name} already exists. Choose another name.`)
      const now = Date.now()
      const saved = { ...p, id: p.id || `preset-${now}`, created: p.created || now, changed: now, ...this.#namesOf(p) }
      this.presets = { ...this.presets, list: [...others, saved].sort((a, b) => a.name.localeCompare(b.name)) }
      return saved
    },
    'PresetService.Delete': (id: string) => {
      const keep = this.presets.list?.filter((p) => p.id !== id)
      this.presets = { list: keep?.length ? keep : null, damaged: this.presets.damaged?.filter((d) => d !== id) ?? null }
    },
    'PresetService.OpenFolder': () => null,

    'SettingsService.Get': () => this.settings,
    'SettingsService.Save': (s: core.Settings) => (this.settings = s),
    'SettingsService.UIState': () => this.uiState,
    'SettingsService.SaveUIState': (json: string) => {
      this.uiState = json
      sessionStorage.setItem('mock-ui', json) // survives a reload, like the real file
    },
    'SettingsService.ChooseHistoryFolder': () => (this.settings = { ...this.settings, historyDir: 'D:\\Speech' }),
    'SettingsService.ChooseModelsFolder': () => (this.settings = { ...this.settings, modelsDir: 'D:\\Models' }),

    'SystemService.Info': () => {
      if (this.options.has('broken')) throw userError('The settings file cannot be read.', 'open settings.json: access is denied')
      return { version: '0.1.0', rescued: this.options.has('rescued') ? 1 : 0, os: 'windows', arch: 'amd64', dark: false, server: false, dataDir: 'C:\\' }
    },
    'SystemService.Machine': () => machine,
    'SystemService.Recheck': () => wait(300).then(() => machine),
    'SystemService.OpenText': () => ({ name: 'Harbour walk.md', text: 'Every morning I walk down to the harbour with a hot coffee and watch the fishing boats come in.' }),
    'SystemService.ReadText': (path: string) => ({ name: path.split(/[\\/]/).pop()!, text: 'Text from a dropped file.' }),
    'SystemService.OpenLink': () => null,
    'SystemService.CheckUpdate': () => this.#update(),
    'SystemService.LookForUpdate': () => this.#update(),
    'SystemService.Licences': () => 'Teeter Totter\nGNU General Public License, version 3\n\n'.repeat(20),
  })

  /** The present names, unless the model or the voice is gone. */
  #namesOf({ setup, modelName, voiceName }: core.Preset) {
    const look = this.#outlook({ ...setup, text: '', tidy: true, keepTags: false, filename: '', format: 'mp3', autoplay: false })
    return { modelName: look.modelName || modelName, voiceName: look.voiceName || voiceName }
  }

  #update = () => ({ available: this.options.has('update'), unknown: this.options.has('source'), version: '0.2.0', url: 'https://example.com', notes: '' })

  /** Keeps a list of calls, so that tests can see what was sent. */
  #recorded(methods: Service['methods']): Service['methods'] {
    const wrap = ([name, run]: [string, (...args: never[]) => unknown]) => [
      name,
      (...args: never[]) => {
        this.calls.push({ name, args: structuredClone(args) })
        if (this.failing.has(name)) throw userError(this.failing.get(name)!, 'refused')
        return run(...args)
      },
    ]
    return Object.fromEntries(Object.entries(methods).map(wrap))
  }
}

const machine: core.Machine = {
  cpu: 'Intel Core i5-8250U', cores: 4, threads: 8, features: ['AVX', 'AVX2'], totalMemory: 7.8 * 2 ** 30, freeMemory: 3.4 * 2 ** 30,
  os: 'Windows 10', arch: 'amd64', defaultThreads: 4,
} // prettier-ignore
