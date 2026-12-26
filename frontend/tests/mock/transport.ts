import { objectNames, setTransport } from '@wailsio/runtime'

const servicePath = 'github.com/ethanpil/teeter-totter/internal/app.'

/** Wails names a method by the FNV-1a hash of its full Go name. */
export function methodID(name: string): number {
  let hash = 2166136261
  for (const byte of new TextEncoder().encode(servicePath + name)) hash = Math.imul(hash ^ byte, 16777619) >>> 0
  return hash
}

export interface Service {
  /** "SynthService.Check" and so on. */
  methods: Record<string, (...args: never[]) => unknown>
  emit: (name: string, data: unknown) => void
  sendLevel: (seconds: number, peak: number) => void
}

export function connect(service: Service) {
  const names = new Map(Object.keys(service.methods).map((name) => [methodID(name), name]))

  setTransport({
    async call(object: number, _method: number, _window: string, args: { methodID?: number; args?: never[] }) {
      if (object !== objectNames.Call) return null
      const run = service.methods[names.get(args.methodID ?? 0) ?? ''] // looked up now: a test may have replaced it
      if (!run) throw new ReferenceError(`unknown bound method id ${args.methodID}`)
      return structuredClone(await run(...(args.args ?? [])))
    },
  })

  service.emit = (name, data) => {
    const wails = (window as unknown as { _wails: { dispatchWailsEvent(e: unknown): void } })._wails
    wails.dispatchWailsEvent({ name, data: structuredClone(data) })
  }
  service.sendLevel = mockStream()
}

/** Plays the server side of the runtime's stream protocol inside fetch, for one stream. */
function mockStream(): Service['sendLevel'] {
  const real = window.fetch
  let connection = 0
  let queue: { kind: number; payload: ArrayBuffer }[] = []
  let wake = () => {}

  const push = (kind: number, payload: ArrayBuffer) => {
    queue.push({ kind, payload })
    wake()
  }

  async function poll(): Promise<Response> {
    while (!queue.length) await new Promise<void>((done) => (wake = done))
    const frames = queue
    queue = []
    const out = new DataView(new ArrayBuffer(9 + frames.reduce((n, f) => n + 9 + f.payload.byteLength, 0)))
    ;[0x57, 0x53, 0x31, 0, 0].forEach((b, i) => out.setUint8(i, b))
    out.setUint32(5, frames.length)
    let at = 9
    for (const f of frames) {
      out.setUint32(at, connection)
      out.setUint8(at + 4, f.kind)
      out.setUint32(at + 5, f.payload.byteLength)
      new Uint8Array(out.buffer).set(new Uint8Array(f.payload), at + 9)
      at += 9 + f.payload.byteLength
    }
    return new Response(out.buffer)
  }

  window.fetch = async (input, init) => {
    const url = String(input instanceof Request ? input.url : input)
    if (!url.includes('/wails/stream/')) return real(input, init)
    if (url.endsWith('/poll')) return poll()
    const headers = new Headers(init?.headers)
    if (headers.get('x-wails-stream-kind') === '1') {
      connection = Number(headers.get('x-wails-stream-conn'))
      push(1, new ArrayBuffer(0))
    }
    return new Response(null, { status: 204 })
  }
  return (seconds, peak) => push(0, new Float32Array([seconds, peak]).buffer)
}
