<script lang="ts">
  import { ui } from '../state/ui.svelte'
  import Icon from './Icon.svelte'
</script>

<!-- In the empty middle of the title row, away from the buttons of dialogs and from the panels. -->
<div class="tt-toasts" role="status" aria-live="polite">
  {#each ui.toasts as t (t.id)}
    <div class="tt-toast">
      <span>{t.text}</span>
      {#if t.action}
        {const action = $derived(t.action)}
        <button
          type="button"
          class="btn btn-sm btn-soft"
          onclick={() => {
            action.run()
            ui.dismiss(t.id)
          }}>{action.label}</button
        >
      {/if}
      <button type="button" class="btn btn-quiet btn-icon" aria-label="Dismiss" onclick={() => ui.dismiss(t.id)}><Icon name="close" size={11} /></button>
    </div>
  {/each}
</div>
