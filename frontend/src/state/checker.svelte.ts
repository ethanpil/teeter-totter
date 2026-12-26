import { api } from '../lib/api'
import { debounce } from '../lib/debounce'
import { problem } from '../lib/errors'
import type { Check, Request } from '../lib/types'

/** Runs the text check a moment after the last change and drops answers that come too late. */
export class Checker {
  result = $state.raw<Check>()
  /** The text the result belongs to: positions are only valid for exactly this text. */
  text = $state.raw('')
  error = $state('')
  pending = $state(false)

  #request?: Request
  #latest = 0
  #run = debounce(() => void this.#check(), 250)

  update(r: Request) {
    this.#request = r
    this.pending = true
    this.#run()
  }

  async #check() {
    const request = this.#request
    if (!request) return
    const mine = ++this.#latest
    try {
      const result = await api.synth.check(request)
      if (mine !== this.#latest) return
      this.result = result
      this.text = request.text
      this.error = ''
    } catch (e) {
      if (mine !== this.#latest) return
      this.result = undefined
      const { message, details } = problem(e, "Couldn't check the text. Change it to try again.")
      console.error('No text check:', message, details)
      this.error = message
    }
    if (this.#request === request) this.pending = false
  }
}

export const checker = new Checker()
