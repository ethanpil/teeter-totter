import type { Issue, Model } from './types'

// Colours for the editor while somebody types. What is spoken is decided in Go
// (internal/text). Its text check also says which tags do not work, so that is
// not repeated here.

export type MarkKind = 'tag' | 'pause' | 'ipa' | 'ipa-off'

export interface Mark {
  kind: MarkKind
  from: number
  to: number
}

const pattern = /\[[^[\]\n]+\]\(\/[^/\n]+\/\)|\[([^[\]\n]{1,40})\]|<([a-z][a-z _-]{0,30})>/gi
const pause = /^\s*pause([ :=-]+\d+([.,]\d+)?\s*(s|secs?|seconds?|ms|msec|milliseconds|m|min|minutes?)?)?\s*$/i

export interface Vocabulary {
  tags: Set<string> // that the current model turns into a sound, in every spelling
  phonemes: boolean
}

const tagKey = (name: string) => name.toLowerCase().replace(/[\s_-]+/g, ' ').trim()

export const vocabulary = (m: Model): Vocabulary => ({ tags: new Set(m.tagNames), phonemes: m.spec.capabilities.phonemes })

/** How a tag is written in the text. */
export const tagMark = (id: string) => `[${tagKey(id)}]`

/** Finds the markup in a piece of text that starts at offset. */
export function findMarks(text: string, v: Vocabulary, offset = 0): Mark[] {
  const marks: Mark[] = []
  for (const m of text.matchAll(pattern)) {
    const name = m[1] ?? m[2]
    const kind = name === undefined ? (v.phonemes ? 'ipa' : 'ipa-off') : pause.test(name) ? 'pause' : v.tags.has(tagKey(name)) ? 'tag' : undefined
    if (kind) marks.push({ kind, from: offset + m.index, to: offset + m.index + m[0].length })
  }
  return marks
}

/** True when an issue is about a whole tag that does nothing with this model. */
export function isDeadTag(issue: Issue, text: string): boolean {
  return issue.kind === 'tag' && issue.severity === 'warning' && issue.replace === '' && /^[[<][^[\]<>]+[\]>]$/.test(text.slice(issue.start, issue.end))
}
