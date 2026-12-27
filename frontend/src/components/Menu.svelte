<script lang="ts" module>
  import type { IconName } from './Icon.svelte'

  export interface MenuItem {
    label: string
    hint?: string
    icon?: IconName
    danger?: boolean
    disabled?: boolean
    apart?: boolean // with a line above
    run: () => void
  }
</script>

<script lang="ts">
  import type { Snippet } from 'svelte'
  import { tip } from '../lib/tip'
  import Icon from './Icon.svelte'

  interface Props {
    items: MenuItem[]
    label: string // for screen readers
    tooltip?: string // "" when the button shows the label
    class?: string
    children: Snippet
  }
  let { items, label, tooltip = label, class: classes = 'btn btn-quiet', children }: Props = $props()

  let open = $state(false)
  let button: HTMLButtonElement
  let popup = $state<HTMLUListElement>()

  // Fixed, because the panes around it scroll and would cut it off.
  $effect(() => {
    if (!popup) return
    const a = button.getBoundingClientRect()
    const p = popup.getBoundingClientRect()
    const left = a.left + p.width > innerWidth - 8 ? a.right - p.width : a.left
    const top = a.bottom + 4 + p.height > innerHeight - 8 ? a.top - p.height - 4 : a.bottom + 4
    popup.style.left = `${Math.max(8, left)}px`
    popup.style.top = `${Math.max(8, top)}px`
    popup.querySelector<HTMLButtonElement>('button:enabled')?.focus()
  })

  function close(refocus: boolean) {
    open = false
    if (refocus) button.focus()
  }

  function onkeydown(e: KeyboardEvent) {
    const buttons = [...popup!.querySelectorAll<HTMLButtonElement>('button:enabled')]
    const at = buttons.indexOf(document.activeElement as HTMLButtonElement)
    const to = { ArrowDown: at + 1, ArrowUp: at - 1, Home: 0, End: buttons.length - 1 }[e.key]
    if (to !== undefined) buttons[(to + buttons.length) % buttons.length]?.focus()
    else if (e.key === 'Escape') close(true)
    else if (e.key === 'Tab') close(false)
    if (to !== undefined || e.key === 'Escape') {
      e.preventDefault()
      e.stopPropagation()
    }
  }

  function outside(e: Event) {
    const target = e.target as Node
    if (open && !popup?.contains(target) && !button.contains(target)) close(false)
  }
</script>

<svelte:window onpointerdowncapture={outside} onresize={() => (open = false)} onblur={() => (open = false)} />

<button
  bind:this={button}
  type="button"
  class={classes}
  aria-haspopup="menu"
  aria-expanded={open}
  aria-label={label}
  onclick={() => (open = !open)}
  {@attach tip(open ? '' : tooltip)}
>
  {@render children()}
</button>
{#if open}
  <ul bind:this={popup} class="tt-menu" role="menu" aria-label={label} {onkeydown}>
    {#each items as item, i (i)}
      <li role="none" class={{ apart: item.apart }}>
        <button
          type="button"
          role="menuitem"
          class={{ danger: item.danger }}
          disabled={item.disabled}
          onclick={() => {
            close(true)
            item.run()
          }}
        >
          {#if item.icon}<Icon name={item.icon} size={14} />{/if}
          <span>{item.label}</span>
          {#if item.hint}<small>{item.hint}</small>{/if}
        </button>
      </li>
    {/each}
  </ul>
{/if}
