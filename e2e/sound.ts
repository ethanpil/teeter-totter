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

export function writeWav(file: string, { rate, samples }: Omit<Sound, 'seconds'>) {
  const head = Buffer.alloc(44)
  head.write('RIFF')
  head.writeUInt32LE(36 + samples.byteLength, 4)
  head.write('WAVEfmt ', 8)
  head.writeUInt32LE(16, 16)
  head.writeUInt16LE(1, 20) // PCM
  head.writeUInt16LE(1, 22) // mono
  head.writeUInt32LE(rate, 24)
  head.writeUInt32LE(rate * 2, 28)
  head.writeUInt16LE(2, 32)
  head.writeUInt16LE(16, 34)
  head.write('data', 36)
  head.writeUInt32LE(samples.byteLength, 40)
  fs.writeFileSync(file, Buffer.concat([head, Buffer.from(samples.buffer, samples.byteOffset, samples.byteLength)]))
}

/** The usual pitch of a voice in Hz: the middle one of all stretches that have a clear pitch. */
export function pitch(sound: Sound): number {
  const { rate, samples } = sound
  const size = Math.round(0.04 * rate)
  const usual = level(sound)
  const found: number[] = []
  for (let at = 0; at + 2 * size <= samples.length; at += size) {
    if (level(sound, at / rate, (at + size) / rate) < usual) continue
    const likeness = (lag: number) => {
      let both = 0
      let one = 0
      let other = 0
      for (let i = at; i < at + size; i++) {
        both += samples[i] * samples[i + lag]
        one += samples[i] ** 2
        other += samples[i + lag] ** 2
      }
      return both / Math.sqrt(one * other || 1)
    }
    const lags = Array.from({ length: Math.floor(rate / 60) - Math.ceil(rate / 400) }, (_, i) => i + Math.ceil(rate / 400))
    const values = lags.map(likeness)
    const best = Math.max(...values)
    // Twice the right distance fits as well, so the shortest good one counts.
    if (best > 0.8) found.push(rate / lags[values.findIndex((v, i) => v > 0.93 * best && v >= (values[i + 1] ?? 0))])
  }
  if (!found.length) throw new Error('There is no voice in this sound')
  return found.sort((a, b) => a - b)[Math.floor(found.length / 2)]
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
