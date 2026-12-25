<script lang="ts">
  import { bytes, capital, count } from '../lib/format'
  import { filterVoices, languageName, ownName, personalUseOnly, voiceDownloads } from '../lib/spec'
  import { memoryOf } from '../lib/session'
  import { tip } from '../lib/tip'
  import type { Model, Voice } from '../lib/types'
  import { openVoiceDialog } from '../state/recorder.svelte'
  import { voices } from '../state/voices.svelte'
  import { workspace } from '../state/workspace.svelte'
  import BlendEditor from './BlendEditor.svelte'
  import Icon from './Icon.svelte'
  import MyVoices from './MyVoices.svelte'
  import VoiceDetails from './VoiceDetails.svelte'

  let { model }: { model: Model } = $props()

  const everyLanguage = '*'
  const maxBlend = 5
  const spec = $derived(model.spec)
  const selection = $derived(workspace.selection!)
  const hide = $derived(workspace.settings.hideNonCommercial)
  const designing = $derived(workspace.designing)

  let search = $state('')
  let gender = $state('')
  let everywhere = $state(false)
  // The list follows the spoken language until another one is picked here.
  let picked = $derived(selection.choice.language)
  const language = $derived(everywhere ? everyLanguage : picked)

  function showLanguage(value: string) {
    everywhere = value === everyLanguage
    if (!everywhere) picked = value
  }

  /** Only languages that some voices do not speak are worth a filter. */
  const perLanguage = $derived(!designing && spec.languages.length > 1 && spec.voices.some((v) => v.languages.length > 0))
  const genders = $derived(new Set(designing ? [] : spec.voices.map((v) => v.gender).filter(Boolean)))
  const filter = $derived({ search, gender, language: perLanguage && language !== everyLanguage ? language : '', hideNonCommercial: hide })
  const found = $derived(designing ? [] : filterVoices(spec, filter))
  const hidden = $derived(hide && !designing ? filterVoices(spec, { ...filter, hideNonCommercial: false }).length - found.length : 0)
  const downloads = $derived(voiceDownloads(model, selection.choice.variant, selection.choice.language))
  const mem = $derived(memoryOf(workspace.session, spec.id))
  const mine = $derived(spec.capabilities.cloning ? voices.list.filter((v) => v.name.toLowerCase().includes(search.trim().toLowerCase())) : [])

  const searching = $derived(search.trim() !== '')
  /** What may bring a voice back when none matches. */
  const wayOut = $derived(
    [filter.language && 'another language', gender && 'any gender', searching && 'a shorter search'].filter(Boolean).join(' or '),
  )

  /** Voices are picked for a blend, so each row is a switch instead of a choice. */
  const mixing = $derived(workspace.mixing)
  const inUse = (v: Voice) => (mixing ? mem.blend.some((b) => b.voice === v.id) : v.id === selection.choice.voice)
  /** The name of the voice in use when the filters hide it, or "". */
  const outOfSight = $derived.by(() => {
    if (!selection.clone) return !mixing && selection.voice && !found.some(inUse) ? selection.voice.name : ''
    const own = voices.find(selection.clone)
    return own && !mine.includes(own) ? ownName(spec, own.name) : ''
  })

  function choose(v: Voice) {
    if (!mixing) workspace.chooseVoice(v)
    else if (inUse(v)) workspace.setBlend(mem.blend.filter((b) => b.voice !== v.id))
    else workspace.setBlend([...mem.blend, { voice: v.id, weight: 0.5 }])
  }

  function clearFilters() {
    search = gender = ''
    showLanguage(selection.choice.language)
  }

  let list: HTMLDivElement
  $effect(() => {
    void [selection.choice.voice, selection.clone]
    list.querySelector('input:checked')?.closest('.tt-row')?.scrollIntoView({ block: 'nearest' })
  })
</script>

<section class="tt-voices" aria-label="Voices">
  <div class="tt-filters">
    <h2>Voices {#if !designing}<small>{found.length + mine.length}</small>{/if}</h2>
    {#if spec.capabilities.cloning}
      <button type="button" class="btn btn-sm btn-soft" onclick={openVoiceDialog}><Icon name="plus" size={12} />Add a voice</button>
    {/if}
    {#if !designing}
      <label class={['tt-search', { wide: spec.capabilities.cloning }]}>
        <Icon name="search" size={12} />
        <span class="visually-hidden">Search voices</span>
        <input type="search" class="form-control form-control-sm" placeholder="Search" bind:value={search} />
      </label>
    {/if}
    {#if perLanguage}
      <select
        class="form-select form-select-sm"
        aria-label="Show voices for language"
        value={language}
        onchange={(e) => showLanguage(e.currentTarget.value)}
      >
        <option value={everyLanguage}>All languages</option>
        {#each spec.languages as l (l.code)}<option value={l.code}>{l.name}</option>{/each}
      </select>
    {/if}
    {#if genders.size > 1}
      <select class={['form-select form-select-sm', { wide: !perLanguage }]} aria-label="Show voices by gender" bind:value={gender}>
        <option value="">Any gender</option>
        {#each [...genders].sort() as g (g)}<option value={g}>{capital(g)}</option>{/each}
      </select>
    {/if}
  </div>

  {#if spec.capabilities.blend}<BlendEditor {spec} {mem} />{/if}

  {#if outOfSight}
    <p class="tt-in-use">
      <strong>{outOfSight}</strong> is still the voice in use. The filters only change this list.
      <button type="button" class="btn btn-link" onclick={clearFilters}>Show the voice</button>
    </p>
  {/if}

  <div bind:this={list} class="tt-list grow" role={mixing ? 'group' : 'radiogroup'} aria-label="Voices">
    {#if spec.capabilities.cloning}
      <MyVoices {model} shown={mine} />
      {#if found.length || (spec.voices.length && !searching)}<h3 class="tt-group">Ready-made voices</h3>{/if}
    {/if}
    {#each found as v (v.id)}
      {const chosen = $derived(inUse(v))}
      {const size = $derived(downloads.get(v.id) ?? 0)}
      <div class={['tt-voice', { chosen }]}>
        <label class="tt-row">
          <!-- Two elements, because a checked box that becomes a radio button unchecks the others. -->
          {#if mixing}
            <input
              type="checkbox"
              class="visually-hidden"
              checked={chosen}
              disabled={!chosen && (size > 0 || mem.blend.length >= maxBlend)}
              onchange={() => choose(v)}
            />
          {:else}
            <input type="radio" name="voice" class="visually-hidden" checked={chosen} onchange={() => choose(v)} />
          {/if}
          <span class="line">
            <span class="name">{v.name}</span>
            {#if personalUseOnly(v)}
              <span
                class="tt-badge warm"
                {@attach tip(
                  v.nonCommercial
                    ? 'The licence of this voice does not allow commercial use.'
                    : 'The licence of this voice is not clear. Treat it as personal use only.',
                )}>{v.nonCommercial ? 'Personal use only' : 'Licence unclear'}</span
              >
            {/if}
            <span class="note">
              {[language === everyLanguage && v.languages.length ? languageName(spec, v.languages[0]) : '', v.gender, v.quality]
                .filter(Boolean)
                .join(', ')}
            </span>
            {#if size > 0}<span class="size"><Icon name="download" size={11} />{bytes(size)}</span>{/if}
            {#if mixing}<span class="mix"><Icon name={chosen ? 'check' : 'plus'} size={13} /></span>{/if}
          </span>
        </label>
        {#if chosen && !mixing}<VoiceDetails {spec} voice={v} speaker={selection.speaker} />{/if}
      </div>
    {:else}
      {#if designing}
        <p class="tt-empty">
          {spec.voices.length ? 'This version' : 'This model'} has no ready-made voices. It makes one from your description, on the right.
        </p>
      {:else if !searching || !mine.length}
        <p class="tt-empty">No voice matches.{wayOut ? ` Try ${wayOut}.` : ''}</p>
      {/if}
    {/each}
    {#if hidden > 0}
      <p class="tt-empty">
        {count(hidden, 'voice')} for personal use only {hidden === 1 ? 'is' : 'are'} hidden.
        <button type="button" class="btn btn-link" onclick={() => workspace.saveSettings({ hideNonCommercial: false })}>Show</button>
      </p>
    {/if}
  </div>
</section>
