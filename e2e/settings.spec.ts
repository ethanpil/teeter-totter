import type { Page } from '@playwright/test'
import fs from 'node:fs'
import path from 'node:path'
import { choose, expect, generate, model, quiet, restart, test, write, type App } from './app.ts'
import { piper } from './models.ts'

const settings = (page: Page) => page.getByRole('dialog', { name: 'Settings' })
async function openSettings(page: Page, tab: string) {
  await page.getByRole('button', { name: 'Settings', exact: true }).click()
  await settings(page).getByRole('tab', { name: tab }).click()
}
const saved = (app: App) => JSON.parse(fs.readFileSync(path.join(app.data, 'settings.json'), 'utf8'))

test('the theme follows the system until one is chosen', async ({ page, app }) => {
  const theme = () => page.evaluate(() => document.documentElement.dataset.bsTheme)
  await page.emulateMedia({ colorScheme: 'dark' })
  await expect.poll(theme).toBe('dark')
  await page.emulateMedia({ colorScheme: 'light' })
  await expect.poll(theme).toBe('light')
  await openSettings(page, 'General')
  await settings(page).getByText('Dark', { exact: true }).click()
  await expect.poll(theme).toBe('dark')
  await expect(page.locator('html')).toHaveCSS('color-scheme', 'dark')
  await restart(page, app)
  await expect.poll(theme).toBe('dark')
})

test('switches reach the text and the file', async ({ page, app }) => {
  await write(page, 'It cost $5.')
  await page.getByRole('tab', { name: 'Model input' }).click()
  await expect(page.getByRole('tabpanel')).toHaveText('It cost five dollars.')
  await openSettings(page, 'General')
  await settings(page).getByLabel('Tidy text').uncheck()
  await settings(page).getByLabel('Trim silence').uncheck()
  await settings(page).getByLabel('Pause between parts').uncheck()
  await settings(page).getByRole('tab', { name: 'Files and folders' }).click()
  await settings(page).getByLabel('File format').selectOption('MP3 · Small files')
  await settings(page).getByLabel('MP3 quality').selectOption('64 kbps')
  await expect.poll(() => saved(app)).toMatchObject({ tidy: false, keepSilence: true, noGaps: true, format: 'mp3', mp3Bitrate: 64 })
  await page.keyboard.press('Escape')
  await expect(page.getByRole('tabpanel')).toHaveText('It cost $5.')

  await generate(page, 'small')
  const file = fs.readFileSync(app.clip('small.mp3'))
  expect(file.toString('latin1', 0, 3)).toBe('ID3')
  expect(file.includes(Buffer.from('Kitten TTS 2 Nano', 'utf16le'))).toBe(true)
})

test.describe('without the switch for testers', () => {
  test.use({ before: { settings: { ...quiet, debugTab: false } } })

  test('the debug report comes with its switch, also after a restart', async ({ page, app }) => {
    const report = page.getByRole('tab', { name: 'Debug' })
    await expect(page.getByRole('tab', { name: 'Text check' })).toBeVisible()
    await expect(report).toHaveCount(0)
    await openSettings(page, 'About')
    await settings(page).getByLabel('Debug tab').check()
    await expect.poll(() => saved(app)).toMatchObject({ debugTab: true })
    await restart(page, app)
    await expect(report).toBeVisible()
  })
})

test.describe('with another folder', () => {
  test.use({ before: { models: [piper], dialogs: (app) => ({ TT_DIALOG_FOLDER: path.join(app.home, 'Neuer Ordner') }) } })

  test('clips and models go to the chosen folder', async ({ page, app }) => {
    const folder = app.dialogs.TT_DIALOG_FOLDER
    fs.mkdirSync(folder)
    await write(page, 'Hello.')
    await generate(page, 'before')
    await openSettings(page, 'Files and folders')
    await settings(page).getByRole('button', { name: 'Change folder' }).first().click()
    await expect(settings(page)).toContainText('0 clips')
    await settings(page).getByRole('button', { name: 'Move models' }).click()
    await expect.poll(() => saved(app)).toMatchObject({ historyDir: folder, modelsDir: folder })
    expect(fs.existsSync(path.join(folder, 'piper', piper.voice, `${piper.voice}.onnx`))).toBe(true)
    await expect.poll(() => fs.existsSync(path.join(app.models, 'piper'))).toBe(false) // deleted once the setting is saved
    expect(fs.existsSync(app.clip('before.wav'))).toBe(true)
    await page.keyboard.press('Escape')

    await choose(model(page, 'Piper'))
    await generate(page, 'after')
    expect(fs.existsSync(path.join(folder, 'after.wav'))).toBe(true)
  })
})

test.describe('with a folder that cannot be used', () => {
  test.use({ before: { models: [piper], dialogs: () => ({ TT_DIALOG_FOLDER: '/proc/1' }) }, expectedProblems: ["Couldn't change the folder", 'Failed to load resource'] })

  test('models that cannot be moved say why', async ({ page }) => {
    await openSettings(page, 'Files and folders')
    await settings(page).getByRole('button', { name: 'Move models' }).click()
    const problem = page.getByRole('alertdialog', { name: "Couldn't change the folder" })
    await expect(problem).toHaveAccessibleDescription(/^Can't find \/proc\/1\. Check that its drive is connected\./)
  })
})

test('the computer is measured and everything inside is credited', async ({ page, app }) => {
  await page.getByRole('button', { name: 'Test speed' }).click()
  await expect(page.getByText(/^10 s clip in \d/)).toBeVisible({ timeout: 120_000 })
  await openSettings(page, 'This computer')
  await expect(settings(page)).toContainText('Processor')
  await settings(page).getByRole('button', { name: 'Check again' }).click()
  await settings(page).getByRole('tab', { name: 'About' }).click()
  await settings(page).getByRole('button', { name: 'View licences' }).click()
  const licences = page.getByRole('dialog', { name: 'Licences' })
  for (const name of ['espeak-ng', 'LAME', 'ONNX Runtime', 'svelte']) await expect(licences).toContainText(name)
  expect(app.internet.hits).toEqual([])
})
