<script lang="ts">
  import { clipLength, clock, duration, jobStep } from '../lib/format'
  import { tip } from '../lib/tip'
  import { compare } from '../state/compare.svelte'
  import { jobs } from '../state/jobs.svelte'
  import { player } from '../state/player.svelte'
  import { ui } from '../state/ui.svelte'
  import { workspace } from '../state/workspace.svelte'
  import Icon from './Icon.svelte'
  import Waveform from './Waveform.svelte'

  const clip = $derived(player.clip)
  const job = $derived(jobs.current)
  const live = $derived(player.live)
  const playing = $derived(live ? !live.paused : player.playing)
  /** While a clip is made, this part of the screen is about that clip, unless an older one is heard. */
  const making = $derived(jobs.busy && !player.playing)
  const canPlay = $derived(live !== null || (!making && clip !== undefined && !clip.missing))
  const parts = $derived(clip?.sections ?? [])
  const fixed = $derived(workspace.models.find((m) => m.spec.id === clip?.request.model)?.spec.capabilities.fixed)
  const redoTip = $derived.by(() => {
    if (!player.section?.part.canRedo) return "This clip's parts weren't saved"
    return fixed ? 'This model never varies. Add a pronunciation first.' : ''
  })

  const progress = $derived.by(() => {
    if (!job) return 'Starting…'
    if (jobs.cancelling) return 'Stopping…'
    return job.group ? `${compare.progress} · ${jobStep(job)}` : jobStep(job)
  })
  const remaining = $derived.by(() => {
    const left = job?.group ? compare.remaining : job?.state === 'running' && job.remainSecs >= 0 ? job.remainSecs : undefined
    return left === undefined ? '' : `About ${duration(left)} left`
  })

  let loud = 1
  function mute() {
    if (ui.layout.volume > 0) loud = ui.layout.volume
    ui.layout.volume = ui.layout.volume > 0 ? 0 : loud
  }
</script>

<section class="tt-player" aria-label="Player">
  <div class="title">
    {#if jobs.busy}
      <strong role="status">{progress}</strong>
      <span>{remaining}</span>
    {:else if clip}
      <strong>{clip.name}</strong>
      <span>{[clip.modelName, clip.voiceName, clip.partial && 'Stopped early'].filter(Boolean).join(' · ')}</span>
    {/if}
  </div>

  <div class="line">
    <button
      type="button"
      class="tt-play"
      aria-disabled={!canPlay}
      aria-label={playing ? 'Pause' : 'Play'}
      onclick={() => canPlay && player.toggle()}><Icon name={playing ? 'pause' : 'play'} size={22} /></button
    >
    {#if jobs.busy}
      <div class="making">
        <div
          class={['progress', { waiting: !job || job.state !== 'running' }]}
          role="progressbar"
          aria-label="Progress"
          aria-valuemin="0"
          aria-valuemax="100"
          aria-valuenow={Math.round(job?.percent ?? 0)}
        >
          <div class="progress-bar" style:width="{job?.percent ?? 0}%"></div>
        </div>
        <div class="tt-level" aria-hidden="true"><div style:transform="scaleX({Math.min(1, live?.peak ?? 0)})"></div></div>
      </div>
    {:else}
      <Waveform
        peaks={player.peaks}
        sections={parts}
        position={live ? live.seconds : player.position}
        duration={player.duration}
        current={player.section?.index ?? 0}
        disabled={!clip || clip.missing}
        onseek={(s) => player.seek(s)}
        ontoggle={() => player.toggle()}
      />
    {/if}
    <span class="time">
      {clock(live ? live.seconds : making ? 0 : player.position)} / {making ? clock(job?.audioSecs ?? 0) : clipLength(player.duration)}
    </span>
    <button type="button" class="btn btn-quiet btn-icon" aria-label={ui.layout.volume > 0 ? 'Mute' : 'Sound on'} onclick={mute}>
      <Icon name={ui.layout.volume > 0 ? 'volume' : 'mute'} />
    </button>
    <input
      type="range"
      class="form-range volume"
      min="0"
      max="1"
      step="0.05"
      aria-label="Volume"
      style:--at="{100 * ui.layout.volume}%"
      bind:value={ui.layout.volume}
    />
  </div>

  <div class="part">
    {#if jobs.busy && player.playing}
      <span class="words">Playing {clip?.name}</span>
    {:else if !jobs.busy && clip?.missing}
      <span class="warn">File not found</span>
    {:else if !jobs.busy && player.section}
      {const { index, part } = $derived(player.section)}
      {#if parts.length > 1}<span class="where">Part {index + 1} of {parts.length}</span>{/if}
      {#if part.incomplete}
        <span class="warn"><Icon name="warning" size={12} />Words may be missing</span>
      {/if}
      <span class="words">{part.text}</span>
      <button
        type="button"
        class={['btn btn-sm btn-soft', { disabled: !part.canRedo }]}
        aria-disabled={!part.canRedo}
        onclick={() => part.canRedo && jobs.redo(clip!, index)}
        {@attach tip(redoTip)}><Icon name="arrowRepeat" size={12} />Regenerate part</button
      >
    {/if}
  </div>
</section>
