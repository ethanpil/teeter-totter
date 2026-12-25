<script lang="ts">
  import Dialog from '../components/Dialog.svelte'
  import FitBadge from '../components/FitBadge.svelte'
  import ComputerFacts from '../components/ComputerFacts.svelte'
  import { bytes } from '../lib/format'
  import { fitOf, missingBytes, recommendedVariant } from '../lib/spec'
  import { select } from '../lib/session'
  import type { Model } from '../lib/types'
  import { ui } from '../state/ui.svelte'
  import { workspace } from '../state/workspace.svelte'

  const missing = (m: Model) => missingBytes(m, select(workspace.session, m, workspace.settings.hideNonCommercial).choice)
  const starter = $derived(workspace.models.find((m) => missing(m) === 0))
  const starterFit = $derived(starter && fitOf(starter, select(workspace.session, starter, workspace.settings.hideNonCommercial).choice.variant))
  const sample = 'Hello, and welcome to Teeter Totter. Type anything here, choose a voice, and press Generate.'

  function begin() {
    if (starter) workspace.chooseModel(starter.spec.id)
    if (!workspace.draft.text) workspace.edit({ text: sample })
    void workspace.saveSettings({ firstRunDone: true })
    ui.close()
  }
</script>

<Dialog title="Welcome to Teeter Totter" onclose={begin}>
  <div class="tt-welcome">
    <img src="/logo.svg" alt="" width="64" height="64" />
    <p>
      Turn text into speech with models that run on your own computer. Nothing you type leaves it. The internet is only used to
      download models and to look for a new version.
    </p>
  </div>
  <h3>Your computer</h3>
  {#if workspace.machine}<ComputerFacts machine={workspace.machine} />{/if}
  <h3>Which models fit</h3>
  <ul class="tt-fits">
    {#each workspace.models as m (m.spec.id)}
      <li>
        <strong>{m.spec.name}</strong>
        <span>{missing(m) === 0 ? 'Ready to use' : `${bytes(missing(m))} to download`}</span>
        <FitBadge fit={fitOf(m, recommendedVariant(m))} />
      </li>
    {/each}
  </ul>
  {#if starter && (starterFit?.level === 'busy' || starterFit?.level === 'blocked')}
    <p>{starter.spec.name} needs no download, but it cannot start right now. {starterFit.message}</p>
  {:else if starter}<p>{starter.spec.name} is ready, so you can start right away. Download others whenever you like.</p>
  {:else}<p>Choose a model on the left and download it to begin.</p>{/if}
  {#snippet footer()}
    <button type="button" class="btn btn-primary" data-autofocus onclick={begin}>{starter ? `Start with ${starter.spec.name}` : 'Choose a model'}</button>
  {/snippet}
</Dialog>
