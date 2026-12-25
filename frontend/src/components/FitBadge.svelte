<script lang="ts">
  import { fitLabels } from '../lib/spec'
  import { tip } from '../lib/tip'
  import type { Fit } from '../lib/types'
  import Icon, { type IconName } from './Icon.svelte'

  /** Short is for tight rows: only a problem gets an icon, and the words are in the tip and for screen readers. */
  let { fit, short = false }: { fit: Fit | undefined; short?: boolean } = $props()

  const icons: Record<string, IconName> = { good: 'check', slow: 'hourglass', busy: 'warning', blocked: 'stop' }
</script>

{#if fit && fit.level in fitLabels}
  {const label = $derived(fitLabels[fit.level])}
  {#if short && fit.level === 'good'}<span class="visually-hidden">{label}</span>
  {:else}
    <span class="tt-fit {fit.level}" {@attach tip(short ? `${label}. ${fit.message}` : fit.message)}>
      <Icon name={icons[fit.level]} size={11} /><span class={{ 'visually-hidden': short }}>{label}</span>
    </span>
  {/if}
{/if}
