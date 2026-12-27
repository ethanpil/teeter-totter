import type { Page } from '@playwright/test'
import { choose, close, expect, generate, model, test, write } from './app.ts'
import { chatterbox, choices, cloning, have, kokoro, phonon, piper, qwen, supertonic, type Choice } from './models.ts'
import { level, readWav } from './sound.ts'
import { expectWords, story } from './words.ts'

// What the app makes of the computer it runs on. TT_MACHINE pretends another one.

const gb = 1024 ** 3
const files: Record<string, Choice | undefined> = {
  'Kitten TTS 2 Nano': undefined, // comes with the app
  Piper: piper,
  'Kokoro 82M': kokoro,
  'Supertonic 3': supertonic,
  'Pocket TTS': cloning,
  'Phonon 31M': phonon,
  'Chatterbox Nano': chatterbox,
  'Qwen3-TTS 1.7B': qwen,
}
const names = Object.keys(files)

const row = (page: Page, name: string) => model(page, name).locator('..')
const controls = (page: Page) => page.getByRole('complementary', { name: /^Settings of/ })
const quality = (page: Page) => controls(page).getByLabel('Model size')

test('every model can be looked at before anything is downloaded', async ({ page, app }) => {
  const rows = page.getByRole('radiogroup', { name: 'Models' }).getByRole('radio')
  await expect(rows).toHaveCount(names.length)
  for (const [i, name] of names.entries()) {
    await expect(rows.nth(i)).toHaveAccessibleName(new RegExp(`^${name}`))
    await choose(rows.nth(i))
    await expect(controls(page).getByRole('heading', { name, exact: true })).toBeVisible()
    await expect(page.getByRole('region', { name: 'Voices' }).getByRole('radio', { checked: true })).toHaveCount(1)
  }
  expect(app.internet.hits).toEqual([])
})

test.describe('with an old processor', () => {
  test.use({ before: { machine: { features: ['AVX'], totalMemory: 8 * gb, freeMemory: 6 * gb } } })

  test('the version that such a processor runs well is chosen', async ({ page }) => {
    await choose(model(page, 'Chatterbox'))
    await expect(quality(page).locator('option:checked')).toHaveText('Full (recommended)')
    await expect(page.getByRole('button', { name: /^Download 1\.\d GB$/ })).toBeVisible()
    await quality(page).selectOption('int8')
    await expect(controls(page)).toContainText('Made for newer processors. The Full size is faster.')
    await expect(controls(page)).toContainText('Memory needed')
    await expect(controls(page), 'no published speed holds here').not.toContainText('10 s clip')
  })
})

test.describe('with a processor of today', () => {
  test.use({ before: { machine: { features: ['AVX', 'AVX2'], totalMemory: 8 * gb, freeMemory: 6 * gb } } })

  test('the compressed version is chosen', async ({ page }) => {
    await choose(model(page, 'Chatterbox'))
    await expect(quality(page).locator('option:checked')).toHaveText('Small (recommended)')
    await expect(row(page, 'Chatterbox')).toContainText('May be slow')
    await expect(controls(page)).toContainText('10 s clip in about 15 s')
  })
})

test.describe('with 2.5 GB of memory', () => {
  test.use({ before: { machine: { features: ['AVX', 'AVX2'], totalMemory: 2.5 * gb, freeMemory: gb } } })

  test('a model that cannot work says so before the download, and names another one', async ({ page }) => {
    await write(page, story)
    await choose(model(page, 'Chatterbox'))
    await expect(row(page, 'Chatterbox')).toContainText("Won't run")
    await expect(controls(page)).toContainText('Needs about 3.4 GB of memory, but this computer has 2.5 GB. Try Kitten TTS 2 Nano.')
    await expect(page.getByRole('button', { name: /^Download/ })).toBeHidden()
    await expect(page.getByRole('button', { name: 'Generate', exact: true })).toBeDisabled()
  })
})

test.describe('with 4 GB of memory', () => {
  test.use({ before: { machine: { features: ['AVX', 'AVX2'], totalMemory: 4 * gb, freeMemory: 2.5 * gb } } })

  test('only the largest model is refused, also in Compare', async ({ page }) => {
    const reason = 'Needs about 4.6 GB of memory, but this computer has 4 GB.'
    await write(page, story)
    for (const name of names) {
      const refused = row(page, name).getByText("Won't run")
      await (name.startsWith('Qwen') ? expect(refused).toBeVisible() : expect(refused, name).toBeHidden())
    }
    await choose(model(page, 'Qwen3-TTS'))
    await expect(controls(page)).toContainText(reason)
    await controls(page).getByLabel('Voice type').selectOption('Described voice')
    await expect(controls(page), 'the other voice type is just as large').toContainText(reason)
    await expect(page.getByRole('button', { name: /^Download/ })).toBeHidden()
    await expect(page.getByRole('button', { name: 'Generate', exact: true })).toBeDisabled()

    await controls(page).getByLabel('Voice type').selectOption('Ready-made voice')
    await page.locator('.tt-generate').getByRole('button', { name: 'Add to Compare' }).click()
    await page.getByRole('button', { name: 'Open', exact: true }).click()
    const card = page.getByRole('listitem', { name: 'Voice 1' })
    await expect(card).toContainText(reason)
    await expect(card.getByRole('button', { name: /^Download/ })).toBeHidden()
  })
})

test.describe('with little free memory', () => {
  test.skip(() => !have(chatterbox), 'needs Chatterbox')
  test.use({
    before: { models: [chatterbox], machine: { features: ['AVX', 'AVX2'], totalMemory: 4 * gb, freeMemory: 922 * 1024 ** 2 } },
    expectedProblems: ['Close some apps.'],
  })

  test('the app asks to close other apps instead of filling the memory', async ({ page, app }) => {
    await write(page, story)
    await choose(model(page, 'Chatterbox'))
    const before = app.memory()
    await expect(controls(page)).toContainText('Needs 1.4 GB of free memory, but 922 MB is free. Close some apps.')
    await page.getByRole('button', { name: 'Generate', exact: true }).click()
    await expect(page.getByRole('alertdialog')).toContainText('Close some apps')
    expect(app.memory() - before).toBeLessThan(0.2 * gb)
  })
})

test.describe('with every model', () => {
  const there = names.filter((name) => !files[name] || have(files[name]))
  test.use({ before: { models: choices.filter((c) => have(c)) } })

  test('one after the other speaks, and gives its memory back', async ({ page, app }) => {
    await write(page, story)
    await generate(page, 'Kitten')
    const small = app.memory() / 2 ** 20
    for (const name of [...there.slice(1), there[0]]) {
      await choose(model(page, name))
      if (name === 'Pocket TTS') await quality(page).selectOption('Small')
      await generate(page, name)
      const file = app.clip(`${name}.wav`)
      expect(level(readWav(file)), name).toBeGreaterThan(0.01)
      expectWords(file, story)
    }
    // The app itself grows a little with use, up to about 200 MB; Chatterbox alone would add far more.
    await expect.poll(() => app.memory() / 2 ** 20, { timeout: 5000 }).toBeLessThan(small + 300)
    await close(page, app)
  })
})
