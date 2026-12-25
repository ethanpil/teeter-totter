import { execFileSync } from 'node:child_process'
import { createHash } from 'node:crypto'
import fs from 'node:fs'
import path from 'node:path'
import { root, testModels } from './paths.ts'

interface SpecFile {
  path: string
  bytes: number
  sha256: string
  source?: string
  remote?: string
  mirror?: string
  variants?: string[]
  languages?: string[]
  voices?: string[]
  cloning?: boolean
}

interface Spec {
  id: string
  sources: Record<string, { repo: string; revision: string }>
  files: SpecFile[]
}

export interface Choice {
  model: string
  variant: string
  language: string
  voice: string
  cloning?: boolean
}

export const piper: Choice = { model: 'piper', variant: 'standard', language: 'en-US', voice: 'en_US-kristin-medium' }
export const kokoro: Choice = { model: 'kokoro', variant: 'full', language: 'en-US', voice: '' }
export const german: Choice = { model: 'kitten', variant: 'standard', language: 'de-DE', voice: '' }
export const supertonic: Choice = { model: 'supertonic', variant: 'small', language: 'en', voice: '' }
export const pocket: Choice = { model: 'pocket', variant: 'light', language: 'en', voice: '' }
export const cloning: Choice = { ...pocket, cloning: true }
export const choices = [piper, kokoro, german, supertonic, cloning]

const specs = new Map(choices.map((c) => [c.model, readSpec(c.model)]))

function readSpec(id: string): Spec {
  return JSON.parse(fs.readFileSync(path.join(root, 'catalog', `${id}.json`), 'utf8'))
}

const hub = (s: Spec, f: SpecFile) => {
  const { repo, revision } = s.sources[f.source ?? '']
  return `https://huggingface.co/${repo}/resolve/${revision}/${f.remote ?? f.path}`
}

/** Same rule as core.ModelSpec.Needed. */
export function filesOf(c: Choice): SpecFile[] {
  const allows = (filter: string[] | undefined, v: string) => !filter?.length || filter.includes(v)
  return specs
    .get(c.model)!
    .files.filter((f) => allows(f.variants, c.variant) && allows(f.languages, c.language) && allows(f.voices, c.voice) && (c.cloning || !f.cloning))
}

const place = (dir: string, c: Choice, f: SpecFile) => path.join(dir, c.model, f.path)

/** Gets the models for the tests, once. TT_MODELS can name a folder with copies of Hugging Face repositories. */
export function fetchModels() {
  for (const c of choices) {
    const spec = specs.get(c.model)!
    for (const f of filesOf(c)) {
      const to = place(testModels, c, f)
      if (fs.existsSync(to)) continue
      fs.mkdirSync(path.dirname(to), { recursive: true })
      const part = `${to}.part`
      const local = path.join(process.env.TT_MODELS ?? '', spec.sources[f.source!].repo, f.remote ?? f.path)
      if (process.env.TT_MODELS && fs.existsSync(local)) fs.copyFileSync(local, part)
      else execFileSync('curl', ['-fsSL', '--retry', '8', '--retry-all-errors', '-o', part, hub(spec, f)], { stdio: 'inherit' })
      const sum = createHash('sha256').update(fs.readFileSync(part)).digest('hex')
      if (sum !== f.sha256) throw new Error(`${part} has the wrong sha256 ${sum}`)
      fs.renameSync(part, to)
    }
  }
}

/** Puts models into the folder of one app. Links cost no space, and the app never changes a finished file. */
export function installModel(modelsDir: string, c: Choice) {
  for (const f of filesOf(c)) {
    const to = place(modelsDir, c, f)
    fs.mkdirSync(path.dirname(to), { recursive: true })
    try {
      fs.linkSync(place(testModels, c, f), to)
    } catch (e) {
      if ((e as NodeJS.ErrnoException).code !== 'EXDEV') throw e
      fs.copyFileSync(place(testModels, c, f), to) // the temporary folder is on another drive
    }
  }
}

/** Every address the app may ask for, with the file that belongs there. */
export function addresses(): Map<string, string> {
  const out = new Map<string, string>()
  for (const c of choices) {
    for (const f of filesOf(c)) {
      const file = place(testModels, c, f)
      out.set(hub(specs.get(c.model)!, f), file)
      if (f.mirror) out.set(`https://github.com/ethanpil/teeter-totter/releases/download/models-v1/${f.mirror}`, file)
    }
  }
  return out
}
