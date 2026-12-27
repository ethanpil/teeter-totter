<script lang="ts">
  import { controlHelp, controlValue, unitOf } from '../lib/format'
  import { fitToControl } from '../lib/spec'
  import { tip } from '../lib/tip'
  import type { Control } from '../lib/types'
  import Icon from './Icon.svelte'

  interface Props {
    control: Control
    value: number
    /** Where the control stands when nothing was changed. */
    normal: number
    onchange: (value: number) => void
    onreset: () => void
  }
  let { control, value, normal, onchange, onreset }: Props = $props()

  const id = $props.id()
  const help = $derived(controlHelp(control, normal))
  const shown = $derived(controlValue(control, value))
  let text = $derived(value.toString())

  function reset() {
    onreset()
    document.getElementById(id)?.focus() // the button is about to disappear
  }

  function typed() {
    const n = Number(text.replace(',', '.'))
    if (text.trim() !== '' && Number.isFinite(n)) onchange(fitToControl(control, n))
    text = value.toString()
  }
</script>

<!-- Always there, so nothing moves when it becomes usable. -->
{#snippet undo()}
  <button
    type="button"
    class="btn btn-quiet btn-icon undo"
    disabled={value === normal}
    aria-label="Reset {control.label}"
    onclick={reset}
    {@attach tip(control.type === 'range' ? `Reset to ${controlValue(control, normal)}` : 'Reset')}><Icon name="undo" size={11} /></button
  >
{/snippet}

<div class="tt-control">
  <span id="{id}-help" hidden>{help}</span>
  {#if control.type === 'toggle'}
    <div class="head">
      <div class="form-check form-switch" {@attach tip(control.help)}>
        <input
          {id}
          class="form-check-input"
          type="checkbox"
          checked={value !== 0}
          aria-describedby="{id}-help"
          onchange={(e) => onchange(e.currentTarget.checked ? 1 : 0)}
        />
        <label class="form-check-label" for={id}>{control.label}</label>
      </div>
      {@render undo()}
    </div>
  {:else if control.type === 'select'}
    <div class="head">
      <label for={id} {@attach tip(control.help)}>{control.label}</label>
      {@render undo()}
    </div>
    <select {id} class="form-select form-select-sm" {value} aria-describedby="{id}-help" onchange={(e) => onchange(Number(e.currentTarget.value))}>
      {#each control.options as o, i (i)}<option value={o.value}>{o.label}</option>{/each}
    </select>
  {:else}
    <div class="head">
      <label for={id} {@attach tip(control.help)}>{control.label}</label>
      {@render undo()}
      <span class={['number', { changed: value !== normal }]}>
        <input
          type="text"
          inputmode="decimal"
          aria-label="{control.label}, exact value"
          bind:value={text}
          onchange={typed}
          onkeydown={(e) => e.key === 'Enter' && typed()}
        />{unitOf(control)}
      </span>
    </div>
    <input
      {id}
      type="range"
      class="form-range"
      style:--at="{(100 * (value - control.min)) / (control.max - control.min || 1)}%"
      min={control.min}
      max={control.max}
      step={control.step}
      {value}
      aria-valuetext={shown}
      aria-describedby="{id}-help"
      oninput={(e) => onchange(Number(e.currentTarget.value))}
      ondblclick={onreset}
    />
  {/if}
</div>
