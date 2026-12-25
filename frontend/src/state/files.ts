import type { FilesDropped, TextFile } from '../lib/types'
import { api } from '../lib/api'
import { isSoundFile } from '../lib/takes'
import { openVoiceDialog, recorder } from './recorder.svelte'
import { ui } from './ui.svelte'
import { workspace } from './workspace.svelte'

/** Puts a file's text in the text box. The old text comes back with one click. */
export async function openText(read: () => PromiseLike<TextFile | null>) {
  const file = await ui.try('The file could not be opened', read)
  if (!file) return
  const before = workspace.draft.text
  workspace.edit({ text: file.text })
  const undo = before.trim() ? { label: 'Undo', run: () => workspace.edit({ text: before }) } : undefined
  ui.toast(`Opened ${file.name}`, undo)
}

export async function openDropped(drop: FilesDropped) {
  const canClone = workspace.models.some((m) => m.spec.capabilities.cloning)
  if (ui.dialog?.kind === 'add-voice' || (canClone && drop.files.some(isSoundFile))) return addRecordings(drop.files)
  const path = drop.files.find((f) => /\.(txt|md|markdown|text)$/i.test(f))
  if (path) await openText(() => api.system.readText(path))
  else if (drop.files.length) ui.toast('Only text files (.txt and .md) can be opened here.')
}

/** Dropped sound files become takes for a new voice. */
async function addRecordings(files: string[]) {
  if (recorder.state !== 'off') {
    ui.toast('Stop the recording first, then drop the file again.')
    return
  }
  if (ui.dialog?.kind !== 'add-voice') await openVoiceDialog()
  await recorder.addFiles(files)
}
