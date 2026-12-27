<script lang="ts">
  import { presets } from '../state/presets.svelte'
  import { ui } from '../state/ui.svelte'
  import { workspace } from '../state/workspace.svelte'
  import Icon from './Icon.svelte'
  import Menu, { type MenuItem } from './Menu.svelte'

  const { active } = $derived(presets)

  const items = $derived<MenuItem[]>([
    ...presets.list.map((p): MenuItem => ({ label: p.name, hint: p.modelName, icon: p === active ? 'check' : 'bookmark', run: () => presets.apply(p) })),
    {
      label: 'Save as preset',
      icon: 'plus',
      apart: true,
      disabled: !presets.present || active !== undefined,
      run: () => ui.open({ kind: 'save-preset', setup: presets.present!, ...workspace.names }),
    },
    { label: 'Manage presets', icon: 'sliders', disabled: !presets.list.length && !presets.damaged.length && !presets.problem, run: () => ui.open({ kind: 'presets' }) },
  ])
  const label = $derived(active ? `Presets: ${active.name}` : 'Presets')
</script>

<Menu {items} {label} tooltip={active ? label : ''} class="btn btn-quiet btn-sm preset">
  <Icon name="bookmark" size={11} /><span class="text">{active?.name ?? 'Presets'}</span><Icon name="chevronDown" size={9} />
</Menu>
