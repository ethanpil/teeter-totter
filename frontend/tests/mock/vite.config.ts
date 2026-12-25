import type { IncomingMessage, ServerResponse } from 'node:http'
import { fileURLToPath } from 'node:url'
import { mergeConfig, type Plugin } from 'vite'
import base from '../../vite.config.ts'
import { speechLikeWav } from './wav.ts'

const path = (p: string) => fileURLToPath(new URL(p, import.meta.url))

/** Answers /media/<seconds>-<name>.wav the way the app does, with Range support. */
function media(): Plugin {
  const answer = (req: IncomingMessage, res: ServerResponse, next: () => void) => {
    const seconds = /^\/media\/([\d.]+)-/.exec(req.url ?? '')?.[1]
    if (!seconds) return next()
    const file = speechLikeWav(Number(seconds))
    const range = /bytes=(\d+)-(\d*)/.exec(req.headers.range ?? '')
    const from = range ? Number(range[1]) : 0
    const to = range?.[2] ? Number(range[2]) : file.length - 1
    res.writeHead(range ? 206 : 200, {
      'Content-Type': 'audio/wav',
      'Accept-Ranges': 'bytes',
      'Content-Length': to - from + 1,
      ...(range && { 'Content-Range': `bytes ${from}-${to}/${file.length}` }),
    })
    res.end(file.subarray(from, to + 1))
  }
  return { name: 'mock-media', configureServer: (server) => void server.middlewares.use(answer) }
}

// The real screen with a stand-in for the Go side. Nothing here is ever built.
export default mergeConfig(base, {
  root: path('.'),
  publicDir: path('../../public'),
  cacheDir: path('../../node_modules/.vite-mock'),
  server: { port: 9246, fs: { allow: [path('../../..')] } },
  plugins: [media()],
})
