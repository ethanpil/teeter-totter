<script lang="ts">
  import Icon from '../../components/Icon.svelte'
  import { api } from '../../lib/api'
  import { recorder } from '../../state/recorder.svelte'
  import { ui } from '../../state/ui.svelte'
  import { workspace } from '../../state/workspace.svelte'

  /** Why nothing can be recorded: "ask", "denied", or anything else when there is no microphone. */
  let { access }: { access: string } = $props()

  const mac = $derived(workspace.info?.os === 'darwin')
  let waiting = $state(false)

  async function ask() {
    waiting = true
    await recorder.askPermission()
    waiting = false
  }
  const settings = () => ui.try('The settings could not be opened', () => api.voices.openMicrophoneSettings())
</script>

{#snippet again()}
  <button type="button" class="btn btn-sm btn-soft" onclick={() => recorder.findMicrophones()}>Check again</button>
{/snippet}

<div class={['tt-note help', { kept: access === 'ask' }]} role="status">
  <Icon name="mic" size={16} />
  <div>
    {#if access === 'ask'}
      <strong>May Teeter Totter use the microphone?</strong>
      <p>Your computer will ask you. The microphone is only on while you record, and nothing leaves this computer.</p>
      <div class="buttons">
        <button type="button" class="btn btn-sm btn-primary" disabled={waiting} onclick={ask}>{waiting ? 'Waiting for your answer' : 'Ask me'}</button>
      </div>
    {:else if access === 'denied'}
      <strong>The microphone is switched off for this app</strong>
      {#if mac}
        <p>Open the settings, turn on Teeter Totter in the list, and come back. The Mac may ask you to restart the app. Your takes stay.</p>
      {:else}
        <p>Open the settings, turn on “Microphone access” and “Let desktop apps access your microphone”, and come back.</p>
      {/if}
      <div class="buttons">
        <button type="button" class="btn btn-sm btn-primary" onclick={settings}>Open the settings</button>
        {@render again()}
      </div>
    {:else}
      <strong>No microphone found</strong>
      <p>Connect a microphone or a headset, then check again. You can also go back and open a sound file.</p>
      <div class="buttons">{@render again()}</div>
    {/if}
  </div>
</div>
