<script lang="ts">
  import { comparisons } from '../lib/compare'
  import { bytes, clipLength, clipTitle, incompleteParts, when } from '../lib/format'
  import { tip } from '../lib/tip'
  import type { Clip } from '../lib/types'
  import { api } from '../lib/api'
  import { compare } from '../state/compare.svelte'
  import { history } from '../state/history.svelte'
  import { jobs } from '../state/jobs.svelte'
  import { player } from '../state/player.svelte'
  import { ui } from '../state/ui.svelte'
  import { workspace } from '../state/workspace.svelte'
  import Icon from './Icon.svelte'
  import Menu, { type MenuItem } from './Menu.svelte'

  const page = 100
  let limit = $state(page)
  let trying = $state(false)
  let list = $state<HTMLElement>()
  let newest = 0

  // A new clip is on top, where it would not be seen while an older one is looked at.
  $effect(() => {
    const created = history.clips[0]?.created ?? 0
    if (created > newest) list?.scrollTo({ top: 0 })
    newest = created
  })

  const spaceTips = {
    fine: '',
    low: 'Delete clips or change the History folder',
    critical: 'New clips may not fit',
  }

  const actions = (c: Clip): MenuItem[] => [
    { label: 'Save a copy', icon: 'save', disabled: c.missing, run: () => history.saveCopy(c) },
    { label: 'Show in folder', icon: 'folder', disabled: c.missing, run: () => history.showInFolder(c) },
    { label: 'Rename', icon: 'pencil', disabled: c.missing, run: () => ui.open({ kind: 'rename', clip: c }) },
    { label: 'Add to Compare', icon: 'plus', run: () => compare.add(c.request, c, c.request.text) },
    ...(c.group ? [{ label: 'Show the comparison', icon: 'columns' as const, run: () => compare.reopen(comparisons(history.clips).find((x) => x.group === c.group)!) }] : []),
    ...(workspace.settings.debugTab ? [{ label: 'Show debug report', icon: 'info' as const, run: () => explain(c) }] : []),
    { label: c.missing ? 'Remove' : 'Delete', icon: 'trash', danger: true, run: () => ui.open({ kind: 'delete', clip: c }) },
  ]

  function explain(c: Clip) {
    void jobs.explain(c)
    ui.layout.panelTab = 'debug'
    ui.layout.panelOpen = true
  }

  async function tryAgain() {
    trying = true
    await history.load()
    trying = false
  }

  function play(c: Clip) {
    if (c.id === jobs.changing) return
    if (c.id === player.clip?.id && !player.live) player.toggle()
    else void player.play(c)
  }
</script>

<section class="tt-history" aria-label="History">
  <header>
    <h2>History {#if history.info?.clips}<small>{history.info.clips}</small>{/if}</h2>
    <label class="tt-search">
      <Icon name="search" size={12} />
      <span class="visually-hidden">Search clips</span>
      <input type="search" class="form-control form-control-sm" placeholder="Search" bind:value={history.search} />
    </label>
    <button
      type="button"
      class="btn btn-quiet btn-icon"
      aria-label="Open History folder"
      onclick={() => ui.try("Couldn't open the folder", () => api.history.openFolder())}
      {@attach tip('Open History folder')}><Icon name="folder" size={14} /></button
    >
    {#if history.info}
      <span class="space {history.space}" {@attach tip(spaceTips[history.space])}>
        {#if history.space !== 'fine'}<Icon name="warning" size={12} />{/if}{bytes(history.info.freeBytes)} free
      </span>
    {/if}
  </header>
  {#if history.problem}
    <div class="away">
      <p role="status">{history.problem.message}</p>
      <button type="button" class="btn btn-sm btn-soft" onclick={tryAgain}>{trying ? 'Trying…' : 'Try again'}</button>
      <button type="button" class="btn btn-sm btn-soft" onclick={() => history.chooseFolder()}>Change folder</button>
    </div>
  {:else}
    <ul bind:this={list}>
      {#each history.found.slice(0, limit) as c (c.id)}
        {const current = $derived(c.id === player.clip?.id)}
        {const playing = $derived(current && player.playing)}
        {const changing = $derived(c.id === jobs.changing)}
        {const title = $derived(clipTitle(c))}
        <li class={{ current, missing: c.missing }} aria-current={current || undefined}>
          <button
            type="button"
            class="btn btn-quiet btn-icon"
            disabled={c.missing}
            aria-disabled={changing}
            aria-label="{playing ? 'Pause' : 'Play'} {c.name}"
            onclick={() => play(c)}
            {@attach tip(changing ? 'Regenerating a part…' : '')}><Icon name={playing ? 'pause' : 'play'} size={16} /></button
          >
          <div class="what">
            <strong {@attach tip(c.name)}><span>{title.start}</span>{title.end}</strong>
            <span>
              {(c.missing ? ['File not found'] : [c.modelName, c.voiceName, c.group && 'Compared', c.partial && 'Stopped early', incompleteParts(c.sections) && 'Words may be missing'])
                .filter(Boolean)
                .join(' · ')}
            </span>
          </div>
          <span class="when">{when(c.created)}</span>
          <span class="length">{clipLength(c.seconds)}</span>
          <button
            type="button"
            class="btn btn-quiet btn-icon"
            aria-label="Reuse the text and settings of {c.name}"
            onclick={() => workspace.reuse(c)}
            {@attach tip('Reuse text and settings')}><Icon name="sliders" size={14} /></button
          >
          <Menu items={actions(c)} label="More for {c.name}" class="btn btn-quiet btn-icon"><Icon name="dots" size={14} /></Menu>
        </li>
      {:else}
        <li class="tt-empty">{history.clips.length ? 'No matches' : 'No clips yet'}</li>
      {/each}
      {#if history.found.length > limit}
        <li class="more"><button type="button" class="btn btn-sm btn-soft" onclick={() => (limit += page)}>Show more</button></li>
      {/if}
    </ul>
  {/if}
</section>
