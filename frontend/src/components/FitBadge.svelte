<script lang="ts">
  import { fitLabels } from '../lib/spec'
  import { tip } from '../lib/tip'
  import type { Fit } from '../lib/types'
  import Icon, { type IconName } from './Icon.svelte'

  let { fit }: { fit: Fit | undefined } = $props()

  const icons: Record<string, IconName> = { good: 'check', slow: 'hourglass', busy: 'warning', blocked: 'stop' }
</script>

{#if fit && fit.level in fitLabels}
  <span class="tt-fit {fit.level}" {@attach tip(fit.message)}>
    <Icon name={icons[fit.level]} size={11} />{fitLabels[fit.level]}
  </span>
{/if}
