import { expect } from '@playwright/test'
import path from 'node:path'
import { listen } from './sound.ts'

export const story = 'The old lighthouse keeper climbed the stairs every evening. He lit the lamp and watched the ships go by.'
/** Nothing may be left out or softened. */
export const joke = 'That was a damn good fucking joke, you lucky bastard. Holy shit, I laughed my ass off.'

/** Checks what a file says, if there is a speech recogniser. most is the share of words that may be wrong. */
export function expectWords(file: string, words: string, most = 0.12, language = 'en') {
  const heard = listen(file, words, language)
  if (heard) expect(heard.wer, `${path.basename(file)}: ${heard.text}`).toBeLessThanOrEqual(most)
}
