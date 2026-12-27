import AxeBuilder from '@axe-core/playwright'
import { expect, test, type Page } from '@playwright/test'
import { addVoice, choose, model, open, recordTake, voice, write } from './helpers'

const text =
  'Welcome to Teeter Totter. The ticket costs $5.50 today. [laugh] Take a breath [pause 1s] and visit [Yosemite](/joʊˈsɛmɪti/), where a quokka said HELLO 😀 to me. That is all.'

const download = (page: Page) => page.getByRole('button', { name: /^Download/ }).click()
const settings = (page: Page) => page.getByRole('button', { name: 'Settings', exact: true }).click()

const usePocket = (page: Page) => choose(model(page, 'Pocket TTS'))
async function startRecording(page: Page) {
  await usePocket(page)
  await addVoice(page)
  await page.getByRole('button', { name: /^Record/ }).click()
  await expect(page.getByRole('region', { name: 'Text to read aloud' })).toBeVisible()
}

/** Kitten, Piper and Kokoro can be made, and Qwen3-TTS is too large for this computer. */
async function collectFour(page: Page) {
  await write(page, 'The ferry leaves at nine. Bring a warm coat, because the wind out there is cold. [laugh]')
  for (const name of ['Kitten TTS', 'Piper', 'Kokoro', 'Qwen3-TTS']) {
    await choose(model(page, name))
    await page.locator('.tt-generate').getByRole('button', { name: 'Add to Compare' }).click()
  }
  await page.locator('.tt-header').getByRole('button', { name: /^Compare/ }).click()
  await expect(page.getByRole('listitem', { name: 'Voice 4' })).toContainText('Needs about 8 GB')
}

/** Each scene is looked at by a person and checked for contrast, names and roles. */
const scenes: Record<string, { options?: string; act: (page: Page) => Promise<void> }> = {
  empty: { options: 'empty', act: async () => {} },
  welcome: { options: 'first', act: async () => {} },
  piper: {
    act: async (page) => {
      await write(page, text)
      await choose(model(page, 'Piper'))
      await expect(page.getByRole('tabpanel')).toContainText('Emoji')
    },
  },
  long: { act: (page) => write(page, `${text}\n`.repeat(20)) },
  away: {
    act: async (page) => {
      const message = "Can't open D:\\Speech. Check that its drive is connected."
      await page.evaluate((m) => window.mock.failing.set('HistoryService.List', m), message)
      await page.evaluate(() => window.dispatchEvent(new Event('focus')))
      await expect(page.getByRole('button', { name: 'Change folder' })).toBeVisible()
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
      await expect(page.getByRole('button', { name: /^Download \d+ MB/ }).last()).toBeVisible()
    },
  },
  working: {
    options: 'pace=400',
    act: async (page) => {
      await write(page, text)
      await page.getByRole('button', { name: 'Generate', exact: true }).click()
      await expect(page.getByText(/Generating part 2/)).toBeVisible()
    },
  },
  incomplete: {
    act: async (page) => {
      await write(page, 'This part is STUCK somewhere in the middle of a rather long sentence.')
      await page.getByRole('button', { name: 'Generate', exact: true }).click()
      await expect(page.getByRole('region', { name: 'Player' })).toContainText('Words may be missing')
    },
  },
  debug: {
    options: 'full&update&debug',
    act: async (page) => {
      await page.getByRole('button', { name: 'More for Harbour walk.mp3' }).click()
      await page.getByRole('menuitem', { name: 'Show debug report' }).click()
      await expect(page.getByRole('tabpanel')).toContainText('Part 1')
    },
  },
  qwen: {
    options: 'ready=qwen',
    act: async (page) => {
      await choose(model(page, 'Qwen3-TTS'))
      await page.getByRole('button', { name: 'Advanced' }).click()
      await page.getByLabel('Block overlap', { exact: true }).scrollIntoViewIfNeeded()
    },
  },
  'described-voice': {
    options: 'ready=qwen',
    act: async (page) => {
      await write(page, `${text} `.repeat(2))
      await choose(model(page, 'Qwen3-TTS'))
      await page.getByLabel('Voice type').selectOption('Described voice')
      await page.getByLabel('Describe the voice').fill('A gravelly, very deep voice of an old sea captain.')
      await expect(page.getByRole('tabpanel')).toContainText('Voice may change between parts')
    },
  },
  blocked: { act: (page) => choose(model(page, 'Qwen3-TTS')) },
  pronounce: { act: (page) => page.getByRole('button', { name: 'Pronunciation', exact: true }).click() },
  settings: { act: settings },
  presets: {
    options: 'presets',
    act: async (page) => {
      await page.getByRole('button', { name: /^Presets/ }).click()
      await page.getByRole('menuitem', { name: 'Manage presets' }).click()
      await expect(page.getByRole('dialog')).toContainText("This model isn't available")
    },
  },
  'preset-menu': { options: 'presets', act: (page) => page.getByRole('button', { name: /^Presets/ }).click() },
  'preset-in-use': {
    options: 'presets',
    act: async (page) => {
      await page.getByRole('button', { name: /^Presets/ }).click()
      await page.getByRole('menuitem', { name: 'Bedtime' }).click()
      await expect(page.getByRole('button', { name: 'Presets: Bedtime' })).toBeVisible()
    },
  },
  'delete-preset': {
    options: 'presets',
    act: async (page) => {
      await page.getByRole('button', { name: /^Presets/ }).click()
      await page.getByRole('menuitem', { name: 'Manage presets' }).click()
      await page.getByRole('button', { name: 'More for Bedtime' }).click()
      await page.getByRole('menuitem', { name: 'Delete' }).click()
    },
  },
  'save-preset': {
    act: async (page) => {
      await page.getByRole('button', { name: /^Presets/ }).click()
      await page.getByRole('menuitem', { name: 'Save as preset' }).click()
    },
  },
  'compare-empty': { options: 'presets', act: (page) => page.getByRole('button', { name: 'Compare' }).first().click() },
  'compare-problems': { options: 'ready=kokoro', act: collectFour },
  'compare-working': {
    options: 'ready=kokoro&pace=300',
    act: async (page) => {
      await collectFour(page)
      await page.getByRole('button', { name: /^(Generate|Regenerate) / }).click()
      await expect(page.getByRole('listitem', { name: 'Voice 1' }).getByRole('button', { name: 'Play voice 1' })).toBeVisible({ timeout: 30_000 })
    },
  },
  compare: {
    options: 'ready=kokoro&pace=5',
    act: async (page) => {
      await collectFour(page)
      await page.getByRole('button', { name: /^(Generate|Regenerate) / }).click()
      await expect(page.getByRole('button', { name: 'Play voice 3' })).toBeVisible({ timeout: 30_000 })
      await expect(page.getByRole('button', { name: /^(Generate|Regenerate) / })).toBeVisible()
      await page.keyboard.press('2')
      await expect(page.getByRole('button', { name: 'Pause voice 2' })).toBeVisible()
      await page.waitForTimeout(1200)
      await page.keyboard.press('2')
    },
  },
  voices: { options: 'voices&ready=pocket', act: (page) => usePocket(page).then(() => choose(voice(page, 'Hanna'))) },
  'voices-none': { options: 'ready=pocket&nocloning', act: (page) => usePocket(page) },
  'add-voice': { options: 'ready=pocket', act: (page) => usePocket(page).then(() => addVoice(page)) },
  'record-ready': { options: 'ready=pocket', act: startRecording },
  recording: {
    options: 'ready=pocket&pace=60',
    act: async (page) => {
      await startRecording(page)
      await page.getByRole('button', { name: 'Record', exact: true }).click()
      await expect(page.getByText('Too loud.')).toBeVisible()
    },
  },
  'still-recording': {
    options: 'ready=pocket',
    act: async (page) => {
      await startRecording(page)
      await page.getByRole('button', { name: 'Record', exact: true }).click()
      await expect(page.getByRole('button', { name: 'Stop', exact: true })).toBeVisible()
      await page.keyboard.press('Escape')
      await expect(page.getByRole('alertdialog')).toBeVisible()
    },
  },
  'voice-menu': {
    options: 'ready=pocket&voices',
    act: async (page) => {
      await usePocket(page)
      await page.getByRole('button', { name: 'More for Papa' }).click()
    },
  },
  'delete-voice': {
    options: 'ready=pocket&voices',
    act: async (page) => {
      await usePocket(page)
      await page.getByRole('button', { name: 'More for Papa' }).click()
      await page.getByRole('menuitem', { name: 'Delete' }).click()
    },
  },
  seed: {
    options: 'ready=pocket',
    act: async (page) => {
      await usePocket(page)
      await page.getByRole('button', { name: 'Advanced' }).click()
      await page.getByLabel('Fixed seed').check()
      await page.getByRole('button', { name: 'New', exact: true }).scrollIntoViewIfNeeded()
    },
  },
  'mic-ask': { options: 'mic=ask', act: startRecording },
  'mic-denied': { options: 'mic=denied', act: startRecording },
  'mic-none': { options: 'mic=none', act: startRecording },
  takes: {
    options: 'ready=pocket',
    act: async (page) => {
      await usePocket(page)
      await addVoice(page)
      await recordTake(page, 4)
      await page.getByRole('dialog').getByRole('button', { name: 'Open file' }).click()
      await expect(page.getByText('Anna at the lake.wav')).toBeVisible()
    },
  },
  'save-voice': {
    options: 'ready=pocket',
    act: async (page) => {
      await usePocket(page)
      await addVoice(page)
      await recordTake(page, 4)
      await page.getByRole('button', { name: 'Next' }).click()
    },
  },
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
