<script lang="ts">
  import { api } from '../../lib/api'
  import { bytes, count } from '../../lib/format'
  import { history } from '../../state/history.svelte'
  import { tip } from '../../lib/tip'
  import { ui } from '../../state/ui.svelte'
  import { workspace } from '../../state/workspace.svelte'
  import Switch from './Switch.svelte'

  const id = $props.id()
  const s = $derived(workspace.settings)
  const used = $derived(workspace.models.reduce((n, m) => n + m.diskBytes, 0))
  let working = $state(false)
  const moved = $derived(workspace.moving?.total ? ` ${Math.floor((100 * workspace.moving.done) / workspace.moving.total)}%` : '')

  async function chooseModels(move: boolean) {
    working = true
    await workspace.chooseFolder(() => api.settings.chooseModelsFolder(move))
    await workspace.refreshModel('')
    working = false
    workspace.moving = undefined
  }
</script>

<div class="tt-setting">
  <h3>History folder</h3>
  <p class="path selectable">{s.historyDir}</p>
  {#if history.info}
    <small>{count(history.info.clips, 'clip')} · {bytes(history.info.bytes)} · {bytes(history.info.freeBytes)} free</small>
  {/if}
  <div class="buttons">
    <button type="button" class="btn btn-soft btn-sm" onclick={() => history.chooseFolder()} {@attach tip('Existing clips stay in the current folder')}>Change folder</button>
    <button type="button" class="btn btn-soft btn-sm" onclick={() => ui.try("Couldn't open the folder", () => api.history.openFolder())}>Open folder</button>
  </div>
</div>
<div class="tt-setting">
  <h3>Models folder</h3>
  <p class="path selectable">{s.modelsDir}</p>
  <small>{bytes(used)} used</small>
  <div class="buttons">
    <button type="button" class="btn btn-soft btn-sm" disabled={working} onclick={() => chooseModels(true)}>{workspace.moving ? `Moving…${moved}` : 'Move models'}</button>
    <button type="button" class="btn btn-soft btn-sm" disabled={working} onclick={() => chooseModels(false)} {@attach tip('Downloaded models stay in the current folder')}>Change folder</button>
  </div>
</div>
<div class="tt-setting two">
  <div>
    <label for="{id}-format">File format</label>
    <select id="{id}-format" class="form-select" value={s.format} onchange={(e) => workspace.saveSettings({ format: e.currentTarget.value })}>
      <option value="mp3">MP3 · Small files</option>
      <option value="wav">WAV · Best quality</option>
    </select>
  </div>
  <div>
    <label for="{id}-bitrate">MP3 quality</label>
    <select
      id="{id}-bitrate"
      class="form-select"
      disabled={s.format !== 'mp3'}
      value={s.mp3Bitrate}
      onchange={(e) => workspace.saveSettings({ mp3Bitrate: Number(e.currentTarget.value) })}
    >
      {#each [64, 96, 128, 160, 192, 256, 320] as rate (rate)}
        <option value={rate}>{rate} kbps{rate === 128 ? ' (default)' : ''}</option>
      {/each}
    </select>
  </div>
</div>
<Switch
  label="Allow “Regenerate part”"
  help="About 3 MB per minute of speech"
  checked={s.keepSections}
  onchange={(keepSections) => workspace.saveSettings({ keepSections })}
/>
