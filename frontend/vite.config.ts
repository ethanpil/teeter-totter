import { fileURLToPath } from 'node:url'
import { svelte } from '@sveltejs/vite-plugin-svelte'
import wails from '@wailsio/runtime/plugins/vite'
import { defineConfig } from 'vitest/config'

const path = (p: string) => fileURLToPath(new URL(p, import.meta.url))

export default defineConfig({
  root: path('.'),
  server: { host: '127.0.0.1', port: Number(process.env.WAILS_VITE_PORT) || 9245, strictPort: true },
  plugins: [svelte(), wails(path('./bindings'))],
  resolve: { alias: { $go: path('./bindings/github.com/ethanpil/teeter-totter/internal') } },
  build: {
    // macOS 12 can still have Safari 15's WebKit. Vite's default target is newer.
    target: ['safari15', 'chrome109'],
    cssTarget: ['safari15', 'chrome109'],
    chunkSizeWarningLimit: 1200,
  },
  css: {
    preprocessorOptions: {
      scss: { quietDeps: true, silenceDeprecations: ['import', 'global-builtin', 'color-functions', 'if-function'] },
    },
  },
  test: { include: ['tests/unit/**/*.test.ts'], environment: 'node' },
})
