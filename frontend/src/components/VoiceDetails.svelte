<script lang="ts">
  import { api } from '../lib/api'
  import type { Voice } from '../lib/types'
  import { ui } from '../state/ui.svelte'
  import { workspace } from '../state/workspace.svelte'
  import Icon from './Icon.svelte'

  let { voice, speaker }: { voice: Voice; speaker: number } = $props()

  const speakers = $derived(voice.speakers.length > 1 ? voice.speakers : [])

  function setSpeaker(id: number) {
    workspace.remember({ speakers: { ...workspace.memory.speakers, [voice.id]: id } })
  }
  const open = (url: string) => ui.try("Couldn't open the link", () => api.system.openLink(url))
</script>

{#if voice.description || speakers.length || voice.sampleUrl || voice.licence}
  <div class="tt-voice-details">
    {#if voice.description}<p>{voice.description}</p>{/if}
    {#if speakers.length}
      <label>
        Speaker
        <select
          class="form-select form-select-sm"
          value={speaker}
          onchange={(e) => setSpeaker(Number(e.currentTarget.value))}
        >
          {#each speakers as s (s.id)}<option value={s.id}>{s.name || `Speaker ${s.id + 1}`}</option>{/each}
        </select>
      </label>
    {/if}
    {#if voice.sampleUrl || voice.licence}
      <p class="links">
        {#if voice.sampleUrl}
          <button type="button" class="btn btn-link" onclick={() => open(voice.sampleUrl!)}><Icon name="headphones" size={12} />Play sample</button>
        {/if}
        {#if voice.licence && voice.licenceUrl}
          <button type="button" class="btn btn-link" onclick={() => open(voice.licenceUrl!)}>{voice.licence}</button>
        {:else if voice.licence}
          <span>{voice.licence}</span>
        {/if}
      </p>
    {/if}
  </div>
{/if}
