import fs from 'node:fs'
import path from 'node:path'
import { choose, expect, generate, model, test, voice, write } from './app.ts'
import { filesOf, phonon, piper } from './models.ts'
import { expectWords } from './words.ts'

test('a language is downloaded from the second address when the first is down, and speaks', async ({ page, app }) => {
  app.internet.broken.set('huggingface.co', 503)
  await page.getByRole('combobox', { name: 'Language', exact: true }).selectOption('German')
  const text = 'Guten Morgen. Heute scheint die Sonne, und wir gehen im Park spazieren.'
  await write(page, text)
  await page.getByRole('button', { name: /^Download \d+ MB/ }).click()
  const dialog = page.getByRole('dialog', { name: 'Download Kitten TTS 2 Nano' })
  await expect(dialog).toContainText('German')
  await expect(dialog).toContainText('Apache 2.0')
  await dialog.getByRole('button', { name: /^Download/ }).click()
  await expect(page.getByText('Kitten TTS 2 Nano downloaded')).toBeVisible({ timeout: 60_000 })
  expect(app.internet.hits.some((h) => h.url.startsWith('https://github.com/ethanpil/teeter-totter/releases/download/models-v1/') && h.status === 200)).toBe(true)

  await generate(page, 'deutsch')
  expectWords(app.clip('deutsch.wav'), text, 0.2, 'de')
})

test('terms are shown and accepted once', async ({ page, app }) => {
  await write(page, 'Hello.')
  await choose(model(page, 'Supertonic'))
  const start = page.getByRole('button', { name: /^Download \d+ MB/ })
  const dialog = page.getByRole('dialog', { name: 'Download Supertonic 3' })
  const agree = dialog.getByRole('button', { name: /^Download/ })
  const ready = page.getByText('Supertonic 3 downloaded')
  await start.click()
  await expect(dialog.getByRole('listitem').filter({ hasText: 'computer-made' })).toBeVisible()
  await expect(dialog.getByRole('region', { name: 'Terms of BigScience Open RAIL-M' })).toContainText('Use restrictions')
  await expect(agree).toBeDisabled()
  await dialog.getByLabel('I have read and accept the terms').check()
  await agree.click()
  await expect(ready).toBeVisible({ timeout: 60_000 })
  expect(app.internet.hits.every((h) => h.url.startsWith('https://github.com/')), 'our copy comes first').toBe(true)
  await generate(page, 'hello')

  await page.getByRole('button', { name: 'Delete files' }).click()
  await page.getByRole('alertdialog').getByRole('button', { name: /^Delete/ }).click()
  await start.click()
  await expect(agree).toBeEnabled()
  await expect(dialog.getByText('I have read and accept the terms')).toBeHidden()
})

test('a stopped download goes on where it was, and the files can be removed', async ({ page, app }) => {
  await write(page, 'Hello.')
  await choose(model(page, 'Piper'))
  await choose(voice(page, 'Kristin'))
  app.internet.rate = 12e6
  const start = page.getByRole('button', { name: /^Download \d+ MB/ })
  const agree = page.getByRole('dialog').getByRole('button', { name: /^Download/ })
  await start.click()
  await agree.click()
  await expect(model(page, 'Piper').locator('..')).toContainText(/[2-9]\d%/)
  await page.getByRole('button', { name: 'Stop download' }).click()
  await expect(start).toBeVisible()
  const voiceFile = path.join(app.models, 'piper', filesOf(piper)[0].path)
  const arrived = fs.statSync(`${voiceFile}.part`).size
  expect(arrived).toBeGreaterThan(5e6)
  const all = filesOf(piper).reduce((n, f) => n + f.bytes, 0) / 1e6
  const megabytes = async () => Number(/\d+/.exec((await start.textContent())!)![0])
  await expect.poll(megabytes, 'what has arrived is taken off').toBeLessThan(all - 4)
  const left = await start.textContent()

  app.internet.rate = 0
  app.internet.hits = []
  await start.click()
  await expect(agree).toHaveText(left!) // the same size in both places
  await agree.click()
  await expect(page.getByText('Piper downloaded')).toBeVisible({ timeout: 60_000 })
  expect(app.internet.hits.map((h) => h.range)).toContain(`bytes=${arrived}-`)
  await generate(page, 'hello')

  await page.getByRole('button', { name: 'Delete files' }).click()
  await page.getByRole('alertdialog').getByRole('button', { name: /^Delete all/ }).click()
  await expect(start).toBeVisible()
  expect(fs.existsSync(voiceFile)).toBe(false)
})

test('files that we made ourselves come from our release', async ({ page, app }) => {
  await write(page, 'Hello.')
  await choose(model(page, 'Phonon'))
  await page.getByRole('button', { name: /^Download \d+ MB/ }).click()
  await page.getByRole('dialog').getByRole('button', { name: /^Download/ }).click()
  await expect(page.getByText('Phonon 31M downloaded')).toBeVisible({ timeout: 60_000 })
  expect(app.internet.hits.every((h) => h.url.startsWith('https://github.com/') && h.status === 200)).toBe(true)
  expect(app.internet.hits).toHaveLength(filesOf(phonon).length)
  await generate(page, 'hello')
})

test('a download says that nothing arrives, and goes on by itself', async ({ page, app }) => {
  for (const host of ['huggingface.co', 'github.com']) app.internet.broken.set(host, 503)
  await write(page, 'Hello.')
  await choose(model(page, 'Phonon'))
  await page.getByRole('button', { name: /^Download \d+ MB/ }).click()
  await page.getByRole('dialog').getByRole('button', { name: /^Download/ }).click()
  await expect(page.getByText("Can't reach the server. Trying again…")).toBeVisible({ timeout: 10_000 })
  await expect(model(page, 'Phonon').locator('..')).toContainText('Waiting…')
  app.internet.broken.clear()
  await expect(page.getByText('Phonon 31M downloaded')).toBeVisible({ timeout: 90_000 })
})

test.describe('with a voice whose file goes away', () => {
  test.use({ before: { models: [piper] }, expectedProblems: ["Couldn't generate", 'status of 422'] })

  test('it can be downloaded again at once', async ({ page, app }) => {
    await write(page, 'Hello.')
    await choose(model(page, 'Piper'))
    await choose(voice(page, 'Kristin'))
    await expect(page.getByRole('button', { name: 'Generate', exact: true })).toBeVisible()
    fs.rmSync(path.join(app.models, 'piper', filesOf(piper)[0].path))
    await page.getByRole('button', { name: 'Generate', exact: true }).click()
    await page.getByRole('alertdialog').getByText('Close').click()
    await page.getByRole('button', { name: /^Download \d+ MB/ }).click()
    await page.getByRole('dialog').getByRole('button', { name: /^Download/ }).click()
    await expect(page.getByText('Piper downloaded')).toBeVisible({ timeout: 60_000 })
    await generate(page, 'hello')
  })
})

test.describe('offline', () => {
  test.use({ expectedProblems: ["Couldn't download Kokoro 82M"] })

  for (const [status, words] of [
    [403, 'Check your internet connection and try again'],
    [404, "The file isn't available right now."],
  ] as const) {
    test(`a download that cannot work says so in plain words (${status})`, async ({ page, app }) => {
      for (const host of ['huggingface.co', 'github.com']) app.internet.broken.set(host, status)
      await write(page, 'Hello.')
      await choose(model(page, 'Kokoro'))
      await page.getByRole('button', { name: /^Download \d+ MB/ }).click()
      await page.getByRole('dialog').getByRole('button', { name: /^Download/ }).click()
      const failed = page.getByRole('alertdialog', { name: "Couldn't download Kokoro 82M" })
      await expect(failed).toContainText(words)
      await failed.getByText('Close').click()
      await expect(page.getByRole('button', { name: /^Download \d+ MB/ })).toBeVisible()
    })
  }
})
