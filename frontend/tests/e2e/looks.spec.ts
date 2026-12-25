import AxeBuilder from '@axe-core/playwright'
import { expect, test, type Page } from '@playwright/test'
import { choose, model, open, write } from './helpers'

const text =
  'Welcome to Teeter Totter. The ticket costs $5.50 today. [laugh] Take a breath [pause 1s] and visit [Yosemite](/joʊˈsɛmɪti/), where a quokka said HELLO 😀 to me. That is all.'

const download = (page: Page) => page.getByRole('button', { name: /^Download/ }).click()
const settings = (page: Page) => page.getByRole('button', { name: 'Settings', exact: true }).click()

/** Each scene is looked at by a person and checked for contrast, names and roles. */
const scenes: Record<string, { options?: string; act: (page: Page) => Promise<void> }> = {
  empty: { options: 'empty', act: async () => {} },
  welcome: { options: 'first', act: async () => {} },
  piper: {
    act: async (page) => {
      await write(page, text)
      await choose(model(page, 'Piper'))
      await expect(page.getByRole('tabpanel')).toContainText('emoji')
    },
  },
  long: { act: (page) => write(page, `${text}\n`.repeat(20)) },
  away: {
    act: async (page) => {
      const message = 'The history folder D:\\Speech cannot be opened. If it is on a removable drive, connect the drive, or choose another folder in Settings.'
      await page.evaluate((m) => window.mock.failing.set('HistoryService.List', m), message)
      await page.evaluate(() => window.dispatchEvent(new Event('focus')))
      await expect(page.getByRole('button', { name: 'Choose another folder' })).toBeVisible()
    },
  },
  supertonic: {
    act: async (page) => {
      await write(page, text)
      await choose(model(page, 'Supertonic 3'))
      await page.getByRole('button', { name: 'Advanced' }).click()
    },
  },
  blend: {
    act: async (page) => {
      await choose(model(page, 'Kokoro'))
      await page.getByLabel('Blend voices').check()
    },
  },
  terms: {
    act: async (page) => {
      await choose(model(page, 'Supertonic 3'))
      await download(page)
      await expect(page.getByText('398 MB in 1 file')).toBeVisible()
    },
  },
  working: {
    options: 'pace=400',
    act: async (page) => {
      await write(page, text)
      await page.getByRole('button', { name: 'Generate' }).click()
      await expect(page.getByText(/Making part 2/)).toBeVisible()
    },
  },
  debug: {
    options: 'full&update',
    act: async (page) => {
      await page.getByRole('button', { name: 'More for Harbour walk.mp3' }).click()
      await page.getByRole('menuitem', { name: 'How it was made' }).click()
      await expect(page.getByRole('tabpanel')).toContainText('Part 1')
    },
  },
  blocked: { act: (page) => choose(model(page, 'Qwen3-TTS')) },
  pronounce: { act: (page) => page.getByRole('button', { name: 'Pronunciation', exact: true }).click() },
  settings: { act: settings },
}

for (const scheme of ['light', 'dark'] as const) {
  for (const [width, height] of [
    [1280, 800],
    [960, 620],
  ]) {
    test.describe(`${scheme} ${width}x${height}`, () => {
      test.use({ colorScheme: scheme, viewport: { width, height }, reducedMotion: 'reduce' })
      for (const [name, scene] of Object.entries(scenes)) {
        test(name, async ({ page }) => {
          await open(page, scene.options)
          await scene.act(page)
          await page.waitForTimeout(400)
          await page.screenshot({ path: `tests/screenshots/${name}-${scheme}-${width}.png` })
          const sideways = await page.evaluate(() => document.documentElement.scrollWidth > innerWidth || document.documentElement.scrollHeight > innerHeight)
          expect(sideways, 'the page itself must not scroll').toBe(false)
          const { violations } = await new AxeBuilder({ page }).withTags(['wcag2a', 'wcag2aa', 'wcag21aa']).analyze()
          expect(violations.map((v) => `${v.id}: ${v.nodes.map((n) => n.html.slice(0, 160)).join('\n')}`)).toEqual([])
        })
      }
    })
  }
}
