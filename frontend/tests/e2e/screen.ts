import type { Page } from '@playwright/test'

// Where things are on the screen. The tests with the real app, in /e2e, use this too.

export const editor = (page: Page) => page.getByRole('textbox', { name: 'Text to speak' })
export const model = (page: Page, name: string) => page.getByRole('radio', { name: new RegExp(`^${name}`) })
export const voice = (page: Page, name: string) => page.getByRole('radio', { name: new RegExp(`^${name}( |$)`) })
/** The same voices while a blend is made: each one is a switch. */
export const blendVoice = (page: Page, name: string) => page.getByRole('checkbox', { name: new RegExp(`^${name}( |$)`) })
/** Radio buttons are drawn by their rows, so the row is what people click. */
export const choose = (row: ReturnType<typeof model>) => row.locator('..').click()

export async function write(page: Page, text: string) {
  await editor(page).click()
  await page.keyboard.press('ControlOrMeta+a')
  await page.keyboard.insertText(text)
}
