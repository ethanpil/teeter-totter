<script lang="ts">
  import { bytes } from '../lib/format'
  import { tip } from '../lib/tip'
  import { compare } from '../state/compare.svelte'
  import { downloads } from '../state/downloads.svelte'
  import { jobs } from '../state/jobs.svelte'
  import { ui } from '../state/ui.svelte'
  import { workspace } from '../state/workspace.svelte'
  import Icon from './Icon.svelte'
  import PresetMenu from './PresetMenu.svelte'

  const download = $derived(downloads.active[workspace.session.model])
  const shortcut = $derived(workspace.info?.os === 'darwin' ? 'Command+Enter' : 'Ctrl+Enter')
  const needsDownload = $derived(workspace.missing > 0 && workspace.fit?.level !== 'blocked')
</script>

<form
  class="tt-generate"
  onsubmit={(e) => {
    e.preventDefault()
    if (!workspace.blocker && !workspace.missing) void jobs.generate()
  }}
>
  <div class="who">
    <p>Voice: <strong>{workspace.speaker}</strong></p>
    <PresetMenu />
    <button
      type="button"
      class="btn btn-quiet btn-sm"
      disabled={!workspace.request}
      onclick={() => compare.addPresent()}
      {@attach tip('Add this voice with its settings to Compare, to hear it beside others')}><Icon name="plus" size={11} />Compare</button
    >
  </div>
  <input
    class="form-control"
    placeholder="File name (automatic)"
    aria-label="File name"
    maxlength="120"
    value={workspace.draft.filename}
    oninput={(e) => workspace.edit({ filename: e.currentTarget.value })}
  />
  <select
    class="form-select"
    aria-label="File format"
    value={workspace.settings.format}
    onchange={(e) => workspace.saveSettings({ format: e.currentTarget.value })}
  >
    <option value="mp3">MP3</option>
    <option value="wav">WAV</option>
  </select>
  {#if jobs.busy}
    <button type="button" class="btn btn-outline-secondary main" disabled={!jobs.current || jobs.cancelling} onclick={() => jobs.cancel()}>
      {jobs.cancelling ? 'Stopping' : 'Cancel'}
    </button>
  {:else if download}
    <button type="button" class="btn btn-outline-secondary main" onclick={() => downloads.cancel(download.model)}>
      Stop download
    </button>
  {:else if needsDownload}
    <button type="button" class="btn btn-primary main" onclick={() => ui.open({ kind: 'download' })}>
      <Icon name="download" size={14} />Download {bytes(workspace.missing)}
    </button>
  {:else}
    <!-- aria-disabled keeps the button reachable, so that the tip can say why it does nothing. -->
    <button
      type="submit"
      class={['btn btn-primary main', { disabled: workspace.blocker }]}
      aria-disabled={workspace.blocker !== ''}
      {@attach tip(workspace.blocker || `Make the clip (${shortcut})`)}>Generate</button
    >
  {/if}
</form>
