<script lang="ts">
  import { onMount, tick } from 'svelte'
  import { comparisons, maxChoices } from '../lib/compare'
  import { clipLength, clock, count, duration, when } from '../lib/format'
  import { tip } from '../lib/tip'
  import { compare } from '../state/compare.svelte'
  import { history } from '../state/history.svelte'
  import { jobs } from '../state/jobs.svelte'
  import { player } from '../state/player.svelte'
  import { presets } from '../state/presets.svelte'
  import { ui } from '../state/ui.svelte'
  import { voices } from '../state/voices.svelte'
  import { workspace } from '../state/workspace.svelte'
  import CompareCard from './CompareCard.svelte'
  import Icon from './Icon.svelte'
  import Menu, { type MenuItem } from './Menu.svelte'

  const id = $props.id()
  const maxEarlier = 15
  let back: HTMLButtonElement

  const { entries, audible } = $derived(compare)
  const playing = $derived(compare.current > 0 && player.playing)

  const earlier = $derived<MenuItem[]>(
    comparisons(history.clips)
      .slice(0, maxEarlier)
      .map((c) => ({
        label: shortened(c.clips[0].request.text),
        hint: `${when(Math.max(...c.clips.map((x) => x.created)))}, ${count(c.clips.length, 'clip')}`,
        icon: c.group === workspace.comparison.group ? 'check' : 'columns',
        run: () => compare.reopen(c),
      })),
  )
  const fromPresets = $derived<MenuItem[]>(presets.list.map((p) => ({ label: p.name, hint: p.modelName, icon: 'bookmark', run: () => compare.add(p.setup, p) })))

  const makeLabel = $derived.by(() => {
    const n = compare.pending.length
    if (!n && compare.able.length) return 'Make all again'
    return n && n < entries.length ? `Make ${count(n, 'clip')}` : 'Make the clips'
  })
  const status = $derived.by(() => {
    if (jobs.cancelling) return 'Stopping'
    if (!compare.busy) return ''
    return compare.remaining === undefined ? compare.progress : `${compare.progress}, about ${duration(compare.remaining)} left`
  })

  function shortened(text: string): string {
    const line = text.replace(/\s+/g, ' ').trim()
    return line.length > 40 ? `${line.slice(0, 38).trim()}…` : line
  }

  $effect(() => {
    void entries
    void workspace.draft.text
    void workspace.settings
    void workspace.models
    void voices.list
    compare.look()
  })
  $effect(() => compare.inspect())
  $effect(() => player.setGain(compare.gain))

  onMount(() => {
    const before = document.activeElement as HTMLElement | null
    back.focus()
    player.onEnd = compare.next
    return () => {
      player.onEnd = () => {}
      player.setGain(1)
      compare.inTurn = false
      void tick().then(() => before?.focus()) // when it is visible again
    }
  })

  function onkeydown(e: KeyboardEvent) {
    if (e.defaultPrevented || ui.dialog || ui.error || e.ctrlKey || e.metaKey || e.altKey) return
    const on = e.target as HTMLElement
    const typing = on.matches('textarea, input:not([type="checkbox"], [type="range"])')
    if (e.key === 'Escape') compare.close()
    else if (typing) return
    else if (/^[1-9]$/.test(e.key) && Number(e.key) <= maxChoices) compare.listen(Number(e.key))
    else if (e.key === ' ' && !on.closest('button, input, [role="slider"], [role="menu"]')) compare.toggle()
    else return
    e.preventDefault()
  }
</script>

<svelte:window {onkeydown} />

<main class="tt-compare" aria-labelledby="{id}-title">
  <div class="bar">
    <button bind:this={back} type="button" class="btn btn-quiet" onclick={() => compare.close()}><Icon name="arrowLeft" size={14} />Back</button>
    <h2 id="{id}-title">Compare</h2>
    {#if earlier.length}
      <Menu items={earlier} label="Earlier comparisons from the history">Earlier<Icon name="chevronDown" size={9} /></Menu>
    {/if}
    {#if entries.length}
      <button type="button" class="btn btn-quiet" disabled={compare.busy} onclick={() => compare.clear()}>Empty the list</button>
    {/if}
    <span class="status" role="status">{status}</span>
    {#if compare.busy}
      <div class="progress" role="progressbar" aria-label="Progress of all clips" aria-valuemin="0" aria-valuemax="100" aria-valuenow={Math.round(compare.percent)}>
        <div class="progress-bar" style:width="{compare.percent}%"></div>
      </div>
      <button type="button" class="btn btn-outline-secondary main" disabled={!jobs.current || jobs.cancelling} onclick={() => jobs.cancel()}>
        {jobs.cancelling ? 'Stopping' : 'Stop'}
      </button>
    {:else}
      <!-- aria-disabled keeps the button reachable, so that the tip can say why it does nothing. -->
      <button
        type="button"
        class={['btn btn-primary main', { disabled: compare.blocker }]}
        aria-disabled={compare.blocker !== ''}
        onclick={() => compare.start()}
        {@attach tip(compare.blocker || 'One after another, with only one model in memory')}>{makeLabel}</button
      >
    {/if}
  </div>

  <label class="text">
    <span>All choices read this text, which is also the one on the main screen.</span>
    <textarea
      class="form-control"
      rows="2"
      placeholder="Type or paste a sentence or two"
      disabled={compare.busy}
      value={workspace.draft.text}
      oninput={(e) => workspace.edit({ text: e.currentTarget.value })}
    ></textarea>
  </label>

  <ul class="cards">
    {#each entries as e (e.place)}<CompareCard entry={e} />{/each}
    {#if entries.length < maxChoices}
      <li class="tt-choice add">
        <h3>{entries.length ? 'Add another choice' : 'Add your first choice'}</h3>
        <button type="button" class="btn btn-soft" onclick={() => compare.addPresent()}><Icon name="plus" size={12} />From the main screen</button>
        <p class="tt-hint">{workspace.speaker}, {workspace.model?.spec.name}</p>
        {#if fromPresets.length}
          <Menu items={fromPresets} label="Add a preset" class="btn btn-soft"><Icon name="bookmark" size={12} />From a preset<Icon name="chevronDown" size={9} /></Menu>
        {/if}
        <p class="tt-hint">You can also add a clip from the menu beside it in the history.</p>
      </li>
    {/if}
  </ul>

  <div class="listen">
    <button type="button" class="tt-play" aria-label={playing ? 'Pause' : 'Play'} aria-disabled={!audible.length} onclick={() => compare.toggle()}>
      <Icon name={playing ? 'pause' : 'play'} size={20} />
    </button>
    <button type="button" class="btn btn-soft" disabled={audible.length < 2} onclick={() => compare.playInTurn()}>Play one after another</button>
    <span class="time">
      {#if compare.current}{clock(player.position)} / {clipLength(player.duration)}, choice {compare.current}{/if}
    </span>
    <span class="tt-hint keys">{audible.length > 1 ? 'Keys 1 to 4 switch at the same place in the text.' : ''}</span>
    <div class="form-check form-switch" {@attach tip('Models differ in loudness, and louder seems better. This turns the louder ones down while you listen. The files stay as they are.')}>
      <input id="{id}-match" class="form-check-input" type="checkbox" role="switch" bind:checked={ui.layout.matchLoudness} />
      <label for="{id}-match">Same loudness</label>
    </div>
    <Icon name="volume" />
    <input type="range" class="form-range" min="0" max="1" step="0.05" aria-label="Volume" style:--at="{100 * ui.layout.volume}%" bind:value={ui.layout.volume} />
  </div>
  {#if ui.layout.matchLoudness && audible.some((c) => compare.unmeasured.includes(c.url))}
    <p class="tt-hint warn unmeasured">The loudness of a clip could not be measured, so it plays as it is.</p>
  {/if}
</main>
