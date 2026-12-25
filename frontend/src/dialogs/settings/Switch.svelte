<script lang="ts">
  interface Props {
    label: string
    help?: string
    checked: boolean
    onchange: (on: boolean) => void
  }
  let { label, help = '', checked, onchange }: Props = $props()

  const id = $props.id()
</script>

<div class="tt-setting">
  <div class="form-check form-switch">
    <input
      {id}
      class="form-check-input"
      type="checkbox"
      {checked}
      aria-describedby={help ? `${id}-help` : undefined}
      onchange={(e) => onchange(e.currentTarget.checked)}
    />
    <label class="form-check-label" for={id}>{label}</label>
  </div>
  {#if help}<small id="{id}-help">{help}</small>{/if}
</div>
