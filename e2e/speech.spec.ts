import { choose, expect, finished, generate, model, test, voice, write } from './app.ts'
import { kokoro, piper, pocket, supertonic } from './models.ts'
import { level, listen, readWav } from './sound.ts'

const story = 'The old lighthouse keeper climbed the stairs every evening. He lit the lamp and watched the ships go by.'

for (const { name, speaker, models, quality } of [
  { name: 'Kitten', speaker: '', models: [] },
  { name: 'Piper', speaker: 'Kristin', models: [piper] },
  { name: 'Kokoro', speaker: 'Heart', models: [kokoro] },
  { name: 'Supertonic', speaker: 'F1', models: [supertonic] },
  { name: 'Pocket', speaker: 'Vera', models: [pocket], quality: 'Light' },
]) {
  test.describe(name, () => {
    test.use({ before: { models } })
    test(`${name} says what was typed`, async ({ page, app }) => {
      await choose(model(page, name))
      if (speaker) await choose(voice(page, speaker))
      if (quality) await page.getByLabel('Quality').selectOption(quality)
      await write(page, story)
      await expect(page.getByText(/ of speech · about /)).toBeVisible()
      await generate(page, 'lighthouse')

      const file = app.clip('lighthouse.wav')
      const sound = readWav(file)
      expect(sound.seconds).toBeGreaterThan(4)
      expect(sound.seconds).toBeLessThan(12)
      expect(level(sound)).toBeGreaterThan(0.01)
      const heard = listen(file, story)
      if (heard) expect(heard.wer, heard.text).toBeLessThanOrEqual(0.12)

      const player = page.getByRole('region', { name: 'Player' })
      await player.getByRole('button', { name: 'Play' }).click()
      await expect(player.locator('.time')).toContainText('0:02 /')
      await player.getByRole('button', { name: 'Pause' }).click()

      await page.getByRole('tab', { name: 'Debug' }).click()
      await expect(page.getByRole('tabpanel')).toContainText('lighthouse keeper')
      expect(app.internet.hits, 'nothing is sent anywhere').toEqual([])
    })
  })
}

test.describe('nothing is softened', () => {
  test.use({ before: { models: [supertonic, pocket] } })

  test('swearing is spoken as it was typed', async ({ page, app }) => {
    const joke = 'That was a damn good fucking joke, you lucky bastard. Holy shit, I laughed my ass off.'
    await write(page, joke)
    for (const name of ['Kitten', 'Supertonic', 'Pocket']) {
      await choose(model(page, name))
      if (name === 'Pocket') await page.getByLabel('Quality').selectOption('Light')
      await page.getByRole('tab', { name: 'What the model receives' }).click()
      await expect(page.getByRole('tabpanel')).toHaveText(joke)
      await page.getByRole('tab', { name: 'Text check' }).click()
      await expect(page.getByRole('tabpanel')).toContainText('Nothing to fix')
      await generate(page, name)
      const heard = listen(app.clip(`${name}.wav`), joke)
      if (heard) expect(heard.wer, `${name}: ${heard.text}`).toBeLessThanOrEqual(0.12)
    }
  })
})

test.describe('numbers', () => {
  test.use({ before: { models: [supertonic] } })

  test('German numbers are written out for a model that misreads digits', async ({ page, app }) => {
    await choose(model(page, 'Supertonic'))
    await page.getByLabel('Language', { exact: true }).selectOption('German')
    await write(page, 'Am 3. Mai kommen 25 Gäste, und das Essen kostet 340 Euro.')
    await page.getByRole('tab', { name: 'What the model receives' }).click()
    await expect(page.getByRole('tabpanel')).toHaveText('Am dritten Mai kommen fünfundzwanzig Gäste, und das Essen kostet dreihundertvierzig Euro.')
    await generate(page, 'zahlen')
    const heard = listen(app.clip('zahlen.wav'), 'Am 3. Mai kommen 25 Gäste, und das Essen kostet 340 Euro.', 'de')
    if (heard) expect(heard.wer, heard.text).toBeLessThanOrEqual(0.1)
  })
})
