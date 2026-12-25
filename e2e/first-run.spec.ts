import { editor, expect, finished, restart, test } from './app.ts'
import { listen } from './sound.ts'

test.use({ before: { settings: { autoplay: false } } })

test('a new person hears speech after one click and a shortcut', async ({ page, app }) => {
  const welcome = page.getByRole('dialog', { name: 'Welcome to Teeter Totter' })
  await expect(welcome).toContainText('Linux (64-bit)')
  await expect(welcome.getByRole('listitem').filter({ hasText: 'Kitten TTS 2 Nano' })).toContainText('Ready to use')
  await expect(welcome.getByRole('listitem').filter({ hasText: 'Kokoro 82M' })).toContainText('347 MB to download')
  await welcome.getByRole('button', { name: 'Start with Kitten TTS 2 Nano' }).click()
  await expect(editor(page)).toContainText('welcome to Teeter Totter')

  await page.keyboard.press('ControlOrMeta+Enter') // works from anywhere
  const name = 'Kitten TTS 2 Nano - Grace - Hello, and welcome to Teeter Totter.mp3'
  await finished(page, name)
  const heard = listen(app.clip(name), 'Hello, and welcome to Teeter Totter. Type anything here, choose a voice, and press Generate.')
  if (heard) expect(heard.wer, heard.text).toBeLessThanOrEqual(0.15)

  await restart(page, app)
  await expect(page.getByRole('dialog')).toBeHidden()
  await expect(editor(page)).toContainText('welcome to Teeter Totter')
  await expect(page.getByRole('region', { name: 'History' })).toContainText('Hello, and welcome to Teeter Totter.mp3')
  // The only address the app may have asked for is the list of new versions.
  expect(app.internet.hits.filter((h) => !h.url.startsWith('https://api.github.com/repos/ethanpil/teeter-totter/releases'))).toEqual([])
})
