<script lang="ts">
  import Dialog from '../components/Dialog.svelte'
  import { maxName } from '../lib/takes'
  import type { ClonedVoice } from '../lib/types'
  import { ui } from '../state/ui.svelte'
  import { voices } from '../state/voices.svelte'

  let { voice }: { voice: ClonedVoice } = $props()

  const id = $props.id()
  // svelte-ignore state_referenced_locally
  let name = $state(voice.name)

  async function save(e: SubmitEvent) {
    e.preventDefault()
    if (name.trim() && (await voices.rename(voice, name.trim()))) ui.close()
  }
</script>

<Dialog title="Rename voice" onclose={() => ui.close()} size="small">
  <form {id} onsubmit={save}>
    <label class="form-label" for="{id}-name">Name</label>
    <input id="{id}-name" class="form-control" maxlength={maxName} data-autofocus bind:value={name} />
  </form>
  {#snippet footer()}
    <button type="button" class="btn btn-soft" onclick={() => ui.close()}>Cancel</button>
    <button type="submit" form={id} class="btn btn-primary" disabled={!name.trim()}>Rename</button>
  {/snippet}
</Dialog>
