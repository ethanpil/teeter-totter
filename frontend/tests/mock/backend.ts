import type * as core from '$go/core/models.js'
import { JobState } from '$go/core/models.js'
import type { DownloadPlan, HistoryInfo } from '$go/app/models.js'
import { specs } from './specs'
import type { Service } from './transport'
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
  good: { level: 'good', message: 'Fast enough to listen while it works.', suggestion: '', needBytes: 0, measured: false },
  slow: { level: 'slow', message: 'Making 10 seconds of speech will take about 18 seconds.', suggestion: '', needBytes: 0, measured: false },
  busy: { level: 'busy', message: 'Only 1.1 GB of memory is free right now. Close some apps and try again.', suggestion: '', needBytes: 0, measured: false },
  blocked: {
    level: 'blocked', message: 'This model needs 8 GB of memory and this computer has 7.8 GB. Kokoro 82M fits.',
    suggestion: 'kokoro', needBytes: 8 * GB, measured: false,
  }, // prettier-ignore
}
const fitOf: Record<string, string> = { supertonic: 'slow', chatterbox: 'slow', 'qwen-custom': 'blocked' }

const matches = (filter: string[] | null | undefined, v: string) => !filter?.length || filter.includes(v)

/**
 * A stand-in for the Go side with believable timing. The address can ask for
 * special situations: ?first (first run), ?empty (no clips), ?full (disk almost
 * full), ?rescued (closed while working), ?update and ?source (new version), ?broken (the app cannot start), ?busy (little free
 * memory), ?pace=<ms>, ?ready=<model id> (downloaded), ?nocloning (without the
 * file for copying voices), ?voices (some copied voices), ?mic=ask, denied or none.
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
  #recording?: { seconds: number; language: string; timer: ReturnType<typeof setInterval> }
  #jobs = 0
  #cancelled = new Set<string>()
  #pace: number

  constructor(private options: URLSearchParams) {
    this.#pace = Number(options.get('pace') ?? 120)
    this.free = options.has('full') ? 0.4 * GB : 182 * GB
    this.models = specs.map((spec) => this.#status(spec))
    this.clips = options.has('empty') || options.has('first') ? [] : sampleClips()
    this.voices = options.has('voices') ? sampleVoices() : []
    this.access = { ask: 'ask', denied: 'denied' }[options.get('mic') ?? ''] ?? 'granted'
    this.settings = {
      theme: options.get('theme') ?? 'auto',
      modelsDir: 'C:\\Users\\Anna Müller\\AppData\\Local\\Teeter Totter\\models',
      historyDir: 'C:\\Users\\Anna Müller\\Documents\\Teeter Totter',
      format: 'mp3', mp3Bitrate: 128, tidy: true, keepTags: false, autoplay: true, threads: 0, checkUpdates: true,
      hideNonCommercial: false, keepSections: true, keepSilence: false, noGaps: false,
      pronunciations: [{ word: 'Yosemite', say: 'yoh-SEM-uh-tee', ipa: 'joʊˈsɛmɪti', language: 'en' }],
      acceptedTerms: null, firstRunDone: !options.has('first'),
    } // prettier-ignore
  }

  #status(spec: core.ModelSpec): core.ModelStatus {
    const level = this.options.has('busy') ? 'busy' : (fitOf[spec.id] ?? 'good')
    const starter = spec.id.startsWith('kitten')
    const ready = this.options.get('ready') === spec.id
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
    if (!m) throw userError('This model does not exist.', id)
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
    if (!c) throw userError('This clip no longer exists.', id)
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
        kind: 'tag', fix: 'Remove it',
        message: known.has(m[1]) ? `${spec.name} has no “${m[1]}” sound, so it is left out.` : `“${m[0]}” is not a tag, so it is read aloud.`,
      }) // prettier-ignore
    }
    for (const m of r.text.matchAll(/\p{Extended_Pictographic}/gu))
      add(m, { kind: 'character', message: `The emoji ${m[0]} cannot be spoken.`, fix: 'Remove it' })
    for (const m of r.text.matchAll(/\b[A-Z]{5,}\b/g))
      add(m, { message: `${m[0]} may be spelled out letter by letter.`, fix: 'Use small letters', replace: m[0].toLowerCase() })
    for (const m of r.text.matchAll(/\bquokka\b/gi)) add(m, { kind: 'pronunciation', severity: 'info', message: `"${m[0]}" is not in the dictionary. Its pronunciation is a guess.` })

    const preview = r.text.replace(/\$5\.50/g, 'five dollars fifty').replace(/\[(?!pause)[^\]]+\](?!\()/g, (t) => (own.has(t.slice(1, -1)) ? t : '')).trim()
    const audioSecs = r.text.trim().length / 15 / (r.settings?.speed || 1)
    const measured = this.#model(r.model).measured?.[r.variant]
    const fileBytes = audioSecs * 16000
    const workBytes = fileBytes + audioSecs * 48000
    return {
      issues: issues.length ? issues : null, preview, sections: Math.ceil(r.text.length / 300), audioSecs,
      spentSecs: audioSecs * (measured?.rtf ?? spec.variants?.[0]?.rtf ?? 1), measured: Boolean(measured),
      fileBytes, workBytes, freeBytes: this.free, fits: workBytes < this.free,
    } // prettier-ignore
  }

  async #run(id: string, redo: boolean, r: core.SynthRequest, finish: (parts: string[], partial: boolean) => core.Clip) {
    const parts = r.text.match(/[^.!?]+[.!?]*\s*/g)?.map((s) => s.trim()).filter(Boolean) ?? [r.text]
    const update = (u: Partial<core.JobUpdate>) =>
      this.emit('job', {
        id, group: '', model: r.model, redo, state: JobState.JobRunning, section: 0, sections: parts.length, percent: 0, audioSecs: 0,
        spentSecs: 0, remainSecs: -1, message: '', error: '', clip: null, trace: null, ...u,
      } satisfies core.JobUpdate) // prettier-ignore
    update({ state: JobState.JobLoading })
    await wait(this.#pace * 2)
    if (r.text.includes('FAIL')) {
      const trace = { sections: null, loadSecs: 0.4, firstSound: 0, peakMemory: 4e8, threads: 2, settings: 'speed 1', errorDetail: 'onnxruntime: Run failed: Non-zero status code while running Gather node' }
      update({ state: JobState.JobFailed, error: 'The model stopped with an error. Try shorter sentences.', trace })
      return
    }
    const steps = parts.length * 5
    for (let i = 0; i <= steps; i++) {
      const section = Math.floor(i / 5)
      if (this.#cancelled.has(id)) {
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
    void this.#run(id, redo, r, (parts, partial) => finish(id, parts, partial))
    return id
  }

  #finished(id: string, r: core.SynthRequest, parts: string[], partial: boolean): core.Clip {
    const spec = this.#model(r.model).spec
    const voice = [...this.voices, ...(spec.voices ?? [])].find((v) => v.id === (r.clone || r.voice))
    const clip = makeClip({
      id, request: r, parts, partial, created: Date.now(), modelName: spec.name, voiceName: voice?.name ?? '',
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
    if (!this.#recording) throw userError('Nothing is being recorded.')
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
    const message = 'The microphone was disconnected. What was recorded before is kept.'
    this.emit('recording', { active: false, seconds, level: 0, loud: false, message } satisfies core.RecordingUpdate)
  }
  #addTake(source: string, { seconds, language = '' }: { seconds: number; language?: string }): core.Take {
    const take = takeOf(source, seconds, language)
    this.takes = [...this.takes, take]
    return take
  }
  #voice(id: string): core.ClonedVoice {
    const v = this.voices.find((x) => x.id === id)
    if (!v) throw userError('This voice no longer exists.', id)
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
    'SynthService.Cancel': (id: string) => void this.#cancelled.add(id),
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
      if (!/\.(wav|mp3)$/i.test(name)) throw userError(`${name} is not a WAV or MP3 file.`)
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
      return renamed
    },
    'VoiceService.Delete': (id: string) => {
      this.#voice(id)
      this.voices = this.voices.filter((v) => v.id !== id)
      this.emit('voices', id)
    },
    'VoiceService.Preview': () => wait(this.#pace * 8).then(() => '/media/3-preview.wav'),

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

interface ClipParts {
  id: string
  name: string
  request: core.SynthRequest
  parts: string[]
  partial: boolean
  created: number
  modelName: string
  voiceName: string
}

function makeClip(p: ClipParts): core.Clip {
  let start = 0
  const sections = p.parts.map((text, i) => {
    const section = { text, start, seconds: Math.max(1, text.length / 15), seed: 1000 + i, canRedo: true, incomplete: text.includes('STUCK') }
    start += section.seconds
    return section
  })
  const spent = start * 0.24
  return {
    id: p.id, name: p.name, path: `C:\\Users\\Anna Müller\\Documents\\Teeter Totter\\${p.name}`, url: `/media/${start.toFixed(2)}-${p.id}.wav`,
    created: p.created, seconds: start, bytes: Math.round(start * 16000), spentSecs: spent, rtf: 0.24, peakMemory: 412 * 2 ** 20,
    modelName: p.modelName, voiceName: p.voiceName, partial: p.partial, missing: false, request: p.request, sections,
    trace: {
      sections: p.parts.map((text) => ({
        sent: text, source: text, incomplete: text.includes('STUCK'), phonemes: 'wˈɛlkəm tə tˈiːtɚ tˈɑːtɚ', tokens: text.length, notes: null, audioSecs: text.length / 15, spentSecs: text.length / 62,
      })),
      loadSecs: 0.62, firstSound: 0.38, peakMemory: 412 * 2 ** 20, threads: 4, settings: 'speed 1.00, expressiveness 0.67', errorDetail: '',
    },
  } // prettier-ignore
}

function sampleClips(): core.Clip[] {
  const text = 'Welcome to Teeter Totter. This is a short clip with three parts. Each part can be made again on its own.'
  const rows = [
    ['Welcome take 2.mp3', 'kitten', 'Kitten TTS 2 Nano', 'Bella', 'bella', 8],
    ['Harbour walk.mp3', 'piper', 'Piper', 'Kristin', 'en_US-kristin-medium', 55],
    ['Kitten TTS 2 Nano - Jasper - Welcome to Teeter Totter. This is (2).wav', 'kitten', 'Kitten TTS 2 Nano', 'Jasper', 'jasper', 190],
    ['A very long file name that somebody typed to describe the clip in detail.mp3', 'piper', 'Piper', 'Alba', 'en_GB-alba-medium', 60 * 26],
    ['Bruno test.mp3', 'kitten', 'Kitten TTS 2 Nano', 'Bruno', 'bruno', 60 * 27],
    ['Kristin slow.mp3', 'piper', 'Piper', 'Kristin', 'en_US-kristin-medium', 60 * 80],
  ] as const
  return rows.map(([name, model, modelName, voiceName, voice, minutes], i) => {
    const request: core.SynthRequest = {
      model, variant: '', language: 'en-US', voice, speaker: 0, blend: null, clone: '', text, instruction: '', settings: { speed: i === 5 ? 0.8 : 1 },
      seed: -1, tidy: true, keepTags: false, filename: '', format: name.slice(-3), autoplay: true,
    } // prettier-ignore
    const clip = makeClip({
      id: `clip-${i}`, name, request, parts: text.match(/[^.]+\./g)!.map((s) => s.trim()), partial: i === 4,
      created: Date.now() - minutes * 60_000, modelName, voiceName,
    }) // prettier-ignore
    return i === 2 ? { ...clip, missing: true } : clip
  })
}
