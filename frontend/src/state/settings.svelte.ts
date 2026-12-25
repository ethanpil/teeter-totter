import { api } from '../lib/api'
import type { Settings } from '../lib/types'
import { theme } from './theme.svelte'
import { ui } from './ui.svelte'

/**
 * The settings as the screen shows them: what Go saved last, with newer changes
 * on top. Go takes all settings at once, so only one call runs at a time, and
 * changes made meanwhile go together into the next one.
 */
export class SavedSettings {
  current = $state.raw<Settings>()!
  #saved!: Settings
  #sending: Partial<Settings> = {}
  #waiting: Partial<Settings> = {}
  #running?: Promise<boolean>
  #next?: Promise<boolean>

  load(s: Settings) {
    this.#saved = s
    this.#show()
  }

  /** Shows the change at once. Resolves to whether it was saved; if not, the reason is on the screen. */
  save(change: Partial<Settings>): Promise<boolean> {
    this.#waiting = { ...this.#waiting, ...change }
    this.#show()
    if (!this.#running) return this.#send()
    return (this.#next ??= this.#running.then(() => this.#send()))
  }

  /** Go changes the folders by itself. Everything else in its answer may be older than what is shown. */
  takeFolders({ historyDir, modelsDir }: Settings) {
    this.load({ ...this.#saved, historyDir, modelsDir })
  }

  #send(): Promise<boolean> {
    this.#next = undefined
    this.#sending = this.#waiting
    this.#waiting = {}
    return (this.#running = this.#call())
  }

  async #call(): Promise<boolean> {
    let saved = true
    try {
      this.#saved = await api.settings.save({ ...this.#saved, ...this.#sending })
    } catch (e) {
      saved = false
      ui.fail(e, 'The setting could not be saved')
    }
    this.#sending = {} // saved, or taken back
    this.#show()
    if (!this.#next) this.#running = undefined
    return saved
  }

  #show() {
    this.current = { ...this.#saved, ...this.#sending, ...this.#waiting }
    theme.set(this.current.theme)
  }
}
