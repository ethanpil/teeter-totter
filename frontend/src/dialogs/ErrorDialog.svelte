<script lang="ts">
  import Dialog from '../components/Dialog.svelte'
  import type { Problem } from '../lib/errors'
  import { ui } from '../state/ui.svelte'

  let { title, problem }: { title: string; problem: Problem } = $props()

  const close = () => (ui.error = null)
  let copied = $state(false)

  async function copy() {
    try {
      await navigator.clipboard.writeText(`${title}\n${problem.message}\n${problem.details}`)
      copied = true
    } catch (e) {
      console.error('Copying failed:', e) // the text can still be selected by hand
    }
  }
</script>

<Dialog {title} onclose={close} size="small" alert>
  <p>{problem.message}</p>
  {#if problem.details}
    <details>
      <summary>Details</summary>
      <pre class="selectable">{problem.details}</pre>
      <button type="button" class="btn btn-sm btn-soft" onclick={copy}>{copied ? 'Copied' : 'Copy details'}</button>
    </details>
  {/if}
  {#snippet footer()}
    <button type="button" class="btn btn-primary" data-autofocus onclick={close}>Close</button>
  {/snippet}
</Dialog>
