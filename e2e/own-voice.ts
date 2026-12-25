import type { Page } from '@playwright/test'
import path from 'node:path'
import { choose, expect, generate, model, voice, write, type App } from './app.ts'
import { readWav, writeWav, type Sound } from './sound.ts'

// Voices of one's own: the dialog that adds them, and something to copy.

const script =
  'Every morning I walk down to the harbor with a hot coffee and watch the fishing boats come in. ' +
  'The air is usually cool, and the gulls make quite a noise. Do I ever get tired of it? Not really. ' +
  "There's something joyful about a small, ordinary routine, and I think you'd enjoy it too."

export const dialog = (page: Page) => page.getByRole('dialog', { name: 'Add a voice' })
export const take = (page: Page, number: number) => dialog(page).getByRole('radio', { name: new RegExp(`^Take ${number}`) })
export const button = (page: Page, name: string | RegExp) => dialog(page).getByRole('button', { name })

/** Has a model read the text aloud that a person would read. */
export async function readAloud(page: Page, app: App, name: string): Promise<Sound> {
  await write(page, script)
  await generate(page, name)
  return readWav(app.clip(`${name}.wav`))
}

/** Opens a sound as a take. The dialog of the system always finds the same file. */
export async function openTake(page: Page, app: App, sound: Pick<Sound, 'rate' | 'samples'>, number: number) {
  writeWav(app.dialogs.TT_DIALOG_OPEN, sound)
  await button(page, 'Open a file').click()
  await expect(take(page, number)).toBeVisible()
}

export async function addVoice(page: Page) {
  await page.getByRole('button', { name: 'Add a voice' }).click()
  await expect(dialog(page)).toBeVisible()
}

export async function usePocket(page: Page) {
  await choose(model(page, 'Pocket TTS'))
  await page.getByLabel('Quality').selectOption('Light')
}

export async function save(page: Page, name: string) {
  await button(page, 'Next').click()
  await dialog(page).getByLabel('Name', { exact: true }).fill(name)
  await expect(button(page, 'Save the voice'), 'the permission is missing').toBeDisabled()
  await dialog(page).getByLabel(/^This is my voice/).check()
  await button(page, 'Save the voice').click()
  await expect(dialog(page)).toBeHidden()
  await expect(voice(page, name)).toBeChecked()
}

/** The dialog of the system always finds this file. */
export const openSound = (app: App) => ({ TT_DIALOG_OPEN: path.join(app.home, 'Meine Stimme – 声.wav') })
