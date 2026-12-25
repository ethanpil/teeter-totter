import { execFileSync } from 'node:child_process'
import fs from 'node:fs'

export interface Sound {
  rate: number
  samples: Int16Array
  seconds: number
}

/** Reads a 16-bit mono WAV file made by the app. */
export function readWav(file: string): Sound {
  const b = fs.readFileSync(file)
  if (b.toString('latin1', 0, 4) !== 'RIFF' || b.toString('latin1', 8, 12) !== 'WAVE') throw new Error(`${file} is not a WAV file`)
  let rate = 0
  for (let at = 12; at + 8 <= b.length; ) {
    const id = b.toString('latin1', at, at + 4)
    const size = b.readUInt32LE(at + 4)
    if (id === 'fmt ') rate = b.readUInt32LE(at + 12)
    if (id === 'data') {
      if (at + 8 + size > b.length) throw new Error(`${file} is cut off`)
      const samples = new Int16Array(b.buffer.slice(b.byteOffset + at + 8, b.byteOffset + at + 8 + size))
      return { rate, samples, seconds: samples.length / rate }
    }
    at += 8 + size + (size % 2)
  }
  throw new Error(`${file} has no sound`)
}

/** Loudness of a stretch of sound, 0 to 1. */
export function level({ rate, samples }: Sound, from = 0, to = Infinity): number {
  const part = samples.subarray(Math.round(from * rate), Math.min(samples.length, Math.round(to * rate)))
  return Math.sqrt(part.reduce((sum, v) => sum + (v / 32768) ** 2, 0) / Math.max(1, part.length))
}

/**
 * What a speech recogniser hears, and the share of wrong words. TT_ASR is the
 * command for it: <command> <file> <expected text> [language], which prints
 * {"text": ..., "wer": ...}. Undefined when it is not set.
 */
export function listen(file: string, expected: string, language = 'en'): { text: string; wer: number } | undefined {
  if (!process.env.TT_ASR) return undefined
  const [command, ...args] = process.env.TT_ASR.split(' ')
  return JSON.parse(execFileSync(command, [...args, file, expected, language], { encoding: 'utf8', stdio: ['ignore', 'pipe', 'ignore'] }))
}
