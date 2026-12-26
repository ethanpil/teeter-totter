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
  const settings = () => ui.try("Couldn't open the settings", () => api.voices.openMicrophoneSettings())
</script>

{#snippet again()}
  <button type="button" class="btn btn-sm btn-soft" onclick={() => recorder.findMicrophones()}>Check again</button>
{/snippet}

<div class={['tt-note help', { kept: access === 'ask' }]} role="status">
  <Icon name="mic" size={16} />
  <div>
    {#if access === 'ask'}
      <strong>Microphone access needed</strong>
      <p>It's only on while you record. Recordings stay on this computer.</p>
      <div class="buttons">
        <button type="button" class="btn btn-sm btn-primary" disabled={waiting} onclick={ask}>{waiting ? 'Waiting…' : 'Allow microphone'}</button>
      </div>
    {:else if access === 'denied'}
      <strong>Microphone access is off</strong>
      {#if mac}
        <p>Turn on Teeter Totter in System Settings. macOS may ask to restart the app.</p>
      {:else}
        <p>Turn on “Microphone access” and “Let desktop apps access your microphone”</p>
      {/if}
      <div class="buttons">
        <button type="button" class="btn btn-sm btn-primary" onclick={settings}>Open settings</button>
        {@render again()}
      </div>
    {:else}
      <strong>No microphone found</strong>
      <div class="buttons">{@render again()}</div>
    {/if}
  </div>
</div>
