<script lang="ts">
  import { api } from '../lib/api'
  import { count } from '../lib/format'
  import { tagMark } from '../lib/markup'
  import { tip } from '../lib/tip'
  import type { Tag } from '../lib/types'
  import { editor } from '../state/editor.svelte'
  import { openText } from '../state/files'
  import { ui } from '../state/ui.svelte'
  import { workspace } from '../state/workspace.svelte'
  import Icon from './Icon.svelte'
  import Menu from './Menu.svelte'

  let { tags }: { tags: Tag[] } = $props()

  const insert = (text: string) => editor.handle?.insert(text)
  const pauses = [
    { label: 'Short', length: '300ms' },
    { label: 'Half a second', length: '500ms' },
    { label: 'One second', length: '1s' },
    { label: 'Two seconds', length: '2s' },
    { label: 'Five seconds', length: '5s' },
  ].map((p) => ({ label: p.label, hint: `[pause ${p.length}]`, run: () => insert(`[pause ${p.length}]`) }))

  let sample: HTMLAudioElement | undefined
  function playSample(tag: Tag) {
    sample?.pause()
    sample = new Audio(`/samples/${tag.sample}`)
    void ui.try('The sample could not be played', () => sample!.play())
  }
</script>

<div class="tt-toolbar" role="toolbar" aria-label="Text tools">
  <button type="button" class="btn btn-quiet" onclick={() => openText(() => api.system.openText())}><Icon name="folder" size={14} />Open file</button>
  <Menu items={pauses} label="Insert a pause at the cursor"><Icon name="stopwatch" size={14} />Pause<Icon name="chevronDown" size={9} /></Menu>
  <button
    type="button"
    class="btn btn-quiet"
    onclick={() => ui.open({ kind: 'pronounce', word: editor.handle?.selected().trim() ?? '' })}
    {@attach tip('Teach a pronunciation. Select the word in the text first.')}><Icon name="speech" size={14} />Pronunciation</button
  >
  <span class="count">{count(workspace.draft.text.length, 'character')}</span>
</div>
{#if tags.length}
  <div class="tt-tags" role="toolbar" aria-label="Sounds you can insert">
    {#each tags as t (t.id)}
      <span class="tt-tag">
        <button type="button" onclick={() => insert(tagMark(t.id))} {@attach tip(t.tip)}>{t.label}</button>
        {#if t.sample}
          <button type="button" aria-label="Hear {t.label}" onclick={() => playSample(t)}><Icon name="volume" size={12} /></button>
        {/if}
      </span>
    {/each}
  </div>
{/if}
