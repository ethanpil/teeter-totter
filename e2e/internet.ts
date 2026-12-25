import { execFileSync } from 'node:child_process'
import fs from 'node:fs'
import http from 'node:http'
import https from 'node:https'
import type { AddressInfo } from 'node:net'
import path from 'node:path'
import { addresses } from './models.ts'

export interface Hit {
  url: string
  status: number
  range?: string
}

const storage = 'https://cas-bridge.xethub.hf.co/'

/**
 * Stands in for the whole internet: a proxy that answers for Hugging Face and
 * GitHub with the test models. The app trusts only its certificate, so nothing
 * real can be reached.
 */
export class Internet {
  hits: Hit[] = []
  /** Hosts that answer every request with an error, and its number. */
  broken = new Map<string, number>()
  /** Bytes per second, or 0 for no limit. */
  rate = 0

  #files = addresses()
  #proxy = http.createServer()
  #site: https.Server
  #certificate: string

  constructor(dir: string) {
    const key = path.join(dir, 'key.pem')
    this.#certificate = path.join(dir, 'certificate.pem')
    const names = ['huggingface.co', 'cas-bridge.xethub.hf.co', 'github.com', 'api.github.com'].map((n) => `DNS:${n}`).join()
    const args = ['req', '-x509', '-newkey', 'rsa:2048', '-nodes', '-days', '2', '-subj', '/CN=test', '-addext', `subjectAltName=${names}`]
    execFileSync('openssl', [...args, '-keyout', key, '-out', this.#certificate], { stdio: 'pipe' })
    this.#site = https.createServer({ key: fs.readFileSync(key), cert: fs.readFileSync(this.#certificate) }, (q, a) => void this.#answer(q, a))
    this.#proxy.on('connect', (_, socket) => {
      socket.on('error', () => socket.destroy()) // the app hangs up when a download is cancelled
      socket.write('HTTP/1.1 200 OK\r\n\r\n')
      this.#site.emit('connection', socket)
    })
  }

  start = () => new Promise<void>((done) => this.#proxy.listen(0, '127.0.0.1', done))

  stop() {
    this.#proxy.closeAllConnections()
    this.#proxy.close()
  }

  /** Environment of a program that shall use it. */
  get env() {
    const proxy = `http://127.0.0.1:${(this.#proxy.address() as AddressInfo).port}`
    return { HTTPS_PROXY: proxy, https_proxy: proxy, NO_PROXY: '', no_proxy: '', SSL_CERT_FILE: this.#certificate, SSL_CERT_DIR: '/nonexistent' }
  }

  async #answer(ask: http.IncomingMessage, answer: http.ServerResponse) {
    const url = `https://${ask.headers.host}${decodeURI(ask.url ?? '')}`
    const { range } = ask.headers
    const reply = (status: number, headers: http.OutgoingHttpHeaders = {}) => {
      this.hits.push({ url, status, range })
      answer.writeHead(status, headers)
    }
    const failure = this.broken.get(ask.headers.host!)
    if (failure) {
      reply(failure)
      answer.end()
      return
    }
    // Hugging Face sends every download on to its storage.
    const wanted = url.startsWith(storage) ? url.slice(storage.length) : url
    const file = this.#files.get(wanted)
    if (!file) {
      reply(404)
      answer.end()
    } else if (new URL(url).host === 'huggingface.co') {
      reply(302, { location: storage + wanted })
      answer.end()
    } else {
      await this.#send(file, range, reply, answer)
    }
  }

  async #send(file: string, range: string | undefined, reply: (status: number, headers: http.OutgoingHttpHeaders) => void, answer: http.ServerResponse) {
    const { size } = fs.statSync(file)
    const start = Number(/^bytes=(\d+)-$/.exec(range ?? '')?.[1] ?? 0)
    if (start) reply(206, { 'content-length': size - start, 'content-range': `bytes ${start}-${size - 1}/${size}` })
    else reply(200, { 'content-length': size })
    const pieces = fs.createReadStream(file, { start, highWaterMark: 256 << 10 })
    for await (const piece of pieces) {
      if (answer.destroyed) break
      answer.write(piece)
      if (this.rate) await new Promise((r) => setTimeout(r, (1000 * piece.length) / this.rate))
    }
    answer.end()
  }
}
