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
    const m = await ui.try("Couldn't check this computer", () => api.system.recheck())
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
      <button type="button" class="btn btn-soft btn-sm" disabled={checking} onclick={recheck}>{checking ? 'Checking…' : 'Check again'}</button>
    </div>
  </div>
  <div class="tt-setting">
    <label for="{id}-threads">Processor threads</label>
    <select
      id="{id}-threads"
      class="form-select narrow"
      value={workspace.settings.threads}
      onchange={(e) => workspace.saveSettings({ threads: Number(e.currentTarget.value) })}
    >
      <option value={0}>Automatic</option>
      {#each Array.from({ length: machine.threads }, (_, i) => i + 1) as n (n)}<option value={n}>{n}</option>{/each}
    </select>
  </div>
{/if}
