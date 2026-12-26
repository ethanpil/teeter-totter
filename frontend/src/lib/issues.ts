import type { Edit, Issue } from './types'

/** Every known place of an issue in the text, without places that do not exist in it. */
export function placesOf(issue: Issue, length: number): Edit[] {
  const { start, end, replace, more } = issue
  return [{ start, end, replace }, ...more].filter((p) => p.end > p.start && p.end <= length)
}

/**
 * Carries edits over from the text that was checked to the present one. Edits in
 * the stretch that has changed since then are left out.
 */
export function carryOver(edits: Edit[], checked: string, now: string): Edit[] {
  const shorter = Math.min(checked.length, now.length)
  let same = 0
  while (same < shorter && checked[same] === now[same]) same++
  let tail = 0
  // Not at(-1): Safari 15.0 to 15.3 lacks it.
  while (tail < shorter - same && checked[checked.length - 1 - tail] === now[now.length - 1 - tail]) tail++
  const shift = now.length - checked.length
  return edits.flatMap((e) => {
    if (e.end <= same) return [e]
    if (e.start >= checked.length - tail) return [{ ...e, start: e.start + shift, end: e.end + shift }]
    return []
  })
}

/** Takes one of the two spaces along that would be left around something removed. */
export function closeGap(edit: Edit, text: string): Edit {
  const { start, end, replace } = edit
  if (replace || (start > 0 && text[start - 1] !== ' ')) return edit
  if (text[end] === ' ') return { ...edit, end: end + 1 }
  return start > 0 && /^([.,;:!?\n]|$)/.test(text.slice(end, end + 1)) ? { ...edit, start: start - 1 } : edit
}

/** Says what a fix button does when the issue occurs more than once. */
export function fixHint(issue: Issue): string {
  if (issue.count < 2) return ''
  const places = issue.more.length + 1
  return places < issue.count ? `Changes the first ${places} places` : `Changes all ${places} places`
}
