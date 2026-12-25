<script lang="ts">
  import { api } from '../lib/api'
  import { bytes, duration, memory } from '../lib/format'
  import { findVoice, speedOf } from '../lib/spec'
  import { tip } from '../lib/tip'
  import type { Model, Variant } from '../lib/types'
  import { jobs } from '../state/jobs.svelte'
  import { ui } from '../state/ui.svelte'
  import { workspace } from '../state/workspace.svelte'

  let { model, variant }: { model: Model; variant: Variant | undefined } = $props()

  let testing = $state(false)
  const speed = $derived(
    speedOf(model, variant, workspace.machine?.features ?? [], findVoice(model.spec, workspace.selection?.choice.voice ?? '')),
  )

  async function measure() {
    testing = true
    const { spec } = model
    const done = await ui.try('The speed test did not finish', () => api.models.measure(spec.id, workspace.selection!.choice))
    testing = false
    if (done) await workspace.refreshModel(spec.id)
  }
</script>

<h3>On this computer</h3>
{#if speed}
  <p class="tt-fact"><span>10 s of speech takes</span><span>{speed.rtf ? duration(speed.rtf * 10) : 'not known yet'}</span></p>
  <p class="tt-fact"><span>Memory needed</span><span>{memory(speed.peakMemory)}</span></p>
{/if}
{#if model.diskBytes > 0}
  <p class="tt-fact"><span>Disk space used</span><span>{bytes(model.diskBytes)}</span></p>
{/if}
<p class="tt-measure">
  <small>{speed?.measured ? 'Speed measured on this computer.' : 'Published figures. Test the speed to measure it here.'}</small>
</p>
<p class="tt-measure">
  <button
    type="button"
    class="btn btn-sm btn-soft"
    disabled={testing || jobs.busy || workspace.missing > 0 || workspace.fit?.level === 'blocked'}
    onclick={measure}
    {@attach tip('Speaks a short text without saving it, to measure how fast this computer is.')}
    >{testing ? 'Testing' : speed?.measured ? 'Test again' : 'Test the speed'}</button
  >
  {#if model.diskBytes > 0}
    <button type="button" class="btn btn-sm btn-soft" onclick={() => ui.open({ kind: 'remove-model', model: model.spec.id })}>Remove files</button>
  {/if}
</p>
