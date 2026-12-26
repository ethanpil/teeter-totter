<script lang="ts">
  import { tip } from '../../lib/tip'

  interface Props {
    label: string
    help?: string
    hint?: string // in place of help: only on hover and on keyboard focus
    checked: boolean
    onchange: (on: boolean) => void
  }
  let { label, help = '', hint = '', checked, onchange }: Props = $props()

  const id = $props.id()
</script>

<div class="tt-setting switch">
  <div class="form-check form-switch" {@attach tip(hint)}>
    <input
      {id}
      class="form-check-input"
      type="checkbox"
      {checked}
      aria-describedby={help || hint ? `${id}-help` : undefined}
      onchange={(e) => onchange(e.currentTarget.checked)}
    />
    <label class="form-check-label" for={id}>{label}</label>
  </div>
  {#if help}<small id="{id}-help">{help}</small>
  {:else if hint}<span id="{id}-help" hidden>{hint}</span>{/if}
</div>
