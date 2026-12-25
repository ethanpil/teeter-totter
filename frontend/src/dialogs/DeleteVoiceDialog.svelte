<script lang="ts">
  import Dialog from '../components/Dialog.svelte'
  import type { ClonedVoice } from '../lib/types'
  import { sampler } from '../state/sampler.svelte'
  import { ui } from '../state/ui.svelte'
  import { voices } from '../state/voices.svelte'
  import { workspace } from '../state/workspace.svelte'

  let { voice }: { voice: ClonedVoice } = $props()

  let working = $state(false)
  async function remove() {
    working = true
    sampler.stop() // it may be reading the file
    const gone = await voices.remove(voice)
    working = false
    if (!gone) return
    workspace.dropLostVoice()
    ui.close()
  }
</script>

<Dialog title="Delete this voice?" onclose={() => ui.close()} size="small" alert>
  <p><strong>{voice.name}</strong> and its recording will be deleted from this computer. This cannot be undone. Clips you made with it stay.</p>
  {#snippet footer()}
    <button type="button" class="btn btn-soft" data-autofocus onclick={() => ui.close()}>Keep</button>
    <button type="button" class="btn btn-danger" disabled={working} onclick={remove}>Delete</button>
  {/snippet}
</Dialog>
