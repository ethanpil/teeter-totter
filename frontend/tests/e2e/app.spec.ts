import { expect, test } from '@playwright/test'
import { blendVoice, choose, describe, editor, lastCall, model, open, voice, write } from './helpers'

test('first run says what runs here and starts with the ready model', async ({ page }) => {
  await open(page, 'first')
  const welcome = page.getByRole('dialog', { name: 'Welcome to Teeter Totter' })
  await expect(welcome).toContainText("Won't run")
  await welcome.getByRole('button', { name: /^Start with/ }).click()
  await expect(editor(page)).toContainText('welcome to Teeter Totter')
  await expect(editor(page)).toBeFocused()
  await page.keyboard.type(' Bye.')
  await expect(editor(page)).toContainText('press Generate. Bye.')
  expect((await lastCall(page, 'SettingsService.Save'))[0].firstRunDone).toBe(true)
})

test('makes, plays and redoes a clip', async ({ page }) => {
  await open(page, 'empty&debug')
  const player = page.getByRole('region', { name: 'Player' })
  await expect(page.getByRole('button', { name: 'Generate', exact: true })).toHaveAttribute('aria-disabled', 'true')
  await write(page, 'The first part. The second part.')
  await page.getByLabel('File name').fill('two parts')
  await page.getByRole('button', { name: 'Generate', exact: true }).click()
  await expect(player.getByRole('progressbar')).toBeVisible()
  await expect(player).toContainText(/Generating part \d of 2/)
  await expect(page.getByRole('region', { name: 'History' })).toContainText('two parts.mp3')
  await expect(page.getByLabel('File name')).toHaveValue('') // it was for this clip

  const wave = player.getByRole('slider', { name: 'Position in the clip' })
  await wave.focus()
  await page.keyboard.press('PageUp')
  await expect(player).toContainText('Part 2 of 2')
  await player.getByRole('button', { name: 'Play' }).click()
  await expect(player.getByRole('button', { name: 'Pause' })).toBeVisible()
  await player.getByRole('button', { name: 'Pause' }).click()

  await player.getByRole('button', { name: 'Regenerate part' }).click()
  await expect(player.getByRole('button', { name: 'Regenerate part' })).toBeVisible()
  expect(await lastCall(page, 'SynthService.Redo')).toEqual(['job-1', 1, true])
  await expect(player, 'the same part can be made again').toContainText('Part 2 of 2')

  await page.getByRole('tab', { name: 'Debug' }).click()
  await expect(page.getByRole('tabpanel')).toContainText('Most memory used')
})

test('a part that may lack words is marked until it is made again', async ({ page }) => {
  await open(page, 'empty')
  await write(page, 'The first part. The second part is STUCK. The third part.')
  await page.getByRole('button', { name: 'Generate', exact: true }).click()
  const toast = page.getByText('Words may be missing in part 2')
  await expect(toast).toBeVisible()
  const history = page.getByRole('region', { name: 'History' })
  await expect(history).toContainText('Words may be missing')
  const player = page.getByRole('region', { name: 'Player' })
  await player.getByRole('button', { name: 'Pause' }).click()
  await page.getByRole('button', { name: 'Show part 2' }).click()
  await expect(player).toContainText('Part 2 of 3')
  await expect(player).toContainText('Words may be missing')
  await player.getByRole('button', { name: 'Regenerate part' }).click()
  await expect(player.getByRole('button', { name: 'Regenerate part' })).toBeVisible()
  await expect(player).toContainText('Part 2 of 3')
  await expect(player).not.toContainText('Words may be missing')
  await expect(history).not.toContainText('Words may be missing')
})

test('cancel keeps the finished parts and says so', async ({ page }) => {
  await open(page, 'empty&pace=80')
  await write(page, 'One. Two. Three. Four. Five. Six.')
  await page.keyboard.press('ControlOrMeta+Enter')
  await expect(page.getByText(/Generating part [3-6] of 6/)).toBeVisible()
  await page.getByRole('button', { name: 'Stop', exact: true }).click()
  await expect(page.getByText(/^Stopped\. [2-6] parts saved\.$/)).toBeVisible()
  await expect(page.getByRole('region', { name: 'Player' })).toContainText('Stopped early')
})

test('an older clip can be heard while another one is made', async ({ page }) => {
  await open(page, 'pace=150')
  const player = page.getByRole('region', { name: 'Player' })
  const history = page.getByRole('region', { name: 'History' })
  await write(page, 'One. Two. Three')
  await page.getByRole('button', { name: 'Generate', exact: true }).click()
  await expect(player.getByRole('button', { name: 'Pause' }), 'live sound').toBeVisible()
  await history.getByRole('button', { name: 'Play Harbour walk.mp3' }).click()
  await expect(player).toContainText('Playing Harbour walk.mp3')
  expect(await lastCall(page, 'SynthService.StopLive')).toBeTruthy()
  await expect(page.getByText('Clip ready'), 'it does not interrupt').toBeVisible()
  await expect(player.getByRole('strong').first()).toHaveText('Harbour walk.mp3')
  await page.getByRole('status').getByRole('button', { name: 'Play' }).click()
  await expect(player.getByRole('strong').first()).toContainText('One. Two. Three.mp3')
})

test('a message about a new clip leads to it while an older one plays', async ({ page }) => {
  await open(page)
  const player = page.getByRole('region', { name: 'Player' })
  await write(page, 'The first part. The second part is STUCK. The third part.')
  await page.getByRole('button', { name: 'Generate', exact: true }).click()
  await page.getByRole('region', { name: 'History' }).getByRole('button', { name: 'Play Harbour walk.mp3' }).click()
  await page.getByRole('button', { name: 'Show part 2' }).click()
  await expect(player).toContainText('Part 2 of 3')
  await player.getByRole('button', { name: 'Play', exact: true }).click()
  await expect(player.getByRole('button', { name: 'Pause' })).toBeVisible()
  await expect(player).toContainText('Part 3 of 3')
})

test('a clip with a part that has no sound is shown like any other', async ({ page }) => {
  await open(page)
  await page.evaluate(() => {
    const [clip] = window.mock.clips
    const [a, b, c] = clip.sections!
    window.mock.clips = [{ ...clip, name: 'silent part.mp3', sections: [a, { ...b, seconds: 0 }, { ...c, start: b.start }] }]
    window.mock.emit('history', '')
  })
  await expect(page.getByRole('region', { name: 'History' })).toContainText('silent part.mp3')
  const player = page.getByRole('region', { name: 'Player' })
  await expect(player).toContainText('silent part.mp3')
  await expect(player.locator('.tt-wave i')).toHaveCount(2)
})

test('a part that cannot sound different says so', async ({ page }) => {
  await open(page)
  await page.evaluate(() => {
    const [clip] = window.mock.clips
    window.mock.clips = [{ ...clip, request: { ...clip.request, model: 'kokoro' }, modelName: 'Kokoro 82M' }, ...window.mock.clips.slice(1)]
    window.mock.emit('history', '')
  })
  const again = page.getByRole('button', { name: 'Regenerate part' })
  await again.hover()
  await expect(page.getByRole('tooltip')).toContainText('Add a pronunciation first')
  await again.click()
  await expect(page.getByText('Part unchanged')).toBeVisible()
  await page.getByRole('button', { name: 'Add pronunciation' }).click()
  await expect(page.getByRole('dialog', { name: 'Add pronunciation' })).toBeVisible()
})

test('a part that cannot be made again says why, also to the keyboard', async ({ page }) => {
  await open(page)
  await page.evaluate(() => {
    const [clip] = window.mock.clips
    window.mock.clips = [{ ...clip, sections: clip.sections!.map((s) => ({ ...s, canRedo: false })) }, ...window.mock.clips.slice(1)]
    window.mock.emit('history', '')
  })
  const again = page.getByRole('button', { name: 'Regenerate part' })
  await expect(again).toHaveAttribute('aria-disabled', 'true')
  await page.getByRole('slider', { name: 'Volume' }).focus()
  await page.keyboard.press('Tab')
  await expect(again).toBeFocused()
  await expect(page.getByRole('tooltip')).toHaveText("This clip's parts weren't saved")
  await page.keyboard.press('Enter')
  expect(await lastCall(page, 'SynthService.Redo')).toBeUndefined()
})

test('the keyboard gets tips also in Safari 15.0, which does not know :focus-visible', async ({ page }) => {
  await page.addInitScript(() => {
    const { matches } = Element.prototype
    Element.prototype.matches = function (selector) {
      if (selector.includes(':focus-visible')) throw new SyntaxError(selector)
      return matches.call(this, selector)
    }
    const { supports } = CSS
    CSS.supports = (...args: string[]) => !args[0].includes(':focus-visible') && supports.apply(CSS, args as [string])
  })
  await open(page, 'empty')
  await page.getByRole('button', { name: 'Generate', exact: true }).focus()
  await expect(page.getByRole('tooltip')).toHaveText('Add some text')
})

test('stopping a part leaves the clip alone, and a deleted clip needs no message', async ({ page }) => {
  await open(page, 'pace=200')
  const player = page.getByRole('region', { name: 'Player' })
  await player.getByRole('button', { name: 'Regenerate part' }).click()
  await page.getByRole('button', { name: 'Stop', exact: true }).click()
  await expect(page.getByText('Stopped. Clip unchanged.')).toBeVisible()
  await page.getByRole('button', { name: 'Dismiss' }).click()

  await player.getByRole('button', { name: 'Regenerate part' }).click()
  await page.getByRole('button', { name: 'More for Welcome take 2.mp3' }).click()
  await page.getByRole('menuitem', { name: 'Delete' }).click()
  await page.getByRole('alertdialog').getByRole('button', { name: 'Delete' }).click()
  await page.getByRole('button', { name: 'Stop', exact: true }).click()
  await expect(page.getByRole('button', { name: 'Generate', exact: true })).toBeVisible()
  await expect(page.getByText(/^Stopped/)).toHaveCount(0)
})

test('a failure shows plain words first and details on request', async ({ page }) => {
  await open(page)
  await write(page, 'FAIL.')
  await page.getByRole('button', { name: 'Generate', exact: true }).click()
  const dialog = page.getByRole('alertdialog', { name: "Couldn't generate the clip" })
  await expect(dialog).toContainText('Try again or choose another model')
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
  await page.getByRole('button', { name: 'Insert pause' }).click()
  await page.getByRole('menuitem', { name: '1 s', exact: true }).click()
  await expect(editor(page)).toHaveText('Well [laugh][pause 1s]')
  await expect(page.locator('.cm-mark-tag')).toHaveText('[laugh]')
  await expect(page.locator('.cm-mark-pause')).toHaveText('[pause 1s]')

  await choose(model(page, 'Kitten'))
  await expect(page.getByRole('tabpanel')).toContainText('This model skips [laugh]')
  await expect(page.locator('.cm-mark-dead')).toHaveText('[laugh]')
  await expect(page.locator('.cm-mark-tag')).toHaveCount(0)
  await expect(page.locator('.cm-lintRange-warning').first()).toBeVisible()
  await page.getByRole('tabpanel').getByRole('button', { name: 'Remove' }).click()
  await expect(editor(page)).toHaveText('Well [pause 1s]')
  await expect(page.getByRole('tabpanel')).toContainText('No issues found')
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
  await page.getByRole('slider', { name: 'Steps' }).fill('11')
  await choose(model(page, 'Kokoro'))
  await expect(voice(page, 'Michael')).toBeChecked()

  await expect.poll(() => page.evaluate(() => window.mock.uiState)).toContain('"model":"kokoro')
  await page.reload()
  await expect(voice(page, 'Michael')).toBeChecked()
  await choose(model(page, 'Supertonic 3'))
  await expect(page.getByRole('slider', { name: 'Steps' })).toHaveValue('11')
  await page.getByRole('button', { name: 'Reset Steps' }).click()
  await expect(page.getByRole('slider', { name: 'Steps' })).toHaveValue('8')
  await expect(page.getByRole('slider', { name: 'Steps' })).toBeFocused()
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
  await expect(dialog, 'the short version').toContainText('Free to use')
  await expect(dialog.getByRole('region', { name: 'Terms of BigScience Open RAIL-M' })).toContainText('exploit or harm minors')
  await dialog.getByLabel('I have read and accept the terms').check()
  await go.click()
  await expect(page.getByRole('button', { name: 'Stop download' })).toBeVisible()
  await expect(page.getByText('Supertonic 3 downloaded')).toBeVisible()
  await expect(page.getByRole('button', { name: 'Generate', exact: true })).toBeEnabled()
  expect(await lastCall(page, 'ModelService.AcceptTerms')).toBeTruthy()
})

test('a voice that is there can speak while another one is downloaded', async ({ page }) => {
  await open(page, 'pace=300')
  await write(page, 'Hello.')
  await choose(model(page, 'Piper'))
  await choose(voice(page, 'Joe'))
  const start = page.locator('.tt-generate').getByRole('button', { name: /^Download/ })
  await start.focus()
  await page.keyboard.press('Enter')
  await expect(page.getByRole('dialog').getByRole('button', { name: /^Download/ })).toBeFocused()
  await page.keyboard.press('Enter')
  await expect(page.getByRole('button', { name: 'Stop download' })).toBeVisible()
  await choose(voice(page, 'Kristin'))
  await expect(page.getByRole('button', { name: 'Generate', exact: true })).toBeVisible()
  await choose(voice(page, 'Joe'))
  await expect(page.getByRole('button', { name: 'Stop download' })).toBeVisible()
})

test('a download that is slow to prepare leaves the focus where the person put it', async ({ page }) => {
  await open(page, 'pace=300')
  await page.evaluate(() => {
    const plan = window.mock.methods['ModelService.Plan']
    window.mock.methods['ModelService.Plan'] = async (...args: Parameters<typeof plan>) => {
      await new Promise((done) => setTimeout(done, 500))
      return plan(...args)
    }
  })
  await choose(model(page, 'Kokoro'))
  await page.locator('.tt-generate').getByRole('button', { name: /^Download/ }).click()
  const cancel = page.getByRole('dialog').getByRole('button', { name: 'Cancel' })
  await cancel.focus()
  await expect(page.getByRole('dialog').getByRole('button', { name: /^Download \d/ })).toBeEnabled()
  await expect(cancel).toBeFocused()
})

test('deleting a voice deletes it for every size and language', async ({ page }) => {
  await open(page, 'ready=piper')
  await choose(model(page, 'Piper'))
  await page.getByRole('button', { name: 'Delete files' }).click()
  await page.getByRole('alertdialog').getByRole('button', { name: /^Delete Kristin/ }).click()
  await expect(page.getByRole('alertdialog')).toHaveCount(0)
  expect(await lastCall(page, 'ModelService.Remove')).toEqual(['piper', { variant: '', language: '', voice: 'en_US-kristin-medium' }])
})

test("a model file of one's own may lack an address and say things twice", async ({ page }) => {
  await open(page)
  const control = { id: 'mood', label: 'Mood', help: '', type: 'select', min: 0, max: 0, step: 0, default: 1, advanced: false }
  const options = [{ value: 1, label: 'Calm' }, { value: 1, label: 'Quiet' }] // prettier-ignore
  await describe(page, 'supertonic', { licence: { name: 'My licence', url: '', terms: 'Be nice.', summary: ['Be nice', 'Be nice'] }, controls: [{ ...control, options }] })
  await choose(model(page, 'Supertonic 3'))
  await expect(page.getByLabel('Mood', { exact: true })).toHaveValue('1')
  const settings = page.getByRole('complementary', { name: /^Settings of/ })
  await expect(settings.getByText('My licence')).toBeVisible()
  await expect(settings.getByRole('button', { name: 'My licence' })).toHaveCount(0)
  await page.locator('.tt-generate').getByRole('button', { name: /^Download/ }).click()
  await expect(page.getByRole('dialog').getByRole('listitem')).toHaveText(['Be nice', 'Be nice'])
})

test('the voices of a blend are switches in the list', async ({ page }) => {
  await open(page)
  await choose(model(page, 'Kokoro'))
  await page.getByRole('button', { name: /^Download/ }).click()
  await page.getByRole('dialog').getByRole('button', { name: /^Download/ }).click()
  await expect(page.getByText(/^Kokoro.* downloaded/)).toBeVisible()
  await page.getByLabel('Blend voices').check()
  await expect(blendVoice(page, 'Heart')).toBeChecked()
  await choose(blendVoice(page, 'Michael'))
  await page.getByRole('slider', { name: 'Amount of Michael' }).fill('1')
  await write(page, 'Hello.')
  await page.getByRole('button', { name: 'Generate', exact: true }).click()
  const [request] = await lastCall(page, 'SynthService.Generate')
  expect(request.blend).toEqual([
    { voice: 'af_heart', weight: expect.closeTo(1 / 3) },
    { voice: 'am_michael', weight: expect.closeTo(2 / 3) },
  ])

  await page.getByRole('combobox', { name: 'Language', exact: true }).selectOption({ index: 1 })
  await expect(page.getByText('Heart and Michael: not made for')).toBeVisible()
  await page.getByRole('combobox', { name: 'Language', exact: true }).selectOption({ index: 0 })
  await page.getByRole('button', { name: 'Remove Heart from the blend' }).click()
  await expect(page.locator('.tt-generate')).toContainText('Michael · English (US)')
  await page.getByRole('button', { name: 'Generate', exact: true }).click()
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
  await page.getByLabel('Hide “Personal use only” voices').check()
  await page.keyboard.press('Escape')
  await expect(voices).toContainText('hidden')
  await expect(voices.getByRole('radio')).toHaveCount(0)
})

test('a filter changes the list, not the voice in use', async ({ page }) => {
  await open(page)
  await choose(model(page, 'Piper'))
  const inUse = page.locator('.tt-generate').getByText('Kristin · English (US)')
  await expect(inUse).toBeVisible()
  await page.getByRole('combobox', { name: 'Show voices for language' }).selectOption({ label: 'German' })
  await expect(page.getByRole('radiogroup', { name: 'Voices' }).getByRole('radio', { checked: true })).toHaveCount(0)
  await expect(inUse).toBeVisible()
})

test('the switch for testers shows the debug report and what belongs to it', async ({ page }) => {
  await open(page)
  const more = page.getByRole('button', { name: 'More for Harbour walk.mp3' })
  const report = page.getByRole('menuitem', { name: 'Show debug report' })
  const settings = page.getByRole('dialog', { name: 'Settings' })
  const openSettings = (tab: string) =>
    page
      .getByRole('button', { name: 'Settings', exact: true })
      .click()
      .then(() => settings.getByRole('tab', { name: tab }).click())

  await expect(page.getByRole('tab', { name: 'Debug' })).toHaveCount(0)
  await more.click()
  await expect(page.getByRole('menuitem', { name: 'Delete' })).toBeVisible()
  await expect(report).toHaveCount(0)
  await page.keyboard.press('Escape')
  await openSettings('General')
  await expect(settings.getByLabel('Tidy text')).toBeVisible()
  await expect(settings.getByLabel('Keep sound tags')).toHaveCount(0)
  await settings.getByRole('tab', { name: 'About' }).click()
  await expect(settings.getByText('Your own model files')).toHaveCount(0)

  await settings.getByLabel('Debug tab').check()
  await expect(settings.getByText('Your own model files')).toBeVisible()
  await settings.getByRole('tab', { name: 'General' }).click()
  await settings.getByLabel('Keep sound tags').check()
  await page.keyboard.press('Escape')
  await more.click()
  await report.click()
  await expect(page.getByRole('tabpanel', { name: 'Debug' })).toContainText('Part 1')

  // Without the switch, the text check takes the place of the report, and a choice that is on can still be turned off.
  await openSettings('About')
  await settings.getByLabel('Debug tab').uncheck()
  await settings.getByRole('tab', { name: 'General' }).click()
  await expect(settings.getByLabel('Keep sound tags')).toBeChecked()
  await settings.getByLabel('Keep sound tags').uncheck()
  await page.keyboard.press('Escape')
  await expect(page.getByRole('tab', { name: 'Debug' })).toHaveCount(0)
  await expect(page.getByRole('tab', { name: 'Text check' })).toHaveAttribute('aria-selected', 'true')
  await openSettings('General')
  await expect(settings.getByLabel('Keep sound tags')).toHaveCount(0)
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
  await expect(page.getByText('“Tidy text” is now off')).toBeVisible()
  expect((await lastCall(page, 'SettingsService.Save'))[0].tidy).toBe(false)
  await expect(page.getByRole('textbox', { name: 'File name' })).toHaveValue('')
  await page.getByRole('button', { name: 'Undo' }).click()
  await expect(page.getByRole('textbox', { name: 'File name' })).toHaveValue('old name')
  await expect.poll(async () => (await lastCall(page, 'SettingsService.Save'))[0].tidy).toBe(true)
})

test('a new clip is seen, also after looking at older ones', async ({ page }) => {
  await page.setViewportSize({ width: 1000, height: 640 })
  await open(page)
  const list = page.getByRole('region', { name: 'History' }).getByRole('list')
  await list.getByRole('listitem').last().scrollIntoViewIfNeeded()
  expect(await list.evaluate((el) => el.scrollTop)).toBeGreaterThan(0)
  await write(page, 'Hello.')
  await page.getByRole('textbox', { name: 'File name' }).fill('newest')
  await page.getByRole('button', { name: 'Generate', exact: true }).click()
  await expect(list.getByText('newest.mp3')).toBeInViewport()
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
  await rename.getByLabel('File name').fill('a/b')
  await expect(rename.getByRole('button', { name: 'Rename' })).toBeDisabled()
  await rename.getByLabel('File name').fill('Slow Kristin')
  await page.keyboard.press('Enter')
  await expect(history).toContainText('Slow Kristin.mp3')

  await history.getByRole('button', { name: 'More for Slow Kristin.mp3' }).click()
  await page.getByRole('menuitem', { name: 'Delete' }).click()
  await page.getByRole('alertdialog').getByRole('button', { name: 'Delete' }).click()
  await expect(history).toContainText('No matches')
})

test('pronunciations: for every text, or only here', async ({ page }) => {
  await open(page)
  await write(page, 'Quokka')
  await page.keyboard.press('ControlOrMeta+a')
  await page.getByRole('button', { name: 'Pronunciation', exact: true }).click()
  const dialog = page.getByRole('dialog', { name: 'Add pronunciation' })
  await expect(dialog.getByLabel('Word', { exact: true })).toHaveValue('Quokka')
  await dialog.getByLabel('IPA (optional)').fill('/ˈkwɒkə/')
  await dialog.getByLabel('At the cursor').check()
  await dialog.getByRole('button', { name: 'Insert' }).click()
  await expect(editor(page)).toHaveText('[Quokka](/ˈkwɒkə/)')
  await expect(page.locator('.cm-mark-ipa')).toBeVisible()

  await page.getByRole('button', { name: 'Pronunciation', exact: true }).click()
  await dialog.getByLabel('Word', { exact: true }).fill('Goethe')
  await dialog.getByLabel('Sounds like').fill('GUR-tuh')
  await dialog.getByRole('button', { name: 'Save' }).click()
  const [saved] = await lastCall(page, 'SettingsService.Save')
  expect(saved.pronunciations).toContainEqual({ word: 'Goethe', say: 'GUR-tuh', ipa: '', language: 'en' })
})

test('IPA symbols go where the cursor is, one after another', async ({ page }) => {
  await open(page)
  await page.getByRole('button', { name: 'Pronunciation', exact: true }).click()
  const ipa = page.getByLabel('IPA (optional)')
  await ipa.fill('hlo')
  await page.getByText('IPA symbols').click()
  await ipa.evaluate((el: HTMLInputElement) => el.setSelectionRange(1, 1))
  for (const symbol of ['ə about', 'ˈ stress next']) await page.getByRole('button', { name: symbol }).click()
  await expect(ipa).toHaveValue('həˈlo')
  await expect(ipa).toBeFocused()
})

test('any two words can be listed, and one be removed', async ({ page }) => {
  await open(page)
  const dialog = page.getByRole('dialog', { name: 'Add pronunciation' })
  for (const [word, everyLanguage] of [['gold', false], ['golden', true]] as const) {
    await page.getByRole('button', { name: 'Pronunciation', exact: true }).click()
    await dialog.getByLabel('Word', { exact: true }).fill(word)
    await dialog.getByLabel('Sounds like').fill('goald')
    await dialog.getByLabel('All languages').setChecked(everyLanguage)
    await dialog.getByRole('button', { name: 'Save' }).click()
  }
  await page.getByRole('button', { name: 'Settings', exact: true }).click()
  await page.getByRole('tab', { name: 'Pronunciation', exact: true }).click()
  await page.getByRole('button', { name: 'Remove golden' }).click()
  await expect(page.getByRole('button', { name: 'Remove golden' })).toHaveCount(0)
  await expect(page.getByRole('button', { name: 'Remove gold', exact: true })).toBeVisible()
  await expect(page.getByRole('button', { name: 'Add pronunciation' })).toBeFocused()
})

test('a pronunciation that cannot be saved stays in its dialog', async ({ page }) => {
  await open(page)
  await page.getByRole('button', { name: 'Pronunciation', exact: true }).click()
  const dialog = page.getByRole('dialog', { name: 'Add pronunciation' })
  await dialog.getByLabel('Word', { exact: true }).fill('Goethe')
  await dialog.getByLabel('Sounds like').fill('GUR-tuh')
  await page.evaluate(() => window.mock.failing.set('SettingsService.Save', 'The disk is full.'))
  await dialog.getByRole('button', { name: 'Save' }).click()
  await expect(page.getByRole('alertdialog')).toContainText('The disk is full.')
  await page.getByRole('alertdialog').getByRole('button', { name: 'Close' }).last().click()
  await expect(dialog.getByLabel('Sounds like')).toHaveValue('GUR-tuh')
  await page.evaluate(() => window.mock.failing.clear())
  await dialog.getByRole('button', { name: 'Save' }).click()
  await expect(dialog).toBeHidden()
})

test('a word can have a pronunciation in each language', async ({ page }) => {
  await open(page)
  const dialog = page.getByRole('dialog', { name: /^(Add|Edit) pronunciation$/ })
  await write(page, 'The quokka sleeps.')
  await page.getByRole('tabpanel').getByRole('button', { name: 'Add pronunciation' }).click()
  await expect(dialog.getByLabel('Word', { exact: true })).toHaveValue('quokka')
  await dialog.getByLabel('Word', { exact: true }).fill('Yosemite')
  await dialog.getByRole('button', { name: 'Close' }).click()

  await page.getByRole('combobox', { name: 'Language', exact: true }).selectOption({ label: 'German' })
  await write(page, 'Yosemite')
  await page.keyboard.press('ControlOrMeta+a')
  await page.getByRole('button', { name: 'Pronunciation', exact: true }).click()
  await expect(dialog.getByLabel('Sounds like')).toHaveValue('')
  await dialog.getByLabel('Sounds like').fill('Josemmiti')
  await dialog.getByRole('button', { name: 'Save' }).click()
  const [saved] = await lastCall(page, 'SettingsService.Save')
  expect(saved.pronunciations.map((p: { language: string }) => p.language)).toEqual(['en', 'de'])

  await page.getByRole('button', { name: 'Settings', exact: true }).click()
  await page.getByRole('tab', { name: 'Pronunciation', exact: true }).click()
  await page.getByRole('button', { name: 'Edit Yosemite' }).first().click()
  await expect(dialog.getByLabel('All languages')).toBeVisible()
  await dialog.getByLabel('Sounds like').fill('yo-SEM')
  await dialog.getByRole('button', { name: 'Save' }).click()
  const [changed] = await lastCall(page, 'SettingsService.Save')
  expect(changed.pronunciations.map((p: { say: string }) => p.say)).toEqual(['Josemmiti', 'yo-SEM'])
})

test('dropped files, undo and wrong kinds', async ({ page }) => {
  await open(page)
  await write(page, 'Before')
  await page.evaluate(() => window.mock.emit('files:dropped', { files: ['C:\\Übung\\text.md'], target: 'text-drop' }))
  await expect(editor(page)).toHaveText('Text from a dropped file.')
  await expect(page.getByText('Text replaced')).toBeVisible()
  await page.getByRole('button', { name: 'Undo' }).click()
  await expect(editor(page)).toHaveText('Before')
  await page.evaluate(() => window.mock.emit('files:dropped', { files: ['a.exe'], target: '' }))
  await expect(page.getByText('Use a .txt or .md file')).toBeVisible()
  await write(page, '')
  await page.keyboard.press('Delete')
  await page.evaluate(() => window.mock.emit('files:dropped', { files: ['C:\\Übung\\text.md'], target: 'text-drop' }))
  await expect(editor(page)).toHaveText('Text from a dropped file.')
  await expect(page.getByText('Text replaced')).toHaveCount(0)
})

test('the button for new versions says what is known', async ({ page }) => {
  for (const [option, text] of [
    ['', 'Up to date'],
    ['update', 'Version 0.2.0 available'],
    ['source', 'Latest version: 0.2.0'],
  ]) {
    await open(page, option)
    await page.getByRole('button', { name: 'Settings', exact: true }).click()
    await page.getByRole('tab', { name: 'About' }).click()
    await page.getByRole('button', { name: 'Check for updates' }).click()
    await expect(page.getByRole('dialog').getByRole('status')).toHaveText(text)
  }
})

test('says at the start what happened or what is missing', async ({ page }) => {
  await open(page, 'rescued')
  await expect(page.getByText('Unfinished clip saved in History')).toBeVisible()
  await open(page, 'first&busy')
  await expect(page.getByRole('dialog')).toContainText('Kitten TTS 2 Nano: Needs 1.5 GB of free memory, but 1.1 GB is free.')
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
  await open(page)
  await expect(page.locator('.space.fine')).toHaveText(/^\d+ GB free$/)
  await open(page, 'full')
  await expect(page.locator('.space.critical')).toHaveText('400 MB free')
  await choose(model(page, 'Qwen3-TTS'))
  await write(page, 'Hello.')
  await expect(page.getByRole('button', { name: 'Generate', exact: true })).toHaveAttribute('aria-disabled', 'true')
  await expect(page.getByText(/Try Kokoro 82M\.$/)).toBeVisible()
  await open(page, 'broken')
  await expect(page.getByRole('heading', { name: 'The settings file cannot be read.' })).toBeVisible()
  await expect(page.getByRole('button', { name: 'Try again' })).toBeVisible()
})

test('a history folder that is away is shown in its pane, not in a dialog', async ({ page }) => {
  await open(page)
  const history = page.getByRole('region', { name: 'History' })
  const away = "Can't open E:\\Speech. Check that its drive is connected."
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
  await history.getByRole('button', { name: 'Change folder' }).click()
  await expect(history).toContainText('Harbour walk.mp3')
  expect(await lastCall(page, 'SettingsService.ChooseHistoryFolder')).toEqual([])
})

test('says only once that the text cannot be saved', async ({ page }) => {
  await open(page)
  const problem = page.getByRole('alertdialog', { name: "Couldn't save your text and settings" })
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
    await expect(row).toBeInViewport({ ratio: 0.99 })
    await expect(row).toHaveClass(/chosen/)
    await page.waitForTimeout(800)

    // It does not pull the list back while the person looks around.
    if (height === 620) {
      await models.evaluate((el) => el.scrollTo(0, 0))
      await page.getByRole('slider').first().press('ArrowRight')
      await page.waitForTimeout(100)
      expect(await models.evaluate((el) => el.scrollTop)).toBe(0)
    }
    await open(page)
    await expect(row).toBeInViewport({ ratio: 0.99 })
  })
}

test('the chosen model stays in sight when the window gets smaller', async ({ page }) => {
  await open(page)
  await choose(model(page, 'Qwen3-TTS'))
  const row = model(page, 'Qwen3-TTS').locator('..')
  await expect(row).toBeInViewport({ ratio: 0.99 })
  await page.setViewportSize({ width: 960, height: 620 })
  await expect(row).toBeInViewport({ ratio: 0.99 })
})

test('a version that invents voices has a description of its own', async ({ page }) => {
  await open(page)
  await choose(model(page, 'Qwen3-TTS'))
  const settings = page.getByRole('complementary', { name: /^Settings of/ })
  const voices = page.getByRole('radiogroup', { name: 'Voices' })
  await settings.getByRole('textbox', { name: 'Speaking style' }).fill('Speak slowly.')
  await expect(voices.getByRole('radio')).toHaveCount(9)

  await settings.getByLabel('Version').selectOption('VoiceDesign')
  await expect(settings.getByRole('status')).toHaveText('Speaking style: kept, but VoiceDesign does not use it.')
  const description = settings.getByRole('textbox', { name: 'Describe the voice' })
  await expect(description).toHaveValue('')
  await description.fill('An old man.')
  await expect(voices).toContainText('No ready-made voices')

  await settings.getByLabel('Version').selectOption('CustomVoice')
  await expect(settings.getByRole('textbox', { name: 'Speaking style' })).toHaveValue('Speak slowly.')
  await expect(voices.getByRole('radio')).toHaveCount(9)

  await settings.getByLabel('Language', { exact: true }).selectOption('und')
  await expect(settings.getByText('The model finds the language out from the text.')).toBeVisible()
})

test('a switch that was just turned on looks like it', async ({ page }) => {
  await open(page, 'theme=light')
  await page.getByRole('button', { name: 'Settings', exact: true }).click()
  await page.getByRole('tab', { name: 'About' }).click()
  const box = page.getByLabel('Debug tab')
  const knob = () => box.evaluate((el) => getComputedStyle(el).backgroundImage)
  const off = await knob()
  await box.check()
  await expect(box).toBeFocused()
  const on = await knob()
  await box.blur()
  expect(on).toBe(await knob())
  expect(on).not.toBe(off)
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

  await page.keyboard.press('Enter')
  await page.getByRole('tab', { name: 'About' }).click()
  await page.getByRole('button', { name: 'View licences' }).click()
  await expect(page.getByRole('dialog', { name: 'Licences' })).toBeFocused()
  for (const name of ['Licences', 'Settings']) {
    await expect(page.getByRole('dialog', { name })).toBeVisible()
    await page.keyboard.press('Escape')
  }
  await expect(page.getByRole('dialog')).toHaveCount(0)
  await expect(page.getByRole('button', { name: 'Settings', exact: true }), 'after two dialogs').toBeFocused()

  const bar = page.getByRole('separator', { name: 'Height of the player and history' })
  const before = Number(await bar.getAttribute('aria-valuenow'))
  await bar.focus()
  await page.keyboard.press('ArrowUp')
  await expect(bar).toHaveAttribute('aria-valuenow', String(before + 24))
})
