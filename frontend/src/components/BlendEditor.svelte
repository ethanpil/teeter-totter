<script lang="ts">
  import { sentenceList } from '../lib/format'
  import { foreignVoices, shares, type Memory } from '../lib/session'
  import { findVoice, languageName } from '../lib/spec'
  import type { Spec } from '../lib/types'
  import { workspace } from '../state/workspace.svelte'
  import Icon from './Icon.svelte'

  let { spec, mem }: { spec: Spec; mem: Memory } = $props()

  const percent = $derived(shares(mem.blend).map((v) => Math.round(v.weight * 100)))
  const language = $derived(workspace.selection!.choice.language)
  const foreign = $derived(foreignVoices(spec, mem, language).map((v) => v.name))

  function setWeight(voice: string, weight: number) {
    workspace.setBlend(mem.blend.map((v) => (v.voice === voice ? { voice, weight } : v)))
  }
  function remove(voice: string) {
    workspace.setBlend(mem.blend.filter((v) => v.voice !== voice))
  }
</script>

<div class="tt-blend">
  <div class="form-check form-switch">
    <input id="blend" class="form-check-input" type="checkbox" checked={workspace.mixing} onchange={(e) => workspace.switchBlend(e.currentTarget.checked)} />
    <label class="form-check-label" for="blend">Blend voices</label>
  </div>
  {#if workspace.mixing}
    <ul>
      {#each mem.blend as mix, i (mix.voice)}
        {const name = $derived(findVoice(spec, mix.voice)?.name ?? mix.voice)}
        <li>
          <span class="name">{name}</span>
          <input
            type="range"
            class="form-range"
            min="0.05"
            max="1"
            step="0.05"
            value={mix.weight}
            style:--at="{(100 * (mix.weight - 0.05)) / 0.95}%"
            aria-label="Share of {name}"
            aria-valuetext="{percent[i]} percent"
            oninput={(e) => setWeight(mix.voice, Number(e.currentTarget.value))}
          />
          <output>{percent[i]}%</output>
          <button type="button" class="btn btn-quiet btn-icon" aria-label="Remove {name} from the blend" onclick={() => remove(mix.voice)}>
            <Icon name="close" size={11} />
          </button>
        </li>
      {/each}
    </ul>
    {#if mem.blend.length < 2}<p class="tt-hint">Choose more voices in the list below to mix them.</p>{/if}
    {#if foreign.length}
      <p class="tt-hint warn">{sentenceList(foreign)}: not made for {languageName(spec, language)}. Expect a foreign accent.</p>
    {/if}
  {/if}
</div>
