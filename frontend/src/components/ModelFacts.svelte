<script lang="ts">
  import { api } from '../lib/api'
  import { capital, duration, memory } from '../lib/format'
  import { findVoice, speedOf } from '../lib/spec'
  import type { Model, Variant } from '../lib/types'
  import { jobs } from '../state/jobs.svelte'
  import { ui } from '../state/ui.svelte'
  import { workspace } from '../state/workspace.svelte'

  let { model, variant }: { model: Model; variant: Variant | undefined } = $props()

  let testing = $state(false)
  const speed = $derived(
    speedOf(model, variant, workspace.machine?.features ?? [], findVoice(model.spec, workspace.selection?.choice.voice ?? '')),
  )

  const about = $derived(speed?.measured ? '' : 'about ')

  async function measure() {
    testing = true
    const { spec } = model
    const done = await ui.try("Couldn't test the speed", () => api.models.measure(spec.id, workspace.selection!.choice))
    testing = false
    if (done) await workspace.refreshModel(spec.id)
  }
</script>

<div class="block">
  {#if speed?.rtf}<p class="tt-fact"><span>Speed</span><span>10 s clip in {about}{duration(speed.rtf * 10)}</span></p>{/if}
  {#if speed}<p class="tt-fact"><span>Memory needed</span><span>{capital(about)}{memory(speed.peakMemory)}</span></p>{/if}
  <p class="tt-measure">
    <button
      type="button"
      class="btn btn-sm btn-soft"
      disabled={testing || jobs.busy || workspace.missing > 0 || workspace.fit?.level === 'blocked'}
      onclick={measure}>{testing ? 'Testing…' : 'Test speed'}</button
    >
    {#if model.diskBytes > 0}
      <button type="button" class="btn btn-sm btn-soft" onclick={() => ui.open({ kind: 'remove-model', model: model.spec.id })}>Delete files</button>
    {/if}
  </p>
</div>
