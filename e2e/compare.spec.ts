import type { Page } from '@playwright/test'
import fs from 'node:fs'
import { choose, expect, fixSeed, generate, model, open, restart, test, voice, write } from './app.ts'
import { cloning, have, kokoro, piper, qwen } from './models.ts'
import { addVoice, openSound, openTake, readAloud, save, usePocket } from './own-voice.ts'
import { level, readWav } from './sound.ts'
import { expectWords, joke } from './words.ts'

const card = (page: Page, place: number) => page.getByRole('listitem', { name: `Choice ${place}:` })
const openPane = (page: Page) => page.locator('.tt-header').getByRole('button', { name: /^Compare/ }).click()
const button = (page: Page, name: string) => page.getByRole('main', { name: 'Compare' }).getByRole('button', { name, exact: true })

async function collect(page: Page, ...names: string[]) {
  for (const name of names) {
    await choose(model(page, name))
    await page.locator('.tt-generate').getByRole('button', { name: 'Compare' }).click()
  }
  await openPane(page)
}

const facts = /Speech\s*\d.*Made in\s*\d.*10 s take\s*\d.*Memory\s*\d.* [MG]B/

test.use({ before: { models: [piper, kokoro] } })

test('three models say the same words, and are found again after a restart', async ({ page, app }) => {
  await write(page, joke)
  await collect(page, 'Kitten', 'Piper', 'Kokoro', 'Supertonic')
  await expect(card(page, 4).getByRole('button', { name: /^Download/ })).toBeVisible()
  await button(page, 'Make 3 clips').click()
  await expect(button(page, 'Play choice 3')).toBeVisible({ timeout: 3 * 60_000 })
  await expect(button(page, 'Make all again')).toBeVisible()

  const files = fs.readdirSync(app.history).filter((f) => f.endsWith('.wav'))
  expect(files).toHaveLength(3)
  for (const f of files) {
    expect(level(readWav(app.clip(f))), f).toBeGreaterThan(0.01)
    expectWords(app.clip(f), joke)
  }
  for (const place of [1, 2, 3]) await expect(card(page, place)).toContainText(facts)
  await expect(page.getByText('could not be measured')).toHaveCount(0)

  await button(page, 'Play choice 1').click()
  await expect(card(page, 1).locator('.time')).toHaveText('0:02')
  await page.keyboard.press('3')
  await expect(button(page, 'Pause choice 3')).toBeVisible()
  await expect(card(page, 3).locator('.time')).not.toHaveText('0:00')

  await restart(page, app)
  await openPane(page)
  await expect(button(page, 'Play choice 2')).toBeVisible()
  await expect(button(page, 'Make all again')).toBeVisible()
  await button(page, 'Empty the list').click()
  await button(page, 'Earlier comparisons from the history').click()
  await page.getByRole('menuitem', { name: /^That was a damn good fucking joke/ }).click()
  await expect(card(page, 3)).toContainText('Kokoro')
  await card(page, 2).getByRole('button', { name: 'Use this one' }).click()
  await expect(model(page, 'Piper')).toBeChecked()
  await expect(voice(page, 'Kristin')).toBeChecked()
})

test('stopping keeps the clips that are finished', async ({ page, app }) => {
  await write(page, 'A rather long sentence keeps the slow model busy for a while, so that there is time to stop it. '.repeat(12))
  await collect(page, 'Piper', 'Kokoro')
  await button(page, 'Make the clips').click()
  await expect(button(page, 'Play choice 1')).toBeVisible({ timeout: 2 * 60_000 })
  await expect(card(page, 2)).toContainText(/Generating part/)
  const start = Date.now()
  await button(page, 'Stop').click()
  await expect(button(page, 'Make 1 clip')).toBeVisible()
  expect(Date.now() - start).toBeLessThan(3000)
  expect(fs.readdirSync(app.history).some((f) => f.startsWith('Piper'))).toBe(true)
})

test('a crash in the middle leaves every clip on its card', async ({ page, app }) => {
  await write(page, 'A rather long sentence keeps the slow model busy for a while, so that there is time to stop it. '.repeat(12))
  await collect(page, 'Piper', 'Kokoro')
  await button(page, 'Make the clips').click()
  await expect(card(page, 2)).toContainText(/Generating part [2-9]/, { timeout: 2 * 60_000 })
  await page.goto('about:blank')
  await app.crash()
  await app.start()
  await open(page, app)
  await openPane(page)
  await expect(button(page, 'Play choice 1')).toBeVisible()
  await expect(card(page, 2)).toContainText('Stopped early')
  await expect(button(page, 'Play choice 2')).toBeVisible()
  await expect(button(page, 'Make 1 clip')).toBeVisible()
})

test.describe('with an own voice and the largest model', () => {
  test.skip(() => !have(qwen), 'needs Qwen3-TTS')
  test.use({ before: { models: [piper, cloning, qwen], dialogs: openSound } })

  test('four choices are made one after another, and the memory is given back', async ({ page, app }) => {
    const mb = 1024 ** 2
    const recording = await readAloud(page, app, 'recording')
    const small = app.memory()
    await usePocket(page)
    await addVoice(page)
    await openTake(page, app, recording, 1)
    await save(page, 'Zoë')
    await write(page, joke)
    await choose(model(page, 'Qwen3-TTS'))
    await fixSeed(page, '7') // with some seeds it really laughs
    await collect(page, 'Qwen3-TTS', 'Pocket', 'Kitten', 'Piper')
    await expect(card(page, 2)).toContainText('Zoë')
    await button(page, 'Make the clips').click()
    await expect(button(page, 'Make all again')).toBeVisible({ timeout: 4 * 60_000 })
    for (const place of [1, 2, 3, 4]) await expect(card(page, place)).toContainText(facts)
    await expect(card(page, 1)).toContainText(/Memory\s*[12]\.\d GB/)
    for (const place of [2, 3, 4]) await expect(card(page, place), 'without the memory of the model before').toContainText(/Memory\s*\d{3} MB/)
    const clips = fs.readdirSync(app.history).filter((f) => f.endsWith('.wav') && f !== 'recording.wav')
    expect(clips).toHaveLength(4)
    for (const f of clips) expectWords(app.clip(f), joke)

    await card(page, 2).getByRole('button', { name: 'Use this one' }).click()
    await expect(voice(page, 'Zoë')).toBeChecked()
    await choose(model(page, 'Kitten'))
    await generate(page, 'small again')
    await expect.poll(() => app.memory() / mb, { timeout: 5000 }).toBeLessThan(small / mb + 300)
  })
})
