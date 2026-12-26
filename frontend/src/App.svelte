<script lang="ts">
  import { onMount, untrack } from 'svelte'
  import ComparePane from './components/ComparePane.svelte'
  import ControlsPane from './components/ControlsPane.svelte'
  import Editor from './components/Editor.svelte'
  import GenerateBar from './components/GenerateBar.svelte'
  import HistoryList from './components/HistoryList.svelte'
  import Icon from './components/Icon.svelte'
  import ModelList from './components/ModelList.svelte'
  import Player from './components/Player.svelte'
  import Splitter from './components/Splitter.svelte'
  import TextPanel from './components/TextPanel.svelte'
  import Toasts from './components/Toasts.svelte'
  import Toolbar from './components/Toolbar.svelte'
  import VoiceList from './components/VoiceList.svelte'
  import Dialogs from './dialogs/Dialogs.svelte'
  import { api, listen } from './lib/api'
  import { problem, type Problem } from './lib/errors'
  import { count } from './lib/format'
  import type { Update } from './lib/types'
  import { checker } from './state/checker.svelte'
  import { compare } from './state/compare.svelte'
  import { downloads } from './state/downloads.svelte'
  import { openDropped } from './state/files'
  import { history } from './state/history.svelte'
  import { jobs } from './state/jobs.svelte'
  import { player } from './state/player.svelte'
  import { presets } from './state/presets.svelte'
  import { recorder } from './state/recorder.svelte'
  import { sampler } from './state/sampler.svelte'
  import { theme } from './state/theme.svelte'
  import { ui } from './state/ui.svelte'
  import { voices } from './state/voices.svelte'
  import { workspace } from './state/workspace.svelte'

  const { layout } = $derived(ui)
  const model = $derived(workspace.model)
  /** Only sounds that were heard to work are offered. */
  const tags = $derived((model?.spec.tags ?? []).filter((t) => t.tested))

  let broken = $state.raw<Problem>()
  let update = $state.raw<Update>()
  let innerHeight = $state(800)
  let leftHeight = $state(600)

  const header = 40
  const minVoices = 230 // the filters and a few voices
  const maxBottom = $derived(innerHeight - header - 300)
  const maxPanel = $derived(innerHeight - header - Math.min(layout.bottomHeight, maxBottom) - 290)

  $effect(() => document.documentElement.setAttribute('data-bs-theme', theme.dark ? 'dark' : 'light'))
  $effect(() => player.setVolume(layout.volume))
  $effect(() => {
    if (workspace.ready) void api.synth.setVolume(layout.volume).catch((e) => console.error('Volume not set:', e))
  })
  $effect(() => {
    if (workspace.request) checker.update(workspace.request)
  })
  $effect(() => {
    if (player.playing || player.live) sampler.stop()
  })
  // The player keeps up when its clip is renamed, redone or deleted.
  $effect(() => {
    const { clips } = history
    untrack(() => {
      if (player.clip) player.load(clips.find((c) => c.id === player.clip!.id))
    })
  })
  $effect(() => {
    void workspace.session
    void workspace.draft
    void workspace.comparison
    void $state.snapshot(layout)
    if (workspace.ready) workspace.save()
  })

  onMount(() => {
    const stop = listen({
      job: (j) => (j.group ? compare.onUpdate(j) : jobs.onUpdate(j)),
      download: (d) => downloads.onUpdate(d),
      models: (id) => void workspace.refreshModel(id),
      moving: (p) => (workspace.moving = p),
      history: (id) => void history.refresh(id),
      // Without an id it is about a take: the recording that an earlier page left running was kept.
      voices: (id) => void (id ? voices.load().then(() => (workspace.dropLostVoice(), presets.load())) : recorder.findTakes()),
      recording: (u) => recorder.onUpdate(u),
      machine: (m) => {
        workspace.machine = m
        ui.toast('Computer hardware changed', { label: 'Check again', run: () => ui.open({ kind: 'settings', page: 'computer' }) }, 30_000)
      },
      dark: (dark) => (theme.systemDark = dark),
      filesDropped: (f) => void openDropped(f),
      level: (seconds, peak) => player.onLevel(seconds, peak),
    })
    const folder = setInterval(() => void history.load(), 60_000)
    void start()
    return () => {
      stop()
      clearInterval(folder)
    }
  })

  async function start() {
    broken = undefined
    try {
      await workspace.load()
    } catch (e) {
      broken = problem(e, "Couldn't start Teeter Totter")
      return
    }
    await Promise.all([history.load(), presets.load()])
    compare.adopt()
    player.load(history.clips[0])
    if (presets.damaged.length) ui.toast(`${count(presets.damaged.length, 'preset')} cannot be read.`, { label: 'Show', run: () => ui.open({ kind: 'presets' }) }, 15_000)
    if (!workspace.settings.firstRunDone) ui.open({ kind: 'welcome' })
    if (workspace.info?.rescued) ui.toast('Unfinished clip saved in History', undefined, 15_000)
    if (workspace.settings.checkUpdates) await checkUpdate()
  }

  function generate() {
    if (!workspace.blocker && !workspace.missing) void jobs.generate()
  }

  /** The text box has this shortcut itself and stops the event. */
  function onkeydown(e: KeyboardEvent) {
    if (e.key !== 'Enter' || !(e.ctrlKey || e.metaKey) || e.defaultPrevented || ui.dialog || ui.error) return
    e.preventDefault()
    if (compare.open) void compare.start()
    else generate()
  }

  /** Quiet on failure: being offline is not a problem worth a message. */
  async function checkUpdate() {
    try {
      const found = await api.system.checkUpdate()
      if (found.available) update = found
    } catch (e) {
      console.info('No update check:', e)
    }
  }
</script>

<svelte:window
  bind:innerHeight
  {onkeydown}
  onblur={() => workspace.flush()}
  onfocus={() => workspace.ready && void history.load()}
  onpagehide={() => workspace.flush()}
/>

{#if broken}
  <main class="tt-broken">
    <img src="/logo.svg" alt="" width="72" height="72" />
    <h1>{broken.message}</h1>
    {#if broken.details}
      <details>
        <summary>Details</summary>
        <pre class="selectable">{broken.details}</pre>
      </details>
    {/if}
    <button type="button" class="btn btn-primary" onclick={start}>Try again</button>
  </main>
{:else if workspace.ready}
  <div class={['tt-app', { comparing: compare.open }]} style:--bottom="{Math.min(layout.bottomHeight, maxBottom)}px" inert={ui.dialog !== null || ui.error !== null}>
    <header class="tt-header">
      <img src="/logo-small.svg" alt="" width="22" height="22" />
      <h1>Teeter Totter</h1>
      <span class="spacer"></span>
      {#if update}
        {const { version, url } = $derived(update)}
        <button type="button" class="btn btn-soft btn-sm" onclick={() => ui.try("Couldn't open the link", () => api.system.openLink(url))}>
          <Icon name="boxArrow" size={12} />Version {version} available
        </button>
      {/if}
      <button type="button" class="btn btn-quiet" aria-pressed={compare.open} onclick={() => (compare.open ? compare.close() : compare.show())}>
        <Icon name="columns" size={14} />Compare{#if compare.entries.length}<span class="tt-count">{compare.entries.length}</span>{/if}
      </button>
      <button type="button" class="btn btn-quiet" onclick={() => ui.open({ kind: 'settings' })}><Icon name="gear" size={14} />Settings</button>
    </header>

    <nav class="tt-side tt-left" aria-label="Models and voices" bind:clientHeight={leftHeight}>
      <div class="tt-models" style:max-height="min({layout.modelsHeight}px, 100% - {minVoices}px)">
        <h2>Models</h2>
        <ModelList />
      </div>
      <Splitter label="Height of the model list" value={layout.modelsHeight} min={90} max={leftHeight - minVoices} pane="above" onchange={(v) => (ui.layout.modelsHeight = v)} />
      {#if model}{#key model.spec.id}<VoiceList {model} />{/key}{/if}
    </nav>

    <main id="text-drop" class="tt-middle" data-file-drop-target>
      <Toolbar {tags} />
      <Editor
        value={workspace.draft.text}
        words={workspace.words}
        {tags}
        check={checker.result}
        checkedText={checker.text}
        onchange={(text) => workspace.edit({ text })}
        onsubmit={generate}
      />
      {#if layout.panelOpen}
        <Splitter label="Height of the text check" value={layout.panelHeight} min={70} max={maxPanel} pane="below" onchange={(v) => (ui.layout.panelHeight = v)} />
      {/if}
      <TextPanel height={Math.max(70, Math.min(layout.panelHeight, maxPanel))} />
      <GenerateBar />
    </main>

    {#if model}<ControlsPane {model} />{/if}

    <div class="tt-bottom">
      <Splitter label="Height of the player and history" value={layout.bottomHeight} min={128} max={maxBottom} pane="below" onchange={(v) => (ui.layout.bottomHeight = v)} />
      <Player />
      <HistoryList />
    </div>

    {#if compare.open}<ComparePane />{/if}
  </div>
{/if}
<Dialogs />
<Toasts />
