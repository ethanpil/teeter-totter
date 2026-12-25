<script lang="ts">
  import { api } from '../lib/api'
  import { resetControls, isChanged } from '../lib/session'
  import { controlDefault, findVariant, languageName, speaks, variantsDiffer, variantsFor } from '../lib/spec'
  import { tip } from '../lib/tip'
  import type { Control, Model } from '../lib/types'
  import { player } from '../state/player.svelte'
  import { ui } from '../state/ui.svelte'
  import { workspace } from '../state/workspace.svelte'
  import ControlField from './ControlField.svelte'
  import Icon from './Icon.svelte'
  import ModelFacts from './ModelFacts.svelte'
  import SeedField from './SeedField.svelte'

  let { model }: { model: Model } = $props()

  const id = $props.id()
  const spec = $derived(model.spec)
  const can = $derived(spec.capabilities)
  const selection = $derived(workspace.selection!)
  const basic = $derived(spec.controls.filter((c) => !c.advanced))
  const advanced = $derived(spec.controls.filter((c) => c.advanced))
  const variant = $derived(findVariant(spec, selection.choice.variant))
  const designing = $derived(workspace.designing)
  const different = $derived(variantsDiffer(spec))
  /** Some variants exist for some languages only. */
  const variantChoice = $derived(variantsFor(spec, selection.choice.language).length > 1)
  const heard = $derived(player.clip?.request.model === spec.id ? player.clip.sections[0]?.seed : undefined)
  let showAdvanced = $state(false)
  const unknownLanguage = 'und' // the code for text that nobody named the language of

  const open = (url: string) => ui.try('The link could not be opened', () => api.system.openLink(url))
</script>

{#snippet field(c: Control)}
  <ControlField
    control={c}
    value={selection.settings[c.id]}
    normal={controlDefault(c, selection.voice, variant)}
    onchange={(v) => workspace.setControl(c, v)}
    onreset={() => workspace.resetControl(c)}
  />
{/snippet}

{#snippet versions()}
  <div class="tt-control">
    <label for="{id}-variant">{different ? 'Version' : 'Quality'}</label>
    <select
      id="{id}-variant"
      class="form-select form-select-sm"
      value={selection.choice.variant}
      aria-describedby="{id}-variant-help"
      onchange={(e) => workspace.chooseVariant(e.currentTarget.value)}
    >
      {#each spec.variants as v (v.id)}
        {const able = $derived(speaks(v, selection.choice.language))}
        <option value={v.id} disabled={!able}>
          {v.label}{!able ? ' (not for this language)' : !different && v.id === model.bestVariant ? ' (best for this computer)' : ''}
        </option>
      {/each}
    </select>
    <small id="{id}-variant-help">{variant?.help}</small>
  </div>
{/snippet}

<aside class="tt-side tt-controls" aria-label="Settings of {spec.name}">
  <header>
    <h2>{spec.name}</h2>
    <button
      type="button"
      class="btn btn-quiet"
      disabled={!isChanged(workspace.session, spec)}
      onclick={() => workspace.update((s) => resetControls(s, spec))}
      {@attach tip('Put all settings of this model back to normal')}><Icon name="undo" size={13} />Reset</button
    >
  </header>
  <p class="about">{spec.description}</p>

  {#if model.problem}<p class="tt-note bad"><Icon name="stop" size={14} /><span>{model.problem}</span></p>{/if}
  {#if workspace.fit && workspace.fit.level !== 'good'}
    <p class="tt-note {workspace.fit.level === 'slow' ? '' : 'bad'}"><Icon name="warning" size={14} /><span>{workspace.fit.message}</span></p>
  {/if}
  {#if spec.notice}<p class="tt-notice"><Icon name="info" size={12} /><span>{spec.notice}</span></p>{/if}
  {#if workspace.notes.length}
    <div class="tt-note kept" role="status">
      <Icon name="info" size={14} />
      <div>{#each workspace.notes as n (n)}<p>{n}</p>{/each}</div>
      <button type="button" class="btn btn-quiet btn-icon" aria-label="Hide this note" onclick={() => (workspace.notes = [])}><Icon name="close" size={11} /></button>
    </div>
  {/if}

  {#if different}{@render versions()}{/if}

  {#if can.instructions || designing}
    <div class="tt-control">
      <label for="{id}-instruction">{designing ? 'Describe the voice' : 'Instructions'}</label>
      <textarea
        id="{id}-instruction"
        class="form-control"
        rows="3"
        maxlength="1000"
        placeholder={designing ? 'A warm, low voice of an older man, speaking slowly' : 'Say it slowly and calmly, like a bedtime story'}
        value={designing ? workspace.memory.description : workspace.memory.instruction}
        oninput={(e) => workspace.remember({ [designing ? 'description' : 'instruction']: e.currentTarget.value })}
      ></textarea>
    </div>
  {/if}

  {#if spec.languages.length > 1}
    <div class="tt-control">
      <label for="{id}-language">Language</label>
      <select
        id="{id}-language"
        class="form-select form-select-sm"
        value={selection.choice.language}
        onchange={(e) => workspace.chooseLanguage(e.currentTarget.value)}
      >
        {#each spec.languages as l (l.code)}<option value={l.code}>{l.name}</option>{/each}
      </select>
      {#if selection.choice.language === unknownLanguage}
        <small>The model finds the language out from the text. Choose it yourself if words sound wrong.</small>
      {/if}
    </div>
  {:else}
    <p class="tt-fact"><span>Language</span><span>{languageName(spec, selection.choice.language)}</span></p>
  {/if}

  {#if !different && variantChoice}{@render versions()}{/if}

  {#each basic as c (spec.id + c.id)}{@render field(c)}{/each}

  {#if advanced.length || can.seed}
    <button type="button" class="tt-disclosure" aria-expanded={showAdvanced} onclick={() => (showAdvanced = !showAdvanced)}>
      <Icon name="chevronRight" size={11} />Advanced
    </button>
    {#if showAdvanced}
      {#each advanced as c (spec.id + c.id)}{@render field(c)}{/each}
      {#if can.seed}<SeedField seed={workspace.memory.seed} {heard} onchange={(seed) => workspace.remember({ seed })} />{/if}
    {/if}
  {/if}

  <ModelFacts {model} {variant} />

  {#if spec.tips.length}
    <h3>Tips</h3>
    <ul class="tips">{#each spec.tips as t (t)}<li>{t}</li>{/each}</ul>
  {/if}

  <h3>Licence and links</h3>
  <p class="links">
    <button type="button" class="btn btn-link" onclick={() => open(spec.licence.url)}>{spec.licence.name}</button>
    {#if spec.homepage}<button type="button" class="btn btn-link" onclick={() => open(spec.homepage)}>Model page</button>{/if}
  </p>
  {#if spec.licence.attribution}<p class="small">{spec.licence.attribution}</p>{/if}
</aside>
