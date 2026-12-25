<script lang="ts">
  import { tip } from '../lib/tip'
  import { sampler } from '../state/sampler.svelte'
  import Icon, { type IconName } from './Icon.svelte'

  interface Props {
    /** What the sampler calls this sound. */
    name: string
    label: string
    icon?: IconName
    blocker?: string // why it cannot be heard now. What is heard already can always be stopped.
    class?: string
    onclick: () => void
  }
  let { name, label, icon = 'play', blocker = '', class: classes = 'btn btn-soft btn-sm', onclick }: Props = $props()

  const loading = $derived(sampler.loading === name)
  const active = $derived(loading || sampler.playing === name)
  const reason = $derived(active ? '' : blocker)
</script>

<!-- aria-disabled keeps the button reachable, so that the tip can say why it does nothing. -->
<button
  type="button"
  class={[classes, { disabled: reason }]}
  aria-disabled={reason !== ''}
  onclick={() => !reason && onclick()}
  {@attach tip(reason)}
>
  <Icon name={loading ? 'hourglass' : active ? 'square' : icon} size={13} />{loading ? 'Getting ready' : active ? 'Stop' : label}
</button>
