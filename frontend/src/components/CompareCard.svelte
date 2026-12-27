<script lang="ts">
  import type { Entry } from '../lib/compare'
  import { bytes, clock, duration, incompleteParts, jobStep, memory } from '../lib/format'
  import { changesOf } from '../lib/setup'
  import { languageName, missingBytes } from '../lib/spec'
  import { tip } from '../lib/tip'
  import type { Choice } from '../lib/types'
  import { compare } from '../state/compare.svelte'
  import { downloads, noServer } from '../state/downloads.svelte'
  import { player } from '../state/player.svelte'
  import { ui } from '../state/ui.svelte'
  import { workspace } from '../state/workspace.svelte'
  import Icon from './Icon.svelte'
  import Menu, { type MenuItem } from './Menu.svelte'
  import Waveform from './Waveform.svelte'

  let { entry }: { entry: Entry } = $props()

  const { place, setup } = $derived(entry)
  const model = $derived(workspace.models.find((m) => m.spec.id === setup.model))
  const look = $derived(compare.looks[place])
  const clip = $derived(compare.clips[place])
  const job = $derived(compare.making[place])
  const waiting = $derived(compare.waiting.includes(place))
  const trouble = $derived(!waiting && look?.trouble !== 'text' ? look?.trouble : undefined)
  /** Why the last try failed, unless what is in the way now is told below. */
  const error = $derived(trouble ? '' : compare.errors[place])
  const voiceName = $derived(look?.voiceName || entry.voiceName)
  const current = $derived(compare.current === place)
  const playing = $derived(current && player.playing)
  const download = $derived(downloads.active[setup.model])
  const changes = $derived(model ? changesOf(setup, model.spec).join(' · ') : '')
  const notes = $derived(compare.notes[place] ?? [])
  const sentOther = $derived(compare.otherTexts.includes(place))
  /** The clip is from before the text was changed. */
  const outdated = $derived(clip !== undefined && !clip.partial && !clip.missing && !compare.isMade(entry))

  const step = $derived(!job || job.state === 'queued' ? 'Waiting…' : jobStep(job))
  const stop = $derived(job?.state === 'running' ? 'Stop' : 'Skip')

  const items = $derived<MenuItem[]>([
    {
      label: 'Save as preset',
      icon: 'bookmark',
      run: () => ui.open({ kind: 'save-preset', setup, modelName: entry.modelName, voiceName }),
    },
    { label: 'Remove', icon: 'close', disabled: waiting, run: () => compare.remove(entry) },
  ])

  /** The voices of a blend can be downloads of their own; the first one that is missing comes first. */
  function getFiles() {
    const choice = (voice: string): Choice => ({ variant: setup.variant, language: setup.language, voice, cloning: setup.clone !== '' })
    const voices = setup.blend.length ? setup.blend.map((v) => v.voice) : [setup.clone ? '' : setup.voice]
    const voice = voices.find((v) => model && missingBytes(model, choice(v)) > 0) ?? voices[0]
    ui.open({ kind: 'download', model: setup.model, choice: choice(voice) })
  }
</script>

<li class={['tt-choice', { current }]} aria-label="Voice {place}: {voiceName}, {entry.modelName}">
  <div>
    <header>
      <span class="number" aria-hidden="true">{place}</span>
      <div class="who">
        <strong {@attach tip(voiceName)}>{voiceName}</strong>
        <span>{look?.modelName || entry.modelName}{model ? ` · ${languageName(model.spec, setup.language)}` : ''}</span>
      </div>
      <Menu {items} label="More for voice {place}" class="btn btn-quiet btn-icon"><Icon name="dots" size={14} /></Menu>
    </header>

    {#if changes}<p class="changes">{changes}</p>{/if}
    {#if setup.instruction}<p class="changes instruction" {@attach tip(setup.instruction)}>“{setup.instruction}”</p>{/if}
  </div>
  <div>
    {#if waiting}
      <div class="working">
        <p>{step}</p>
        <div
          class={['progress', { waiting: job?.state !== 'running' }]}
          role="progressbar"
          aria-label="Progress of voice {place}"
          aria-valuemin="0"
          aria-valuemax="100"
          aria-valuenow={Math.round(job?.percent ?? 0)}
        >
          <div class="progress-bar" style:width="{job?.percent ?? 0}%"></div>
        </div>
        <p class="tt-hint">{job?.state === 'running' && job.remainSecs >= 0 ? `About ${duration(job.remainSecs)} left` : ''}</p>
      </div>
    {:else if clip?.missing}
      <p class="tt-note bad"><Icon name="warning" size={13} /><span>File not found</span></p>
    {:else if clip}
      <Waveform
        peaks={compare.peaks[clip.url] ?? []}
        sections={clip.sections}
        position={current ? player.position : 0}
        duration={clip.seconds}
        current={current ? (player.section?.index ?? 0) : 0}
        disabled={false}
        label="Position in voice {place}"
        onseek={(s) => compare.seek(place, s)}
        ontoggle={() => compare.listen(place)}
      />
      <dl class="facts">
        <div><dt>Length</dt><dd>{duration(clip.seconds)}</dd></div>
        <div><dt>Speed {#if compare.fastest === place}<span class="best">Fastest</span>{/if}</dt><dd>10 s clip in {duration(clip.rtf * 10)}</dd></div>
        {#if clip.peakMemory}
          <div><dt>Memory {#if compare.smallest === place}<span class="best">Lowest</span>{/if}</dt><dd>{memory(clip.peakMemory)}</dd></div>
        {/if}
      </dl>
      {#if clip.partial}<p class="tt-hint warn">Stopped early</p>{/if}
      {#if incompleteParts(clip.sections)}<p class="tt-hint warn">Words may be missing {incompleteParts(clip.sections)}</p>{/if}
      {#if outdated}<p class="tt-hint warn">Text or settings differ</p>{/if}
    {:else if look && !look.trouble}
      <p class="tt-hint">
        {look.spentSecs >= 0 ? `About ${duration(look.audioSecs)} long · about ${duration(look.spentSecs)} to generate` : `About ${duration(look.audioSecs)} long`}
      </p>
    {/if}

    {#if error}
      <p class="tt-note bad" role="alert"><Icon name="warning" size={13} /><span>{error}</span></p>
    {/if}
    {#if trouble}
      <div class="tt-note">
        <Icon name="warning" size={13} />
        <div>
          {#if look.trouble === 'download' && download}
            <p>{#if download.state === 'waiting'}{noServer}{:else}Downloading… {download.total > 0 ? Math.floor((100 * download.done) / download.total) : 0}%{/if}</p>
          {:else}
            <p>{look.problem}</p>
            {#if look.trouble === 'download'}
              <button type="button" class="btn btn-soft btn-sm" onclick={getFiles}><Icon name="download" size={12} />Download {bytes(look.missingBytes)}</button>
            {:else if look.trouble === 'describe' || (look.trouble === 'choice' && model)}
              <button type="button" class="btn btn-soft btn-sm" onclick={() => compare.choose(entry)}>Edit settings</button>
            {/if}
          {/if}
        </div>
      </div>
    {/if}
    {#if sentOther || notes.length}
      <ul class="notes tt-hint">
        {#if sentOther}<li {@attach tip(look!.sent.slice(0, 400))}>Model input differs</li>{/if}
        {#each notes as note, i (i)}<li>{note}</li>{/each}
      </ul>
    {/if}

    {#if waiting}
      <footer>
        <button type="button" class="btn btn-soft" aria-label="{stop} voice {place}" disabled={!job} onclick={() => compare.skip(place)}>{stop}</button>
      </footer>
    {:else if clip && !clip.missing}
      <footer>
        <button
          type="button"
          class="btn btn-soft listen"
          aria-label="{playing ? 'Pause' : 'Play'} voice {place}"
          onclick={() => compare.listen(place)}
          {@attach tip(`${playing ? 'Pause' : 'Play'} (key ${place})`)}
        >
          <Icon name={playing ? 'pause' : 'play'} size={16} /><span class="time">{clock(current ? player.position : 0)}</span>
        </button>
        <button type="button" class="btn btn-soft" onclick={() => compare.choose(entry)}>Use this voice</button>
      </footer>
    {/if}
  </div>
</li>
