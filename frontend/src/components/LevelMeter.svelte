<script lang="ts">
  let { level, loud }: { level: number; loud: boolean } = $props()

  // Speech is quiet on a straight scale; this shows it from -50 to 0 dB.
  const shown = $derived(level > 0 ? Math.min(1, Math.max(0, 1 + (20 * Math.log10(level)) / 50)) : 0)
</script>

<div
  class={['tt-meter', { loud }]}
  role="meter"
  aria-label="Loudness"
  aria-valuemin="0"
  aria-valuemax="100"
  aria-valuenow={Math.round(100 * shown)}
>
  <div style:clip-path="inset(0 {(100 * (1 - shown)).toFixed(1)}% 0 0)"></div>
</div>
