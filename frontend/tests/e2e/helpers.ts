import { expect, type Page } from '@playwright/test'
import type { Backend } from '../mock/backend'

declare global {
  interface Window {
    mock: Backend
  }
}

export * from './screen'

export async function open(page: Page, options = '') {
  await page.goto(`/?${options.includes('pace=') ? '' : 'pace=30&'}${options}`)
  await expect(page.locator('.tt-app, .tt-broken')).toBeVisible({ timeout: 30_000 })
}

/** Arguments of the last call of a Go method, such as "SynthService.Generate". */
export const lastCall = (page: Page, name: string) =>
  page.evaluate((n) => window.mock.calls.filter((c) => c.name === n).pop()?.args as any[], name)

export async function addVoice(page: Page) {
  await page.getByRole('button', { name: 'Add a voice' }).click()
  await expect(page.getByRole('dialog', { name: 'Add a voice' })).toBeVisible()
}

/** Records about this many seconds. The mock is faster than real time. */
export async function recordTake(page: Page, seconds: number) {
  await page.getByRole('button', { name: /^Record/ }).click()
  await page.getByRole('button', { name: 'Record', exact: true }).click()
  await expect.poll(async () => Number((await page.getByRole('timer').textContent())!.split(':')[1])).toBeGreaterThanOrEqual(seconds)
  await page.getByRole('button', { name: 'Stop', exact: true }).click()
  await expect(page.getByRole('heading', { name: 'Choose the best take' })).toBeVisible()
}
