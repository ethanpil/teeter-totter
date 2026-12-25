import { execFileSync } from 'node:child_process'
import fs from 'node:fs'
import path from 'node:path'
import { fetchModels } from './models.ts'
import { program, root } from './paths.ts'

const run = (command: string, ...args: string[]) => execFileSync(command, args, { cwd: root, stdio: 'inherit' })

export default async function setup() {
  if (!fs.existsSync(path.join(root, 'frontend/dist/index.html'))) throw new Error('Build the frontend first: cd frontend && npm run build')
  run('go', 'run', './build/starter')
  if (!process.env.TT_APP) run('go', 'build', '-tags', 'server', '-o', program, '.')
  await fetchModels()
}
