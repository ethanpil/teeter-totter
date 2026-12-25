<script lang="ts">
  import Dialog from '../components/Dialog.svelte'
  import type { Clip } from '../lib/types'
  import { history } from '../state/history.svelte'
  import { ui } from '../state/ui.svelte'

  let { clip }: { clip: Clip } = $props()

  let working = $state(false)
  async function remove() {
    working = true
    if (await history.remove(clip)) ui.close()
    working = false
  }
</script>

<Dialog title="Delete this clip?" onclose={() => ui.close()} size="small" alert>
  <p>
    {#if clip.missing}<strong>{clip.name}</strong> is no longer in the history folder. This removes it from the list.
    {:else}<strong>{clip.name}</strong> will be deleted from your history folder. This cannot be undone.{/if}
  </p>
  {#snippet footer()}
    <button type="button" class="btn btn-soft" data-autofocus onclick={() => ui.close()}>Keep</button>
    <button type="button" class="btn btn-danger" disabled={working} onclick={remove}>Delete</button>
  {/snippet}
</Dialog>
