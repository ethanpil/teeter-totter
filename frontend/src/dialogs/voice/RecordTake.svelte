<script lang="ts">
  import { onMount } from 'svelte'
  import Icon from '../../components/Icon.svelte'
  import LevelMeter from '../../components/LevelMeter.svelte'
  import { focusFirst } from '../../lib/focus'
  import { clock } from '../../lib/format'
  import { baseLanguage } from '../../lib/spec'
  import { hearsNothing, recordingAdvice } from '../../lib/takes'
  import { recorder } from '../../state/recorder.svelte'
  import { ui } from '../../state/ui.svelte'
  import { workspace } from '../../state/workspace.svelte'
  import MicrophoneHelp from './MicrophoneHelp.svelte'

  let { language = $bindable(), onback }: { language: string; onback: () => void } = $props()

  const id = $props.id()
  const { layout } = $derived(ui)
  const script = $derived(
    recorder.scripts.find((s) => s.language === language) ??
      recorder.scripts.find((s) => baseLanguage(s.language) === baseLanguage(workspace.selection?.choice.language ?? '')) ??
      recorder.scripts[0],
  )
  const access = $derived(recorder.microphones?.access)
  const microphones = $derived(recorder.microphones?.list ?? [])
  /** The one that was used last may be unplugged now. */
  const microphone = $derived(microphones.some((m) => m.id === layout.microphone) ? layout.microphone : '')
  const usable = $derived(microphones.length > 0 && access !== 'ask' && access !== 'denied')
  const on = $derived(recorder.state === 'on' || recorder.state === 'stopping')

  onMount(() => void recorder.findMicrophones())

  const deaf = $derived(on && hearsNothing(recorder.silence))

  const start = () => recorder.start(microphone, script?.language ?? '')
  async function startOver() {
    await recorder.cancel()
    await start()
  }
  function press() {
    if (recorder.state === 'on') void recorder.stop()
    else void start()
  }
</script>

<!-- Coming back from the settings of the system, the answer may be another one. -->
<svelte:window onfocus={() => recorder.state === 'off' && void recorder.findMicrophones()} />

<div class="tt-voice-page">
  <h3 tabindex="-1" {@attach focusFirst}>Read this text aloud</h3>
  <div class="tt-form-row">
    <div>
      <label for="{id}-language">Language of the text</label>
      <select id="{id}-language" class="form-select form-select-sm" disabled={on} value={script?.language} onchange={(e) => (language = e.currentTarget.value)}>
        {#each recorder.scripts as s (s.language)}<option value={s.language}>{s.name}</option>{/each}
      </select>
    </div>
    <div>
      <label for="{id}-microphone">Microphone</label>
      <select
        id="{id}-microphone"
        class="form-select form-select-sm"
        disabled={on || !usable}
        value={microphone}
        onchange={(e) => (ui.layout.microphone = e.currentTarget.value)}
      >
        <option value="">{microphones.find((m) => m.default)?.name ?? 'The one the system uses'}</option>
        {#each microphones.filter((m) => !m.default) as m (m.id)}<option value={m.id}>{m.name}</option>{/each}
      </select>
    </div>
  </div>

  <!-- Focusable so that the keyboard can scroll it. -->
  <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
  <p class="tt-script" lang={script?.language} tabindex="0" role="region" aria-label="Text to read aloud">{script?.text ?? ''}</p>

  {#if recorder.microphones && !usable}
    <MicrophoneHelp access={access ?? ''} />
  {:else}
    <ul class="tt-mic-tips">
      <li><Icon name="mute" size={14} />Quiet room, no echo</li>
      <li><Icon name="mic" size={14} />A hand’s width from the microphone</li>
      <li><Icon name="speech" size={14} />The tone you want the copy to have</li>
    </ul>
    <div class={['tt-recording', { on }]}>
      <span class="time" role="timer" aria-label="Recorded">{clock(recorder.seconds)}</span>
      <LevelMeter level={on ? recorder.level : 0} loud={recorder.loud} />
      <p class={{ loud: recorder.loud, deaf }} role="status">
        {#if recorder.loud}<Icon name="warning" size={13} />Too loud. Move back a little or speak more softly.
        {:else if on}{#if deaf}<Icon name="warning" size={13} />{/if}{recordingAdvice(recorder.seconds, recorder.silence)}
        {:else if script}Takes about {Math.round(script.seconds)} seconds. Nothing is recorded yet.{/if}
      </p>
    </div>
  {/if}

  <div class="tt-actions">
    <button type="button" class="btn btn-soft first" disabled={recorder.state !== 'off'} onclick={onback}>Back</button>
    {#if on}
      <button type="button" class="btn btn-soft" disabled={recorder.state !== 'on'} onclick={startOver}><Icon name="undo" size={13} />Start over</button>
    {/if}
    <!-- One button for both, so that it keeps the focus. -->
    <button type="button" class="btn btn-primary wide" disabled={!usable || recorder.state === 'stopping'} onclick={press}>
      <Icon name={on ? 'square' : 'mic'} size={14} />{on ? 'Stop' : recorder.state === 'starting' ? 'Starting' : 'Record'}
    </button>
  </div>
</div>
