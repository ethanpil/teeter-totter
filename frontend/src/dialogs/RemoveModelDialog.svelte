<script lang="ts">
  import Dialog from '../components/Dialog.svelte'
  import { api } from '../lib/api'
  import { bytes } from '../lib/format'
  import { select } from '../lib/session'
  import type { Choice } from '../lib/types'
  import { history } from '../state/history.svelte'
  import { ui } from '../state/ui.svelte'
  import { workspace } from '../state/workspace.svelte'

  let { id }: { id: string } = $props()

  const model = $derived(workspace.models.find((m) => m.spec.id === id)!)
  const chosen = $derived(select(workspace.session, model, workspace.settings.hideNonCommercial))
  /** Bytes that belong to the chosen voice alone. */
  const voiceBytes = $derived(
    model.spec.files
      .filter((f) => f.voices.includes(chosen.choice.voice) && model.installed.includes(f.path))
      .reduce((n, f) => n + f.bytes, 0),
  )
  let working = $state(false)

  async function remove(choice: Choice) {
    working = true
    try {
      await api.models.remove(id, choice)
    } catch (e) {
      ui.fail(e, 'The files could not be removed')
      working = false
      return
    }
    await workspace.refreshModel(id)
    ui.close()
    await history.refreshInfo()
  }
</script>

<Dialog title="Remove files of {model.spec.name}?" onclose={() => ui.close()} size="small" alert>
  <p>The downloaded files are deleted from this computer. You can download them again at any time. Your clips and settings stay.</p>
  {#snippet footer()}
    <button type="button" class="btn btn-soft" data-autofocus onclick={() => ui.close()}>Keep</button>
    {#if voiceBytes > 0 && voiceBytes < model.diskBytes}
      <button type="button" class="btn btn-outline-danger" disabled={working} onclick={() => remove(chosen.choice)}>
        Only {chosen.voice?.name} ({bytes(voiceBytes)})
      </button>
    {/if}
    <button type="button" class="btn btn-danger" disabled={working} onclick={() => remove({ variant: '', language: '', voice: '' })}>
      Remove all ({bytes(model.diskBytes)})
    </button>
  {/snippet}
</Dialog>
