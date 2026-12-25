/** Longer clips get a plain bar: decoding an hour of sound would need gigabytes. */
export const maxWaveformSeconds = 20 * 60

/** The loudest sample in each of n equal pieces, scaled so that the loudest piece is 1. */
export function peaksOf(samples: Float32Array, n: number): number[] {
  const out: number[] = []
  let top = 0
  for (let i = 0; i < n; i++) {
    const end = Math.floor(((i + 1) * samples.length) / n)
    let peak = 0
    for (let j = Math.floor((i * samples.length) / n); j < end; j++) peak = Math.max(peak, Math.abs(samples[j]))
    out.push(peak)
    top = Math.max(top, peak)
  }
  return top > 0 ? out.map((p) => p / top) : out
}

/** Reads the outline of a sound file. A low rate is plenty for a picture and saves memory. */
export async function readPeaks(file: ArrayBuffer, n: number): Promise<number[]> {
  const context = new OfflineAudioContext(1, 1, 8000)
  const sound = await context.decodeAudioData(file)
  return peaksOf(sound.getChannelData(0), n)
}

/** The highest peak of each of so many equal parts of a sound. */
export function thinned(peaks: number[], bars: number): number[] {
  if (!peaks.length) return []
  return Array.from({ length: bars }, (_, i) => {
    const from = Math.floor((i * peaks.length) / bars)
    const to = Math.max(from + 1, Math.floor(((i + 1) * peaks.length) / bars))
    return Math.max(...peaks.slice(from, to))
  })
}
