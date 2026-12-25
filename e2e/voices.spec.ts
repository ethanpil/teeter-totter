import type { Page } from '@playwright/test'
import { execFile } from 'node:child_process'
import fs from 'node:fs'
import path from 'node:path'
import { promisify } from 'node:util'
import { choose, close, expect, fixSeed, generate, model, restart, test, voice, write, type App } from './app.ts'
import { chatterbox, cloning, have, kokoro, pocket } from './models.ts'
import { listen, pitch, readWav, writeWav, type Sound } from './sound.ts'

const run = promisify(execFile)
const script =
  'Every morning I walk down to the harbor with a hot coffee and watch the fishing boats come in. ' +
  'The air is usually cool, and the gulls make quite a noise. Do I ever get tired of it? Not really. ' +
  "There's something joyful about a small, ordinary routine, and I think you'd enjoy it too."
const story = 'The old lighthouse keeper climbed the stairs every evening. He lit the lamp and watched the ships go by.'

const dialog = (page: Page) => page.getByRole('dialog', { name: 'Add a voice' })
const take = (page: Page, number: number) => dialog(page).getByRole('radio', { name: new RegExp(`^Take ${number}`) })
const button = (page: Page, name: string | RegExp) => dialog(page).getByRole('button', { name })

/** Has a model read the text aloud that a person would read. */
async function readAloud(page: Page, app: App, name: string): Promise<Sound> {
  await write(page, script)
  await generate(page, name)
  return readWav(app.clip(`${name}.wav`))
}

/** Opens a sound as a take. The dialog of the system always finds the same file. */
async function openTake(page: Page, app: App, sound: Pick<Sound, 'rate' | 'samples'>, number: number) {
  writeWav(app.dialogs.TT_DIALOG_OPEN, sound)
  await button(page, 'Open a file').click()
  await expect(take(page, number)).toBeVisible()
}

async function addVoice(page: Page) {
  await page.getByRole('button', { name: 'Add a voice' }).click()
  await expect(dialog(page)).toBeVisible()
}

async function usePocket(page: Page) {
  await choose(model(page, 'Pocket TTS'))
  await page.getByLabel('Quality').selectOption('Light')
}

async function save(page: Page, name: string) {
  await button(page, 'Next').click()
  await dialog(page).getByLabel('Name', { exact: true }).fill(name)
  await expect(button(page, 'Save the voice'), 'the permission is missing').toBeDisabled()
  await dialog(page).getByLabel(/^This is my voice/).check()
  await button(page, 'Save the voice').click()
  await expect(dialog(page)).toBeHidden()
  await expect(voice(page, name)).toBeChecked()
}

/**
 * Speaks the story and returns the pitch of the voice. The seed is fixed: the
 * models vary, and about one copy in ten is more than three half tones off.
 */
async function tell(page: Page, app: App, name: string): Promise<number> {
  await write(page, story)
  await fixSeed(page, '7')
  await generate(page, name)
  const file = app.clip(`${name}.wav`)
  const heard = listen(file, story)
  if (heard) expect(heard.wer, heard.text).toBeLessThanOrEqual(0.15)
  return pitch(readWav(file))
}

/** Two people rarely differ by less than these three half tones. */
const near = (hz: number, wanted: number) => expect(Math.abs(12 * Math.log2(hz / wanted)), `${hz} Hz is not ${wanted} Hz`).toBeLessThan(3)

async function menu(page: Page, name: string, item: string) {
  await page.getByRole('button', { name: `More for ${name}` }).click()
  await page.getByRole('menuitem', { name: item }).click()
}

const openSound = (app: App) => ({ TT_DIALOG_OPEN: path.join(app.home, 'Meine Stimme – 声.wav') })

test.describe('with recordings', () => {
  test.use({ before: { models: [kokoro, cloning], dialogs: openSound }, expectedProblems: ['status of 422', 'The voice Bruno was deleted'] })

  test('copied voices sound like their recordings, and stay', async ({ page, app }) => {
    await choose(model(page, 'Kokoro'))
    await choose(voice(page, 'Heart'))
    const high = await readAloud(page, app, 'high')
    await choose(voice(page, 'Onyx'))
    const low = await readAloud(page, app, 'low')
    const [highPitch, lowPitch] = [pitch(high), pitch(low)]
    expect(highPitch / lowPitch).toBeGreaterThan(1.8)

    await usePocket(page)
    await addVoice(page)
    await openTake(page, app, high, 1)
    await expect(dialog(page)).toContainText('No problems found.')
    // An error after the cancelled call would be reported at the end of this test.
    await button(page, 'Next').click()
    await button(page, 'Hear a preview').click()
    await button(page, 'Getting ready').click()
    await expect(button(page, 'Hear a preview')).toBeVisible()
    await button(page, 'Back').click()
    await save(page, 'Käthe')
    near(await tell(page, app, 'high copy'), highPitch)
    await addVoice(page)
    await openTake(page, app, low, 1)
    await save(page, 'Bruno')
    near(await tell(page, app, 'low copy'), lowPitch)
    await expect(page.getByRole('region', { name: 'History' })).toContainText('Pocket TTS, Bruno')

    await choose(model(page, 'Kokoro'))
    await expect(page.getByText('Your voice Bruno and seed: kept, but Kokoro 82M does not use them.')).toBeVisible()
    await expect(voice(page, 'Onyx')).toBeChecked()
    await restart(page, app)
    await choose(model(page, 'Pocket TTS'))
    await expect(voice(page, 'Bruno')).toBeChecked()

    await menu(page, 'Bruno', 'Rename')
    await page.getByRole('dialog', { name: 'Rename voice' }).getByLabel('Name').fill('Jörg 声')
    await page.keyboard.press('Enter')
    await expect(voice(page, 'Jörg 声')).toBeChecked()
    await menu(page, 'Jörg 声', 'Delete')
    await page.getByRole('alertdialog').getByRole('button', { name: 'Delete' }).click()
    await expect(voice(page, 'Charles'), 'a ready-made voice like the last one takes over').toBeChecked()
    await expect(voice(page, 'Käthe')).toBeVisible()
    expect(fs.readdirSync(path.join(app.data, 'voices'))).toHaveLength(1)

    const player = page.getByRole('region', { name: 'Player' })
    await expect(player).toContainText('low copy.wav')
    await player.getByRole('button', { name: 'Make this part again' }).click()
    await expect(page.getByRole('alertdialog')).toContainText('The voice Bruno was deleted')
    await page.getByRole('alertdialog').getByText('Close').click()
    await page.getByRole('button', { name: 'Reuse the text and settings of low copy.wav' }).click()
    await expect(page.getByText('The voice Bruno was deleted, so another one was chosen.')).toBeVisible()
  })
})

test.describe('with two models that copy voices', () => {
  test.skip(() => !have(chatterbox), 'needs Chatterbox')
  test.use({ before: { models: [kokoro, cloning, chatterbox], dialogs: openSound } })

  test('a voice that was added once speaks in both', async ({ page, app }) => {
    await choose(model(page, 'Kokoro'))
    await choose(voice(page, 'Onyx'))
    const original = await readAloud(page, app, 'original')
    await usePocket(page)
    await addVoice(page)
    await openTake(page, app, original, 1)
    await save(page, 'Bruno')
    near(await tell(page, app, 'in Pocket'), pitch(original))

    await choose(model(page, 'Chatterbox'))
    await expect(voice(page, 'Bruno'), 'the voice stays chosen').toBeChecked()
    near(await tell(page, app, 'in Chatterbox'), pitch(original))
    const clips = page.getByRole('region', { name: 'History' })
    await expect(clips).toContainText('Pocket TTS, Bruno')
    await expect(clips).toContainText('Chatterbox Nano, Bruno')
    expect(fs.readdirSync(path.join(app.data, 'voices'))).toHaveLength(1)
  })
})

test.describe('with a file', () => {
  test.use({ before: { models: [pocket], dialogs: openSound }, expectedProblems: ['status of 422', 'This file is not a WAV or MP3 recording.'] })

  test('takes are judged, compared and kept until they are discarded', async ({ page, app }) => {
    const good = await readAloud(page, app, 'good')
    await usePocket(page)
    await addVoice(page)
    const { rate, samples } = good
    const second = (from: number, to: number) => ({ rate, samples: samples.subarray(from * rate, to * rate) })

    await openTake(page, app, second(1, 4), 1)
    await expect(dialog(page)).toContainText('too little to copy a voice')
    await expect(take(page, 1)).toBeDisabled()
    await expect(button(page, 'Next')).toBeDisabled()
    const loud = { rate, samples: samples.map((v) => Math.max(-32768, Math.min(32767, v * 20))) }
    await openTake(page, app, loud, 2)
    await expect(dialog(page)).toContainText('too loud for the microphone')
    await openTake(page, app, good, 3)
    await expect(take(page, 3), 'the best one').toBeChecked()
    await expect(button(page, 'Open a file')).toBeHidden()

    await restart(page, app)
    await addVoice(page)
    await expect(dialog(page).getByRole('radio')).toHaveCount(3)
    await expect(take(page, 3)).toBeChecked()
    await button(page, 'Discard').first().click()
    await page.getByRole('alertdialog').getByRole('button', { name: 'Discard' }).click()
    await expect(dialog(page).getByRole('radio')).toHaveCount(2)

    fs.writeFileSync(app.dialogs.TT_DIALOG_OPEN, 'This is not a sound.')
    await button(page, 'Open a file').click()
    await expect(page.getByRole('alertdialog')).toContainText('This file is not a WAV or MP3 recording.')
    await page.getByRole('alertdialog').getByText('Close').click()
    await expect(dialog(page).getByRole('radio')).toHaveCount(2)
  })
})

/** The pretended microphone hears it. */
const play = (app: App, name: string) => run('paplay', [app.clip(`${name}.wav`)])

test.describe('with a microphone', () => {
  test.skip(!process.env.TT_AUDIO_LOOPBACK, 'needs a microphone that hears what paplay plays')
  test.use({ before: { models: [pocket] } })

  test('a voice is recorded, tried out and spoken with after one more download', async ({ page, app }) => {
    const original = await readAloud(page, app, 'original')
    await usePocket(page)
    await addVoice(page)
    await button(page, /^Record/).click()
    await button(page, 'Record').click()
    await expect(page.getByRole('timer')).toHaveText('0:01')
    await play(app, 'original')
    await expect(dialog(page)).toContainText('Long enough.')
    await page.waitForTimeout(500) // a person does not stop within the last word either
    await button(page, 'Stop').click()
    await expect(dialog(page)).toContainText('No problems found.')
    await button(page, 'Play').click()
    await expect(button(page, 'Stop')).toBeVisible()
    await button(page, 'Stop').click()

    await button(page, 'Next').click()
    await expect(dialog(page)).toContainText('Pocket TTS must be downloaded first (20 MB). You can save the voice now and hear it later.')
    await expect(button(page, 'Hear a preview')).toBeDisabled()
    await button(page, 'Back').click()
    await save(page, 'Me')

    await page.getByRole('button', { name: 'Download 20 MB' }).click()
    const download = page.getByRole('dialog', { name: 'Download Pocket TTS' })
    await expect(download).toContainText('Speaking with your own voices (20 MB)')
    await download.getByRole('button', { name: /^Download/ }).click()
    await expect(page.getByText('Pocket TTS is ready to use.')).toBeVisible()

    const clips = page.getByRole('region', { name: 'History' }).getByRole('listitem')
    await page.getByRole('button', { name: 'Hear a preview' }).click()
    await expect(page.getByRole('button', { name: 'Stop', exact: true })).toBeVisible({ timeout: 60_000 })
    await expect(clips, 'a preview is no clip').toHaveCount(1)
    near(await tell(page, app, 'copy'), pitch(original))
  })

  test('a microphone that is unplugged ends the recording, and the app goes on', async ({ page, app }) => {
    await write(page, story)
    await generate(page, 'story')
    await usePocket(page)
    const { stdout } = await run('pactl', ['load-module', 'module-null-sink', 'sink_name=tt_plug'])
    let plugged = true
    const unplug = async () => {
      if (plugged) await run('pactl', ['unload-module', stdout.trim()])
      plugged = false
    }
    try {
      await addVoice(page)
      await button(page, /^Record/).click()
      await dialog(page).getByLabel('Microphone').selectOption(Buffer.from('tt_plug.monitor').toString('hex'))
      await button(page, 'Record').click()
      await expect(page.getByRole('timer')).toHaveText('0:01')
      await run('paplay', ['--device=tt_plug', app.clip('story.wav')])
      await unplug()
      await expect(page.getByText('The microphone was disconnected.')).toBeVisible()
      await expect(take(page, 1), 'what was said before is kept').toBeChecked()
    } finally {
      await unplug()
    }
    await page.keyboard.press('Escape')
    await close(page, app)
  })

  test('a recording survives a new page', async ({ page, app }) => {
    await write(page, story)
    await generate(page, 'story')
    await usePocket(page)
    await addVoice(page)
    await button(page, /^Record/).click()
    await button(page, 'Record').click()
    await expect(page.getByRole('timer')).toHaveText('0:01')
    await play(app, 'story')
    await page.reload()
    await addVoice(page)
    await expect(take(page, 1)).toBeChecked()
  })
})
