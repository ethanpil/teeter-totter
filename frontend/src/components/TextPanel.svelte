<script lang="ts">
  import { bytes, duration } from '../lib/format'
  import { checker } from '../state/checker.svelte'
  import { jobs } from '../state/jobs.svelte'
  import { ui, type PanelTab } from '../state/ui.svelte'
  import { workspace } from '../state/workspace.svelte'
  import DebugReport from './DebugReport.svelte'
  import Icon from './Icon.svelte'
  import IssueList from './IssueList.svelte'

  let { height }: { height: number } = $props()

  const id = $props.id()
  const result = $derived(checker.result)
  const problems = $derived(result?.issues.length ?? 0)
  const tabs = $derived<{ id: PanelTab; label: string; count?: number }[]>([
    { id: 'check', label: 'Text check', count: problems },
    { id: 'preview', label: 'Model input' },
    ...(workspace.settings.debugTab ? [{ id: 'debug' as const, label: 'Debug' }] : []),
  ])
  const chosen = $derived(tabs.some((t) => t.id === ui.layout.panelTab) ? ui.layout.panelTab : 'check')

  function choose(tab: PanelTab) {
    ui.layout.panelOpen = tab !== chosen || !ui.layout.panelOpen
    ui.layout.panelTab = tab
  }

  function onkeydown(e: KeyboardEvent) {
    const at = tabs.findIndex((t) => t.id === chosen)
    const to = { ArrowRight: at + 1, ArrowLeft: at - 1 }[e.key]
    if (to === undefined) return
    e.preventDefault()
    const next = tabs[(to + tabs.length) % tabs.length].id
    ui.layout.panelTab = next
    document.getElementById(`${id}-${next}`)?.focus()
  }

  const estimate = $derived.by(() => {
    if (!result || !workspace.draft.text.trim()) return ''
    const parts = [`About ${duration(result.audioSecs)} long`]
    if (result.spentSecs >= 0) parts.push(`about ${duration(result.spentSecs)} to generate`)
    parts.push(bytes(result.fileBytes))
    return parts.join(' · ')
  })
</script>

<section class="tt-panel" aria-label="Text check and model input">
  <div class="tt-tabs">
    <div role="tablist" aria-label="Text check and model input" tabindex="-1" {onkeydown}>
      {#each tabs as t (t.id)}
        {const selected = $derived(chosen === t.id)}
        <button
          type="button"
          role="tab"
          id="{id}-{t.id}"
          aria-selected={selected}
          aria-controls="{id}-panel"
          tabindex={selected ? 0 : -1}
          class={{ open: selected && ui.layout.panelOpen }}
          onclick={() => choose(t.id)}
        >
          {t.label}{#if t.count}<span class="number">{t.count}</span>{/if}
        </button>
      {/each}
    </div>
    <button
      type="button"
      class={['btn btn-quiet btn-icon fold', { open: ui.layout.panelOpen }]}
      aria-label={ui.layout.panelOpen ? 'Hide the panel' : 'Show the panel'}
      aria-expanded={ui.layout.panelOpen}
      aria-controls="{id}-panel"
      onclick={() => (ui.layout.panelOpen = !ui.layout.panelOpen)}><Icon name="chevronDown" size={12} /></button
    >
  </div>

  {#if ui.layout.panelOpen}
    <!-- A tab panel is focusable so that the keyboard can scroll it. -->
    <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
    <div
      class="content selectable"
      id="{id}-panel"
      role="tabpanel"
      tabindex="0"
      aria-labelledby="{id}-{chosen}"
      style:height="{height}px"
    >
      {#if chosen === 'check'}
        <IssueList {result} text={checker.text} error={checker.error} empty={!workspace.draft.text.trim()} />
      {:else if chosen === 'preview'}
        {#if result?.preview}<p class="tt-preview">{result.preview}</p>{/if}
      {:else}
        <DebugReport report={jobs.report} />
      {/if}
    </div>
  {/if}
  <p class="tt-estimate">
    {estimate}
    {#if result && !result.fits}
      <strong><Icon name="warning" size={12} />Needs {bytes(result.workBytes)} · {bytes(result.freeBytes)} free</strong>
    {/if}
  </p>
</section>
