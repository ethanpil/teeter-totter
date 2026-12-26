<script lang="ts">
  import { onMount } from 'svelte'
  import Dialog from '../components/Dialog.svelte'
  import { bestTake, newVoiceForm } from '../lib/takes'
  import type { Take } from '../lib/types'
  import { recorder } from '../state/recorder.svelte'
  import { sampler } from '../state/sampler.svelte'
  import { ui } from '../state/ui.svelte'
  import ChooseTake from './voice/ChooseTake.svelte'
  import ChooseWay from './voice/ChooseWay.svelte'
  import RecordTake from './voice/RecordTake.svelte'
  import SaveVoice from './voice/SaveVoice.svelte'

  const steps = ['Record or open', 'Choose recording', 'Name and save']

  /** How many takes there were when the page with the microphone was opened. One more take closes it. */
  let recordingFrom = $state<number>()
  let naming = $state(false) // the last page is open
  let picked = $state('') // id of a take, "" = the best one
  let asking = $state(false)
  let language = $state('') // of the text to read aloud, "" = like the voice in use
  let form = $state(newVoiceForm())

  const chosen = $derived<Take | undefined>(recorder.takes.find((t) => t.id === picked && t.usable) ?? bestTake(recorder.takes))
  const page = $derived.by(() => {
    if (recordingFrom !== undefined && recorder.takes.length <= recordingFrom) return 'record'
    if (!recorder.takes.length) return 'start'
    return naming && chosen ? 'save' : 'takes'
  })
  const step = $derived({ start: 0, record: 0, takes: 1, save: 2 }[page])

  // The button of a message can open another dialog in place of this one.
  onMount(() => () => {
    sampler.stop()
    void recorder.stop()
  })
  // Discarding that take later must not open the page again.
  $effect(() => {
    if (recordingFrom !== undefined && page !== 'record') recordingFrom = undefined
  })

  // A recording can end by itself while the question is open. It must not come back with the next one.
  $effect(() => {
    if (recorder.state !== 'on') asking = false
  })

  const record = () => (recordingFrom = recorder.takes.length)

  function close() {
    if (recorder.state === 'on') asking = true
    else if (recorder.state === 'off') ui.close()
  }

  async function finish(end: () => Promise<void>) {
    asking = false
    await end()
    ui.close()
  }
</script>

<Dialog title="Add voice" onclose={close} size="large">
  <ol class="tt-steps" aria-label="Steps">
    {#each steps as s, i (s)}
      <li aria-current={i === step ? 'step' : undefined} class={{ done: i < step }}><span>{i + 1}</span>{s}</li>
    {/each}
  </ol>
  {#if page === 'start'}<ChooseWay onrecord={record} />
  {:else if page === 'record'}<RecordTake bind:language onback={() => (recordingFrom = undefined)} />
  {:else if page === 'takes'}
    <ChooseTake {chosen} onchoose={(t) => (picked = t.id)} onrecord={record} onnext={() => (naming = true)} />
  {:else if chosen}
    <SaveVoice take={chosen} bind:form onback={() => (naming = false)} />
  {/if}
</Dialog>

{#if asking}
  <Dialog title="Stop recording?" onclose={() => (asking = false)} size="small" alert>
    {#snippet footer()}
      <button type="button" class="btn btn-soft" data-autofocus onclick={() => (asking = false)}>Continue recording</button>
      <button type="button" class="btn btn-outline-danger" onclick={() => finish(() => recorder.cancel())}>Delete recording</button>
      <button type="button" class="btn btn-primary" onclick={() => finish(() => recorder.stop())}>Save recording</button>
    {/snippet}
  </Dialog>
{/if}
