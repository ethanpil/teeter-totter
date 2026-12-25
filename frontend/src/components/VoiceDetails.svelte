<script lang="ts">
  import { api } from '../lib/api'
  import type { Spec, Voice } from '../lib/types'
  import { ui } from '../state/ui.svelte'
  import { workspace } from '../state/workspace.svelte'
  import Icon from './Icon.svelte'

  let { spec, voice, speaker }: { spec: Spec; voice: Voice; speaker: number } = $props()

  const speakers = $derived(voice.speakers.length > 1 ? voice.speakers : [])

  function setSpeaker(id: number) {
    workspace.remember({ speakers: { ...workspace.memory.speakers, [voice.id]: id } })
  }
  const open = (url: string) => ui.try('The link could not be opened', () => api.system.openLink(url))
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
    <p class="links">
      {#if voice.sampleUrl}
        <button type="button" class="btn btn-link" onclick={() => open(voice.sampleUrl!)}>
          <Icon name="headphones" size={12} />Hear a sample online
        </button>
      {/if}
      {#if voice.licence}
        {#if voice.licenceUrl}
          <button type="button" class="btn btn-link" onclick={() => open(voice.licenceUrl!)}>Licence: {voice.licence}</button>
        {:else}
          <span>Licence: {voice.licence}</span>
        {/if}
      {:else}
        <span>Licence: {spec.licence.name}</span>
      {/if}
    </p>
  </div>
{/if}
