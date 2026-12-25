import fs from 'node:fs'
import path from 'node:path'
import { choose, expect, generate, model, test, voice, write } from './app.ts'
import { filesOf, piper } from './models.ts'
import { listen } from './sound.ts'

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
  await expect(page.getByText('Kitten TTS 2 Nano is ready to use.')).toBeVisible({ timeout: 60_000 })
  expect(app.internet.hits.some((h) => h.url.startsWith('https://github.com/ethanpil/teeter-totter/releases/download/models-v1/') && h.status === 200)).toBe(true)

  await generate(page, 'deutsch')
  const heard = listen(app.clip('deutsch.wav'), text, 'de')
  if (heard) expect(heard.wer, heard.text).toBeLessThanOrEqual(0.2)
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

  app.internet.rate = 0
  app.internet.hits = []
  await start.click()
  await agree.click()
  await expect(page.getByText('Piper is ready to use.')).toBeVisible({ timeout: 60_000 })
  expect(app.internet.hits.map((h) => h.range)).toContain(`bytes=${arrived}-`)
  await generate(page, 'hello')

  await page.getByRole('button', { name: 'Remove files' }).click()
  await page.getByRole('alertdialog').getByRole('button', { name: /^Remove all/ }).click()
  await expect(start).toBeVisible()
  expect(fs.existsSync(voiceFile)).toBe(false)
})

test.describe('offline', () => {
  test.use({ expectedProblems: ['Kokoro 82M was not downloaded'] })

  for (const [status, words] of [
    [403, 'Check the internet connection and try again.'],
    [404, 'This is not a problem with your connection.'],
  ] as const) {
    test(`a download that cannot work says so in plain words (${status})`, async ({ page, app }) => {
      for (const host of ['huggingface.co', 'github.com']) app.internet.broken.set(host, status)
      await write(page, 'Hello.')
      await choose(model(page, 'Kokoro'))
      await page.getByRole('button', { name: /^Download \d+ MB/ }).click()
      await page.getByRole('dialog').getByRole('button', { name: /^Download/ }).click()
      const failed = page.getByRole('alertdialog', { name: 'Kokoro 82M was not downloaded' })
      await expect(failed).toContainText(words)
      await failed.getByText('Close').click()
      await expect(page.getByRole('button', { name: /^Download \d+ MB/ })).toBeVisible()
    })
  }
})
