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
        hint: `${when(Math.max(...c.clips.map((x) => x.created)))} · ${count(c.clips.length, 'clip')}`,
        icon: c.group === workspace.comparison.group ? 'check' : 'columns',
        run: () => compare.reopen(c),
      })),
  )
  const fromPresets = $derived<MenuItem[]>(presets.list.map((p) => ({ label: p.name, hint: p.modelName, icon: 'bookmark', run: () => compare.add(p.setup, p) })))

  const makeLabel = $derived.by(() => {
    const n = compare.pending.length
    if (!n && compare.able.length) return 'Regenerate all'
    return n && n < entries.length ? `Generate ${count(n, 'clip')}` : 'Generate all'
  })
  const status = $derived.by(() => {
    if (!compare.busy || jobs.cancelling) return ''
    return compare.remaining === undefined ? compare.progress : `${compare.progress} · About ${duration(compare.remaining)} left`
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
      <Menu items={earlier} label="Earlier comparisons">Earlier<Icon name="chevronDown" size={9} /></Menu>
    {/if}
    {#if entries.length}
      <button type="button" class="btn btn-quiet" disabled={compare.busy} onclick={() => compare.clear()}>Remove all</button>
    {/if}
    <span class="status" role="status">{status}</span>
    {#if compare.busy}
      <div class="progress" role="progressbar" aria-label="Progress of all clips" aria-valuemin="0" aria-valuemax="100" aria-valuenow={Math.round(compare.percent)}>
        <div class="progress-bar" style:width="{compare.percent}%"></div>
      </div>
      <button type="button" class="btn btn-outline-secondary main" disabled={!jobs.current || jobs.cancelling} onclick={() => jobs.cancel()}>
        {jobs.cancelling ? 'Stopping…' : 'Stop'}
      </button>
    {:else}
      <!-- aria-disabled keeps the button reachable, so that the tip can say why it does nothing. -->
      <button
        type="button"
        class={['btn btn-primary main', { disabled: compare.blocker }]}
        aria-disabled={compare.blocker !== ''}
        onclick={() => compare.start()}
        {@attach tip(compare.blocker)}>{makeLabel}</button
      >
    {/if}
  </div>

  <textarea
    class="form-control"
    rows="2"
    placeholder="Type or paste text"
    aria-label="Text"
    disabled={compare.busy}
    value={workspace.draft.text}
    oninput={(e) => workspace.edit({ text: e.currentTarget.value })}
  ></textarea>

  <ul class="cards">
    {#each entries as e (e.place)}<CompareCard entry={e} />{/each}
    {#if entries.length < maxChoices}
      <li class="tt-choice add">
        <button type="button" class="btn btn-soft" onclick={() => compare.addPresent()}><Icon name="plus" size={12} />Add current voice</button>
        <p class="tt-hint">{workspace.speaker} · {workspace.model?.spec.name}</p>
        {#if fromPresets.length}
          <Menu items={fromPresets} label="Add preset" tooltip="" class="btn btn-soft"><Icon name="bookmark" size={12} />Add preset<Icon name="chevronDown" size={9} /></Menu>
        {/if}
      </li>
    {/if}
  </ul>

  <div class="listen">
    <button type="button" class="tt-play" aria-label={playing ? 'Pause' : 'Play'} aria-disabled={!audible.length} onclick={() => compare.toggle()}>
      <Icon name={playing ? 'pause' : 'play'} size={20} />
    </button>
    <button type="button" class="btn btn-soft" disabled={audible.length < 2} onclick={() => compare.playInTurn()}>Play all</button>
    {#if compare.current}<span class="time">{clock(player.position)} / {clipLength(player.duration)}</span>{/if}
    <div class="form-check form-switch" {@attach tip('Only while you listen. Files stay unchanged.')}>
      <input id="{id}-match" class="form-check-input" type="checkbox" role="switch" bind:checked={ui.layout.matchLoudness} />
      <label for="{id}-match">Even out volume</label>
    </div>
    <Icon name="volume" />
    <input type="range" class="form-range" min="0" max="1" step="0.05" aria-label="Volume" style:--at="{100 * ui.layout.volume}%" bind:value={ui.layout.volume} />
  </div>
  {#if ui.layout.matchLoudness && audible.some((c) => compare.unmeasured.includes(c.url))}
    <p class="tt-hint warn unmeasured">Couldn't even out the volume of every clip</p>
  {/if}
</main>
