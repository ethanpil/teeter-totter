<script lang="ts">
  import Dialog from '../components/Dialog.svelte'
  import { api } from '../lib/api'
  import { problem } from '../lib/errors'
  import { ui } from '../state/ui.svelte'

  const texts = api.system.licences()
  const back = () => ui.open({ kind: 'settings', page: 'about' })
</script>

<Dialog title="Licences" onclose={back} size="large">
  {#await texts}
    <p class="tt-empty">Loading…</p>
  {:then text}
    <!-- Focusable so that the keyboard can scroll it. -->
    <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
    <pre class="tt-licences selectable" tabindex="0">{text}</pre>
  {:catch e}
    <p>{problem(e, "Couldn't load the licences. Install the app again.").message}</p>
  {/await}
  {#snippet footer()}
    <button type="button" class="btn btn-primary" onclick={back}>Back</button>
  {/snippet}
</Dialog>
