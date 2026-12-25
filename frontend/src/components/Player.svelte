<script lang="ts">
  import { clipLength, clock, duration } from '../lib/format'
  import { tip } from '../lib/tip'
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
  const playTip = $derived.by(() => {
    if (playing) return 'Pause'
    return making && !live ? 'There is no sound to hear yet. You can play older clips from the history.' : 'Play'
  })
  const parts = $derived(clip?.sections ?? [])
  const fixed = $derived(workspace.models.find((m) => m.spec.id === clip?.request.model)?.spec.capabilities.fixed)
  const redoTip = $derived.by(() => {
    if (!player.section?.part.canRedo) return 'The sound of this part was not kept, so it cannot be replaced.'
    return fixed
      ? `${clip?.modelName} always says the same words the same way. Teach a pronunciation first, then make this part again to hear it.`
      : 'Make only this part again. The rest of the clip stays the same.'
  })

  const progress = $derived.by(() => {
    if (!job) return 'Starting'
    if (jobs.cancelling) return 'Stopping'
    if (job.message) return job.message
    if (job.state === 'queued') return 'Waiting'
    if (job.state === 'loading') return 'Loading the model'
    const part = Math.min(job.section + 1, job.sections)
    return job.sections > 1 ? `Making part ${part} of ${job.sections}` : 'Making the clip'
  })
  const remaining = $derived(job && job.remainSecs >= 0 && job.state === 'running' ? `about ${duration(job.remainSecs)} left` : '')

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
      <span>{clip.modelName}{clip.voiceName ? `, ${clip.voiceName}` : ''}{clip.partial ? ', stopped early' : ''}</span>
    {:else}
      <strong>No clip yet</strong>
      <span>Your clips appear here</span>
    {/if}
  </div>

  <div class="line">
    <button
      type="button"
      class="tt-play"
      aria-disabled={!canPlay}
      aria-label={playing ? 'Pause' : 'Play'}
      onclick={() => canPlay && player.toggle()}
      {@attach tip(playTip)}><Icon name={playing ? 'pause' : 'play'} size={22} /></button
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
    {:else if jobs.busy}
      <span>{job ? `${duration(job.audioSecs)} of sound so far` : ''}</span>
    {:else if clip?.missing}
      <span class="warn">This file was moved or deleted outside the app.</span>
    {:else if player.section}
      {const { index, part } = $derived(player.section)}
      <span class="where">Part {index + 1} of {parts.length}</span>
      {#if part.incomplete}
        <span class="warn" {@attach tip('The model lost its way here. Listen to this part, and make it again if something is missing.')}>
          <Icon name="warning" size={12} />Words may be missing
        </span>
      {/if}
      <span class="words">{part.text}</span>
      <button
        type="button"
        class="btn btn-sm btn-soft"
        disabled={!part.canRedo}
        onclick={() => jobs.redo(clip!, index)}
        {@attach tip(redoTip)}><Icon name="arrowRepeat" size={12} />Make this part again</button
      >
    {/if}
  </div>
</section>
