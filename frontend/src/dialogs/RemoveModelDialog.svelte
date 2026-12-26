<script lang="ts">
  import Dialog from '../components/Dialog.svelte'
  import { api } from '../lib/api'
  import { bytes } from '../lib/format'
  import { select } from '../lib/session'
  import { voiceBytes } from '../lib/spec'
  import { history } from '../state/history.svelte'
  import { ui } from '../state/ui.svelte'
  import { workspace } from '../state/workspace.svelte'

  let { id }: { id: string } = $props()

  const model = $derived(workspace.models.find((m) => m.spec.id === id)!)
  const { voice } = $derived(select(workspace.session, model, workspace.settings.hideNonCommercial))
  const freed = $derived(voice ? voiceBytes(model, voice.id) : 0)
  let working = $state(false)

  /** Without a voice, everything goes. */
  async function remove(voice = '') {
    working = true
    try {
      await api.models.remove(id, { variant: '', language: '', voice })
    } catch (e) {
      ui.fail(e, "Couldn't delete the files")
      working = false
      return
    }
    await workspace.refreshModel(id)
    ui.close()
    await history.refreshInfo()
  }
</script>

<Dialog title="Delete {model.spec.name} files?" onclose={() => ui.close()} size="small" alert>
  <p>You can download them again.</p>
  {#snippet footer()}
    <button type="button" class="btn btn-soft" data-autofocus onclick={() => ui.close()}>Keep</button>
    {#if voice && freed > 0 && freed < model.diskBytes}
      <button type="button" class="btn btn-outline-danger" disabled={working} onclick={() => remove(voice.id)}>
        Delete {voice.name} · {bytes(freed)}
      </button>
    {/if}
    <button type="button" class="btn btn-danger" disabled={working} onclick={() => remove()}>
      Delete all · {bytes(model.diskBytes)}
    </button>
  {/snippet}
</Dialog>
