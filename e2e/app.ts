import { test as base, expect, type Page } from '@playwright/test'
import { spawn, type ChildProcess } from 'node:child_process'
import fs from 'node:fs'
import net from 'node:net'
import os from 'node:os'
import path from 'node:path'
import { Internet } from './internet.ts'
import { installModel, type Choice } from './models.ts'
import { program } from './paths.ts'

export * from '../frontend/tests/e2e/screen.ts'
export { expect }

interface Pretended {
  features?: string[]
  totalMemory?: number
  freeMemory?: number
}

/** One copy of the app with its own data, in a folder with spaces and accents. */
export class App {
  readonly home = fs.mkdtempSync(path.join(os.tmpdir(), 'Teeter Tötter '))
  readonly data = path.join(this.home, 'data')
  readonly models = path.join(this.data, 'models')
  readonly history = path.join(this.home, 'Music', 'Teeter Totter')
  readonly internet = new Internet(this.home)
  /** Answers of the file dialogs, as TT_DIALOG_OPEN, TT_DIALOG_SAVE and TT_DIALOG_FOLDER. */
  dialogs: Record<string, string> = {}
  /** What to pretend about this computer: fields of core.Machine. */
  machine: Pretended = {}
  url = ''
  log = ''
  #process?: ChildProcess

  constructor() {
    fs.mkdirSync(path.dirname(this.history))
    fs.mkdirSync(this.data)
  }

  settings(change: object) {
    fs.writeFileSync(path.join(this.data, 'settings.json'), JSON.stringify(change))
  }

  async start() {
    const port = await freePort()
    this.url = `http://127.0.0.1:${port}`
    const env = { ...process.env, HOME: this.home, WAILS_SERVER_PORT: String(port), TT_MACHINE: JSON.stringify(this.machine), ...this.internet.env, ...this.dialogs }
    const app = spawn(program, ['-data', this.data], { env, stdio: ['ignore', 'pipe', 'pipe'] })
    for (const out of [app.stdout, app.stderr]) out.on('data', (b: Buffer) => (this.log += b))
    this.#process = app
    const before = this.log.length
    const log = () => this.log.slice(before)
    await expect(async () => {
      if (app.exitCode !== null) throw new Error(`The app ended with code ${app.exitCode}: ${this.log}`)
      expect((await fetch(`${this.url}/health`)).ok).toBe(true)
      // A browser misses what happens before it is connected. The window of the real app does not.
      expect(log()).toContain('model files checked')
    }).toPass({ timeout: 30_000 })
  }

  /** Ends the app as closing its window does, and returns its exit code. */
  async stop(): Promise<number | null> {
    const app = this.#process
    if (!app || app.exitCode !== null) return app?.exitCode ?? null
    const ended = new Promise<number | null>((done) => app.once('exit', done))
    app.kill('SIGTERM')
    return ended
  }

  /** Ends the app without giving it time to do anything, as a power cut does. */
  async crash() {
    const app = this.#process!
    const ended = new Promise((done) => app.once('exit', done))
    app.kill('SIGKILL')
    await ended
  }

  /** Memory that the app uses now, in bytes. */
  memory(): number {
    const status = fs.readFileSync(`/proc/${this.#process!.pid}/status`, 'utf8')
    return Number(/^VmRSS:\s+(\d+) kB$/m.exec(status)![1]) * 1024
  }

  clip = (name: string) => path.join(this.history, name)

  async remove() {
    await this.stop()
    this.internet.stop()
    fs.rmSync(this.home, { recursive: true, force: true })
  }
}

function freePort(): Promise<number> {
  return new Promise((done, failed) => {
    const s = net.createServer().once('error', failed)
    s.listen(0, '127.0.0.1', () => {
      const { port } = s.address() as net.AddressInfo
      s.close(() => done(port))
    })
  })
}

/** What is there before the app starts. */
interface Before {
  /** Models besides the one that comes with the app. */
  models?: Choice[]
  settings?: object
  dialogs?: (app: App) => Record<string, string>
  machine?: Pretended
}

/** Settings for a quiet, repeatable run that tells how each clip was made. */
export const quiet = { firstRunDone: true, autoplay: false, checkUpdates: false, format: 'wav', threads: 2, debugTab: true }

export const test = base.extend<{ before: Before; expectedProblems: string[]; app: App }>({
  before: [{}, { option: true }],
  app: async ({ before }, use, info) => {
    const app = new App()
    app.settings(before.settings ?? quiet)
    app.dialogs = before.dialogs?.(app) ?? {}
    app.machine = before.machine ?? {}
    for (const c of before.models ?? []) installModel(app.models, c)
    await app.internet.start()
    try {
      await app.start()
      await use(app)
    } finally {
      await app.remove()
      if (info.errors.length) await info.attach('log', { body: app.log })
    }
  },
  expectedProblems: [[], { option: true }],
  page: async ({ page, app, expectedProblems }, use, info) => {
    const problems: string[] = []
    page.on('pageerror', (e) => problems.push(String(e)))
    page.on('console', (m) => m.type() === 'error' && problems.push(m.text()))
    await open(page, app)
    await use(page)
    // The app waits 5 seconds for a page that is still connected. After a failure the page is wanted for the picture.
    if (!info.errors.length) await page.goto('about:blank')
    expect(problems.filter((p) => !expectedProblems.some((e) => p.includes(e))), 'errors on the console').toEqual([])
  },
})

export async function open(page: Page, app: App) {
  await page.goto(app.url)
  await expect(page.locator('.tt-app')).toBeVisible({ timeout: 30_000 })
}

/** Leaving the page does what closing the window does: choices are saved. */
export async function close(page: Page, app: App) {
  await page.goto('about:blank')
  expect(await app.stop(), app.log).toBe(0)
}

/** Closes the app and starts it again with the same data. */
export async function restart(page: Page, app: App) {
  await close(page, app)
  await app.start()
  await open(page, app)
}

/** Chooses a seed, so that the same settings make the same speech. */
export async function fixSeed(page: Page, seed: string) {
  const fixed = page.getByLabel('Fixed seed')
  if (!(await fixed.isVisible())) await page.getByRole('button', { name: 'Advanced' }).click()
  await fixed.check()
  await page.getByRole('spinbutton', { name: 'Seed' }).fill(seed)
  await page.keyboard.press('Tab')
}

/** Makes a clip and waits until it is in the history. */
export async function generate(page: Page, filename: string) {
  await page.getByLabel('File name').fill(filename)
  await page.getByRole('button', { name: 'Generate', exact: true }).click()
  await finished(page, filename)
}

export async function finished(page: Page, filename: string) {
  const player = page.getByRole('region', { name: 'Player' })
  await expect(player.getByRole('strong').first()).toContainText(filename, { timeout: 4 * 60_000 })
  await expect(page.getByRole('button', { name: 'Generate', exact: true })).toBeVisible()
}
