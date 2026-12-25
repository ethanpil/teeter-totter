<script lang="ts">
  import { fixHint } from '../lib/issues'
  import { tip } from '../lib/tip'
  import type { Check, Issue } from '../lib/types'
  import { editor } from '../state/editor.svelte'
  import { ui } from '../state/ui.svelte'
  import Icon, { type IconName } from './Icon.svelte'

  interface Props {
    result: Check | undefined
    /** The text the result belongs to. */
    text: string
    error: string
    empty: boolean
  }
  let { result, text, error, empty }: Props = $props()

  const icons: Record<string, IconName> = { error: 'stop', warning: 'warning', info: 'info' }
  const rank: Record<string, number> = { error: 0, warning: 1, info: 2 }
  const issues = $derived([...(result?.issues ?? [])].sort((a, b) => (rank[a.severity] ?? 3) - (rank[b.severity] ?? 3) || a.start - b.start))
  const placed = (i: Issue) => i.end > i.start
</script>

{#if error}
  <p class="tt-empty">{error}</p>
{:else if empty}
  <p class="tt-empty">Your text is checked while you type.</p>
{:else if result && issues.length === 0}
  <p class="tt-empty good"><Icon name="checkCircle" size={14} />Nothing to fix. This text suits the model.</p>
{:else}
  <ul class="tt-issues">
    {#each issues as i, n (n)}
      <li class={i.severity}>
        <Icon name={icons[i.severity] ?? 'info'} size={13} />
        {#if placed(i)}
          <button type="button" class="message" onclick={() => editor.handle?.show(i.start, i.end)}>{i.message}</button>
        {:else}
          <span class="message">{i.message}</span>
        {/if}
        {#if i.count > 1}<small>{i.count} times</small>{/if}
        {#if i.fix}
          <button type="button" class="btn btn-sm btn-soft" onclick={() => editor.fix(i, text)} {@attach tip(fixHint(i))}>{i.fix}</button>
        {:else if i.kind === 'pronunciation' && placed(i)}
          <button type="button" class="btn btn-sm btn-soft" onclick={() => ui.open({ kind: 'pronounce', word: text.slice(i.start, i.end) })}
            >Teach a pronunciation</button
          >
        {/if}
      </li>
    {/each}
  </ul>
{/if}
