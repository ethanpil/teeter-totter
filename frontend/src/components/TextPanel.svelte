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
    { id: 'preview', label: 'What the model receives' },
    { id: 'debug', label: 'Debug' },
  ])

  function choose(tab: PanelTab) {
    ui.layout.panelOpen = tab !== ui.layout.panelTab || !ui.layout.panelOpen
    ui.layout.panelTab = tab
  }

  function onkeydown(e: KeyboardEvent) {
    const at = tabs.findIndex((t) => t.id === ui.layout.panelTab)
    const to = { ArrowRight: at + 1, ArrowLeft: at - 1 }[e.key]
    if (to === undefined) return
    e.preventDefault()
    const next = tabs[(to + tabs.length) % tabs.length].id
    ui.layout.panelTab = next
    document.getElementById(`${id}-${next}`)?.focus()
  }

  const estimate = $derived.by(() => {
    if (!result || !workspace.draft.text.trim()) return 'Length, time and file size appear here when there is text.'
    const parts = [`${duration(result.audioSecs)} of speech`]
    if (result.spentSecs >= 0) parts.push(`about ${duration(result.spentSecs)} to make${result.measured ? '' : ' (estimate)'}`)
    const kept = result.workBytes - result.fileBytes
    parts.push(bytes(result.fileBytes) + (kept > 0 ? `, plus ${bytes(kept)} for its parts` : ''))
    return parts.join(' · ')
  })
</script>

<section class="tt-panel" aria-label="Text check and details">
  <div class="tt-tabs">
    <div role="tablist" aria-label="Text check and details" tabindex="-1" {onkeydown}>
      {#each tabs as t (t.id)}
        {const selected = $derived(ui.layout.panelTab === t.id)}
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
      aria-labelledby="{id}-{ui.layout.panelTab}"
      style:height="{height}px"
    >
      {#if ui.layout.panelTab === 'check'}
        <IssueList {result} text={checker.text} error={checker.error} empty={!workspace.draft.text.trim()} />
      {:else if ui.layout.panelTab === 'preview'}
        {#if result?.preview}<p class="tt-preview">{result.preview}</p>
        {:else}<p class="tt-empty">The exact text for the model appears here once there is something to say.</p>{/if}
      {:else}
        <DebugReport report={jobs.report} />
      {/if}
    </div>
  {/if}
  <p class="tt-estimate">
    {estimate}
    {#if result && !result.fits}
      <strong><Icon name="warning" size={12} />Needs {bytes(result.workBytes)}, only {bytes(result.freeBytes)} free</strong>
    {/if}
  </p>
</section>
