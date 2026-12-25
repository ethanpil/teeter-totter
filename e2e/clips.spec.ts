import type { Locator, Page } from '@playwright/test'
import fs from 'node:fs'
import path from 'node:path'
import { choose, close, editor, expect, finished, generate, model, open, quiet, test, write } from './app.ts'
import { chatterbox, have, phonon, pocket, supertonic } from './models.ts'
import { level, listen, readWav } from './sound.ts'

const parts = [
  'The baker opens his shop before sunrise, and the smell of warm bread fills the whole street.',
  'Two children wait at the door with coins in their hands, hoping for the first sweet rolls of the day.',
  'By noon every shelf is empty, and the baker finally sits down with a cup of strong coffee.',
]
// Long enough for the splitter to make one part of each.
const text = parts.join('\n\n')
const player = (page: Page) => page.getByRole('region', { name: 'Player' })
const history = (page: Page) => page.getByRole('region', { name: 'History' })

async function menu(page: Page, clip: string, item: string) {
  await history(page).getByRole('button', { name: `More for ${clip}` }).click()
  await page.getByRole('menuitem', { name: item }).click()
}

test('one part is made again and the rest stays the same', async ({ page, app }) => {
  await write(page, text)
  await generate(page, 'bakery')
  await expect(player(page)).toContainText('Part 1 of 3')
  const file = app.clip('bakery.wav')
  const before = readWav(file)

  await player(page).getByRole('slider', { name: 'Position in the clip' }).focus()
  await page.keyboard.press('PageUp')
  await expect(player(page)).toContainText('Part 2 of 3')
  await player(page).getByRole('button', { name: 'Make this part again' }).click()
  await expect(player(page).getByRole('progressbar')).toBeVisible()
  await finished(page, 'bakery.wav')
  await expect(player(page), 'the same part can be made again').toContainText('Part 2 of 3')

  const after = readWav(file)
  const second = await page.locator('.tt-wave i').first().evaluate((i) => parseFloat((i as HTMLElement).style.left) / 100)
  const untouched = Math.floor(second * after.samples.length) - after.rate / 10
  expect(after.samples.subarray(0, untouched)).toEqual(before.samples.subarray(0, untouched))
  expect(after.samples.slice(-after.rate)).toEqual(before.samples.slice(-before.rate))
  expect(Buffer.from(after.samples.buffer).equals(Buffer.from(before.samples.buffer)), 'the part has changed').toBe(false)
  const heard = listen(file, text)
  if (heard) expect(heard.wer, heard.text).toBeLessThanOrEqual(0.12)
  await expect(history(page).getByRole('listitem')).toHaveCount(1)
})

test('a typed pause is silent and has its length', async ({ page, app }) => {
  await write(page, 'Wait for it. [pause 2s] Now.')
  await generate(page, 'pause')
  const sound = readWav(app.clip('pause.wav'))
  const step = 0.02
  let longest = 0
  for (let at = 0, run = 0; at < sound.seconds; at += step) {
    run = level(sound, at, at + step) === 0 ? run + step : 0
    longest = Math.max(longest, run)
  }
  expect(longest).toBeGreaterThan(1.9)
  expect(longest).toBeLessThan(2.4)
})

test('cancelling keeps the finished parts, and so does closing the app', async ({ page, app }) => {
  await write(page, Array(12).fill(text).join('\n\n'))
  await page.getByLabel('File name').fill('stopped')
  await page.getByRole('button', { name: 'Generate' }).click()
  await expect(player(page)).toContainText(/Making part [3-9] of 36/, { timeout: 60_000 })
  await page.getByRole('button', { name: 'Cancel' }).click()
  await expect(page.getByText(/^Stopped\. The [2-9] finished parts were saved\.$/)).toBeVisible()
  await expect(history(page)).toContainText('stopped early')
  const stopped = readWav(app.clip('stopped.wav'))
  expect(stopped.seconds).toBeGreaterThan(8)
  expect(level(stopped)).toBeGreaterThan(0.01)

  await page.getByLabel('File name').fill('closed')
  await page.getByRole('button', { name: 'Generate' }).click()
  await expect(player(page)).toContainText(/Making part [3-9] of 36/, { timeout: 60_000 })
  await close(page, app)
  expect(readWav(app.clip('closed.wav')).seconds).toBeGreaterThan(8)
  await app.start()
  await open(page, app)
  await expect(history(page).getByRole('listitem')).toHaveCount(2)
})

test('the finished parts survive a crash', async ({ page, app }) => {
  await write(page, Array(12).fill(text).join('\n\n'))
  await page.getByLabel('File name').fill('crashed')
  await page.getByRole('button', { name: 'Generate' }).click()
  await expect(player(page)).toContainText(/Making part [3-9] of 36/, { timeout: 60_000 })
  await page.goto('about:blank')
  await app.crash()
  expect(fs.existsSync(app.clip('crashed.wav'))).toBe(false)
  await app.start()
  await open(page, app)
  await expect(page.getByText('The app closed before a clip was finished.')).toBeVisible()
  await expect(history(page)).toContainText('stopped early')
  expect(readWav(app.clip('crashed.wav')).seconds).toBeGreaterThan(8)
  await page.reload()
  await expect(player(page).getByRole('button', { name: 'Make this part again' })).toBeEnabled()
})

test.describe('with a place for copies', () => {
  test.use({ before: { dialogs: (app) => ({ TT_DIALOG_SAVE: path.join(app.home, 'Kopie – 副本.wav') }) } })

  test('the history finds, renames, copies, reuses and deletes', async ({ page, app }) => {
    await write(page, 'The first clip.')
    await page.getByRole('slider', { name: 'Speed' }).fill('1.3')
    await generate(page, 'one')
    await write(page, 'A second clip, about otters.')
    await page.getByRole('slider', { name: 'Speed' }).fill('0.8')
    await generate(page, 'two')

    await page.getByRole('searchbox', { name: 'Search clips' }).fill('otters')
    await expect(history(page).getByRole('listitem')).toHaveCount(1)
    await page.getByRole('searchbox', { name: 'Search clips' }).fill('')

    await history(page).getByRole('button', { name: 'Reuse the text and settings of one.wav' }).click()
    await expect(editor(page)).toHaveText('The first clip.')
    await expect(page.getByRole('slider', { name: 'Speed' })).toHaveValue('1.3')

    await menu(page, 'one.wav', 'Rename')
    await page.getByRole('dialog').getByLabel('Name').fill('Größe 大きさ')
    await page.getByRole('dialog').getByRole('button', { name: 'Rename' }).click()
    await expect(history(page)).toContainText('Größe 大きさ.wav')
    expect(fs.existsSync(app.clip('one.wav'))).toBe(false)
    await player(page).getByRole('button', { name: 'Play' }).click()
    await expect(player(page).getByRole('button', { name: 'Pause' })).toBeVisible()

    await menu(page, 'Größe 大きさ.wav', 'Save a copy')
    await expect(page.getByText(/^Saved a copy as/)).toBeVisible()
    expect(fs.readFileSync(app.dialogs.TT_DIALOG_SAVE)).toEqual(fs.readFileSync(app.clip('Größe 大きさ.wav')))

    await menu(page, 'two.wav', 'Delete')
    await page.getByRole('alertdialog').getByRole('button', { name: 'Delete' }).click()
    await expect(history(page).getByRole('listitem')).toHaveCount(1)
    expect(fs.existsSync(app.clip('two.wav'))).toBe(false)

    fs.rmSync(app.clip('Größe 大きさ.wav'))
    await page.evaluate(() => window.dispatchEvent(new Event('focus'))) // back from the file manager
    await expect(history(page)).toContainText('File not found')
  })
})

for (const { name, choice, quality } of [{ name: 'Pocket', choice: pocket, quality: 'Light' }, { name: 'Phonon', choice: phonon }]) {
  test.describe(`${name}, which streams`, () => {
    test.skip(() => !have(choice), `needs ${name}`)
    test.use({ before: { models: [choice] } })

    test('the first words are ready before a part is finished', async ({ page }) => {
      await choose(model(page, name))
      if (quality) await page.getByLabel('Quality').selectOption(quality)
      await write(page, text)
      await generate(page, 'stream')
      await page.getByRole('tab', { name: 'Debug' }).click()
      const report = page.getByRole('tabpanel')
      const seconds = async (l: Locator) => parseFloat(/([\d.]+) s(,|$)/.exec((await l.textContent())!)![1])
      const first = await seconds(report.locator('dt', { hasText: 'First sound after' }).locator('+ dd'))
      const part = await seconds(report.getByText(/of speech in/).first())
      expect(first).toBeLessThan(part / 2)
    })
  })
}

for (const { name, choice, slowest } of [
  { name: 'Supertonic', choice: supertonic, slowest: (page: Page) => page.getByRole('slider', { name: 'Quality steps' }).fill('12') },
  { name: 'Chatterbox', choice: chatterbox },
]) {
  test.describe(`${name}, which takes its time`, () => {
    test.skip(() => !have(choice), `needs ${name}`)
    test.use({ before: { models: [choice] } })

    test('cancelling does not wait for the end of a part', async ({ page }) => {
      await choose(model(page, name))
      await slowest?.(page)
      await write(page, text)
      await page.getByRole('button', { name: 'Generate' }).click()
      await expect(player(page)).toContainText('Making part 2 of', { timeout: 60_000 })
      await page.getByRole('button', { name: 'Cancel' }).click()
      await expect(page.getByRole('button', { name: 'Generate' })).toBeVisible({ timeout: 1500 })
      await expect(page.getByText('Stopped. The finished part was saved.')).toBeVisible()
    })
  })
}

for (const { name, choices } of [{ name: 'Kitten', choices: [] }, { name: 'Phonon', choices: [phonon] }]) {
  test.describe(`live with ${name}`, () => {
    test.skip(() => !have(...choices), `needs ${name}`)
    test.use({ before: { models: choices, settings: { ...quiet, autoplay: true, format: 'mp3' } } })

    test('the clip is heard while it is made, or the app says why not', async ({ page }) => {
      await choose(model(page, name))
      await write(page, Array(8).fill(text).join('\n\n'))
      await page.getByLabel('File name').fill('live')
      await page.getByRole('button', { name: 'Generate' }).click()
      const pause = player(page).getByRole('button', { name: 'Pause' })
      const silent = player(page).getByText(/without live sound/)
      // The build computers have no sound device; see docs/BUILDING.md for a pretended one.
      await expect(process.env.TT_AUDIO_LOOPBACK ? pause : pause.or(silent)).toBeVisible({ timeout: 60_000 })
      if (await pause.isVisible()) {
        await expect(player(page).locator('.time')).toContainText('0:02 /')
        await expect(page.getByRole('button', { name: 'Cancel' }), 'more of it is still being made').toBeVisible()
        await pause.click()
        await expect(player(page).getByRole('button', { name: 'Play' })).toBeVisible()
      }
      await finished(page, 'live.mp3')
    })
  })
}
