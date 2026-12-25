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

  const blocker = $derived(jobs.previewBlocker)
  const cannotHear = $derived(blocker || (words.trim() ? '' : 'Type a few words first.'))
  const help = $derived.by(() => {
    if (blocker) return `${blocker} You can save the voice now and hear it later.`
    return cannotHear || `${spec.name} says these words in ${languageName(spec, spoken)}.`
  })
  const sound = $derived(`trial ${take.id}`)
  const todo = $derived(!name.trim() ? 'Give the voice a name.' : !language ? 'Choose the language of the recording.' : !agreed ? 'Tick the box about the permission.' : '')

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
    ui.toast(`${voice.name} is saved in My voices.`)
  }
</script>

<form class="tt-voice-page tt-form" onsubmit={save}>
  <div class="tt-form-row">
    <div>
      <label class="form-label" for="{id}-name">Name</label>
      <input id="{id}-name" class="form-control" maxlength={maxName} bind:value={() => name, (v) => (form.name = v)} {@attach focusFirst} />
    </div>
    <div>
      <label class="form-label" for="{id}-language">Language of the recording</label>
      <select id="{id}-language" class="form-select" bind:value={() => language, (v) => (form.languages[take.id] = v)}>
        {#if !language}<option value="">Choose one</option>{/if}
        {#each languages as l (l.code)}<option value={l.code}>{l.name}</option>{/each}
      </select>
    </div>
  </div>

  <div>
    <div class="form-check form-switch">
      <input id="{id}-level" class="form-check-input" type="checkbox" bind:checked={form.level} onchange={() => sampler.stop()} aria-describedby="{id}-level-help" />
      <label class="form-check-label" for="{id}-level">Even out the loudness</label>
    </div>
    <small id="{id}-level-help" class="indent">Brings the recording to the usual loudness. Switched off, the models get it as it is. The preview lets you compare.</small>
  </div>

  <div>
    <label class="form-label" for="{id}-words">Hear it before you save</label>
    <div class="tt-try">
      <input id="{id}-words" class="form-control" maxlength="200" bind:value={() => words, (v) => (form.words = v)} aria-describedby="{id}-words-help" {onkeydown} />
      <ListenButton
        name={sound}
        label="Hear a preview"
        icon="speech"
        class="btn btn-soft"
        blocker={cannotHear}
        onclick={listen}
      />
    </div>
    <small id="{id}-words-help">{help}</small>
  </div>

  <div class="form-check tt-consent">
    <input id="{id}-agreed" class="form-check-input" type="checkbox" bind:checked={() => agreed, (v) => (form.agreed[take.id] = v)} />
    <label class="form-check-label" for="{id}-agreed">This is my voice, or I have the person's permission to copy it.</label>
  </div>
  {#if recorder.takes.length > 1}<small>{count(recorder.takes.length - 1, 'other take')} will stay until you discard {recorder.takes.length > 2 ? 'them' : 'it'}.</small>{/if}

  <div class="tt-actions">
    <button type="button" class="btn btn-soft first" disabled={working} onclick={onback}>Back</button>
    <p>{todo}</p>
    <button type="submit" class="btn btn-primary wide" disabled={todo !== '' || working}>{working ? 'Saving' : 'Save the voice'}</button>
  </div>
</form>
