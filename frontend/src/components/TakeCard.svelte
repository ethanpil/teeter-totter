<script lang="ts">
  import { duration } from '../lib/format'
  import { thinned } from '../lib/peaks'
  import type { Take } from '../lib/types'
  import { sampler } from '../state/sampler.svelte'
  import Icon, { type IconName } from './Icon.svelte'
  import ListenButton from './ListenButton.svelte'

  interface Props {
    take: Take
    number: number
    chosen: boolean
    onchoose: () => void
    ondiscard: () => void
  }
  let { take, number, chosen, onchoose, ondiscard }: Props = $props()

  const bars = 90
  const icons: Record<string, IconName> = { error: 'stop', warning: 'warning', info: 'info' }
  const sound = $derived(`take ${take.id}`)
  const progress = $derived(sampler.playing === sound ? sampler.progress : 0)

  /** One bar for every peak, mirrored around the middle of a box 100 units high. */
  const shape = $derived(
    thinned(take.peaks, bars).map((p, i) => {
      const h = Math.max(4, Math.min(1, p) * 100)
      return `M${i} ${((100 - h) / 2).toFixed(1)}h.65v${h.toFixed(1)}h-.65z`
    }).join(''),
  ) // prettier-ignore
</script>

<div class={['tt-take', { chosen, useless: !take.usable }]}>
  <label>
    <input type="radio" class="form-check-input" name="take" checked={chosen} disabled={!take.usable} onchange={onchoose} />
    <strong>Recording {number}</strong>
    <span class="length">{duration(take.seconds)}</span>
  </label>
  {#if take.source}<p class="source">{take.source}</p>{/if}
  <svg viewBox="0 0 {bars} 100" preserveAspectRatio="none" aria-hidden="true">
    <path d={shape} fill="var(--tt-wave)" />
    <path d={shape} fill="var(--tt-accent)" style:clip-path="inset(0 {100 * (1 - progress)}% 0 0)" />
  </svg>
  <div class="buttons">
    <ListenButton name={sound} label="Play" onclick={() => sampler.recording(sound, take.url)} />
    <button type="button" class="btn btn-quiet btn-sm" onclick={ondiscard}><Icon name="trash" size={12} />Delete</button>
  </div>
  <ul class="findings">
    {#each take.findings as f (f.message)}
      <li class={f.severity}><Icon name={icons[f.severity] ?? 'info'} size={12} /><span>{f.message}</span></li>
    {:else}
      <li class="fine"><Icon name="check" size={12} /><span>No issues found</span></li>
    {/each}
  </ul>
</div>
