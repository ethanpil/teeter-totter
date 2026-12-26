<script lang="ts">
  import { paragraphs } from '../lib/terms'
  import type { Licence } from '../lib/types'

  let { licence }: { licence: Licence } = $props()
</script>

<section class="tt-terms">
  <h3>Summary</h3>
  {#if licence.summary.length}
    <ul>{#each licence.summary as point (point)}<li>{point}</li>{/each}</ul>
  {:else}
    <p>These terms apply to you and anyone you share the model with.</p>
  {/if}
  <p><small>Only the full terms are binding</small></p>
  <h3>Full terms</h3>
  <!-- Focusable so that the keyboard can scroll the dialog. -->
  <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
  <div class="full selectable" tabindex="0" role="region" aria-label="Terms of {licence.name}">
    {#each paragraphs(licence.terms ?? '') as p, i (i)}
      {#if p.kind === 'heading'}<h4>{p.text}</h4>{:else}<p class={p.kind}>{p.text}</p>{/if}
    {/each}
  </div>
</section>
