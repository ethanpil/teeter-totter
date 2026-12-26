<script lang="ts" module>
  /** What had the focus before any dialog was open. One dialog can take the place of another. */
  let opener: HTMLElement | null = null
</script>

<script lang="ts">
  import { onMount, type Snippet } from 'svelte'
  import Icon from './Icon.svelte'

  interface Props {
    title: string
    onclose: () => void
    size?: 'small' | 'medium' | 'large'
    alert?: boolean
    children?: Snippet
    footer?: Snippet
  }
  let { title, onclose, size = 'medium', alert = false, children, footer }: Props = $props()

  const id = $props.id()
  let box: HTMLDivElement

  const focusable = 'button:enabled, input:enabled, select:enabled, textarea:enabled, a[href], [tabindex="0"]'

  // Not <dialog>: Safari 15.0 to 15.3, which macOS 12 can still have, lacks it.
  const before = document.activeElement as HTMLElement | null
  if (!document.querySelector('.tt-dialog')) opener = before
  onMount(() => {
    // What is inside may have taken the focus already.
    if (!box.contains(document.activeElement)) (box.querySelector<HTMLElement>('[data-autofocus]') ?? box).focus()
    return () => (before?.isConnected ? before : opener)?.focus()
  })

  /** An error can stand on top of another dialog. */
  const isTop = () => [...document.querySelectorAll('.tt-dialog')].pop() === box

  // Listens on the window, because focus is lost when a button that was pressed gets disabled.
  function onkeydown(e: KeyboardEvent) {
    if (e.defaultPrevented || !isTop()) return
    if (e.key === 'Escape') {
      e.preventDefault() // so that the dialog below does not close too
      onclose()
      return
    }
    if (e.key !== 'Tab') return
    const all = [...box.querySelectorAll<HTMLElement>(focusable)].filter((el) => el.offsetParent !== null)
    const edge = e.shiftKey ? all[0] : all[all.length - 1]
    if (document.activeElement === edge || document.activeElement === box || !box.contains(document.activeElement)) {
      e.preventDefault()
      ;(e.shiftKey ? all[all.length - 1] : all[0])?.focus()
    }
  }
</script>

<svelte:window {onkeydown} />

<div class="tt-backdrop">
  <div
    bind:this={box}
    class="tt-dialog {size}"
    role={alert ? 'alertdialog' : 'dialog'}
    aria-modal="true"
    aria-labelledby="{id}-title"
    aria-describedby={alert && children ? `${id}-body` : undefined}
    tabindex="-1"
  >
    <header>
      <h2 id="{id}-title">{title}</h2>
      <button type="button" class="btn btn-quiet btn-icon" aria-label="Close" onclick={onclose}><Icon name="close" size={14} /></button>
    </header>
    {#if children}<div class="body" id="{id}-body">{@render children()}</div>{/if}
    {#if footer}<footer>{@render footer()}</footer>{/if}
  </div>
</div>
