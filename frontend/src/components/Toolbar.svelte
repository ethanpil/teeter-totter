<script lang="ts">
  import { api } from '../lib/api'
  import { tagMark } from '../lib/markup'
  import { tip } from '../lib/tip'
  import type { Tag } from '../lib/types'
  import { editor } from '../state/editor.svelte'
  import { openText } from '../state/files'
  import { ui } from '../state/ui.svelte'
  import Icon from './Icon.svelte'
  import Menu from './Menu.svelte'

  let { tags }: { tags: Tag[] } = $props()

  const insert = (text: string) => editor.handle?.insert(text)
  const pauses = [
    { label: '0.3 s', length: '300ms' },
    { label: '0.5 s', length: '500ms' },
    { label: '1 s', length: '1s' },
    { label: '2 s', length: '2s' },
    { label: '5 s', length: '5s' },
  ].map((p) => ({ label: p.label, run: () => insert(`[pause ${p.length}]`) }))
</script>

<div class="tt-toolbar" role="toolbar" aria-label="Text tools">
  <button type="button" class="btn btn-quiet" onclick={() => openText(() => api.system.openText())}><Icon name="folder" size={14} />Open file</button>
  <Menu items={pauses} label="Insert pause"><Icon name="stopwatch" size={14} />Pause<Icon name="chevronDown" size={9} /></Menu>
  <button
    type="button"
    class="btn btn-quiet"
    onclick={() => ui.open({ kind: 'pronounce', word: editor.handle?.selected().trim() ?? '' })}><Icon name="speech" size={14} />Pronunciation</button
  >
</div>
{#if tags.length}
  <div class="tt-tags" role="toolbar" aria-label="Sound tags">
    {#each tags as t (t.id)}
      <span class="tt-tag">
        <button type="button" onclick={() => insert(tagMark(t.id))} {@attach tip(t.tip)}>{t.label}</button>
      </span>
    {/each}
  </div>
{/if}
