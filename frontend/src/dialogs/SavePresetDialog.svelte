<script lang="ts">
  import { untrack } from 'svelte'
  import Dialog from '../components/Dialog.svelte'
  import { changesOf } from '../lib/setup'
  import { designsVoice, languageName } from '../lib/spec'
  import type { Setup } from '../lib/types'
  import { presets } from '../state/presets.svelte'
  import { ui } from '../state/ui.svelte'
  import { workspace } from '../state/workspace.svelte'

  let { setup, modelName, voiceName }: { setup: Setup; modelName: string; voiceName: string } = $props()

  const id = $props.id()
  const maxName = 60 // same as in Go
  const spec = $derived(workspace.models.find((m) => m.spec.id === setup.model)?.spec)
  const holds = $derived([modelName, voiceName, ...(spec ? [languageName(spec, setup.language), ...changesOf(setup, spec)] : [])].join(', '))
  const words = $derived(!setup.instruction ? '' : spec && designsVoice(spec, setup.variant) ? ' and your description of the voice' : ' and your speaking style')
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

<Dialog title="Save as a preset" onclose={() => ui.close()} size="small">
  <form {id} onsubmit={save}>
    <label class="form-label" for="{id}-name">Name</label>
    <input id="{id}-name" class="form-control" maxlength={maxName} data-autofocus onfocus={(e) => e.currentTarget.select()} bind:value={name} />
  </form>
  <p class="tt-hint">Keeps {holds}{words}. Your text is not part of a preset.</p>
  {#snippet footer()}
    <button type="button" class="btn btn-soft" onclick={() => ui.close()}>Cancel</button>
    <button type="submit" form={id} class="btn btn-primary" disabled={!name.trim() || working}>Save</button>
  {/snippet}
</Dialog>
