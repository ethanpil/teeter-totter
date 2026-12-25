<script lang="ts">
  let { seed, onchange }: { seed: number | null; onchange: (seed: number | null) => void } = $props()

  const id = $props.id()
  const top = 2 ** 31 - 1
  const random = () => Math.floor(Math.random() * top)

  function typed(e: Event & { currentTarget: HTMLInputElement }) {
    const n = Math.floor(e.currentTarget.valueAsNumber)
    if (Number.isFinite(n)) onchange(Math.min(top, Math.max(0, n)))
    else e.currentTarget.valueAsNumber = seed ?? 0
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
</div>
