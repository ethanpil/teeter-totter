<script lang="ts">
  import Dialog from '../components/Dialog.svelte'
  import Icon from '../components/Icon.svelte'
  import Menu, { type MenuItem } from '../components/Menu.svelte'
  import { api } from '../lib/api'
  import { count } from '../lib/format'
  import { changesOf, requestFor } from '../lib/setup'
  import { languageName } from '../lib/spec'
  import type { Outlook, Preset } from '../lib/types'
  import { compare } from '../state/compare.svelte'
  import { presets } from '../state/presets.svelte'
  import { ui } from '../state/ui.svelte'
  import { workspace } from '../state/workspace.svelte'

  /** What Go says about each preset, by id. */
  let looks = $state.raw<Record<string, Outlook>>({})

  $effect(() => {
    void examine(presets.list)
  })
  async function examine(list: Preset[]) {
    const found = await ui.try("Couldn't check the presets", () =>
      Promise.all(list.map(async (p) => [p.id, await api.synth.outlook(requestFor(p.setup, '', workspace.settings))] as const)),
    )
    if (found && list === presets.list) looks = Object.fromEntries(found)
  }

  const known = (p: Preset) => workspace.models.find((m) => m.spec.id === p.setup.model)?.spec
  const summary = (p: Preset) => {
    const spec = known(p)
    return [looks[p.id]?.voiceName || p.voiceName, p.modelName, ...(spec ? [languageName(spec, p.setup.language), ...changesOf(p.setup, spec)] : [])].filter(Boolean).join(' · ')
  }

  /** What is in the way. */
  function trouble(p: Preset): string {
    const look = looks[p.id]
    if (!look?.trouble || look.trouble === 'text') return ''
    if (look.trouble === 'describe') return 'No voice description'
    if (look.trouble === 'memory') return look.problem
    // A second sentence gives advice for the main screen, such as "Choose another model."
    const end = look.problem.lastIndexOf('. ')
    return end < 0 ? look.problem : look.problem.slice(0, end)
  }

  const actions = (p: Preset): MenuItem[] => [
    { label: 'Add to Compare', icon: 'columns', run: () => compare.add(p.setup, p) },
    { label: 'Update to current settings', icon: 'arrowRepeat', disabled: p === presets.active, run: () => presets.update(p) },
    { label: 'Rename', icon: 'pencil', run: () => ui.open({ kind: 'rename-preset', preset: p }) },
    { label: 'Delete', icon: 'trash', danger: true, run: () => ui.open({ kind: 'delete-preset', preset: p }) },
  ]
  const use = (p: Preset) => presets.apply(p) && ui.close()
</script>

<Dialog title="Presets" onclose={() => ui.close()}>
  {#if presets.problem}
    <p class="tt-note bad"><Icon name="warning" size={14} /><span>{presets.problem.message}</span></p>
  {/if}
  <ul class="tt-presets">
    {#each presets.list as p (p.id)}
      <li>
        <div class="what">
          <strong>{p.name}</strong>
          <span>{summary(p)}</span>
          {#if trouble(p)}<span class="warn">{trouble(p)}</span>{/if}
        </div>
        {#if p === presets.active}
          <span class="in-use"><Icon name="check" size={13} />In use</span>
        {:else}
          <button type="button" class="btn btn-soft btn-sm" disabled={!known(p)} aria-label="Use {p.name}" onclick={() => use(p)}>Use</button>
        {/if}
        <Menu items={actions(p)} label="More for {p.name}" class="btn btn-quiet btn-icon"><Icon name="dots" size={14} /></Menu>
      </li>
    {:else}
      {#if !presets.problem}<li class="tt-empty">No presets yet</li>{/if}
    {/each}
  </ul>
  {#if presets.damaged.length}
    <div class="tt-note">
      <Icon name="warning" size={14} />
      <div>
        <p>Couldn't read {count(presets.damaged.length, 'preset file')}</p>
        <ul>
          {#each presets.damaged as id (id)}
            <li>{id}.json <button type="button" class="btn btn-link" onclick={() => presets.remove(id)}>Delete file</button></li>
          {/each}
        </ul>
      </div>
    </div>
  {/if}
  {#snippet footer()}
    <button type="button" class="btn btn-quiet first" onclick={() => ui.try("Couldn't open the folder", () => api.presets.openFolder())}>
      <Icon name="folder" size={14} />Open folder
    </button>
    <button type="button" class="btn btn-soft" data-autofocus onclick={() => ui.close()}>Close</button>
  {/snippet}
</Dialog>
