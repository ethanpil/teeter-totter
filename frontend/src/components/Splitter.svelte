<script lang="ts">
  interface Props {
    label: string
    value: number // height in pixels of the pane it sizes
    min: number
    max: number
    /** Which side of the bar the sized pane is on. */
    pane: 'above' | 'below'
    onchange: (value: number) => void
  }
  let { label, value, min, max, pane, onchange }: Props = $props()

  const step = 24
  const direction = $derived(pane === 'above' ? 1 : -1)
  const set = (v: number) => onchange(Math.round(Math.min(Math.max(min, max), Math.max(min, v))))

  function onpointerdown(e: PointerEvent) {
    const bar = e.currentTarget as HTMLElement
    const from = e.clientY
    const start = Math.min(value, max)
    const move = (m: PointerEvent) => set(start + (m.clientY - from) * direction)
    const stop = () => {
      bar.removeEventListener('pointermove', move)
      bar.removeEventListener('lostpointercapture', stop)
    }
    bar.setPointerCapture(e.pointerId)
    bar.addEventListener('pointermove', move)
    bar.addEventListener('lostpointercapture', stop)
  }

  function onkeydown(e: KeyboardEvent) {
    const change = { ArrowUp: -step, ArrowDown: step }[e.key]
    if (change === undefined) return
    e.preventDefault()
    set(Math.min(value, max) + change * direction)
  }
</script>

<!-- A focusable separator is the ARIA pattern for a splitter. -->
<!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_noninteractive_element_interactions -->
<div
  class="tt-splitter"
  role="separator"
  tabindex="0"
  aria-orientation="horizontal"
  aria-label={label}
  aria-valuenow={Math.min(value, max)}
  aria-valuemin={min}
  aria-valuemax={max}
  {onpointerdown}
  {onkeydown}
></div>
