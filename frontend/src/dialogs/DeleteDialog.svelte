<script lang="ts">
  import Dialog from '../components/Dialog.svelte'
  import { shortName } from '../lib/format'
  import type { Clip } from '../lib/types'
  import { history } from '../state/history.svelte'
  import { ui } from '../state/ui.svelte'

  let { clip }: { clip: Clip } = $props()

  const name = $derived(shortName(clip.name))
  let working = $state(false)
  async function remove() {
    working = true
    if (await history.remove(clip)) ui.close()
    working = false
  }
</script>

{#snippet warning()}<p>This can't be undone.</p>{/snippet}

<Dialog
  title={clip.missing ? `Remove ${name} from History?` : `Delete ${name}?`}
  onclose={() => ui.close()}
  size="small"
  alert
  children={clip.missing ? undefined : warning}
>
  {#snippet footer()}
    <button type="button" class="btn btn-soft" data-autofocus onclick={() => ui.close()}>Keep</button>
    <button type="button" class="btn btn-danger" disabled={working} onclick={remove}>{clip.missing ? 'Remove' : 'Delete'}</button>
  {/snippet}
</Dialog>
