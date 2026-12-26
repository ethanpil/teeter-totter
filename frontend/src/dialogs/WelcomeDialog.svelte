<script lang="ts">
  import { tick } from 'svelte'
  import Dialog from '../components/Dialog.svelte'
  import FitBadge from '../components/FitBadge.svelte'
  import Icon from '../components/Icon.svelte'
  import { bytes } from '../lib/format'
  import { fitOf, missingBytes, recommendedVariant } from '../lib/spec'
  import { select } from '../lib/session'
  import type { Model } from '../lib/types'
  import { editor } from '../state/editor.svelte'
  import { ui } from '../state/ui.svelte'
  import { workspace } from '../state/workspace.svelte'

  const missing = (m: Model) => missingBytes(m, select(workspace.session, m, workspace.settings.hideNonCommercial).choice)
  const starter = $derived(workspace.models.find((m) => missing(m) === 0))
  const starterFit = $derived(starter && fitOf(starter, select(workspace.session, starter, workspace.settings.hideNonCommercial).choice.variant))
  const sample = 'Hello, and welcome to Teeter Totter. Type anything here, choose a voice, and press Generate.'

  async function begin() {
    if (starter) workspace.chooseModel(starter.spec.id)
    if (!workspace.draft.text) workspace.edit({ text: sample })
    void workspace.saveSettings({ firstRunDone: true })
    ui.close()
    await tick() // the screen behind takes the cursor again
    editor.handle?.focus()
  }
</script>

<Dialog title="Welcome to Teeter Totter" onclose={begin}>
  <div class="tt-welcome">
    <img src="/logo.svg" alt="" width="64" height="64" />
    <p>Your text stays on this computer. The internet is only used for downloads and update checks.</p>
  </div>
  <h3>Models</h3>
  <ul class="tt-fits">
    {#each workspace.models as m (m.spec.id)}
      <li>
        <strong>{m.spec.name}</strong>
        <span>
          {#if missing(m) === 0}Ready
          {:else}<Icon name="download" size={11} /> {bytes(missing(m))} <span class="visually-hidden">to download</span>{/if}
        </span>
        <FitBadge fit={fitOf(m, recommendedVariant(m))} />
      </li>
    {/each}
  </ul>
  {#if starter && (starterFit?.level === 'busy' || starterFit?.level === 'blocked')}
    <p>{starter.spec.name}: {starterFit.message}</p>
  {/if}
  {#snippet footer()}
    <button type="button" class="btn btn-primary" data-autofocus onclick={begin}>{starter ? `Start with ${starter.spec.name}` : 'Choose model'}</button>
  {/snippet}
</Dialog>
