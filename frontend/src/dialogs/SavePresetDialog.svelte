<script lang="ts">
  import { untrack } from 'svelte'
  import Dialog from '../components/Dialog.svelte'
  import type { Setup } from '../lib/types'
  import { presets } from '../state/presets.svelte'
  import { ui } from '../state/ui.svelte'

  let { setup, modelName, voiceName }: { setup: Setup; modelName: string; voiceName: string } = $props()

  const id = $props.id()
  const maxName = 60 // same as in Go
  let name = $state(untrack(() => `${voiceName}, ${modelName}`.slice(0, maxName)))
  let working = $state(false)

  async function save(e: SubmitEvent) {
    e.preventDefault()
    if (!name.trim() || working) return
    working = true
    if (await presets.create(name.trim(), setup, { modelName, voiceName })) ui.close()
    working = false
  }
</script>

<Dialog title="Save as preset" onclose={() => ui.close()} size="small">
  <form {id} onsubmit={save}>
    <label class="form-label" for="{id}-name">Name</label>
    <input id="{id}-name" class="form-control" maxlength={maxName} data-autofocus onfocus={(e) => e.currentTarget.select()} bind:value={name} />
  </form>
  {#snippet footer()}
    <button type="button" class="btn btn-soft" onclick={() => ui.close()}>Cancel</button>
    <button type="submit" form={id} class="btn btn-primary" disabled={!name.trim() || working}>Save</button>
  {/snippet}
</Dialog>
