const rate = 16000

/** A tone whose loudness moves like syllables and pauses, as a 16-bit WAV file. */
export function speechLikeWav(seconds: number): Buffer {
  const n = Math.round(seconds * rate)
  const file = Buffer.alloc(44 + 2 * n)
  file.write('RIFF', 0)
  file.writeUInt32LE(36 + 2 * n, 4)
  file.write('WAVEfmt ', 8)
  file.writeUInt32LE(16, 16)
  file.writeUInt16LE(1, 20)
  file.writeUInt16LE(1, 22)
  file.writeUInt32LE(rate, 24)
  file.writeUInt32LE(2 * rate, 28)
  file.writeUInt16LE(2, 32)
  file.writeUInt16LE(16, 34)
  file.write('data', 36)
  file.writeUInt32LE(2 * n, 40)
  for (let i = 0; i < n; i++) {
    const t = i / rate
    const syllable = Math.abs(Math.sin(Math.PI * 3.1 * t + Math.sin(t * 1.7)))
    const phrase = Math.max(0, Math.sin(t * 0.9 + 0.4)) ** 0.3
    file.writeInt16LE(Math.round(9000 * syllable * phrase * Math.sin(2 * Math.PI * 180 * t)), 44 + 2 * i)
  }
  return file
}
