<script lang="ts">
  import { paragraphs } from '../lib/terms'
  import type { Licence } from '../lib/types'

  let { licence }: { licence: Licence } = $props()
</script>

<section class="tt-terms">
  <h3>In short</h3>
  {#if licence.summary.length}
    <ul>{#each licence.summary as point (point)}<li>{point}</li>{/each}</ul>
  {:else}
    <p>The makers of this model set rules for its use. They apply to you and to everyone you pass the model on to.</p>
  {/if}
  <p><small>Only the full terms below count. This short version is there to help you read them.</small></p>
  <h3>The full terms</h3>
  <!-- Focusable so that the keyboard can scroll the dialog. -->
  <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
  <div class="full selectable" tabindex="0" role="region" aria-label="Terms of {licence.name}">
    {#each paragraphs(licence.terms ?? '') as p, i (i)}
      {#if p.kind === 'heading'}<h4>{p.text}</h4>{:else}<p class={p.kind}>{p.text}</p>{/if}
    {/each}
  </div>
</section>
