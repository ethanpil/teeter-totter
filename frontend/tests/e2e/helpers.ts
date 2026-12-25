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
