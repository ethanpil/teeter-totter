import path from 'node:path'
import { choose, expect, fixSeed, generate, model, open, quiet, test, voice, write } from './app.ts'
import { choices, german, have } from './models.ts'
import { root } from './paths.ts'

// Takes the picture for the README: TT_SCREENSHOT=1 npm test -- screenshot
test.skip(!process.env.TT_SCREENSHOT || !have(...choices), 'takes the picture for the README, with all models')

test.use({ before: { models: choices.filter((c) => c !== german), settings: { ...quiet, theme: 'light', debugTab: false } } })

test('the picture for the README', async ({ browser, app }) => {
  const context = await browser.newContext({ viewport: { width: 1280, height: 800 }, deviceScaleFactor: 2 })
  const page = await context.newPage()
  await open(page, app)
  await choose(model(page, 'Piper'))
  await choose(voice(page, 'Kristin'))
  await write(page, 'The boats come in at noon, and the whole harbor smells of salt and coffee.')
  await generate(page, 'at the harbor')
  await choose(model(page, 'Chatterbox'))
  await expect(voice(page, 'Caro Davy')).toBeChecked()
  await write(
    page,
    'A seesaw only works with two. One goes up, the other comes down, [laugh] and nobody minds waiting for a turn. [pause 1s] Then Dr. Wu rings the bell at 3:15 [whistle], and everyone runs inside.',
  )
  await fixSeed(page, '7')
  await page.getByRole('button', { name: 'Advanced' }).click() // folds it again
  await generate(page, 'the seesaw')
  await expect(page.getByRole('status').filter({ hasText: /\S/ })).toHaveCount(0, { timeout: 20_000 })
  await expect(page.getByText('(estimate)')).toHaveCount(0) // it comes a moment after the clip
  await page.getByRole('heading', { name: 'Chatterbox Nano' }).scrollIntoViewIfNeeded()
  await page.mouse.move(640, 20)
  await page.screenshot({ path: path.join(root, 'docs/screenshot.png') })
  await context.close()
})
