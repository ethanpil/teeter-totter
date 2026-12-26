import { expect, test, type Page } from '@playwright/test'
import { choose, editor, lastCall, model, open, voice, write } from './helpers'

const header = (page: Page) => page.locator('.tt-header').getByRole('button', { name: /^Compare/ })
const add = (page: Page) => page.locator('.tt-generate').getByRole('button', { name: 'Compare' }).click()
const card = (page: Page, place: number) => page.getByRole('listitem', { name: `Choice ${place}:` })
const make = (page: Page) => page.getByRole('button', { name: /^Make/ })
const pane = (page: Page) => page.getByRole('main', { name: 'Compare' })
const textBox = (page: Page) => pane(page).getByRole('textbox')

const words = 'The ferry leaves at nine. Bring a warm coat.'

/** Kitten and Piper can be made at once. */
async function collectTwo(page: Page, text = words) {
  await write(page, text)
  await add(page)
  await choose(model(page, 'Piper'))
  await add(page)
  await header(page).click()
}

test('makes the clips one after another and shows what was measured', async ({ page }) => {
  await open(page)
  await collectTwo(page)
  await expect(card(page, 1)).toContainText('Grace')
  await expect(card(page, 2)).toContainText('Piper')
  await make(page).click()
  await expect(card(page, 2)).toContainText('Waiting for its turn')
  await expect(page.getByRole('status').filter({ hasText: 'Clip 1 of 2' })).toBeVisible()
  await expect(page.getByRole('button', { name: 'Make all again' })).toBeVisible()
  await expect(card(page, 1)).toContainText(/Speech\s*2\.9 s.*Memory\s*171 MB\s*least/)
  await expect(card(page, 2)).toContainText(/10 s take\s*1\.1 s\s*fastest/)

  const [group, choices] = await lastCall(page, 'SynthService.Compare')
  expect(group).toBe('')
  expect(choices.map((c: any) => [c.place, c.request.model, c.request.text, c.request.autoplay])).toEqual([
    [1, 'kitten', words, false],
    [2, 'piper', words, false],
  ])
  await page.getByRole('button', { name: 'Back' }).click()
  await expect(page.getByRole('region', { name: 'History' }).getByText('compared')).toHaveCount(2)
})

test('says before the start what is missing, and makes the others', async ({ page }) => {
  await open(page, 'pace=90')
  await write(page, words)
  await add(page)
  for (const name of ['Kokoro', 'Qwen3-TTS']) {
    await choose(model(page, name))
    await add(page)
  }
  await header(page).click()
  await expect(card(page, 2).getByRole('button', { name: /^Download \d+ MB/ })).toBeVisible()
  await expect(card(page, 3)).toContainText('Needs about 8 GB of memory')
  await page.evaluate(() => window.mock.emit('download', { model: 'qwen', choice: {}, state: 'running', done: 1, total: 2, rate: 0, file: '', error: '' }))
  await page.getByRole('button', { name: 'Make 1 clip' }).click()
  await expect(card(page, 1).getByRole('button', { name: 'Play choice 1' })).toBeVisible()
  await expect(card(page, 3), 'a download would not help').not.toContainText('Downloading')

  // The download is for this choice, not for the model on the main screen.
  await card(page, 2).getByRole('button', { name: /^Download/ }).click()
  await page.getByRole('dialog', { name: 'Download Kokoro 82M' }).getByRole('button', { name: /^Download/ }).click()
  await expect(card(page, 2)).toContainText(/Downloading/)
  await page.getByRole('button', { name: 'Make 1 clip' }).click()
  await expect(card(page, 2).getByRole('button', { name: 'Play choice 2' })).toBeVisible()
  const [group, choices] = await lastCall(page, 'SynthService.Compare')
  expect(group, 'it goes on with the same comparison').toMatch(/^group-/)
  expect(choices).toHaveLength(1)
})

test('a voice without a description is sent back to the main screen', async ({ page }) => {
  await open(page)
  await choose(model(page, 'Qwen3-TTS'))
  await page.getByLabel('Version').selectOption('voicedesign')
  await add(page)
  await header(page).click()
  await expect(card(page, 1)).toContainText('Describe the voice')
  await card(page, 1).getByRole('button', { name: 'Change on the main screen' }).click()
  await expect(pane(page)).toBeHidden()
  await expect(page.getByLabel('Describe the voice')).toBeVisible()
})

test('one that fails does not stop the others', async ({ page }) => {
  await open(page, 'fails=kitten')
  await collectTwo(page)
  await make(page).click()
  await expect(card(page, 1).getByRole('alert')).toHaveText('Try again or choose another model')
  await expect(card(page, 2).getByRole('button', { name: 'Play choice 2' })).toBeVisible()
  await expect(page.getByRole('alertdialog')).toHaveCount(0)
})

test('stopping keeps what is finished, and one can be left out', async ({ page }) => {
  await open(page, 'ready=kokoro&pace=120')
  await write(page, words)
  for (const name of ['Kitten TTS', 'Piper', 'Kokoro']) {
    await choose(model(page, name))
    await add(page)
  }
  await header(page).click()
  await make(page).click()
  await card(page, 2).getByRole('button', { name: 'Leave out' }).click()
  await expect(card(page, 2)).not.toContainText('Waiting')
  await expect(card(page, 1).getByRole('button', { name: 'Play choice 1' })).toBeVisible()
  await expect(card(page, 3)).toContainText('Generating part 2 of 2')
  await pane(page).getByRole('button', { name: 'Stop', exact: true }).click()
  await expect(card(page, 3)).toContainText('Stopped early')
  await expect(card(page, 1).getByRole('button', { name: 'Play choice 1' })).toBeVisible()
  await expect(page.getByRole('button', { name: 'Make 2 clips' })).toBeVisible()
})

test('goes on in the background and says when it is ready', async ({ page }) => {
  await open(page, 'pace=60')
  await collectTwo(page)
  await make(page).click()
  await page.keyboard.press('Escape')
  await expect(page.getByRole('region', { name: 'Player' })).toContainText(/Clip \d of 2/)
  await page.getByRole('button', { name: 'Show', exact: true }).click()
  await expect(card(page, 2).getByRole('button', { name: 'Play choice 2' })).toBeVisible()
})

test('says in the background that a clip failed', async ({ page }) => {
  await open(page, 'pace=60&fails=kitten')
  await collectTwo(page)
  await make(page).click()
  await page.keyboard.press('Escape')
  await expect(page.getByText("Couldn't generate 1 of 2 clips.")).toBeVisible()
})

test('making all again keeps the clip of a choice that cannot be made now', async ({ page }) => {
  await open(page)
  await collectTwo(page)
  await make(page).click()
  await expect(page.getByRole('button', { name: 'Make all again' })).toBeVisible()
  await page.getByRole('button', { name: 'Back' }).click()
  await page.getByRole('button', { name: 'Delete files' }).click()
  await page.getByRole('alertdialog').getByRole('button', { name: 'Delete' }).click()
  await expect(page.getByRole('alertdialog')).toHaveCount(0)
  await header(page).click()
  await expect(card(page, 2).getByRole('button', { name: /^Download/ })).toBeVisible()
  await page.getByRole('button', { name: 'Make all again' }).click()
  await expect.poll(async () => (await lastCall(page, 'SynthService.Compare'))[1].length).toBe(1)
  await expect(page.getByRole('button', { name: 'Make all again' })).toBeVisible()
  await expect(card(page, 2).getByRole('button', { name: 'Play choice 2' })).toBeVisible()
})

test('switches between clips at the same place, with the keyboard', async ({ page }) => {
  await open(page, 'compared')
  await header(page).click()
  await page.getByRole('button', { name: 'Earlier comparisons from the history' }).click()
  await page.getByRole('menuitem', { name: /^The ferry leaves/ }).click()
  await expect(textBox(page)).toHaveValue(/^The ferry leaves/)
  await expect(card(page, 1).getByRole('slider')).toBeVisible()

  await card(page, 1).getByRole('slider').click()
  await expect(card(page, 1).getByRole('button', { name: 'Pause choice 1' })).toBeVisible()
  await page.keyboard.press('2')
  await expect(card(page, 2).getByRole('button', { name: 'Pause choice 2' })).toBeVisible()
  const at = async (place: number) => {
    const slider = card(page, place).getByRole('slider')
    return Number(await slider.getAttribute('aria-valuenow')) / Number(await slider.getAttribute('aria-valuemax'))
  }
  expect(await at(2)).toBeGreaterThan(0.3)
  expect(await at(2)).toBeLessThan(0.9)
  await page.keyboard.press('2')
  await expect(card(page, 2).getByRole('button', { name: 'Play choice 2' })).toBeVisible()

  // A digit in the text is a digit.
  await textBox(page).focus()
  await page.keyboard.press('End')
  await page.keyboard.type('1')
  await expect(textBox(page)).toHaveValue(/1$/)
  await expect(card(page, 1).getByRole('button', { name: 'Play choice 1' })).toBeVisible()
  await expect(card(page, 1)).toContainText('Made from another text')
})

test('plays one after another, equally loud if wanted', async ({ page }) => {
  await page.addInitScript(() => {
    const heard: { src: string; volume: number }[] = []
    Object.assign(window, { heard })
    const play = HTMLMediaElement.prototype.play
    HTMLMediaElement.prototype.play = function () {
      setTimeout(() => {
        heard.push({ src: this.src, volume: this.volume })
        this.currentTime = this.duration - 0.2 // nobody waits for the rest
      }, 200)
      return play.call(this)
    }
  })
  await open(page, 'compared')
  await page.getByRole('button', { name: /^More for Piper - Kristin/ }).click()
  await page.getByRole('menuitem', { name: 'Show the comparison' }).click()
  await expect.poll(() => page.evaluate(() => window.mock.calls.filter((c) => c.name === 'HistoryService.Loudness').length)).toBe(2)
  await page.getByRole('button', { name: 'Play one after another' }).click()
  const heard = () => page.evaluate(() => (window as any).heard as { src: string; volume: number }[])
  await expect.poll(async () => (await heard()).length).toBe(2)
  const [kitten, piper] = await heard()
  expect(kitten.src).toContain('compared-1')
  expect(kitten.volume).toBeCloseTo(1)
  expect(piper.src).toContain('compared-2')
  expect(piper.volume, '6 dB down').toBeCloseTo(0.501, 2)

  await page.getByLabel('Same loudness').uncheck()
  await page.keyboard.press('1')
  await page.keyboard.press('2')
  await expect.poll(async () => (await heard()).pop()?.volume).toBe(1)
})

test('takes the winner over to the main screen', async ({ page }) => {
  await open(page, 'compared')
  await write(page, 'My own text')
  await page.getByRole('button', { name: /^More for Piper - Kristin/ }).click()
  await page.getByRole('menuitem', { name: 'Show the comparison' }).click()
  await page.getByRole('button', { name: 'Undo' }).click()
  await expect(textBox(page), 'the text comes back too').toHaveValue('My own text')
  await page.getByRole('button', { name: 'Earlier comparisons from the history' }).click()
  await page.getByRole('menuitem', { name: /^The ferry leaves/ }).click()
  await card(page, 2).getByRole('button', { name: 'Use this one' }).click()
  await expect(pane(page)).toBeHidden()
  await expect(model(page, 'Piper')).toBeChecked()
  await expect(voice(page, 'Kristin')).toBeChecked()
  await expect(page.getByText('Choice 2 from Compare is set, with Piper instead of Kitten TTS 2 Nano.')).toBeVisible()
})

test('the list is still there after a restart', async ({ page }) => {
  await open(page, 'compared')
  await page.getByRole('button', { name: /^More for Piper - Kristin/ }).click()
  await page.getByRole('menuitem', { name: 'Show the comparison' }).click()
  await expect.poll(() => page.evaluate(() => window.mock.uiState)).toContain('group-old')
  await page.reload()
  await expect(header(page)).toContainText('2')
  await header(page).click()
  await expect(card(page, 1).getByRole('button', { name: 'Play choice 1' })).toBeVisible()
  await expect(page.getByRole('button', { name: 'Make all again' })).toBeVisible()
})

test('keeps the main screen out of reach and gives the focus back', async ({ page }) => {
  await open(page)
  await header(page).focus()
  await page.keyboard.press('Enter')
  await expect(page.getByRole('button', { name: 'Back' })).toBeFocused()
  await expect(editor(page)).toBeHidden()
  await page.keyboard.press('Escape')
  await expect(header(page)).toBeFocused()
  await expect(editor(page)).toBeVisible()
})
