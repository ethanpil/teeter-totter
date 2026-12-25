import fs from 'node:fs'
import path from 'node:path'
import { blendVoice, choose, editor, expect, generate, model, restart, test, voice, write } from './app.ts'
import { kokoro, piper, pocket, supertonic } from './models.ts'
import { listen } from './sound.ts'

test('the text check finds problems and fixes them', async ({ page }) => {
  const check = page.getByRole('tabpanel')
  await write(page, 'Hi [laugh] and HELLO, HELLO 😀 there.')
  await check.getByRole('listitem').filter({ hasText: 'no “laugh” sound' }).getByRole('button', { name: 'Remove it' }).click()
  await expect(editor(page)).toHaveText('Hi and HELLO, HELLO 😀 there.')
  await check.getByRole('button', { name: 'Use small letters' }).click()
  await expect(editor(page)).toHaveText('Hi and hello, hello 😀 there.')
  await check.getByRole('button', { name: 'Remove them' }).click()
  await expect(editor(page)).toHaveText('Hi and hello, hello there.')
  await expect(check).toContainText('Nothing to fix')

  await write(page, 'Dr. Smith paid $5.50 on 12/25/2026.')
  await page.getByRole('tab', { name: 'What the model receives' }).click()
  await expect(check).toHaveText(/^Doctor Smith paid five dollars and fifty cents on December twenty-fifth, twenty twenty-six\.$/)
})

test('a taught word is spoken as it was taught', async ({ page, app }) => {
  await write(page, 'My friend Xqz lives by the river.')
  await page.getByRole('button', { name: 'Pronunciation', exact: true }).click()
  const dialog = page.getByRole('dialog', { name: 'Teach a pronunciation' })
  await dialog.getByLabel('Word', { exact: true }).fill('Xqz')
  await dialog.getByLabel('Say it like').fill('Barbara')
  await dialog.getByRole('button', { name: 'Save' }).click()
  await page.getByRole('tab', { name: 'What the model receives' }).click()
  await expect(page.getByRole('tabpanel')).toContainText('My friend Barbara lives')
  await generate(page, 'taught')
  const heard = listen(app.clip('taught.wav'), 'My friend Barbara lives by the river.')
  if (heard) expect(heard.text.toLowerCase()).toContain('barbara')
})

test.describe('with a text file', () => {
  test.use({ before: { dialogs: (app) => ({ TT_DIALOG_OPEN: path.join(app.home, 'Märchen.md') }) } })

  test('a Markdown file opens without its symbols', async ({ page, app }) => {
    await write(page, 'Old text.')
    fs.writeFileSync(app.dialogs.TT_DIALOG_OPEN, '# The *old* mill\n\nIt stood by the [river](https://example.com).')
    await page.getByRole('button', { name: 'Open file' }).click()
    await expect(editor(page)).toContainText('The old mill')
    await expect(editor(page)).toContainText('It stood by the river.')
    await page.getByRole('button', { name: 'Undo' }).click()
    await expect(editor(page)).toHaveText('Old text.')
  })
})

test.describe('with a model in several versions', () => {
  test.use({ before: { models: [pocket] } })

  test('a version that a language lacks gives way and comes back', async ({ page }) => {
    await write(page, 'Guten Morgen.')
    await choose(model(page, 'Pocket'))
    const quality = page.getByLabel('Quality')
    const language = page.getByLabel('Language', { exact: true })
    await quality.selectOption('Light')
    await expect(page.getByRole('button', { name: 'Generate' })).toBeVisible()
    await language.selectOption('German')
    await expect(quality).toBeHidden()
    await expect(page.getByRole('button', { name: /^Download 1\d\d MB/ })).toBeVisible()
    await language.selectOption('English')
    await expect(quality).toHaveValue('light')
    await expect(page.getByRole('button', { name: 'Generate' })).toBeVisible()
  })
})

test.describe('with a model that can laugh', () => {
  test.use({ before: { models: [supertonic, pocket] } })

  test('sound buttons write tags, and other models leave them out', async ({ page }) => {
    const received = page.getByRole('tabpanel')
    await choose(model(page, 'Supertonic'))
    await write(page, 'What a joke. ')
    await page.getByRole('button', { name: 'Laugh' }).click()
    await expect(editor(page)).toHaveText('What a joke. [laugh]')
    await page.getByRole('tab', { name: 'What the model receives' }).click()
    await expect(received).toHaveText('What a joke. <laugh>')
    await choose(model(page, 'Pocket'))
    await expect(received).toHaveText('What a joke.')
    await expect(editor(page), 'the text stays').toHaveText('What a joke. [laugh]')
  })
})

test.describe('with all models', () => {
  test.use({ before: { models: [piper, kokoro] } })

  test('every model gets its settings back, also after a restart', async ({ page, app }) => {
    const speed = page.getByRole('slider', { name: 'Speed' })
    await write(page, 'One text for all of them.')
    await choose(model(page, 'Piper'))
    await speed.fill('1.5')
    await page.getByRole('slider', { name: 'Expressiveness' }).fill('0.2')
    await choose(model(page, 'Kokoro'))
    await choose(voice(page, 'Michael'))
    await expect(speed).toHaveValue('1.5')
    await expect(page.getByText(/Expressiveness.* kept, but Kokoro 82M does not use/)).toBeVisible()
    await choose(model(page, 'Kitten'))
    await expect(editor(page)).toHaveText('One text for all of them.')
    await choose(model(page, 'Piper'))
    await expect(page.getByRole('slider', { name: 'Expressiveness' })).toHaveValue('0.2')

    await restart(page, app)
    await expect(model(page, 'Piper')).toBeChecked()
    await expect(page.getByRole('slider', { name: 'Expressiveness' })).toHaveValue('0.2')
    await choose(model(page, 'Kokoro'))
    await expect(voice(page, 'Michael')).toBeChecked()
    await generate(page, 'michael')
    await expect(page.getByRole('region', { name: 'History' })).toContainText('Kokoro 82M, Michael')
  })

  test('two voices are blended', async ({ page, app }) => {
    await choose(model(page, 'Kokoro'))
    await choose(voice(page, 'Heart'))
    await page.getByLabel('Blend voices').check()
    await choose(blendVoice(page, 'Bella'))
    await write(page, 'Two voices speak as one.')
    await generate(page, 'blend')
    await expect(page.getByRole('region', { name: 'History' })).toContainText('Heart 50 %, Bella 50 %')
    const heard = listen(app.clip('blend.wav'), 'Two voices speak as one.')
    if (heard) expect(heard.wer, heard.text).toBeLessThanOrEqual(0.2)
  })
})
