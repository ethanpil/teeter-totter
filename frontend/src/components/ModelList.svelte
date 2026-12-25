<script lang="ts">
  import { bytes } from '../lib/format'
  import { fitOf, missingBytes, neededBytes, recommendedVariant } from '../lib/spec'
  import { select } from '../lib/session'
  import { tip } from '../lib/tip'
  import type { Model } from '../lib/types'
  import { downloads } from '../state/downloads.svelte'
  import { workspace } from '../state/workspace.svelte'
  import FitBadge from './FitBadge.svelte'
  import Icon from './Icon.svelte'

  const shown = $derived(
    workspace.models.filter(
      (m) => !workspace.settings.hideNonCommercial || !m.spec.licence.nonCommercial || m === workspace.model,
    ),
  )

  function state(m: Model): { text: string; ready: boolean } {
    const { choice } = select(workspace.session, m, workspace.settings.hideNonCommercial)
    const missing = missingBytes(m, choice)
    if (missing > 0) return { text: bytes(missing), ready: false }
    if (m.bundled && m.diskBytes === 0) return { text: 'Included', ready: true }
    return { text: bytes(Math.max(m.diskBytes, neededBytes(m, choice))), ready: true }
  }
</script>

<div class="tt-list" role="radiogroup" aria-label="Models">
  {#each shown as m (m.spec.id)}
    {const download = $derived(downloads.active[m.spec.id])}
    {const now = $derived(state(m))}
    <label class={['tt-row tt-model', { chosen: m === workspace.model }]}>
      <input
        type="radio"
        name="model"
        class="visually-hidden"
        value={m.spec.id}
        checked={workspace.session.model === m.spec.id}
        onchange={() => workspace.chooseModel(m.spec.id)}
      />
      <span class="line">
        <span class="name">{m.spec.name}</span>
        {#if m.spec.licence.nonCommercial}<span class="tt-badge warm">Personal use only</span>{/if}
        <FitBadge fit={fitOf(m, recommendedVariant(m))} />
      </span>
      <span class="line">
        <span class="note">{m.spec.tagline}</span>
        {#if download}
          <span class="size">
            <span class="tt-mini-progress" style:--done={download.total ? download.done / download.total : 0}></span>
            {download.total ? Math.floor((100 * download.done) / download.total) : 0}%
          </span>
        {:else}
          <span class={['size', { ready: now.ready }]} {@attach tip(now.ready ? 'Ready to use' : 'Must be downloaded first')}>
            <Icon name={now.ready ? 'check' : 'download'} size={11} />{now.text}
            <span class="visually-hidden">{now.ready ? 'ready to use' : 'to download'}</span>
          </span>
        {/if}
      </span>
    </label>
  {/each}
</div>
