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
  #run?: Promise<void>

  load(s: Settings) {
    this.#saved = s
    this.#show()
  }

  /** Shows the change at once. Resolves when nothing is left to save. */
  save(change: Partial<Settings>): Promise<void> {
    this.#waiting = { ...this.#waiting, ...change }
    this.#show()
    this.#run ??= this.#sendAll().finally(() => (this.#run = undefined))
    return this.#run
  }

  /** Go changes the folders by itself. Everything else in its answer may be older than what is shown. */
  takeFolders({ historyDir, modelsDir }: Settings) {
    this.load({ ...this.#saved, historyDir, modelsDir })
  }

  async #sendAll() {
    while (Object.keys(this.#waiting).length) {
      this.#sending = this.#waiting
      this.#waiting = {}
      try {
        this.#saved = await api.settings.save({ ...this.#saved, ...this.#sending })
      } catch (e) {
        ui.fail(e, 'The setting could not be saved')
      }
      this.#sending = {} // saved, or taken back
      this.#show()
    }
  }

  #show() {
    this.current = { ...this.#saved, ...this.#sending, ...this.#waiting }
    theme.set(this.current.theme)
  }
}
