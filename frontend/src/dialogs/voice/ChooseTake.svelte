<script lang="ts">
  import Dialog from '../../components/Dialog.svelte'
  import Icon from '../../components/Icon.svelte'
  import TakeCard from '../../components/TakeCard.svelte'
  import { focusFirst } from '../../lib/focus'
  import { maxTakes } from '../../lib/takes'
  import type { Take } from '../../lib/types'
  import { recorder } from '../../state/recorder.svelte'

  interface Props {
    chosen: Take | undefined
    onchoose: (t: Take) => void
    onrecord: () => void
    onnext: () => void
  }
  let { chosen, onchoose, onrecord, onnext }: Props = $props()

  let leaving = $state.raw<Take>() // about to be discarded

  async function discard(take: Take) {
    leaving = undefined
    await recorder.discard(take)
  }
</script>

<div id="voice-drop" class="tt-voice-page" data-file-drop-target>
  <h3 tabindex="-1" {@attach focusFirst}>Choose the best take</h3>
  <p>The copy sounds like the recording, with its tone and its flaws. Compare up to {maxTakes} takes. They stay here until you discard them.</p>
  <div class="tt-takes" role="radiogroup" aria-label="Takes">
    {#each recorder.takes as t, i (t.id)}
      <TakeCard take={t} number={i + 1} chosen={t.id === chosen?.id} onchoose={() => onchoose(t)} ondiscard={() => (leaving = t)} />
    {/each}
    {#if recorder.room > 0}
      <div class="tt-take more">
        {#if recorder.adding}<p role="status">Reading the file</p>
        {:else}
          <button type="button" class="btn btn-soft" onclick={onrecord}><Icon name="mic" size={14} />Record another</button>
          <button type="button" class="btn btn-soft" onclick={() => recorder.openFile()}><Icon name="folder" size={14} />Open a file</button>
        {/if}
      </div>
    {/if}
  </div>
  <div class="tt-actions">
    {#if !chosen}<p class="first">None of these takes can be used. Record or open another one.</p>{/if}
    <button type="button" class="btn btn-primary wide" disabled={!chosen} onclick={onnext}>Next</button>
  </div>
</div>

{#if leaving}
  {const take = $derived(leaving)}
  <Dialog title="Discard this take?" onclose={() => (leaving = undefined)} size="small" alert>
    <p>{take.source ? 'The copy in this app is deleted. Your own file stays.' : 'The recording is deleted. This cannot be undone.'}</p>
    {#snippet footer()}
      <button type="button" class="btn btn-soft" data-autofocus onclick={() => (leaving = undefined)}>Keep</button>
      <button type="button" class="btn btn-danger" onclick={() => discard(take)}>Discard</button>
    {/snippet}
  </Dialog>
{/if}
