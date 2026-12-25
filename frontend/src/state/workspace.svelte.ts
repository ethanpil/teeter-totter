import { api } from '../lib/api'
import { debounce } from '../lib/debounce'
import { vocabulary } from '../lib/markup'
import {
  buildRequest,
  isMixing,
  memoryOf,
  pickLanguage,
  pickVoice,
  reuse,
  restoreDraft,
  restoreSession,
  newSession,
  select,
  resetControl,
  setBlend,
  setControl,
  setMemory,
  settle,
  speakerNames,
  switchBlend,
  switchNotes,
  type Draft,
  type Memory,
  type Session,
} from '../lib/session'
import { fitOf, languageName, missingBytes } from '../lib/spec'
import type { AppInfo, Clip, Control, Machine, Model, MoveProgress, Request, Settings, Voice, VoiceMix } from '../lib/types'
import { theme } from './theme.svelte'
import { defaultLayout, ui, type Layout } from './ui.svelte'

const stateVersion = 1

/** The models, the settings and everything the person has chosen. */
class Workspace {
  ready = $state(false)
  info = $state.raw<AppInfo>()
  machine = $state.raw<Machine>()
  models = $state.raw<Model[]>([])
  settings = $state.raw<Settings>()!
  session = $state.raw<Session>(newSession())
  draft = $state.raw<Draft>({ text: '', filename: '' })
  notes = $state.raw<string[]>([])
  /** Set while the models folder is moved. */
  moving = $state.raw<MoveProgress>()

  model = $derived(this.models.find((m) => m.spec.id === this.session.model))
  memory = $derived(memoryOf(this.session, this.session.model))
  selection = $derived(this.model && select(this.session, this.model, this.settings.hideNonCommercial))
  words = $derived(this.model ? vocabulary(this.model.spec) : { tags: new Set<string>(), phonemes: false })
  request = $derived<Request | undefined>(this.model && buildRequest(this.session, this.draft, this.model, this.settings))
  /** Bytes to download before the current choice can speak. */
  missing = $derived(this.model && this.selection ? missingBytes(this.model, this.selection.choice) : 0)
  fit = $derived(this.model && this.selection && fitOf(this.model, this.selection.choice.variant))
  mixing = $derived(this.model ? isMixing(this.model.spec, this.memory) : false)
  /** Who will speak and in which language. */
  speaker = $derived.by(() => {
    if (!this.model || !this.selection) return ''
    const names = speakerNames(this.session, this.model, this.settings.hideNonCommercial)
    return [names, languageName(this.model.spec, this.selection.choice.language)].filter(Boolean).join(', ')
  })

  /** Why nothing can be made right now, in words for people, or "". */
  blocker = $derived.by(() => {
    const m = this.model
    if (!m) return 'Choose a model first.'
    if (m.problem) return m.problem
    if (this.fit?.level === 'blocked') return this.fit.message
    if (m.spec.capabilities.voiceDesign && !this.memory.instruction.trim()) return 'Describe the voice you want first.'
    if (!this.draft.text.trim()) return 'Type or paste some text first.'
    return ''
  })

  #save = debounce(() => void this.#saveState(), 700)

  async load() {
    const [info, settings, models, saved, machine] = await Promise.all([
      api.system.info(),
      api.settings.get(),
      api.models.list(),
      api.settings.uiState(),
      api.system.machine(),
    ])
    this.info = info
    this.machine = machine
    this.#applySettings(settings)
    this.models = sorted(models)
    this.#restore(saved)
    const first = this.model ?? this.models.find((m) => m.bundled) ?? this.models[0]
    if (first) this.session = settle(this.session, first, settings.hideNonCommercial)
    this.ready = true
  }

  #restore(json: string) {
    if (!json) return
    try {
      const saved = JSON.parse(json) as { version?: number; session?: unknown; draft?: unknown; layout?: Partial<Layout> }
      if (saved.version !== stateVersion) return
      this.session = restoreSession(saved.session)
      this.draft = restoreDraft(saved.draft)
      ui.layout = { ...defaultLayout, ...saved.layout }
    } catch (e) {
      console.error('The saved screen state could not be read and is ignored.', e)
    }
  }

  /** Call when the session, the draft or the layout changed. */
  save() {
    this.#save()
  }
  flush() {
    this.#save.flush()
  }
  async #saveState() {
    try {
      await api.settings.saveUIState(JSON.stringify({ version: stateVersion, session: this.session, draft: this.draft, layout: ui.layout }))
    } catch (e) {
      ui.fail(e, 'Your text and choices could not be saved')
    }
  }

  // ---- models --------------------------------------------------------------

  async refreshModel(id: string) {
    if (!id) {
      const models = await ui.try('The list of models could not be read', () => api.models.list())
      if (models) this.models = sorted(models)
      return
    }
    const status = await ui.try('The model could not be read', () => api.models.status(id))
    if (status) this.models = this.models.map((m) => (m.spec.id === id ? status : m))
  }

  chooseModel(id: string) {
    const next = this.models.find((m) => m.spec.id === id)
    if (!next || id === this.session.model) return
    const hide = this.settings.hideNonCommercial
    const from = this.model
    const left = from ? settle(this.session, from, hide) : this.session
    this.notes = from ? switchNotes(left, from.spec, next.spec) : []
    this.session = settle(left, next, hide)
  }

  // ---- choices for the current model ---------------------------------------

  #change(edit: (s: Session, m: Model, hide: boolean) => Session) {
    if (this.model) this.session = edit(this.session, this.model, this.settings.hideNonCommercial)
  }
  chooseLanguage(code: string) {
    this.#change((s, m, hide) => pickLanguage(s, m, code, hide))
  }
  chooseVoice(v: Voice) {
    this.#change((s, m, hide) => pickVoice(s, m, v, hide))
  }
  switchBlend(on: boolean) {
    this.#change((s, m, hide) => switchBlend(s, m, on, hide))
  }
  setBlend(blend: VoiceMix[]) {
    this.#change((s, m, hide) => setBlend(s, m, blend, hide))
  }
  setControl(c: Control, value: number) {
    this.#change((s, m) => setControl(s, m.spec.id, c, value))
  }
  resetControl(c: Control) {
    this.#change((s, m) => resetControl(s, m.spec.id, c))
  }
  remember(change: Partial<Memory>) {
    this.#change((s, m) => setMemory(s, m.spec.id, change))
  }
  edit(change: Partial<Draft>) {
    this.draft = { ...this.draft, ...change }
  }
  update(edit: (s: Session, m: Model) => Session) {
    this.#change(edit)
  }

  /** Brings back everything a clip was made with. */
  reuse(clip: Clip) {
    const m = this.models.find((x) => x.spec.id === clip.request.model)
    if (!m) {
      ui.showProblem('These settings cannot be used', {
        message: `The model ${clip.modelName} is no longer part of the app.`,
        details: '',
      })
      return
    }
    const { session, draft } = this
    const { tidy, keepTags } = this.settings
    this.edit({ text: clip.request.text, filename: '' })
    this.session = settle(reuse(session, clip.request, m.spec), m, this.settings.hideNonCommercial)
    const voice = clip.request.voice
    this.notes =
      voice && voice !== this.selection?.choice.voice
        ? [`The voice ${clip.voiceName} is hidden by your settings or no longer available, so another one was chosen.`]
        : []
    this.#reuseSwitches(clip.request)
    const undo = () => {
      Object.assign(this, { session, draft, notes: [] })
      void this.saveSettings({ tidy, keepTags })
    }
    ui.toast(`Text and settings of ${clip.name} are back.`, { label: 'Undo', run: undo })
  }

  /** These two are settings of the whole app, so a note says when a clip changes them. */
  #reuseSwitches({ tidy, keepTags }: Pick<Settings, 'tidy' | 'keepTags'>) {
    const changed: string[] = []
    if (tidy !== this.settings.tidy) changed.push(`“Tidy English text before speaking” is now ${tidy ? 'on' : 'off'}, as it was for this clip.`)
    if (keepTags !== this.settings.keepTags) changed.push(`“Hand sound tags over exactly as typed” is now ${keepTags ? 'on' : 'off'}, as it was for this clip.`)
    if (!changed.length) return
    this.notes = [...this.notes, ...changed]
    void this.saveSettings({ tidy, keepTags })
  }

  // ---- settings ------------------------------------------------------------

  #applySettings(s: Settings) {
    this.settings = s
    theme.set(s.theme)
  }

  async saveSettings(change: Partial<Settings>) {
    const before = this.settings
    this.#applySettings({ ...before, ...change }) // the switch moves at once
    try {
      this.#applySettings(await api.settings.save(this.settings))
    } catch (e) {
      this.#applySettings(before)
      ui.fail(e, 'The setting could not be saved')
    }
  }

  /** For calls that change settings on the Go side, such as choosing a folder. */
  async takeSettings(title: string, call: () => Promise<Settings>) {
    const s = await ui.try(title, call)
    if (s) this.#applySettings(s)
  }
}

const sorted = (models: Model[]) => [...models].sort((a, b) => a.spec.order - b.spec.order || a.spec.name.localeCompare(b.spec.name))

export const workspace = new Workspace()
