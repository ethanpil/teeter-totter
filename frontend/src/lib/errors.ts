export interface Problem {
  message: string // a plain sentence
  details: string // for the curious and for bug reports, or ""
}

/**
 * Splits an error into words for people and technical details. A core.UserError
 * arrives as an Error whose cause is {Message}; its own message is the sentence
 * followed by the technical cause.
 */
export function problem(e: unknown, fallback = 'Try again. If it keeps failing, see the details.'): Problem {
  const text = e instanceof Error ? e.message : String(e)
  const plain = (e as { cause?: { Message?: unknown } } | null)?.cause?.Message
  if (typeof plain === 'string' && plain) return { message: plain, details: text === plain ? '' : text }
  return { message: fallback, details: text }
}
