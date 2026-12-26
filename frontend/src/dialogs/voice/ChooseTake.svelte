<script lang="ts">
  import { onMount, tick } from 'svelte'
  import Dialog from '../../components/Dialog.svelte'
  import Icon from '../../components/Icon.svelte'
  import TakeCard from '../../components/TakeCard.svelte'
  import type { Take } from '../../lib/types'
  import { recorder } from '../../state/recorder.svelte'

  interface Props {
    chosen: Take | undefined
    onchoose: (t: Take) => void
    onrecord: () => void
    onnext: () => void
  }
  let { chosen, onchoose, onrecord, onnext }: Props = $props()

  let page: HTMLDivElement | undefined
  let leaving = $state.raw<Take>() // about to be deleted

  function focusChosen() {
    const first = (what: string) => page?.querySelector<HTMLElement>(what)
    ;(first('input:checked') ?? first('button:enabled'))?.focus()
  }
  onMount(focusChosen)

  async function discard(take: Take) {
    leaving = undefined
    await recorder.discard(take)
    await tick()
    focusChosen()
  }
</script>

<div bind:this={page} id="voice-drop" class="tt-voice-page" data-file-drop-target>
  <div class="tt-takes" role="radiogroup" aria-label="Recordings">
    {#each recorder.takes as t, i (t.id)}
      <TakeCard take={t} number={i + 1} chosen={t.id === chosen?.id} onchoose={() => onchoose(t)} ondiscard={() => (leaving = t)} />
    {/each}
    {#if recorder.room > 0}
      <div class="tt-take more">
        {#if recorder.adding}<p role="status">Opening…</p>
        {:else}
          <button type="button" class="btn btn-soft" onclick={onrecord}><Icon name="mic" size={14} />Record another</button>
          <button type="button" class="btn btn-soft" onclick={() => recorder.openFile()}><Icon name="folder" size={14} />Open file</button>
        {/if}
      </div>
    {/if}
  </div>
  <div class="tt-actions">
    {#if !chosen}<p class="first">No usable recording. {recorder.room > 0 ? 'Add another.' : 'Delete one and try again.'}</p>{/if}
    <button type="button" class="btn btn-primary wide" disabled={!chosen} onclick={onnext}>Next</button>
  </div>
</div>

{#if leaving}
  {const take = $derived(leaving)}
  <Dialog title="Delete recording {recorder.takes.indexOf(take) + 1}?" onclose={() => (leaving = undefined)} size="small" alert>
    <p>{take.source ? 'Your own file stays.' : "This can't be undone."}</p>
    {#snippet footer()}
      <button type="button" class="btn btn-soft" data-autofocus onclick={() => (leaving = undefined)}>Keep</button>
      <button type="button" class="btn btn-danger" onclick={() => discard(take)}>Delete</button>
    {/snippet}
  </Dialog>
{/if}
