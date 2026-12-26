<script lang="ts">
  import { untrack } from 'svelte'
  import Dialog from '../components/Dialog.svelte'
  import type { Preset } from '../lib/types'
  import { presets } from '../state/presets.svelte'
  import { ui } from '../state/ui.svelte'

  let { preset }: { preset: Preset } = $props()

  const id = $props.id()
  let name = $state(untrack(() => preset.name))
  const back = () => ui.open({ kind: 'presets' })

  async function save(e: SubmitEvent) {
    e.preventDefault()
    if (!name.trim()) return
    const renamed = await presets.rename(preset, name.trim())
    if (renamed || !presets.list.some((p) => p.id === preset.id)) back()
  }
</script>

<Dialog title="Rename preset" onclose={back} size="small">
  <form {id} onsubmit={save}>
    <label class="form-label" for="{id}-name">Name</label>
    <input id="{id}-name" class="form-control" maxlength="60" data-autofocus bind:value={name} />
  </form>
  {#snippet footer()}
    <button type="button" class="btn btn-soft" onclick={back}>Cancel</button>
    <button type="submit" form={id} class="btn btn-primary" disabled={!name.trim()}>Rename</button>
  {/snippet}
</Dialog>
