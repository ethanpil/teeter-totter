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
  /** Too large to download for the tests: they are skipped unless TT_MODELS has the files. */
  rare?: boolean
}

export const piper: Choice = { model: 'piper', variant: 'standard', language: 'en-US', voice: 'en_US-kristin-medium' }
export const kokoro: Choice = { model: 'kokoro', variant: 'full', language: 'en-US', voice: '' }
export const german: Choice = { model: 'kitten', variant: 'standard', language: 'de-DE', voice: '' }
export const supertonic: Choice = { model: 'supertonic', variant: 'small', language: 'en', voice: '' }
export const pocket: Choice = { model: 'pocket', variant: 'light', language: 'en', voice: '' }
export const cloning: Choice = { ...pocket, cloning: true }
export const phonon: Choice = { model: 'phonon', variant: 'full', language: 'en', voice: '' }
/** 870 MB */
export const chatterbox: Choice = { model: 'chatterbox', variant: 'int8', language: 'en', voice: '', cloning: true, rare: true }
/** 2.9 GB, and 2.4 GB more for the version that invents voices */
export const qwen: Choice = { model: 'qwen', variant: 'customvoice', language: 'en', voice: '', rare: true }
export const qwenDesign: Choice = { ...qwen, variant: 'voicedesign' }
export const choices = [piper, kokoro, german, supertonic, cloning, phonon, chatterbox, qwen, qwenDesign]

const specs = new Map(choices.map((c) => [c.model, readSpec(c.model)]))

function readSpec(id: string): Spec {
  return JSON.parse(fs.readFileSync(path.join(root, 'catalog', `${id}.json`), 'utf8'))
}

/** Where a file can be had. Files that we made ourselves have no source. */
function addressesOf(s: Spec, f: SpecFile): string[] {
  const out: string[] = []
  if (f.source) {
    const { repo, revision } = s.sources[f.source]
    out.push(`https://huggingface.co/${repo}/resolve/${revision}/${f.remote ?? f.path}`)
  }
  if (f.mirror) out.push(`https://github.com/ethanpil/teeter-totter/releases/download/models-v1/${f.mirror}`)
  return out
}

/** A copy in TT_MODELS: in the folder of its repository, or in that of the model as the app has it. A repository can hold another version. */
function localCopy(s: Spec, f: SpecFile): string | undefined {
  const dir = process.env.TT_MODELS
  if (!dir) return undefined
  const places = [path.join(dir, s.id, f.path)]
  if (f.source) places.unshift(path.join(dir, s.sources[f.source].repo, f.remote ?? f.path))
  return places.find((p) => fs.existsSync(p) && fs.statSync(p).size === f.bytes)
}

/** Same rule as core.ModelSpec.Needed. */
export function filesOf(c: Choice): SpecFile[] {
  const allows = (filter: string[] | undefined, v: string) => !filter?.length || filter.includes(v)
  return specs
    .get(c.model)!
    .files.filter((f) => allows(f.variants, c.variant) && allows(f.languages, c.language) && allows(f.voices, c.voice) && (c.cloning || !f.cloning))
}

const place = (dir: string, c: Choice, f: SpecFile) => path.join(dir, c.model, f.path)

/** Whether the tests have all files of a choice. Only rare ones can be missing. */
export const have = (...wanted: Choice[]) => wanted.every((c) => filesOf(c).every((f) => fs.existsSync(place(testModels, c, f))))

/** Gets the models for the tests, once. TT_MODELS can name a folder with copies of Hugging Face repositories. */
export async function fetchModels() {
  for (const c of choices) {
    const spec = specs.get(c.model)!
    for (const f of filesOf(c)) {
      const to = place(testModels, c, f)
      const local = localCopy(spec, f)
      if (fs.existsSync(to) || (c.rare && !local)) continue
      fs.mkdirSync(path.dirname(to), { recursive: true })
      const part = `${to}.part`
      fs.rmSync(part, { force: true }) // it can be a link to a copy that must not be written to
      if (local) linkOrCopy(local, part)
      else execFileSync('curl', ['-fsSL', '--retry', '8', '--retry-all-errors', '-o', part, addressesOf(spec, f)[0]], { stdio: 'inherit' })
      const hash = createHash('sha256')
      for await (const piece of fs.createReadStream(part)) hash.update(piece)
      const sum = hash.digest('hex')
      if (sum !== f.sha256) throw new Error(`${part} has the wrong sha256 ${sum}`)
      fs.renameSync(part, to)
    }
  }
}

/** Puts models into the folder of one app, which never changes a finished file. */
export function installModel(modelsDir: string, c: Choice) {
  for (const f of filesOf(c)) {
    const to = place(modelsDir, c, f)
    fs.mkdirSync(path.dirname(to), { recursive: true })
    if (!fs.existsSync(to)) linkOrCopy(place(testModels, c, f), to) // two versions can share it
  }
}

/** A link costs no space. */
function linkOrCopy(from: string, to: string) {
  try {
    fs.linkSync(from, to)
  } catch (e) {
    if ((e as NodeJS.ErrnoException).code !== 'EXDEV') throw e
    fs.copyFileSync(from, to) // on another drive
  }
}

/** Every address the app may ask for, with the file that belongs there. */
export function addresses(): Map<string, string> {
  const out = new Map<string, string>()
  for (const c of choices.filter((c) => have(c))) {
    for (const f of filesOf(c)) {
      for (const address of addressesOf(specs.get(c.model)!, f)) out.set(address, place(testModels, c, f))
    }
  }
  return out
}
