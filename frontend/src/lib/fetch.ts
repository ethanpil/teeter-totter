export async function fetchFile(url: string): Promise<ArrayBuffer> {
  const answer = await fetch(url)
  if (!answer.ok) throw new Error(`${url}: ${answer.status} ${answer.statusText}`)
  return answer.arrayBuffer()
}

export const soundType = (url: string) => (/\.wav\b/.test(url) ? 'audio/wav' : 'audio/mpeg')
