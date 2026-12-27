import { expect, test, type Page } from '@playwright/test'
import { choose, editor, lastCall, model, open, voice, write } from './helpers'

const button = (page: Page) => page.getByRole('button', { name: /^Presets/ })
async function pick(page: Page, item: string) {
  await button(page).click()
  await page.getByRole('menuitem', { name: item }).click()
}
async function manage(page: Page) {
  await pick(page, 'Manage presets')
  return page.getByRole('dialog', { name: 'Presets' })
}
async function more(page: Page, preset: string, item: string) {
  await page.getByRole('button', { name: `More for ${preset}` }).click()
  await page.getByRole('menuitem', { name: item }).click()
}
async function save(page: Page, name: string) {
  await pick(page, 'Save as preset')
  await page.getByRole('dialog').getByLabel('Name', { exact: true }).fill(name)
  await page.keyboard.press('Enter')
  await expect(page.getByRole('dialog')).toHaveCount(0)
}

test('saves the present settings without the text, and brings them back', async ({ page }) => {
  await open(page)
  await write(page, 'A private text')
  await choose(voice(page, 'Danny'))
  await save(page, 'Bedtime')
  await expect(button(page)).toContainText('Bedtime')
  await expect(button(page)).toHaveAccessibleName('Presets: Bedtime')
  await button(page).hover()
  await expect(page.getByRole('tooltip')).toHaveText('Presets: Bedtime')
  const [sent] = await lastCall(page, 'PresetService.Save')
  expect(sent).toMatchObject({ name: 'Bedtime', modelName: 'Kitten TTS 2 Nano', voiceName: 'Danny', setup: { model: 'kitten', voice: 'danny' } })
  expect(JSON.stringify(sent)).not.toContain('private')

  await choose(model(page, 'Piper'))
  await expect(button(page)).toHaveAccessibleName('Presets')
  await button(page).hover()
  await page.waitForTimeout(700)
  await expect(page.getByRole('tooltip'), 'it would only repeat the button').toHaveCount(0)
  await pick(page, 'Bedtime')
  await expect(page.getByText('“Bedtime” applied')).toBeVisible()
  await expect(voice(page, 'Danny')).toBeChecked()
  await expect(editor(page)).toHaveText('A private text')
  await page.getByRole('button', { name: 'Undo' }).click()
  await expect(model(page, 'Piper')).toBeChecked()
})

test('refuses a name that is taken and keeps what was typed', async ({ page }) => {
  await open(page, 'presets')
  await pick(page, 'Save as preset')
  await page.getByRole('dialog').getByLabel('Name', { exact: true }).fill('BEDTIME')
  await page.getByRole('button', { name: 'Save', exact: true }).click()
  await expect(page.getByText('BEDTIME already exists. Choose another name.')).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(page.getByRole('dialog').getByLabel('Name', { exact: true })).toHaveValue('BEDTIME')
})

test('renames, updates and deletes', async ({ page }) => {
  await open(page, 'presets')
  await manage(page)
  await more(page, 'Bedtime', 'Rename')
  await page.getByRole('dialog').getByLabel('Name', { exact: true }).fill('Good night')
  await page.keyboard.press('Enter')
  await expect(page.getByRole('dialog', { name: 'Presets' })).toContainText('Good night')

  await more(page, 'Good night', 'Update to current settings')
  await expect(page.getByText('In use')).toBeVisible()
  await page.getByRole('button', { name: 'Undo' }).dispatchEvent('click') // the dialog covers it for the mouse only
  await expect(page.getByText('In use')).toHaveCount(0)

  await more(page, 'Good night', 'Delete')
  await expect(page.getByRole('alertdialog', { name: 'Delete Good night?' })).toContainText("This can't be undone.")
  await page.getByRole('button', { name: 'Delete', exact: true }).click()
  await expect(page.getByRole('dialog', { name: 'Presets' })).not.toContainText('Good night')
})

test('an updated preset does not keep the name of its old voice', async ({ page }) => {
  await open(page, 'presets')
  await choose(model(page, 'Qwen3-TTS'))
  await page.getByLabel('Voice type').selectOption('voicedesign')
  await manage(page)
  await more(page, 'Bedtime', 'Update to current settings')
  await expect(page.getByText('Preset updated')).toBeVisible()
  const [sent] = await lastCall(page, 'PresetService.Save')
  expect(sent).toMatchObject({ modelName: 'Qwen3-TTS 1.7B', voiceName: 'Described voice', setup: { variant: 'voicedesign' } })
})

test('says what is missing', async ({ page }) => {
  await open(page, 'presets&ready=pocket')
  await page.getByRole('button', { name: 'Show', exact: true }).click()
  const dialog = page.getByRole('dialog', { name: 'Presets' })
  await expect(dialog.getByRole('listitem').filter({ hasText: 'From an old version' })).toContainText("This model isn't available")
  await expect(page.getByRole('button', { name: 'Use From an old version' })).toBeDisabled()
  await expect(dialog.getByRole('listitem').filter({ hasText: 'Anna reads the news' })).toContainText("This voice isn't available")
  await dialog.getByRole('button', { name: 'Delete file' }).click()
  await expect(dialog).not.toContainText("Couldn't read")

  await page.getByRole('button', { name: 'Use Anna reads the news' }).click()
  await expect(model(page, 'Pocket TTS')).toBeChecked()
  await expect(page.locator('.tt-note.kept')).toContainText('Anna')
})

test('says what a preset still needs', async ({ page }) => {
  await open(page)
  await page.evaluate(() => {
    const setup = { model: 'kokoro', variant: 'full', language: 'en-US', voice: 'af_heart', speaker: 0, blend: null, clone: '', instruction: '', settings: {}, seed: -1 }
    const preset = (id: string, change: object) => ({ id, name: id, created: 1, changed: 1, modelName: '', voiceName: '', setup: { ...setup, ...change } })
    window.mock.presets = { list: [preset('far', {}), preset('silent', { model: 'qwen', variant: 'voicedesign', voice: '' })], damaged: null }
  })
  await save(page, 'near') // reads the list again
  const dialog = await manage(page)
  await expect(dialog.getByRole('listitem').filter({ hasText: 'far' })).toContainText('Not downloaded')
  await expect(dialog.locator('.warn').nth(1)).toHaveText('No voice description')
})

test('deleting an own voice tells which presets use it', async ({ page }) => {
  await open(page, 'voices&ready=pocket')
  await choose(model(page, 'Pocket TTS'))
  await choose(voice(page, 'Hanna'))
  await save(page, 'Letters from home')
  await page.getByRole('button', { name: 'More for Hanna' }).click()
  await page.getByRole('menuitem', { name: 'Rename' }).click()
  await page.getByRole('dialog').getByLabel('Name', { exact: true }).fill('Grandma')
  await page.keyboard.press('Enter')
  await manage(page)
  await expect(page.getByRole('dialog', { name: 'Presets' })).toContainText('Grandma · Pocket TTS')
  await page.keyboard.press('Escape')

  await page.getByRole('button', { name: 'More for Grandma' }).click()
  await page.getByRole('menuitem', { name: 'Delete' }).click()
  await expect(page.getByRole('alertdialog')).toContainText('Used by preset “Letters from home”')
})

test('goes into Compare', async ({ page }) => {
  await open(page, 'presets')
  await page.locator('.tt-header').getByRole('button', { name: 'Compare' }).click()
  await page.getByRole('button', { name: 'Add preset' }).click()
  await page.getByRole('menuitem', { name: 'Bedtime' }).click()
  await expect(page.getByRole('listitem', { name: 'Voice 1:' })).toContainText('Speed 0.80')
})
