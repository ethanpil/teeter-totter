import type { Page } from '@playwright/test'
import { choose, expect, fixSeed, generate, model, restart, test, voice, write } from './app.ts'
import { have, qwen, qwenDesign } from './models.ts'
import { pitch, readWav } from './sound.ts'
import { expectWords, joke, story } from './words.ts'

const instructions = (page: Page) => page.getByRole('textbox', { name: 'Speaking style' })
const description = (page: Page) => page.getByRole('textbox', { name: 'Describe the voice' })
const voiceType = (page: Page, name: string) => page.getByLabel('Voice type').selectOption(name)

test.skip(() => !have(qwen, qwenDesign), 'needs both voice types of Qwen3-TTS')
test.use({ before: { models: [qwen, qwenDesign] } })

test('instructions and descriptions are kept apart, and both voice types say what was typed', async ({ page, app }) => {
  const calm = 'Speak calmly, in a low voice.'
  const captain = 'A gravelly, very deep voice of an old sea captain.'
  const player = page.getByRole('region', { name: 'Player' })
  const debug = page.getByRole('tabpanel')
  await write(page, joke)
  await choose(model(page, 'Qwen3-TTS'))
  await choose(voice(page, 'Ryan'))
  await instructions(page).fill(calm)
  await fixSeed(page, '7') // with some seeds the model really laughs
  await generate(page, 'ready voice')
  expectWords(app.clip('ready voice.wav'), joke)
  await expect(player).toContainText('Ryan')
  await page.getByRole('tab', { name: 'Debug' }).click()
  await expect(debug).toContainText(`Speaking style: ${calm}`)

  await voiceType(page, 'Described voice')
  await expect(description(page)).toHaveValue('')
  await expect(instructions(page)).toBeHidden()
  await expect(page.getByRole('button', { name: 'Generate', exact: true })).toBeDisabled()
  await description(page).fill('A bright, high-pitched voice of a young girl, excited.')
  await generate(page, 'girl')
  await description(page).fill(captain)
  await generate(page, 'captain')
  for (const name of ['girl', 'captain']) expectWords(app.clip(`${name}.wav`), joke)
  const [girl, old] = ['girl', 'captain'].map((name) => pitch(readWav(app.clip(`${name}.wav`))))
  expect(girl / old, `${girl} Hz and ${old} Hz`).toBeGreaterThan(1.3)
  await expect(player).toContainText('Described voice')
  await expect(debug).toContainText(`Voice description: ${captain}`)
  await expect(debug).not.toContainText(calm)

  await restart(page, app)
  await expect(description(page)).toHaveValue(captain)
  await voiceType(page, 'Ready-made voice')
  await expect(instructions(page)).toHaveValue(calm)
  await expect(voice(page, 'Ryan')).toBeChecked()
})

test('Compare warns that described voices may change in a long text', async ({ page }) => {
  await write(page, `${story} `.repeat(12))
  await choose(model(page, 'Qwen3-TTS'))
  await voiceType(page, 'Described voice')
  for (const words of ['An old man.', 'A young girl.']) {
    await description(page).fill(words)
    await page.locator('.tt-generate').getByRole('button', { name: 'Add to Compare' }).click()
  }
  await page.locator('.tt-header').getByRole('button', { name: /^Compare/ }).click()
  for (const place of [1, 2]) await expect(page.getByRole('listitem', { name: `Voice ${place}:` })).toContainText('Voice may change between parts')
})

test('it is stopped at once in every phase, and gives its memory back', async ({ page, app }) => {
  const gb = 1024 ** 3
  const small = app.memory()
  await choose(model(page, 'Qwen3-TTS'))
  await write(page, story)
  const phases: [string, () => Promise<void>][] = [
    ['loading', () => expect(page.getByText('Loading model…')).toBeVisible()],
    ['writing', () => expect(page.getByText('Generating…')).toBeVisible().then(() => page.waitForTimeout(1500))],
    // The language model leaves the memory before the decoder comes in.
    [
      'decoding',
      async () => {
        await expect.poll(() => app.memory(), { timeout: 60_000, intervals: [50] }).toBeGreaterThan(1.5 * gb)
        await expect.poll(() => app.memory(), { timeout: 60_000, intervals: [50] }).toBeLessThan(gb)
      },
    ],
  ]
  for (const [phase, begun] of phases) {
    await page.getByRole('button', { name: 'Generate', exact: true }).click()
    await begun()
    await page.getByRole('button', { name: 'Stop', exact: true }).click()
    await expect(page.getByRole('button', { name: 'Generate', exact: true }), phase).toBeVisible({ timeout: 1000 })
    await expect(page.getByText('Stopped. Nothing saved.')).toBeVisible()
    await expect(page.getByText('Stopped. Nothing saved.')).toBeHidden({ timeout: 20_000 })
  }
  await generate(page, 'after all')
  expectWords(app.clip('after all.wav'), story)
  await choose(model(page, 'Kitten'))
  await generate(page, 'small again')
  await expect.poll(() => app.memory(), { timeout: 5000 }).toBeLessThan(small + 0.4 * gb)
})
