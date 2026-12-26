<script lang="ts">
  import ListenButton from '../../components/ListenButton.svelte'
  import { focusFirst } from '../../lib/focus'
  import { count } from '../../lib/format'
  import { baseLanguage, languageName } from '../../lib/spec'
  import { maxName, suggestName, trialText, type VoiceForm } from '../../lib/takes'
  import type { Take } from '../../lib/types'
  import { jobs } from '../../state/jobs.svelte'
  import { recorder } from '../../state/recorder.svelte'
  import { sampler } from '../../state/sampler.svelte'
  import { ui } from '../../state/ui.svelte'
  import { workspace } from '../../state/workspace.svelte'

  let { take, form = $bindable(), onback }: { take: Take; form: VoiceForm; onback: () => void } = $props()

  const id = $props.id()
  const spec = $derived(workspace.model!.spec)
  const spoken = $derived(workspace.selection!.choice.language)

  const languages = $derived.by(() => {
    const cloning = workspace.models.filter((m) => m.spec.capabilities.cloning)
    const codes = [...recorder.scripts.map((s) => s.language), ...cloning.flatMap((m) => m.spec.languages.map((l) => l.code))].map(baseLanguage)
    return [...new Set(codes)].map((code) => ({ code, name: languageName(spec, code) })).sort((a, b) => a.name.localeCompare(b.name))
  })

  const name = $derived(form.name ?? suggestName(take.source))
  const words = $derived(form.words ?? trialText(spoken))
  /** "" when nothing tells: the model may be set to a language that no voice can be copied in. */
  const language = $derived.by(() => {
    const guess = form.languages[take.id] ?? baseLanguage(take.language || spoken)
    return languages.some((l) => l.code === guess) ? guess : ''
  })
  const agreed = $derived(form.agreed[take.id] ?? false)
  let working = $state(false)

  const cannotHear = $derived(jobs.previewBlocker || (words.trim() ? '' : 'Type some text first'))
  const sound = $derived(`trial ${take.id}`)
  const todo = $derived(!name.trim() ? 'Enter a name' : !language ? 'Choose a language' : !agreed ? 'Confirm your permission' : '')

  const listen = () => sampler.preview(sound, workspace.trial(`take:${take.id}${form.level ? ':level' : ''}`, words.trim()))

  /** Enter in the box for the preview is about the preview. */
  function onkeydown(e: KeyboardEvent) {
    if (e.key !== 'Enter') return
    e.preventDefault()
    if (!cannotHear) void listen()
  }

  async function save(e: SubmitEvent) {
    e.preventDefault()
    if (todo || working) return
    working = true
    const voice = await recorder.create({ take: take.id, name: name.trim(), language, level: form.level, agreed })
    working = false
    if (!voice) return
    ui.close()
    if (spec.capabilities.cloning) workspace.chooseClone(voice)
    ui.toast('Voice saved')
  }
</script>

<form class="tt-voice-page tt-form" onsubmit={save}>
  <div class="tt-form-row">
    <div>
      <label class="form-label" for="{id}-name">Name</label>
      <input id="{id}-name" class="form-control" maxlength={maxName} bind:value={() => name, (v) => (form.name = v)} {@attach focusFirst} />
    </div>
    <div>
      <label class="form-label" for="{id}-language">Language</label>
      <select id="{id}-language" class="form-select" bind:value={() => language, (v) => (form.languages[take.id] = v)}>
        {#if !language}<option value="">Choose language</option>{/if}
        {#each languages as l (l.code)}<option value={l.code}>{l.name}</option>{/each}
      </select>
    </div>
  </div>

  <div class="form-check form-switch">
    <input id="{id}-level" class="form-check-input" type="checkbox" bind:checked={form.level} onchange={() => sampler.stop()} />
    <label class="form-check-label" for="{id}-level">Even out volume</label>
  </div>

  <div>
    <label class="form-label" for="{id}-words">Preview text</label>
    <div class="tt-try">
      <input id="{id}-words" class="form-control" maxlength="200" bind:value={() => words, (v) => (form.words = v)} aria-describedby={jobs.previewBlocker ? `${id}-words-help` : undefined} {onkeydown} />
      <ListenButton
        name={sound}
        label="Preview"
        icon="speech"
        class="btn btn-soft"
        blocker={cannotHear}
        onclick={listen}
      />
    </div>
    {#if jobs.previewBlocker}<small id="{id}-words-help">{jobs.previewBlocker}</small>{/if}
  </div>

  <div class="form-check tt-consent">
    <input id="{id}-agreed" class="form-check-input" type="checkbox" bind:checked={() => agreed, (v) => (form.agreed[take.id] = v)} />
    <label class="form-check-label" for="{id}-agreed">This is my voice, or I have the person's permission to clone it.</label>
    <small>Never use cloned voices to deceive.</small>
  </div>
  {#if recorder.takes.length > 1}<small>{count(recorder.takes.length - 1, 'other recording')} kept</small>{/if}

  <div class="tt-actions">
    <button type="button" class="btn btn-soft first" disabled={working} onclick={onback}>Back</button>
    <p>{todo}</p>
    <button type="submit" class="btn btn-primary wide" disabled={todo !== '' || working}>{working ? 'Saving…' : 'Save voice'}</button>
  </div>
</form>
