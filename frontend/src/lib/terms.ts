export interface Paragraph {
  kind: 'heading' | 'item' | 'text'
  text: string
}

const title = /^(section|article|part) [\divx]+\s*[:.-]/i
const item = /^(\([a-z0-9]{1,3}\)|\d{1,2}\.|[a-z]\.|[-*•])\s*\S/i

/**
 * Licence texts come with fixed line breaks, which look torn in a narrow box.
 * This joins the lines of a paragraph again. No word is changed or left out.
 */
export function paragraphs(terms: string): Paragraph[] {
  const lines = terms.split(/\r?\n/).map((l) => l.trim())
  const width = usualLength(lines.filter(Boolean))
  const wrapped = width < 130 // else every line is a whole paragraph
  const out: string[] = []
  let open = false // the last line was a full one, so the next one continues it
  for (const line of lines) {
    if (line && open && !item.test(line) && !title.test(line)) out[out.length - 1] += ` ${line}`
    else if (line) out.push(line)
    open = wrapped && !title.test(line) && line.length > 0.55 * width
  }
  return out.map((text) => ({ kind: kindOf(text), text }))
}

function usualLength(lines: string[]): number {
  const lengths = lines.map((l) => l.length).sort((a, b) => a - b)
  return lengths[Math.floor(lengths.length / 2)] ?? 0
}

function kindOf(text: string): Paragraph['kind'] {
  if (text.length < 70 && /^[A-Z0-9].*[^.;:,]$/.test(text)) return 'heading'
  return item.test(text) ? 'item' : 'text'
}
