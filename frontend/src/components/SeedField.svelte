<script lang="ts">
  import { tip } from '../lib/tip'

  interface Props {
    seed: number | null // null = a new one for each clip
    /** Of the clip in the player, if this model made it. */
    heard?: number
    onchange: (seed: number | null) => void
  }
  let { seed, heard, onchange }: Props = $props()

  const id = $props.id()
  const top = 2 ** 31 - 1
  const random = () => Math.floor(Math.random() * top)

  function typed(e: Event & { currentTarget: HTMLInputElement }) {
    const n = Math.floor(e.currentTarget.valueAsNumber)
    const used = Number.isFinite(n) ? Math.min(top, Math.max(0, n)) : (seed ?? 0)
    e.currentTarget.valueAsNumber = used // the field is only redrawn when the seed changes
    onchange(used)
  }
</script>

<div class="tt-control">
  <div class="form-check form-switch">
    <input
      {id}
      class="form-check-input"
      type="checkbox"
      checked={seed !== null}
      onchange={(e) => onchange(e.currentTarget.checked ? random() : null)}
    />
    <label class="form-check-label" for={id}>Same result every time</label>
  </div>
  {#if seed !== null}
    <div class="tt-seed">
      <label for="{id}-seed">Seed</label>
      <input id="{id}-seed" type="number" class="form-control form-control-sm" min="0" max={top} value={seed} onchange={typed} />
      <button type="button" class="btn btn-sm btn-soft" onclick={() => onchange(random())}>New</button>
    </div>
  {:else}
    <small>Each clip sounds a little different.</small>
  {/if}
  {#if heard !== undefined && heard !== seed}
    <button
      type="button"
      class="btn btn-sm btn-soft tt-keep-seed"
      onclick={() => onchange(heard)}
      {@attach tip('Takes the seed of the clip in the player. The same text and settings then sound like that clip again.')}
      >Keep the sound of this clip</button
    >
  {/if}
</div>
