import { choose, expect, finished, generate, model, test, voice, write } from './app.ts'
import { kokoro, piper } from './models.ts'
import { level, listen, readWav } from './sound.ts'

const story = 'The old lighthouse keeper climbed the stairs every evening. He lit the lamp and watched the ships go by.'

for (const { name, speaker, models } of [
  { name: 'Kitten', speaker: '', models: [] },
  { name: 'Piper', speaker: 'Kristin', models: [piper] },
  { name: 'Kokoro', speaker: 'Heart', models: [kokoro] },
]) {
  test.describe(name, () => {
    test.use({ before: { models } })
    test(`${name} says what was typed`, async ({ page, app }) => {
      await choose(model(page, name))
      if (speaker) await choose(voice(page, speaker))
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
