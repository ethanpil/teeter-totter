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
    found = await ui.try('The update check failed', () => api.system.lookForUpdate())
    checking = false
  }
  const open = (url: string) => ui.try('The link could not be opened', () => api.system.openLink(url))

  async function reload() {
    const refused = await ui.try('The model files could not be read', () => api.models.reload())
    if (!refused) return
    await workspace.refreshModel('')
    if (refused.length) ui.showProblem('Some model files were not accepted', { message: 'The other models are up to date.', details: refused.join('\n') })
    else ui.toast('The list of models is up to date.')
  }
</script>

<div class="tt-setting tt-about">
  <img src="/logo.svg" alt="" width="56" height="56" />
  <div>
    <h3>Teeter Totter {workspace.info?.version}</h3>
    <p>Free software under the GNU General Public License, version 3.</p>
    <button type="button" class="btn btn-link" onclick={() => ui.open({ kind: 'licences' })}>Licences of everything inside</button>
  </div>
</div>
<div class="tt-setting">
  <div class="buttons">
    <button type="button" class="btn btn-soft btn-sm" disabled={checking} onclick={check}>{checking ? 'Checking' : 'Look for a new version'}</button>
    {#if found}
      {const { url, version, unknown } = $derived(found)}
      {#if !version}<span role="status">No version was published yet.</span>
      {:else if found.available || unknown}
        <span role="status">
          {unknown ? `This copy was built from the source and has no version number to compare. The newest version is ${version}.` : `Version ${version} is available.`}
        </span>
        <button type="button" class="btn btn-link" onclick={() => open(url)}>Open the download page</button>
      {:else}<span role="status">You have the newest version.</span>{/if}
    {/if}
  </div>
</div>
<Switch
  label="Look for a new version when the app starts"
  help="The app only tells you about it. It never installs anything by itself."
  checked={workspace.settings.checkUpdates}
  onchange={(checkUpdates) => workspace.saveSettings({ checkUpdates })}
/>
<div class="tt-setting">
  <h3>Your own model files</h3>
  <small>Put a description file in this folder to add a voice or version of a model the app already knows.</small>
  <div class="buttons">
    <button type="button" class="btn btn-soft btn-sm" onclick={() => ui.try('The folder could not be opened', () => api.models.openCatalogFolder())}>Open the folder</button>
    <button type="button" class="btn btn-soft btn-sm" onclick={reload}>Read it again</button>
  </div>
</div>
