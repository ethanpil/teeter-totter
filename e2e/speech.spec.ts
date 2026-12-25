import type { Page } from '@playwright/test'
import { choose, editor, expect, fixSeed, generate, model, test, voice, write, type App } from './app.ts'
import { chatterbox, have, kokoro, phonon, piper, pocket, qwen, supertonic } from './models.ts'
import { level, listen, readWav } from './sound.ts'
import { expectWords, joke, story } from './words.ts'


for (const { name, speaker, models, quality } of [
  { name: 'Kitten', speaker: '', models: [] },
  { name: 'Piper', speaker: 'Kristin', models: [piper] },
  { name: 'Kokoro', speaker: 'Heart', models: [kokoro] },
  { name: 'Supertonic', speaker: 'F1', models: [supertonic] },
  { name: 'Pocket', speaker: 'Vera', models: [pocket], quality: 'Light' },
  { name: 'Phonon', speaker: 'Reuben', models: [phonon] },
  { name: 'Chatterbox', speaker: 'Stuart Bell', models: [chatterbox] },
  { name: 'Qwen3-TTS', speaker: 'Ryan', models: [qwen] },
]) {
  test.describe(name, () => {
    test.skip(() => !have(...models), `needs ${name}`)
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
      expectWords(file, story)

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

async function swear(page: Page, app: App, names: string[]) {
  await write(page, joke)
  for (const name of names) {
    await choose(model(page, name))
    if (name === 'Pocket') await page.getByLabel('Quality').selectOption('Light')
    await page.getByRole('tab', { name: 'What the model receives' }).click()
    await expect(page.getByRole('tabpanel')).toHaveText(joke)
    await page.getByRole('tab', { name: 'Text check' }).click()
    await expect(page.getByRole('tabpanel')).toContainText('Nothing to fix')
    await generate(page, name)
    expectWords(app.clip(`${name}.wav`), joke)
  }
}

test.describe('nothing is softened', () => {
  test.use({ before: { models: [supertonic, pocket] } })

  test('swearing is spoken as it was typed', ({ page, app }) => swear(page, app, ['Kitten', 'Supertonic', 'Pocket']))
})

for (const [name, choice] of [['Phonon', phonon], ['Chatterbox', chatterbox]] as const) {
  test.describe(`nothing is softened by ${name}`, () => {
    test.skip(() => !have(choice), `needs ${name}`)
    test.use({ before: { models: [choice] } })

    test('swearing is spoken as it was typed', ({ page, app }) => swear(page, app, [name]))
  })

  test.describe(`a seed for ${name}`, () => {
    test.skip(() => !have(choice), `needs ${name}`)
    test.use({ before: { models: [choice] } })

    test('the same seed gives the same speech, and another one does not', async ({ page, app }) => {
      const step = 0.04
      await write(page, story)
      await choose(model(page, name))
      for (const [clip, seed] of [['a', '11'], ['b', '11'], ['c', '12']]) {
        await fixSeed(page, seed)
        await generate(page, clip)
      }
      const [a, b, c] = ['a', 'b', 'c'].map((clip) => readWav(app.clip(`${clip}.wav`)))
      if (name === 'Phonon') expect(b.samples).toEqual(a.samples)
      // The last stage of Chatterbox adds noise of its own, which moves the end of the last sound by less than one step of the model.
      else expect(Math.abs(b.seconds - a.seconds)).toBeLessThan(step)
      expect(Math.abs(c.seconds - a.seconds), 'with another seed').toBeGreaterThan(step)
    })
  })
}

test.describe('sound tags', () => {
  test.skip(() => !have(chatterbox), 'needs Chatterbox')
  test.use({ before: { models: [phonon, chatterbox] } })

  test('a sound tag is heard, and never read aloud', async ({ page, app }) => {
    await choose(model(page, 'Chatterbox'))
    await fixSeed(page, '7')
    const words = ['Please be very quiet in here tonight.', 'The baby has only just fallen asleep.']
    await write(page, words.join(' '))
    await generate(page, 'plain')
    await write(page, `${words[0]} `)
    await page.getByRole('toolbar', { name: 'Sounds you can insert' }).getByRole('button', { name: 'Shush' }).click()
    await page.keyboard.insertText(` ${words[1]}`)
    await expect(editor(page)).toHaveText(words.join(' [shush] '))
    await page.getByRole('tab', { name: 'What the model receives' }).click()
    await expect(page.getByRole('tabpanel')).toContainText('[shush]')
    await generate(page, 'shush')
    const [plain, shush] = ['plain', 'shush'].map((name) => readWav(app.clip(`${name}.wav`)))
    expect(shush.seconds - plain.seconds).toBeGreaterThan(0.3)
    const heard = listen(app.clip('shush.wav'), words.join(' '))
    if (heard) {
      expect(heard.wer, heard.text).toBeLessThanOrEqual(0.15)
      expect(heard.text).not.toMatch(/shush/i)
    }

    await choose(model(page, 'Phonon'))
    await page.getByRole('tab', { name: 'Text check' }).click()
    await expect(page.getByRole('tabpanel')).toContainText('Phonon 31M has no “shush” sound, so it is left out.')
    await generate(page, 'left out')
    expectWords(app.clip('left out.wav'), words.join(' '), 0.1)
  })
})

test.describe('Chatterbox in trouble', () => {
  test.skip(() => !have(chatterbox), 'needs Chatterbox')
  test.use({ before: { models: [chatterbox] } })

  test('loading a large model is stopped at once, and works the next time', async ({ page }) => {
    await choose(model(page, 'Chatterbox'))
    await write(page, 'Good morning.')
    await page.getByRole('button', { name: 'Generate' }).click()
    await expect(page.getByText('Loading the model')).toBeVisible()
    await page.getByRole('button', { name: 'Cancel' }).click()
    await expect(page.getByText('Stopped. Nothing was saved.')).toBeVisible({ timeout: 1000 })
    await generate(page, 'morning')
  })

  test('nothing is left out with the least variety', async ({ page, app }) => {
    await choose(model(page, 'Chatterbox'))
    await fixSeed(page, '1')
    await page.getByRole('slider', { name: 'Variety' }).fill('0.4')
    await write(page, story)
    await generate(page, 'even')
    await expect(page.getByRole('region', { name: 'Player' })).not.toContainText('Words may be missing')
    expectWords(app.clip('even.wav'), story, 0.15)
  })
})

test.describe('Phonon in trouble', () => {
  test.use({ before: { models: [phonon] } })

  test('a clip that was cut off says so', async ({ page }) => {
    await choose(model(page, 'Phonon'))
    await page.getByRole('slider', { name: 'Speed' }).fill('0.85')
    await page.getByRole('button', { name: 'Advanced' }).click()
    await page.getByRole('slider', { name: 'Length limit' }).fill('0.5')
    await write(page, 'Red. Green. Blue. Black. White. Brown. Gold. Grey.') // takes long for so few letters
    await generate(page, 'cut off')
    await expect(page.getByText('Words may be missing in this clip. Listen to it, and make it again if they are.')).toBeVisible()
    await expect(page.getByRole('region', { name: 'Player' })).toContainText('Words may be missing')
    await expect(page.getByRole('region', { name: 'History' })).toContainText('words may be missing')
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
    expectWords(app.clip('zahlen.wav'), 'Am 3. Mai kommen 25 Gäste, und das Essen kostet 340 Euro.', 0.1, 'de')
  })
})
