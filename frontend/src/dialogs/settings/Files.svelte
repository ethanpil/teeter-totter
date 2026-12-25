<script lang="ts">
  import { api } from '../../lib/api'
  import { bytes, count } from '../../lib/format'
  import { history } from '../../state/history.svelte'
  import { ui } from '../../state/ui.svelte'
  import { workspace } from '../../state/workspace.svelte'
  import Switch from './Switch.svelte'

  const id = $props.id()
  const s = $derived(workspace.settings)
  const used = $derived(workspace.models.reduce((n, m) => n + m.diskBytes, 0))
  let working = $state(false)
  const moved = $derived(workspace.moving?.total ? ` ${Math.floor((100 * workspace.moving.done) / workspace.moving.total)}%` : '')

  async function chooseHistory() {
    await workspace.takeSettings('The folder could not be changed', api.settings.chooseHistoryFolder)
    await history.load()
  }

  async function chooseModels(move: boolean) {
    working = true
    await workspace.takeSettings('The folder could not be changed', () => api.settings.chooseModelsFolder(move))
    await workspace.refreshModel('')
    working = false
    workspace.moving = undefined
  }
</script>

<div class="tt-setting">
  <h3>History folder</h3>
  <p class="path selectable">{s.historyDir}</p>
  {#if history.info}
    <small>{count(history.info.clips, 'clip')}, {bytes(history.info.bytes)}. {bytes(history.info.freeBytes)} free on this disk.</small>
  {/if}
  <div class="buttons">
    <button type="button" class="btn btn-soft btn-sm" onclick={chooseHistory}>Choose another folder</button>
    <button type="button" class="btn btn-soft btn-sm" onclick={() => ui.try('The folder could not be opened', () => api.history.openFolder())}>Open</button>
  </div>
  <small>Clips you already made stay where they are. Nothing is ever deleted automatically.</small>
</div>
<div class="tt-setting">
  <h3>Models folder</h3>
  <p class="path selectable">{s.modelsDir}</p>
  <small>Downloaded models use {bytes(used)}.</small>
  <div class="buttons">
    <button type="button" class="btn btn-soft btn-sm" disabled={working} onclick={() => chooseModels(true)}>{workspace.moving ? `Moving${moved}` : 'Move to another folder'}</button>
    <button type="button" class="btn btn-soft btn-sm" disabled={working} onclick={() => chooseModels(false)}>Use a folder without moving</button>
  </div>
</div>
<div class="tt-setting two">
  <div>
    <label for="{id}-format">File format</label>
    <select id="{id}-format" class="form-select" value={s.format} onchange={(e) => workspace.saveSettings({ format: e.currentTarget.value })}>
      <option value="mp3">MP3, small files</option>
      <option value="wav">WAV, no loss of quality</option>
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
        <option value={rate}>{rate} kbps{rate === 128 ? ' (normal)' : ''}</option>
      {/each}
    </select>
  </div>
</div>
<Switch
  label="Keep the sound of every part"
  help="Needed to make one part of a clip again later. Uses about 3 MB more for every minute of sound."
  checked={s.keepSections}
  onchange={(keepSections) => workspace.saveSettings({ keepSections })}
/>
