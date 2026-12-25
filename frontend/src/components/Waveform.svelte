<script lang="ts">
  import { clock } from '../lib/format'
  import type { Section } from '../lib/types'

  interface Props {
    peaks: number[]
    sections: Section[]
    position: number
    duration: number
    current: number // index of the section being heard
    disabled: boolean
    onseek: (seconds: number) => void
    ontoggle: () => void
  }
  let { peaks, sections, position, duration, current, disabled, onseek, ontoggle }: Props = $props()

  const id = $props.id()
  const height = 40
  let width = $state(600)
  const done = $derived(duration > 0 ? Math.min(1, position / duration) : 0)

  /** One bar for every 3 pixels, mirrored around the middle. */
  const shape = $derived.by(() => {
    const bars = Math.max(1, Math.floor(width / 3))
    let path = ''
    for (let i = 0; i < bars && peaks.length; i++) {
      const from = Math.floor((i * peaks.length) / bars)
      const to = Math.max(from + 1, Math.floor(((i + 1) * peaks.length) / bars))
      const h = Math.max(1.5, Math.max(...peaks.slice(from, to)) * (height - 6))
      path += `M${i * 3} ${((height - h) / 2).toFixed(1)}h2v${h.toFixed(1)}h-2z`
    }
    return path || `M0 ${height / 2 - 2}h${width}v4h-${width}z`
  })

  function seekTo(e: PointerEvent) {
    const box = (e.currentTarget as HTMLElement).getBoundingClientRect()
    onseek(((e.clientX - box.left) / box.width) * duration)
  }

  function onpointerdown(e: PointerEvent) {
    if (disabled || e.button !== 0) return
    ;(e.currentTarget as HTMLElement).setPointerCapture(e.pointerId)
    seekTo(e)
  }

  function onkeydown(e: KeyboardEvent) {
    if (disabled) return
    const to = {
      ArrowLeft: position - 2,
      ArrowDown: position - 2,
      ArrowRight: position + 2,
      ArrowUp: position + 2,
      PageUp: sections[current + 1]?.start ?? duration,
      PageDown: sections[Math.max(0, current - 1)]?.start ?? 0,
      Home: 0,
      End: duration,
    }[e.key]
    if (to !== undefined) onseek(to)
    else if (e.key === ' ') ontoggle()
    else return
    e.preventDefault()
  }
</script>

<div
  class={['tt-wave', { disabled }]}
  role="slider"
  tabindex={disabled ? -1 : 0}
  aria-label="Position in the clip"
  aria-disabled={disabled}
  aria-valuemin={0}
  aria-valuemax={Math.round(duration)}
  aria-valuenow={Math.round(position)}
  aria-valuetext="{clock(position)} of {clock(duration)}"
  bind:clientWidth={width}
  {onpointerdown}
  onpointermove={(e) => e.currentTarget.hasPointerCapture(e.pointerId) && seekTo(e)}
  {onkeydown}
>
  <svg viewBox="0 0 {width} {height}" preserveAspectRatio="none" aria-hidden="true">
    <defs>
      <linearGradient id="{id}-warm" x1="0" x2="1">
        <stop offset="0" stop-color="var(--tt-wave-from)" />
        <stop offset="1" stop-color="var(--tt-wave-to)" />
      </linearGradient>
      <clipPath id="{id}-done"><rect width={width * done} {height} /></clipPath>
    </defs>
    <path d={shape} fill="var(--tt-wave)" />
    <path d={shape} fill="url(#{id}-warm)" clip-path="url(#{id}-done)" />
  </svg>
  {#if duration > 0 && !disabled}
    {#each sections.slice(1) as s (s.start)}<i style:left="{(100 * s.start) / duration}%"></i>{/each}
    <b style:left="{100 * done}%"></b>
  {/if}
</div>
