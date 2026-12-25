import { expect, test } from '@playwright/test'
import { blendVoice, choose, editor, lastCall, model, open, voice, write } from './helpers'

test('first run explains the computer and starts with the ready model', async ({ page }) => {
  await open(page, 'first')
  const welcome = page.getByRole('dialog', { name: 'Welcome to Teeter Totter' })
  await expect(welcome).toContainText('Intel Core i5-8250U, 4 cores')
  await expect(welcome).toContainText('Will not run')
  await welcome.getByRole('button', { name: /^Start with/ }).click()
  await expect(editor(page)).toContainText('welcome to Teeter Totter')
  expect((await lastCall(page, 'SettingsService.Save'))[0].firstRunDone).toBe(true)
})

test('makes, plays and redoes a clip', async ({ page }) => {
  await open(page, 'empty')
  const player = page.getByRole('region', { name: 'Player' })
  await expect(page.getByRole('button', { name: 'Generate' })).toHaveAttribute('aria-disabled', 'true')
  await write(page, 'The first part. The second part.')
  await page.getByLabel('File name').fill('two parts')
  await page.getByRole('button', { name: 'Generate' }).click()
  await expect(player.getByRole('progressbar')).toBeVisible()
  await expect(player).toContainText(/Making part \d of 2/)
  await expect(page.getByRole('region', { name: 'History' })).toContainText('two parts.mp3')
  await expect(page.getByLabel('File name')).toHaveValue('') // it was for this clip

  const wave = player.getByRole('slider', { name: 'Position in the clip' })
  await wave.focus()
  await page.keyboard.press('PageUp')
  await expect(player).toContainText('Part 2 of 2')
  await player.getByRole('button', { name: 'Play' }).click()
  await expect(player.getByRole('button', { name: 'Pause' })).toBeVisible()
  await player.getByRole('button', { name: 'Pause' }).click()

  await player.getByRole('button', { name: 'Make this part again' }).click()
  await expect(player.getByRole('button', { name: 'Make this part again' })).toBeVisible()
  expect(await lastCall(page, 'SynthService.Redo')).toEqual(['job-1', 1, true])
  await expect(player, 'the same part can be made again').toContainText('Part 2 of 2')

  await page.getByRole('tab', { name: 'Debug' }).click()
  await expect(page.getByRole('tabpanel')).toContainText('Most memory used')
})

test('a part that may lack words is marked until it is made again', async ({ page }) => {
  await open(page, 'empty')
  await write(page, 'The first part. The second part is STUCK. The third part.')
  await page.getByRole('button', { name: 'Generate' }).click()
  const toast = page.getByText('Words may be missing in part 2. Listen to it, and make it again if they are.')
  await expect(toast).toBeVisible()
  const history = page.getByRole('region', { name: 'History' })
  await expect(history).toContainText('words may be missing')
  const player = page.getByRole('region', { name: 'Player' })
  await player.getByRole('button', { name: 'Pause' }).click()
  await page.getByRole('button', { name: 'Show part 2' }).click()
  await expect(player).toContainText('Part 2 of 3')
  await expect(player).toContainText('Words may be missing')
  await player.getByRole('button', { name: 'Make this part again' }).click()
  await expect(player.getByRole('button', { name: 'Make this part again' })).toBeVisible()
  await expect(player).toContainText('Part 2 of 3')
  await expect(player).not.toContainText('Words may be missing')
  await expect(history).not.toContainText('words may be missing')
})

test('cancel keeps the finished parts and says so', async ({ page }) => {
  await open(page, 'empty&pace=80')
  await write(page, 'One. Two. Three. Four. Five. Six.')
  await page.keyboard.press('ControlOrMeta+Enter')
  await expect(page.getByText(/Making part [3-6] of 6/)).toBeVisible()
  await page.getByRole('button', { name: 'Cancel' }).click()
  await expect(page.getByText(/^Stopped\. The [2-6] finished parts were saved\.$/)).toBeVisible()
  await expect(page.getByRole('region', { name: 'Player' })).toContainText('stopped early')
})

test('an older clip can be heard while another one is made', async ({ page }) => {
  await open(page, 'pace=150')
  const player = page.getByRole('region', { name: 'Player' })
  const history = page.getByRole('region', { name: 'History' })
  await write(page, 'One. Two. Three')
  await page.getByRole('button', { name: 'Generate' }).click()
  await expect(player.getByRole('button', { name: 'Pause' }), 'live sound').toBeVisible()
  await history.getByRole('button', { name: 'Play Harbour walk.mp3' }).click()
  await expect(player).toContainText('Playing Harbour walk.mp3')
  expect(await lastCall(page, 'SynthService.StopLive')).toBeTruthy()
  await expect(page.getByText('One. Two. Three.mp3 is ready.'), 'it does not interrupt').toBeVisible()
  await expect(player.getByRole('strong').first()).toHaveText('Harbour walk.mp3')
  await page.getByRole('status').getByRole('button', { name: 'Play' }).click()
  await expect(player.getByRole('strong').first()).toContainText('One. Two. Three.mp3')
})

test('a part that cannot sound different says so', async ({ page }) => {
  await open(page)
  await page.evaluate(() => {
    const [clip] = window.mock.clips
    window.mock.clips = [{ ...clip, request: { ...clip.request, model: 'kokoro' }, modelName: 'Kokoro 82M' }, ...window.mock.clips.slice(1)]
    window.mock.emit('history', '')
  })
  const again = page.getByRole('button', { name: 'Make this part again' })
  await again.hover()
  await expect(page.getByRole('tooltip')).toContainText('Teach a pronunciation first')
  await again.click()
  await expect(page.getByText('This part sounds the same as before')).toBeVisible()
  await page.getByRole('button', { name: 'Teach a pronunciation' }).click()
  await expect(page.getByRole('dialog', { name: 'Teach a pronunciation' })).toBeVisible()
})

test('stopping a part leaves the clip alone, and a deleted clip needs no message', async ({ page }) => {
  await open(page, 'pace=200')
  const player = page.getByRole('region', { name: 'Player' })
  await player.getByRole('button', { name: 'Make this part again' }).click()
  await page.getByRole('button', { name: 'Cancel' }).click()
  await expect(page.getByText('Stopped. The clip was not changed.')).toBeVisible()
  await page.getByRole('button', { name: 'Dismiss' }).click()

  await player.getByRole('button', { name: 'Make this part again' }).click()
  await page.getByRole('button', { name: 'More for Welcome take 2.mp3' }).click()
  await page.getByRole('menuitem', { name: 'Delete' }).click()
  await page.getByRole('alertdialog').getByRole('button', { name: 'Delete' }).click()
  await page.getByRole('button', { name: 'Cancel' }).click()
  await expect(page.getByRole('button', { name: 'Generate' })).toBeVisible()
  await expect(page.getByText(/^Stopped/)).toHaveCount(0)
})

test('a failure shows plain words first and details on request', async ({ page }) => {
  await open(page)
  await write(page, 'FAIL.')
  await page.getByRole('button', { name: 'Generate' }).click()
  const dialog = page.getByRole('alertdialog', { name: 'The clip could not be made' })
  await expect(dialog).toContainText('Try shorter sentences.')
  await dialog.getByText('Details', { exact: true }).click()
  await expect(dialog.getByText(/Gather node/)).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(dialog).toBeHidden()
})

test('tag buttons, highlighting, notes and quick fixes', async ({ page }) => {
  await open(page)
  await choose(model(page, 'Supertonic 3'))
  await write(page, 'Well ')
  await page.getByRole('button', { name: 'Laugh', exact: true }).click()
  await page.getByRole('button', { name: 'Insert a pause at the cursor' }).click()
  await page.getByRole('menuitem', { name: /One second/ }).click()
  await expect(editor(page)).toHaveText('Well [laugh][pause 1s]')
  await expect(page.locator('.cm-mark-tag')).toHaveText('[laugh]')
  await expect(page.locator('.cm-mark-pause')).toHaveText('[pause 1s]')

  await choose(model(page, 'Kitten'))
  await expect(page.getByRole('tabpanel')).toContainText('Kitten TTS 2 Nano has no “laugh” sound, so it is left out.')
  await expect(page.locator('.cm-mark-dead')).toHaveText('[laugh]')
  await expect(page.locator('.cm-mark-tag')).toHaveCount(0)
  await expect(page.locator('.cm-lintRange-warning').first()).toBeVisible()
  await page.getByRole('tabpanel').getByRole('button', { name: 'Remove it' }).click()
  await expect(editor(page)).toHaveText('Well [pause 1s]')
  await expect(page.getByRole('tabpanel')).toContainText('Nothing to fix')
})

test('a fix changes every place, also right after more typing', async ({ page }) => {
  await open(page)
  await write(page, 'HELLO and HELLO')
  const fix = page.getByRole('tabpanel').getByRole('button', { name: 'Use small letters' })
  await expect(fix).toBeVisible()
  await expect(page.locator('.cm-lintRange-warning')).toHaveCount(2)
  // Types and presses the button in one go, before the new text can be checked.
  await fix.evaluate(async (button: HTMLButtonElement) => {
    document.querySelector<HTMLElement>('.cm-content')!.focus()
    document.execCommand('insertText', false, '. Oh')
    await new Promise(requestAnimationFrame)
    button.click()
  })
  await expect(editor(page)).toHaveText('hello and hello. Oh')
})

test('switching models brings settings back, also after a restart', async ({ page }) => {
  await open(page)
  await choose(model(page, 'Kokoro'))
  await choose(voice(page, 'Michael'))
  await page.getByRole('slider', { name: 'Speed' }).fill('1.5')
  await choose(model(page, 'Supertonic 3'))
  await expect(page.getByRole('slider', { name: 'Speed' })).toHaveValue('1.5')
  await expect(voice(page, 'M1')).toBeChecked()
  await page.getByRole('slider', { name: 'Quality steps' }).fill('11')
  await choose(model(page, 'Kokoro'))
  await expect(page.getByText('Quality steps: kept, but Kokoro 82M does not use it.')).toBeVisible()
  await expect(voice(page, 'Michael')).toBeChecked()

  await expect.poll(() => page.evaluate(() => window.mock.uiState)).toContain('"model":"kokoro')
  await page.reload()
  await expect(voice(page, 'Michael')).toBeChecked()
  await choose(model(page, 'Supertonic 3'))
  await expect(page.getByRole('slider', { name: 'Quality steps' })).toHaveValue('11')
  await page.getByRole('button', { name: 'Reset Quality steps' }).click()
  await expect(page.getByRole('slider', { name: 'Quality steps' })).toHaveValue('8')
  await expect(page.getByRole('slider', { name: 'Quality steps' })).toBeFocused()
  await expect(page.getByRole('slider', { name: 'Speed' })).toHaveValue('1.5')
})

test('terms must be accepted before a download, then the model can speak', async ({ page }) => {
  await open(page)
  await write(page, 'Hello.')
  await choose(model(page, 'Supertonic 3'))
  await page.getByRole('button', { name: /^Download/ }).click()
  const dialog = page.getByRole('dialog', { name: 'Download Supertonic 3' })
  const go = dialog.getByRole('button', { name: /^Download/ })
  await expect(go).toBeDisabled()
  await expect(dialog, 'the short version').toContainText('You may use the model for free')
  await expect(dialog.getByRole('region', { name: 'Terms of BigScience Open RAIL-M' })).toContainText('exploit or harm minors')
  await dialog.getByLabel('I have read these terms and accept them').check()
  await go.click()
  await expect(page.getByRole('button', { name: 'Stop download' })).toBeVisible()
  await expect(page.getByText('Supertonic 3 is ready to use.')).toBeVisible()
  await expect(page.getByRole('button', { name: 'Generate' })).toBeEnabled()
  expect(await lastCall(page, 'ModelService.AcceptTerms')).toBeTruthy()
})

test('the voices of a blend are switches in the list', async ({ page }) => {
  await open(page)
  await choose(model(page, 'Kokoro'))
  await page.getByRole('button', { name: /^Download/ }).click()
  await page.getByRole('dialog').getByRole('button', { name: /^Download/ }).click()
  await expect(page.getByText(/^Kokoro.* is ready to use/)).toBeVisible()
  await page.getByLabel('Blend voices').check()
  await expect(blendVoice(page, 'Heart')).toBeChecked()
  await choose(blendVoice(page, 'Michael'))
  await page.getByRole('slider', { name: 'Share of Michael' }).fill('1')
  await write(page, 'Hello.')
  await page.getByRole('button', { name: 'Generate' }).click()
  const [request] = await lastCall(page, 'SynthService.Generate')
  expect(request.blend).toEqual([
    { voice: 'af_heart', weight: expect.closeTo(1 / 3) },
    { voice: 'am_michael', weight: expect.closeTo(2 / 3) },
  ])

  await page.getByRole('combobox', { name: 'Language', exact: true }).selectOption({ index: 1 })
  await expect(page.getByText('Heart and Michael: not made for')).toBeVisible()
  await page.getByRole('combobox', { name: 'Language', exact: true }).selectOption({ index: 0 })
  await page.getByRole('button', { name: 'Remove Heart from the blend' }).click()
  await expect(page.locator('.tt-generate')).toContainText('Voice: Michael, English (US)')
  await page.getByRole('button', { name: 'Generate' }).click()
  const [alone] = await lastCall(page, 'SynthService.Generate')
  expect([alone.voice, alone.blend]).toEqual(['am_michael', []])
  await page.getByLabel('Blend voices').uncheck()
  await expect(voice(page, 'Michael')).toBeChecked()
})

test('voice filters and the personal-use filter', async ({ page }) => {
  await open(page)
  await choose(model(page, 'Piper'))
  const voices = page.getByRole('radiogroup', { name: 'Voices' })
  await page.getByRole('searchbox', { name: 'Search voices' }).fill('lessac')
  await expect(voices.getByText('Personal use only').first()).toBeVisible()
  await page.getByRole('button', { name: 'Settings', exact: true }).click()
  await page.getByLabel('Hide voices for personal use only').check()
  await page.keyboard.press('Escape')
  await expect(voices).toContainText('hidden')
  await expect(voices.getByRole('radio')).toHaveCount(0)
})

test('a filter does not hide which voice is in use', async ({ page }) => {
  await open(page)
  await choose(model(page, 'Piper'))
  await page.getByRole('combobox', { name: 'Show voices for language' }).selectOption({ label: 'German' })
  const voices = page.getByRole('region', { name: 'Voices' })
  await expect(voices).toContainText('is still the voice in use')
  await voices.getByRole('button', { name: 'Show the voice' }).click()
  await expect(voices.getByRole('radio', { checked: true })).toHaveCount(1)
  await expect(voices).not.toContainText('is still the voice in use')
})

test('reusing a clip brings its text switches back', async ({ page }) => {
  await open(page)
  await page.evaluate(() => {
    window.mock.clips = window.mock.clips.map((c) => ({ ...c, request: { ...c.request, tidy: false } }))
    window.mock.emit('history', '')
  })
  await page.getByRole('textbox', { name: 'File name' }).fill('old name')
  await expect.poll(() => page.evaluate(() => window.mock.calls.filter((c) => c.name === 'HistoryService.List').length)).toBeGreaterThan(1)
  await page.getByRole('button', { name: 'Reuse the text and settings of Harbour walk.mp3' }).click()
  await expect(page.getByText('“Tidy English text before speaking” is now off')).toBeVisible()
  expect((await lastCall(page, 'SettingsService.Save'))[0].tidy).toBe(false)
  await expect(page.getByRole('textbox', { name: 'File name' })).toHaveValue('')
  await page.getByRole('button', { name: 'Undo' }).click()
  await expect(page.getByRole('textbox', { name: 'File name' })).toHaveValue('old name')
  await expect.poll(async () => (await lastCall(page, 'SettingsService.Save'))[0].tidy).toBe(true)
})

test('history: search, reuse, rename, delete', async ({ page }) => {
  await open(page)
  const history = page.getByRole('region', { name: 'History' })
  await history.getByRole('searchbox').fill('slow')
  await expect(history.getByRole('listitem')).toHaveCount(1)
  await history.getByRole('button', { name: 'Reuse the text and settings of Kristin slow.mp3' }).click()
  await expect(editor(page)).toContainText('short clip with three parts')
  await expect(model(page, 'Piper')).toBeChecked()
  await expect(page.getByRole('slider', { name: 'Speed' })).toHaveValue('0.8')

  await history.getByRole('button', { name: 'More for Kristin slow.mp3' }).click()
  await page.keyboard.press('ArrowDown')
  await page.keyboard.press('ArrowDown')
  await page.keyboard.press('Enter')
  const rename = page.getByRole('dialog', { name: 'Rename clip' })
  await rename.getByLabel('Name').fill('a/b')
  await expect(rename.getByRole('button', { name: 'Rename' })).toBeDisabled()
  await rename.getByLabel('Name').fill('Slow Kristin')
  await page.keyboard.press('Enter')
  await expect(history).toContainText('Slow Kristin.mp3')

  await history.getByRole('button', { name: 'More for Slow Kristin.mp3' }).click()
  await page.getByRole('menuitem', { name: 'Delete' }).click()
  await page.getByRole('alertdialog').getByRole('button', { name: 'Delete' }).click()
  await expect(history).toContainText('No clip matches')
})

test('pronunciations: for every text, or only here', async ({ page }) => {
  await open(page)
  await write(page, 'Quokka')
  await page.keyboard.press('ControlOrMeta+a')
  await page.getByRole('button', { name: 'Pronunciation', exact: true }).click()
  const dialog = page.getByRole('dialog', { name: 'Teach a pronunciation' })
  await expect(dialog.getByLabel('Word', { exact: true })).toHaveValue('Quokka')
  await dialog.getByLabel('Exact sounds').fill('/ˈkwɒkə/')
  await dialog.getByLabel('Only at the cursor').check()
  await dialog.getByRole('button', { name: 'Insert' }).click()
  await expect(editor(page)).toHaveText('[Quokka](/ˈkwɒkə/)')
  await expect(page.locator('.cm-mark-ipa')).toBeVisible()

  await page.getByRole('button', { name: 'Pronunciation', exact: true }).click()
  await dialog.getByLabel('Word', { exact: true }).fill('Goethe')
  await dialog.getByLabel('Say it like').fill('GUR-tuh')
  await dialog.getByRole('button', { name: 'Save' }).click()
  const [saved] = await lastCall(page, 'SettingsService.Save')
  expect(saved.pronunciations).toContainEqual({ word: 'Goethe', say: 'GUR-tuh', ipa: '', language: 'en' })
})

test('a pronunciation that cannot be saved stays in its dialog', async ({ page }) => {
  await open(page)
  await page.getByRole('button', { name: 'Pronunciation', exact: true }).click()
  const dialog = page.getByRole('dialog', { name: 'Teach a pronunciation' })
  await dialog.getByLabel('Word', { exact: true }).fill('Goethe')
  await dialog.getByLabel('Say it like').fill('GUR-tuh')
  await page.evaluate(() => window.mock.failing.set('SettingsService.Save', 'The disk is full.'))
  await dialog.getByRole('button', { name: 'Save' }).click()
  await expect(page.getByRole('alertdialog')).toContainText('The disk is full.')
  await page.getByRole('alertdialog').getByRole('button', { name: 'Close' }).last().click()
  await expect(dialog.getByLabel('Say it like')).toHaveValue('GUR-tuh')
  await page.evaluate(() => window.mock.failing.clear())
  await dialog.getByRole('button', { name: 'Save' }).click()
  await expect(dialog).toBeHidden()
})

test('a word can have a pronunciation in each language', async ({ page }) => {
  await open(page)
  const dialog = page.getByRole('dialog', { name: 'Teach a pronunciation' })
  await write(page, 'The quokka sleeps.')
  await page.getByRole('tabpanel').getByRole('button', { name: 'Teach a pronunciation' }).click()
  await expect(dialog.getByLabel('Word', { exact: true })).toHaveValue('quokka')
  await dialog.getByLabel('Word', { exact: true }).fill('Yosemite')
  await dialog.getByRole('button', { name: 'Close' }).click()

  await page.getByRole('combobox', { name: 'Language', exact: true }).selectOption({ label: 'German' })
  await write(page, 'Yosemite')
  await page.keyboard.press('ControlOrMeta+a')
  await page.getByRole('button', { name: 'Pronunciation', exact: true }).click()
  await expect(dialog.getByLabel('Say it like')).toHaveValue('')
  await dialog.getByLabel('Say it like').fill('Josemmiti')
  await dialog.getByRole('button', { name: 'Save' }).click()
  const [saved] = await lastCall(page, 'SettingsService.Save')
  expect(saved.pronunciations.map((p: { language: string }) => p.language)).toEqual(['en', 'de'])

  await page.getByRole('button', { name: 'Settings', exact: true }).click()
  await page.getByRole('tab', { name: 'Pronunciation', exact: true }).click()
  await page.getByRole('button', { name: 'Change Yosemite' }).first().click()
  await expect(dialog.getByLabel(/^Also in other languages than English/)).toBeVisible()
  await dialog.getByLabel('Say it like').fill('yo-SEM')
  await dialog.getByRole('button', { name: 'Save' }).click()
  const [changed] = await lastCall(page, 'SettingsService.Save')
  expect(changed.pronunciations.map((p: { say: string }) => p.say)).toEqual(['Josemmiti', 'yo-SEM'])
})

test('dropped files, undo and wrong kinds', async ({ page }) => {
  await open(page)
  await write(page, 'Before')
  await page.evaluate(() => window.mock.emit('files:dropped', { files: ['C:\\Übung\\text.md'], target: 'text-drop' }))
  await expect(editor(page)).toHaveText('Text from a dropped file.')
  await page.getByRole('button', { name: 'Undo' }).click()
  await expect(editor(page)).toHaveText('Before')
  await page.evaluate(() => window.mock.emit('files:dropped', { files: ['a.exe'], target: '' }))
  await expect(page.getByText('Only text files')).toBeVisible()
})

test('the button for new versions says what is known', async ({ page }) => {
  for (const [option, text] of [
    ['', 'You have the newest version.'],
    ['update', 'Version 0.2.0 is available.'],
    ['source', 'This copy was built from the source and has no version number to compare. The newest version is 0.2.0.'],
  ]) {
    await open(page, option)
    await page.getByRole('button', { name: 'Settings', exact: true }).click()
    await page.getByRole('tab', { name: 'Updates and about' }).click()
    await page.getByRole('button', { name: 'Look for a new version' }).click()
    await expect(page.getByRole('dialog').getByRole('status')).toHaveText(text)
  }
})

test('says at the start what happened or what is missing', async ({ page }) => {
  await open(page, 'rescued')
  await expect(page.getByText('The finished parts are in the history.')).toBeVisible()
  await open(page, 'first&busy')
  await expect(page.getByRole('dialog')).toContainText('needs no download, but it cannot start right now. Only 1.1 GB of memory is free right now.')
})

test('messages stay clear of the buttons of a dialog', async ({ page }) => {
  await open(page)
  await page.evaluate(() => window.mock.emit('files:dropped', { files: ['a.exe'], target: '' }))
  await page.getByRole('button', { name: 'Settings', exact: true }).click()
  const toast = (await page.locator('.tt-toast').boundingBox())!
  const close = (await page.getByRole('dialog').getByRole('button', { name: 'Close' }).boundingBox())!
  const panel = (await page.locator('.tt-panel').boundingBox())!
  expect(toast.y + toast.height).toBeLessThan(panel.y)
  expect(toast.x + toast.width <= close.x || toast.y + toast.height <= close.y).toBe(true)
})

test('warnings: full disk, blocked model, broken start', async ({ page }) => {
  await open(page, 'full')
  await expect(page.locator('.space.critical')).toHaveText('400 MB free')
  await choose(model(page, 'Qwen3-TTS'))
  await write(page, 'Hello.')
  await expect(page.getByRole('button', { name: 'Generate' })).toHaveAttribute('aria-disabled', 'true')
  await expect(page.getByText('Kokoro 82M fits.')).toBeVisible()
  await open(page, 'broken')
  await expect(page.getByRole('heading', { name: 'The settings file cannot be read.' })).toBeVisible()
  await expect(page.getByRole('button', { name: 'Try again' })).toBeVisible()
})

test('a history folder that is away is shown in its pane, not in a dialog', async ({ page }) => {
  await open(page)
  const history = page.getByRole('region', { name: 'History' })
  const away = 'The history folder E:\\Speech cannot be opened. If it is on a removable drive, connect the drive.'
  const look = () => page.evaluate(() => window.dispatchEvent(new Event('focus')))
  await page.evaluate((message) => window.mock.failing.set('HistoryService.List', message), away)
  await look()
  await expect(history.getByRole('status')).toHaveText(away)
  await expect(history.getByRole('listitem')).toHaveCount(0)
  await expect(page.getByRole('alertdialog')).toHaveCount(0)
  await history.getByRole('button', { name: 'Try again' }).click()
  await expect(history.getByRole('status')).toHaveText(away)

  await page.evaluate(() => window.mock.failing.clear())
  await look()
  await expect(history).toContainText('Harbour walk.mp3')

  await page.evaluate((message) => window.mock.failing.set('HistoryService.List', message), away)
  await look()
  await expect(history.getByRole('status')).toBeVisible()
  await page.evaluate(() => window.mock.failing.clear())
  await history.getByRole('button', { name: 'Choose another folder' }).click()
  await expect(history).toContainText('Harbour walk.mp3')
  expect(await lastCall(page, 'SettingsService.ChooseHistoryFolder')).toEqual([])
})

test('says only once that the text cannot be saved', async ({ page }) => {
  await open(page)
  const problem = page.getByRole('alertdialog', { name: 'Your text and choices could not be saved' })
  const fail = () => page.evaluate(() => window.mock.failing.set('SettingsService.SaveUIState', 'The disk is full.'))
  const type = async (text: string) => {
    const saves = () => page.evaluate(() => window.mock.calls.filter((c) => c.name === 'SettingsService.SaveUIState').length)
    const before = await saves()
    await write(page, text)
    await expect.poll(saves).toBeGreaterThan(before)
  }
  await fail()
  await type('One')
  await problem.getByRole('button', { name: 'Close' }).last().click()
  await type('Two')
  await expect(problem).toHaveCount(0)
  await page.evaluate(() => window.mock.failing.clear())
  await type('Three')
  await fail()
  await type('Four')
  await expect(problem).toBeVisible()
})

test('a long text can be reached with one Tab', async ({ page }) => {
  await open(page)
  await write(page, 'A long line of text.\n'.repeat(80))
  const scroller = page.locator('.cm-scroller')
  expect(await scroller.evaluate((el) => el.scrollHeight > el.clientHeight)).toBe(true)
  await page.getByRole('button', { name: 'Pronunciation', exact: true }).focus()
  await page.keyboard.press('Tab')
  await expect(editor(page)).toBeFocused()
  await page.keyboard.press('Tab')
  await expect(page.getByRole('separator', { name: 'Height of the text check' })).toBeFocused()
  await page.keyboard.press('Shift+Tab')
  await expect(editor(page)).toBeFocused()
})

for (const [width, height] of [[1280, 800], [960, 620]]) { // prettier-ignore
  test(`eight models leave room for the voices at ${width}x${height}`, async ({ page }) => {
    await page.setViewportSize({ width, height })
    await open(page)
    const models = page.getByRole('radiogroup', { name: 'Models' })
    await expect(models.getByRole('radio')).toHaveCount(8)
    const voices = page.getByRole('radiogroup', { name: 'Voices' })
    expect((await voices.boundingBox())!.height).toBeGreaterThan(110)
    expect((await models.boundingBox())!.height).toBeGreaterThan(110)
    if (height === 800) expect(await models.evaluate((el) => el.scrollHeight - el.clientHeight), 'all eight are in sight').toBe(0)

    // A model at the end stays in sight when it is chosen, also after a restart.
    await choose(model(page, 'Qwen3-TTS'))
    const row = model(page, 'Qwen3-TTS').locator('..')
    await expect(row).toBeInViewport({ ratio: 1 })
    await expect(row).toContainText('Follows written instructions')
    await page.waitForTimeout(800)

    // It does not pull the list back while the person looks around.
    if (height === 620) {
      await models.evaluate((el) => el.scrollTo(0, 0))
      await page.getByRole('slider').first().press('ArrowRight')
      await page.waitForTimeout(100)
      expect(await models.evaluate((el) => el.scrollTop)).toBe(0)
    }
    await open(page)
    await expect(row).toBeInViewport({ ratio: 1 })
  })
}

test('the chosen model stays in sight when the window gets smaller', async ({ page }) => {
  await open(page)
  await choose(model(page, 'Qwen3-TTS'))
  const row = model(page, 'Qwen3-TTS').locator('..')
  await expect(row).toBeInViewport({ ratio: 1 })
  await page.setViewportSize({ width: 960, height: 620 })
  await expect(row).toBeInViewport({ ratio: 1 })
})

test('a version that invents voices has a description of its own', async ({ page }) => {
  await open(page)
  await choose(model(page, 'Qwen3-TTS'))
  const settings = page.getByRole('complementary', { name: /^Settings of/ })
  const voices = page.getByRole('radiogroup', { name: 'Voices' })
  await settings.getByRole('textbox', { name: 'Instructions' }).fill('Speak slowly.')
  await expect(voices.getByRole('radio')).toHaveCount(9)

  await settings.getByLabel('Version').selectOption('VoiceDesign')
  await expect(settings.getByRole('status')).toHaveText('Instructions: kept, but VoiceDesign does not use them.')
  const description = settings.getByRole('textbox', { name: 'Describe the voice' })
  await expect(description).toHaveValue('')
  await description.fill('An old man.')
  await expect(voices).toContainText('This version has no ready-made voices.')

  await settings.getByLabel('Version').selectOption('CustomVoice')
  await expect(settings.getByRole('textbox', { name: 'Instructions' })).toHaveValue('Speak slowly.')
  await expect(voices.getByRole('radio')).toHaveCount(9)

  await settings.getByLabel('Language', { exact: true }).selectOption('und')
  await expect(settings.getByText('The model finds the language out from the text.')).toBeVisible()
})

test('everything can be reached and closed with the keyboard', async ({ page }) => {
  await open(page)
  await page.getByRole('button', { name: 'Settings', exact: true }).focus()
  await page.keyboard.press('Enter')
  await expect(page.getByRole('tab', { name: 'General' })).toBeFocused()
  for (let i = 0; i < 12; i++) await page.keyboard.press('Tab')
  expect(await page.evaluate(() => document.activeElement?.closest('[role=dialog]') !== null)).toBe(true)
  await page.keyboard.press('Escape')
  await expect(page.getByRole('button', { name: 'Settings', exact: true })).toBeFocused()

  const bar = page.getByRole('separator', { name: 'Height of the player and history' })
  const before = Number(await bar.getAttribute('aria-valuenow'))
  await bar.focus()
  await page.keyboard.press('ArrowUp')
  await expect(bar).toHaveAttribute('aria-valuenow', String(before + 24))
})
