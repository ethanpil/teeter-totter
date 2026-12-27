import type { Clip, Control, Job, Section } from './types'

/** Download and disk sizes in decimal units, as file managers and stores show them. */
export function bytes(n: number): string {
  if (n < 1000) return `${Math.max(0, Math.round(n))} bytes`
  const units = ['KB', 'MB', 'GB', 'TB']
  let i = -1
  do {
    n /= 1000
    i++
  } while (n >= 999.5 && i < units.length - 1)
  return `${n < 10 && i > 0 ? n.toFixed(1).replace(/\.0$/, '') : Math.round(n)} ${units[i]}`
}

/** Memory in binary units, so that an 8 GB computer is called 8 GB. */
export function memory(n: number): string {
  const gb = n / 2 ** 30
  if (gb >= 1) return `${gb.toFixed(1).replace(/\.0$/, '')} GB`
  return `${Math.round(n / 2 ** 20)} MB`
}

/** "9 s", "1 min 5 s", "2 h 3 min" */
export function duration(seconds: number): string {
  const s = Math.max(0, seconds)
  if (s < 9.95) return `${s.toFixed(1).replace(/\.0$/, '')} s`
  const whole = Math.round(s)
  if (whole < 60) return `${whole} s`
  if (whole < 3600) return whole % 60 ? `${Math.floor(whole / 60)} min ${whole % 60} s` : `${whole / 60} min`
  const minutes = Math.round(whole / 60)
  const hours = Math.floor(minutes / 60)
  return minutes % 60 ? `${hours} h ${minutes % 60} min` : `${hours} h`
}

/** "0:07", "12:30", "1:02:03" */
export function clock(seconds: number): string {
  const s = Math.max(0, Math.floor(seconds))
  const pad = (n: number) => String(n).padStart(2, '0')
  const h = Math.floor(s / 3600)
  const m = Math.floor((s % 3600) / 60)
  return h ? `${h}:${pad(m)}:${pad(s % 60)}` : `${m}:${pad(s % 60)}`
}

/** The length of a clip. Sound shorter than a second is not nothing. */
export const clipLength = (seconds: number) => clock(seconds > 0 ? Math.max(1, seconds) : 0)

/**
 * A clip's name for a narrow list. An automatic name repeats the model and the
 * voice, which have their own line. The end, such as " (2).mp3", tells clips
 * with the same words apart and must not be cut off.
 */
export function clipTitle(c: Pick<Clip, 'name' | 'modelName' | 'voiceName'>): { start: string; end: string } {
  const made = [c.modelName, c.voiceName].filter(Boolean).map((p) => `${p} - `).join('')
  const name = c.name.startsWith(made) ? c.name.slice(made.length) : c.name
  const end = /( \(\d+\))?\.[^.]+$/.exec(name)?.[0] ?? ''
  return { start: name.slice(0, name.length - end.length), end }
}

/** A long file name for a title. The end tells files with the same words apart, so the middle goes. */
export function shortName(name: string, most = 60): string {
  const letters = [...name]
  return letters.length <= most ? name : `${letters.slice(0, most - 13).join('')}…${letters.slice(-12).join('')}`
}

/** "Today 14:05", "Yesterday 09:12", "3 Dec 2026" */
export function when(ms: number, now = Date.now()): string {
  const d = new Date(ms)
  const time = d.toLocaleTimeString('en-GB', { hour: '2-digit', minute: '2-digit' })
  const midnight = new Date(now)
  midnight.setHours(0, 0, 0, 0)
  if (ms >= midnight.getTime()) return `Today ${time}`
  midnight.setDate(midnight.getDate() - 1)
  if (ms >= midnight.getTime()) return `Yesterday ${time}`
  return d.toLocaleDateString('en-GB', { day: 'numeric', month: 'short', year: 'numeric' })
}

function decimals(step: number): number {
  return (String(step).split('.')[1] ?? '').length
}

/** What follows the number. A word needs a space before it, a sign does not. */
export const unitOf = ({ unit = '' }: Control) => (/^[a-z]{2,}/i.test(unit) ? ` ${unit}` : unit)

export const controlValue = (c: Control, value: number) => value.toFixed(decimals(c.step)) + unitOf(c)

/** The help of a control with its default and range, for people who like to turn every knob. */
export function controlHelp(c: Control, normal: number): string {
  const usual =
    c.type === 'range'
      ? `Normally ${controlValue(c, normal)}, from ${controlValue(c, c.min)} to ${controlValue(c, c.max)}.`
      : `Normally ${c.type === 'toggle' ? (normal ? 'on' : 'off') : (c.options.find((o) => o.value === normal)?.label ?? normal)}.`
  return sentences(c.help, usual)
}

/** Joins texts of which some have no full stop, because each also stands alone. */
export function sentences(...texts: string[]): string {
  const shown = texts.filter(Boolean)
  return shown.map((t, i) => (i < shown.length - 1 && !t.endsWith('.') ? `${t}.` : t)).join(' ')
}

/** Joins words the way a sentence does: "a, b and c". */
export function sentenceList(words: string[]): string {
  if (words.length < 2) return words.join('')
  return `${words.slice(0, -1).join(', ')} and ${words[words.length - 1]}`
}

export function count(n: number, one: string, many = one + 's'): string {
  return `${n.toLocaleString('en-GB')} ${n === 1 ? one : many}`
}

/** Says where words may be missing in a clip, for example "in parts 2 and 4", or "" if nowhere. */
export function incompleteParts(sections: Section[]): string {
  const parts = sections.flatMap((s, i) => (s.incomplete ? [String(i + 1)] : []))
  if (parts.length === 0) return ''
  if (sections.length === 1) return 'in this clip'
  return parts.length > 5 ? `in ${parts.length} parts` : `in ${parts.length === 1 ? 'part' : 'parts'} ${sentenceList(parts)}`
}

/** What is being done for a clip right now. */
export function jobStep(j: Job): string {
  if (j.message) return j.message
  if (j.state === 'queued') return 'Waiting…'
  if (j.state === 'loading') return 'Loading model…'
  return j.sections > 1 ? `Generating part ${Math.min(j.section + 1, j.sections)} of ${j.sections}…` : 'Generating…'
}

export const capital = (s: string) => s.charAt(0).toUpperCase() + s.slice(1)
