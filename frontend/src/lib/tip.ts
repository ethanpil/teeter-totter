import type { Attachment } from 'svelte/attachments'

const showDelay = 450
let bubble: HTMLDivElement | undefined
let owner: Element | undefined

function hide() {
  bubble?.remove()
  owner?.removeAttribute('aria-describedby')
  bubble = owner = undefined
}

function show(anchor: Element, text: string) {
  hide()
  owner = anchor
  bubble = document.createElement('div')
  bubble.id = 'tt-tip'
  bubble.className = 'tt-tip'
  bubble.setAttribute('role', 'tooltip')
  bubble.textContent = text
  document.body.append(bubble)
  anchor.setAttribute('aria-describedby', bubble.id)

  const a = anchor.getBoundingClientRect()
  const b = bubble.getBoundingClientRect()
  const left = Math.max(8, Math.min(innerWidth - b.width - 8, a.left + a.width / 2 - b.width / 2))
  const below = a.bottom + 6 + b.height < innerHeight
  bubble.style.left = `${left}px`
  bubble.style.top = `${below ? a.bottom + 6 : a.top - b.height - 6}px`
}

/** A short explanation on hover and on keyboard focus: {@attach tip('...')} */
export function tip(text: string): Attachment {
  return (el) => {
    if (!text) return
    let timer: ReturnType<typeof setTimeout> | undefined
    const later = () => {
      clearTimeout(timer)
      timer = setTimeout(() => show(el, text), showDelay)
    }
    const stop = () => {
      clearTimeout(timer)
      if (owner === el) hide()
    }
    // Only the keyboard shows a tip on focus; a click already did its work. Safari 15.0 to 15.3 cannot tell.
    const focus = (e: Event) => (!CSS.supports('selector(:focus-visible)') || (e.target as Element).matches(':focus-visible')) && later()
    const escape = (e: Event) => (e as KeyboardEvent).key === 'Escape' && stop()
    el.addEventListener('pointerenter', later)
    el.addEventListener('pointerleave', stop)
    el.addEventListener('pointerdown', stop)
    el.addEventListener('focusin', focus)
    el.addEventListener('focusout', stop)
    el.addEventListener('keydown', escape)
    return () => {
      stop()
      el.removeEventListener('pointerenter', later)
      el.removeEventListener('pointerleave', stop)
      el.removeEventListener('pointerdown', stop)
      el.removeEventListener('focusin', focus)
      el.removeEventListener('focusout', stop)
      el.removeEventListener('keydown', escape)
    }
  }
}
