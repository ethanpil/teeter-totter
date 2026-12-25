import { problem, type Problem } from '../lib/errors'
import type { Choice, ClonedVoice, Clip, Preset, Setup } from '../lib/types'

export type PanelTab = 'check' | 'preview' | 'debug'

/** Sizes, switches and devices of the window, saved with the session. */
export interface Layout {
  panelOpen: boolean
  panelTab: PanelTab
  panelHeight: number
  bottomHeight: number
  modelsHeight: number
  volume: number
  matchLoudness: boolean // in Compare
  microphone: string // "" = the one the system uses
}

export const defaultLayout: Layout = {
  panelOpen: true,
  panelTab: 'check',
  panelHeight: 150,
  bottomHeight: 176,
  modelsHeight: 272,
  volume: 1,
  matchLoudness: true,
  microphone: '',
}

export type DialogState =
  | { kind: 'welcome' }
  | { kind: 'settings'; page?: string }
  | { kind: 'download'; model?: string; choice?: Choice } // without them, what is chosen on the main screen
  | { kind: 'pronounce'; word: string; language?: string }
  | { kind: 'rename'; clip: Clip }
  | { kind: 'delete'; clip: Clip }
  | { kind: 'remove-model'; model: string }
  | { kind: 'licences' }
  | { kind: 'add-voice' }
  | { kind: 'rename-voice'; voice: ClonedVoice }
  | { kind: 'delete-voice'; voice: ClonedVoice }
  | { kind: 'presets' }
  | { kind: 'save-preset'; setup: Setup; modelName: string; voiceName: string }
  | { kind: 'rename-preset'; preset: Preset }
  | { kind: 'delete-preset'; preset: Preset }

export interface Toast {
  id: number
  text: string
  action?: { label: string; run: () => void }
}

class UI {
  layout = $state<Layout>({ ...defaultLayout })
  dialog = $state.raw<DialogState | null>(null)
  /** Shown on top of any other dialog. */
  error = $state.raw<{ title: string; problem: Problem } | null>(null)
  toasts = $state.raw<Toast[]>([])
  #next = 1

  open(dialog: DialogState) {
    this.dialog = dialog
  }
  close() {
    this.dialog = null
  }

  /** Returns a number for dismiss. */
  toast(text: string, action?: Toast['action'], ms = 6000): number {
    const id = this.#next++
    this.toasts = [...this.toasts.slice(-2), { id, text, action }]
    setTimeout(() => this.dismiss(id), action ? ms * 2 : ms)
    return id
  }
  dismiss(id: number) {
    this.toasts = this.toasts.filter((t) => t.id !== id)
  }

  /** Shows an error with its details. Use as the last step of every call that can fail. */
  fail(e: unknown, title: string) {
    this.showProblem(title, problem(e))
  }
  showProblem(title: string, p: Problem) {
    console.error(title, p.message, p.details)
    this.error = { title, problem: p }
  }

  /** Runs a call and shows its error, if any. Resolves to undefined when it failed. */
  async try<T>(title: string, call: () => PromiseLike<T>): Promise<T | undefined> {
    try {
      return await call()
    } catch (e) {
      this.fail(e, title)
      return undefined
    }
  }
}

export const ui = new UI()
