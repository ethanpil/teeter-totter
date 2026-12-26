<script lang="ts">
  import { bytes } from '../lib/format'
  import { cloningDownload, languageName } from '../lib/spec'
  import type { ClonedVoice, Model } from '../lib/types'
  import { jobs } from '../state/jobs.svelte'
  import { ui } from '../state/ui.svelte'
  import { voices } from '../state/voices.svelte'
  import { workspace } from '../state/workspace.svelte'
  import CloneDetails, { hearRecording, hearVoice, isHeard, isSpeaking } from './CloneDetails.svelte'
  import Icon from './Icon.svelte'
  import Menu, { type MenuItem } from './Menu.svelte'

  let { model, shown }: { model: Model; shown: ClonedVoice[] } = $props()

  const extra = $derived(cloningDownload(model, workspace.selection!.choice))

  const actions = (v: ClonedVoice): MenuItem[] => [
    isSpeaking(v)
      ? { label: 'Stop preview', icon: 'square', run: () => hearVoice(v) }
      : { label: 'Preview', icon: 'speech', disabled: v.missing || jobs.previewBlocker !== '', run: () => hearVoice(v) },
    { label: 'Play recording', icon: 'headphones', disabled: v.missing, run: () => hearRecording(v) },
    { label: 'Rename', icon: 'pencil', run: () => ui.open({ kind: 'rename-voice', voice: v }) },
    { label: 'Delete', icon: 'trash', danger: true, run: () => ui.open({ kind: 'delete-voice', voice: v }) },
  ]
</script>

{#if shown.length || voices.problem}<h3 class="tt-group">My voices</h3>{/if}
{#if voices.problem}
  <div class="tt-empty">
    <span role="status">{voices.problem.message}</span>
    <button type="button" class="btn btn-link" onclick={() => voices.load()}>Try again</button>
  </div>
{/if}
{#each shown as v (v.id)}
  {const chosen = $derived(v.id === workspace.selection?.clone)}
  <div class={['tt-voice', { chosen }]}>
    <label class="tt-row">
      <input type="radio" name="voice" class="visually-hidden" checked={chosen} disabled={v.missing} onchange={() => workspace.chooseClone(v)} />
      <span class="line">
        <span class="name">{v.name}</span>
        <span class="note">{v.missing ? 'Recording missing' : languageName(model.spec, v.language)}</span>
        {#if extra > 0}<span class="size"><Icon name="download" size={11} />{bytes(extra)}</span>{/if}
      </span>
    </label>
    <Menu items={actions(v)} label="More for {v.name}" class="btn btn-quiet btn-icon"><Icon name="dots" size={14} /></Menu>
    {#if chosen || isHeard(v)}<CloneDetails voice={v} />{/if}
  </div>
{/each}
