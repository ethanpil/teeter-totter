<script lang="ts">
  import ComputerFacts from '../../components/ComputerFacts.svelte'
  import { api } from '../../lib/api'
  import { ui } from '../../state/ui.svelte'
  import { workspace } from '../../state/workspace.svelte'

  const id = $props.id()
  const machine = $derived(workspace.machine)
  let checking = $state(false)

  async function recheck() {
    checking = true
    const m = await ui.try('This computer could not be checked', () => api.system.recheck())
    if (m) {
      workspace.machine = m
      await workspace.refreshModel('')
    }
    checking = false
  }
</script>

{#if machine}
  <div class="tt-setting">
    <ComputerFacts {machine} />
    <div class="buttons">
      <button type="button" class="btn btn-soft btn-sm" disabled={checking} onclick={recheck}>{checking ? 'Checking' : 'Check this computer again'}</button>
    </div>
    <small>Do this after adding memory or moving the app to another computer.</small>
  </div>
  <div class="tt-setting">
    <label for="{id}-threads">Processor threads for speech</label>
    <select
      id="{id}-threads"
      class="form-select narrow"
      value={workspace.settings.threads}
      onchange={(e) => workspace.saveSettings({ threads: Number(e.currentTarget.value) })}
    >
      <option value={0}>Automatic (up to {machine.defaultThreads})</option>
      {#each Array.from({ length: machine.threads }, (_, i) => i + 1) as n (n)}<option value={n}>{n}</option>{/each}
    </select>
    <small>Automatic is usually fastest. Choose fewer to keep the computer free for other work.</small>
  </div>
{/if}
