import type { Page } from '@playwright/test'
import fs from 'node:fs'
import path from 'node:path'
import { choose, close, editor, expect, generate, model, open, restart, test, voice, write } from './app.ts'
import { piper } from './models.ts'
import { readWav } from './sound.ts'

const menu = (page: Page) => page.getByRole('button', { name: /^Presets/ })
async function pick(page: Page, item: string) {
  await menu(page).click()
  await page.getByRole('menuitem', { name: item }).click()
}

test.use({ before: { models: [piper] } })

test('a preset brings its voice and speed back after a restart', async ({ page, app }) => {
  const text = 'The old lighthouse keeper climbed the stairs every evening.'
  await write(page, text)
  await choose(model(page, 'Piper'))
  await choose(voice(page, 'Kristin'))
  await generate(page, 'usual')
  await page.getByRole('slider', { name: 'Speed' }).fill('0.7')
  await pick(page, 'Save as preset')
  await page.getByRole('dialog').getByLabel('Name', { exact: true }).fill('Gute Nacht: 晚安 / 1?')
  await page.keyboard.press('Enter')
  await expect(page.getByRole('dialog')).toHaveCount(0)

  const dir = path.join(app.data, 'presets')
  const [file] = fs.readdirSync(dir)
  expect(fs.readFileSync(path.join(dir, file), 'utf8')).not.toContain('lighthouse')

  await choose(model(page, 'Kitten'))
  await close(page, app)
  fs.writeFileSync(path.join(dir, 'broken.json'), '{"id": "bro')
  await app.start()
  await open(page, app)
  await expect(page.getByText("Couldn't read 1 preset")).toBeVisible()
  await pick(page, 'Gute Nacht: 晚安 / 1?')
  await expect(page.getByText('“Gute Nacht: 晚安 / 1?” applied')).toBeVisible()
  await expect(editor(page)).toHaveText(text)
  await generate(page, 'slow')
  expect(readWav(app.clip('slow.wav')).seconds).toBeGreaterThan(1.2 * readWav(app.clip('usual.wav')).seconds)
})

test('presets are changed and deleted for good', async ({ page, app }) => {
  await pick(page, 'Save as preset')
  await page.keyboard.press('Enter')
  await pick(page, 'Manage presets')
  await page.getByRole('button', { name: /^More for Grace/ }).click()
  await page.getByRole('menuitem', { name: 'Rename' }).click()
  await page.getByRole('dialog').getByLabel('Name', { exact: true }).fill('Reader')
  await page.keyboard.press('Enter')
  await expect(page.getByRole('dialog', { name: 'Presets' })).toContainText('Reader')
  await restart(page, app)
  await expect(menu(page)).toContainText('Reader')
  await pick(page, 'Manage presets')
  await page.getByRole('button', { name: 'More for Reader' }).click()
  await page.getByRole('menuitem', { name: 'Delete' }).click()
  await page.getByRole('button', { name: 'Delete', exact: true }).click()
  await expect(page.getByRole('dialog')).toHaveCount(0)
  expect(fs.readdirSync(path.join(app.data, 'presets'))).toEqual([])
})

test('a described voice is kept, and brought back before its model is downloaded', async ({ page, app }) => {
  const words = 'A gravelly, very deep voice of an old sea captain.'
  const instructions = page.getByRole('textbox', { name: 'Speaking style' })
  const description = page.getByRole('textbox', { name: 'Describe the voice' })
  const voiceType = page.getByLabel('Voice type')
  await write(page, 'Land ahead.')
  await choose(model(page, 'Qwen3-TTS'))
  await instructions.fill('Whisper.')
  await voiceType.selectOption('Described voice')
  await description.fill(words)
  await pick(page, 'Save as preset')
  await page.getByRole('dialog').getByLabel('Name', { exact: true }).fill('Captain')
  await page.keyboard.press('Enter')
  await description.fill('A child.')
  await voiceType.selectOption('Ready-made voice')
  await choose(model(page, 'Kitten'))
  await restart(page, app)
  await pick(page, 'Captain')
  await expect(model(page, 'Qwen3-TTS')).toBeChecked()
  await expect(description).toHaveValue(words)
  await expect(page.getByRole('button', { name: /^Download \d\.\d GB$/ })).toBeVisible()
  await voiceType.selectOption('Ready-made voice')
  await expect(instructions).toHaveValue('Whisper.')
})
