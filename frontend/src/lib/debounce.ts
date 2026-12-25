export interface Debounced {
  (): void
  /** Runs now if a call is waiting. */
  flush(): void
  cancel(): void
}

export function debounce(run: () => void, ms: number): Debounced {
  let timer: ReturnType<typeof setTimeout> | undefined
  const cancel = () => {
    clearTimeout(timer)
    timer = undefined
  }
  const fire = () => {
    cancel()
    run()
  }
  const call = () => {
    clearTimeout(timer)
    timer = setTimeout(fire, ms)
  }
  return Object.assign(call, {
    cancel,
    flush: () => {
      if (timer !== undefined) fire()
    },
  })
}
