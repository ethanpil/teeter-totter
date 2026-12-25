<script lang="ts">
  import Dialog from '../components/Dialog.svelte'
  import type { Preset } from '../lib/types'
  import { presets } from '../state/presets.svelte'
  import { ui } from '../state/ui.svelte'

  let { preset }: { preset: Preset } = $props()

  let working = $state(false)
  const back = () => (presets.list.length || presets.damaged.length ? ui.open({ kind: 'presets' }) : ui.close())

  async function remove() {
    working = true
    if (await presets.remove(preset.id)) back()
    working = false
  }
</script>

<Dialog title="Delete this preset?" onclose={back} size="small" alert>
  <p><strong>{preset.name}</strong> will be deleted from this computer. The model, the voice and your clips stay.</p>
  {#snippet footer()}
    <button type="button" class="btn btn-soft" data-autofocus onclick={back}>Keep</button>
    <button type="button" class="btn btn-danger" disabled={working} onclick={remove}>Delete</button>
  {/snippet}
</Dialog>
