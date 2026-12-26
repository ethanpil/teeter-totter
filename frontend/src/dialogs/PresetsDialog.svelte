<script lang="ts">
  import Dialog from '../components/Dialog.svelte'
  import Icon from '../components/Icon.svelte'
  import Menu, { type MenuItem } from '../components/Menu.svelte'
  import { api } from '../lib/api'
  import { count, sentences } from '../lib/format'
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
    const found = await ui.try('The presets could not be checked', () =>
      Promise.all(list.map(async (p) => [p.id, await api.synth.outlook(requestFor(p.setup, '', workspace.settings))] as const)),
    )
    if (found && list === presets.list) looks = Object.fromEntries(found)
  }

  const known = (p: Preset) => workspace.models.find((m) => m.spec.id === p.setup.model)?.spec
  const summary = (p: Preset) => {
    const spec = known(p)
    return [looks[p.id]?.voiceName || p.voiceName, p.modelName, ...(spec ? [languageName(spec, p.setup.language), ...changesOf(p.setup, spec)] : [])].filter(Boolean).join(', ')
  }

  /** What is in the way, and what happens then. */
  function trouble(p: Preset): string {
    const look = looks[p.id]
    if (!look?.trouble || look.trouble === 'text') return ''
    const advice: Partial<Record<Outlook['trouble'], string>> = {
      model: 'You can only delete this preset, or keep it in case the model comes back.',
      choice: 'Use it to get the rest, choose something else, and update the preset.',
      describe: 'Use it, describe the voice, and update the preset.',
      download: 'Use it to go on to the download.',
    }
    const instead = advice[look.trouble]
    if (!instead) return look.problem
    if (look.trouble === 'describe') return instead // it says the same as the problem
    // A second sentence of a problem gives advice for the main screen, such as "Choose another model."
    const end = look.problem.lastIndexOf('. ')
    return sentences(end < 0 ? look.problem : look.problem.slice(0, end + 1), instead)
  }

  const actions = (p: Preset): MenuItem[] => [
    { label: 'Add to Compare', icon: 'columns', run: () => compare.add(p.setup, p) },
    { label: 'Update with the present settings', icon: 'arrowRepeat', disabled: p === presets.active, run: () => presets.update(p) },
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
      {#if !presets.problem}<li class="tt-empty">No presets yet. Set up a voice on the main screen and save it from the Presets menu.</li>{/if}
    {/each}
  </ul>
  {#if presets.damaged.length}
    <div class="tt-note">
      <Icon name="warning" size={14} />
      <div>
        <p>{count(presets.damaged.length, 'preset file')} cannot be read. The other presets are fine.</p>
        <ul>
          {#each presets.damaged as id (id)}
            <li>{id}.json <button type="button" class="btn btn-link" onclick={() => presets.remove(id)}>Delete this file</button></li>
          {/each}
        </ul>
      </div>
    </div>
  {/if}
  {#snippet footer()}
    <button type="button" class="btn btn-quiet first" onclick={() => ui.try('The folder could not be opened', () => api.presets.openFolder())}>
      <Icon name="folder" size={14} />Open the folder
    </button>
    <button type="button" class="btn btn-soft" data-autofocus onclick={() => ui.close()}>Close</button>
  {/snippet}
</Dialog>
