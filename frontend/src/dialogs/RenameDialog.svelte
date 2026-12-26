<script lang="ts">
  import Dialog from '../components/Dialog.svelte'
  import type { Clip } from '../lib/types'
  import { history } from '../state/history.svelte'
  import { ui } from '../state/ui.svelte'

  let { clip }: { clip: Clip } = $props()

  const id = $props.id()
  // svelte-ignore state_referenced_locally
  const dot = clip.name.lastIndexOf('.')
  // svelte-ignore state_referenced_locally
  let name = $state(dot > 0 ? clip.name.slice(0, dot) : clip.name)
  // svelte-ignore state_referenced_locally
  const ending = dot > 0 ? clip.name.slice(dot) : ''
  const problem = $derived(/[<>:"/\\|?*]/.test(name) ? 'File name can\'t contain < > : " / \\ | ? *' : '')

  async function save(e: SubmitEvent) {
    e.preventDefault()
    if (problem || !name.trim()) return
    if (await history.rename(clip, name.trim() + ending)) ui.close()
  }
</script>

<Dialog title="Rename clip" onclose={() => ui.close()} size="small">
  <form {id} onsubmit={save}>
    <label class="form-label" for="{id}-name">File name</label>
    <div class="input-group">
      <input id="{id}-name" class="form-control" maxlength="120" data-autofocus bind:value={name} aria-describedby="{id}-problem" />
      {#if ending}<span class="input-group-text">{ending}</span>{/if}
    </div>
    <p id="{id}-problem" class="tt-form-problem" role="status">{problem}</p>
  </form>
  {#snippet footer()}
    <button type="button" class="btn btn-soft" onclick={() => ui.close()}>Cancel</button>
    <button type="submit" form={id} class="btn btn-primary" disabled={!name.trim() || problem !== ''}>Rename</button>
  {/snippet}
</Dialog>
