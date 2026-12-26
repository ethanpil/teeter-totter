<script lang="ts">
  import { api } from '../../lib/api'
  import type { Update } from '../../lib/types'
  import { ui } from '../../state/ui.svelte'
  import { workspace } from '../../state/workspace.svelte'
  import Switch from './Switch.svelte'

  let checking = $state(false)
  let found = $state.raw<Update>()

  async function check() {
    checking = true
    found = await ui.try("Couldn't check for updates", () => api.system.lookForUpdate())
    checking = false
  }
  const open = (url: string) => ui.try("Couldn't open the link", () => api.system.openLink(url))

  async function reload() {
    const refused = await ui.try("Couldn't read the model files", () => api.models.reload())
    if (!refused) return
    await workspace.refreshModel('')
    if (refused.length) ui.showProblem("Couldn't load some model files", { message: 'See the details, fix the files and reload', details: refused.join('\n') })
    else ui.toast('Models reloaded')
  }
</script>

<div class="tt-setting tt-about">
  <img src="/logo.svg" alt="" width="56" height="56" />
  <div>
    <h3>Teeter Totter {workspace.info?.version}</h3>
    <p>GNU General Public License, version 3</p>
    <button type="button" class="btn btn-link" onclick={() => ui.open({ kind: 'licences' })}>View licences</button>
  </div>
</div>
<div class="tt-setting">
  <div class="buttons">
    <button type="button" class="btn btn-soft btn-sm" disabled={checking} onclick={check}>{checking ? 'Checking…' : 'Check for updates'}</button>
    {#if found}
      {const { url, version, unknown } = $derived(found)}
      {#if !version}<span role="status">No updates found</span>
      {:else if found.available || unknown}
        <span role="status">
          {unknown ? `Latest version: ${version}` : `Version ${version} available`}
        </span>
        <button type="button" class="btn btn-link" onclick={() => open(url)}>Open download page</button>
      {:else}<span role="status">Up to date</span>{/if}
    {/if}
  </div>
</div>
<Switch
  label="Automatic update checks"
  checked={workspace.settings.checkUpdates}
  onchange={(checkUpdates) => workspace.saveSettings({ checkUpdates })}
/>
<Switch label="Debug tab" checked={workspace.settings.debugTab} onchange={(debugTab) => workspace.saveSettings({ debugTab })} />
{#if workspace.settings.debugTab}
  <div class="tt-setting">
    <h3>Your own model files</h3>
    <div class="buttons">
      <button type="button" class="btn btn-soft btn-sm" onclick={() => ui.try("Couldn't open the folder", () => api.models.openCatalogFolder())}>Open folder</button>
      <button type="button" class="btn btn-soft btn-sm" onclick={reload}>Reload</button>
    </div>
  </div>
{/if}
