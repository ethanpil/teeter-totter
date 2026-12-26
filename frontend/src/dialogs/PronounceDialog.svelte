<script lang="ts">
  import { tick } from 'svelte'
  import Dialog from '../components/Dialog.svelte'
  import { baseLanguage, findPronunciation } from '../lib/spec'
  import type { Pronunciation } from '../lib/types'
  import { editor } from '../state/editor.svelte'
  import { ui } from '../state/ui.svelte'
  import { workspace } from '../state/workspace.svelte'

  interface Props {
    word: string
    /** Of the entry to change, "" for all languages. Left out for a new word. */
    language?: string
  }
  let { word: initial, language: listed }: Props = $props()

  const id = $props.id()
  const spec = $derived(workspace.model!.spec)
  const spoken = baseLanguage(workspace.selection!.choice.language)
  /** "" while the model does not know the language of the text. */
  const language = $derived(listed || (spoken === 'und' ? '' : spoken))
  const list = $derived(workspace.settings.pronunciations)
  // svelte-ignore state_referenced_locally
  const old = findPronunciation(list, initial, listed === undefined ? [language, ''] : [listed])

  // svelte-ignore state_referenced_locally
  let word = $state(initial)
  let say = $state(old?.say ?? '')
  let ipa = $state(old?.ipa ?? '')
  let everywhere = $state(true)
  // svelte-ignore state_referenced_locally
  let anyLanguage = $state(old ? old.language === '' : language === '')
  let ipaBox: HTMLInputElement

  const cleanIPA = $derived(ipa.trim().replace(/^[/[]|[/\]]$/g, ''))
  const canHere = $derived(spec.capabilities.phonemes && cleanIPA !== '')
  const ready = $derived(word.trim() !== '' && (everywhere ? say.trim() !== '' || cleanIPA !== '' : canHere || say.trim() !== ''))

  // English sounds; other languages can be typed or pasted.
  const sounds = [
    ['ˈ', 'stress next'], ['ə', 'about'], ['ɪ', 'sit'], ['iː', 'see'], ['ɛ', 'bed'], ['æ', 'cat'],
    ['ʌ', 'cup'], ['ɑː', 'father'], ['ɒ', 'British hot'], ['ɔː', 'saw'], ['ʊ', 'good'], ['uː', 'moon'], ['ɜː', 'bird'],
    ['eɪ', 'day'], ['aɪ', 'my'], ['ɔɪ', 'boy'], ['oʊ', 'go'], ['aʊ', 'now'], ['θ', 'think'], ['ð', 'this'],
    ['ʃ', 'she'], ['ʒ', 'vision'], ['tʃ', 'chair'], ['dʒ', 'jam'], ['ŋ', 'sing'], ['j', 'yes'], ['ɹ', 'red'],
  ] // prettier-ignore

  async function add(sound: string) {
    const start = ipaBox.selectionStart ?? ipa.length
    ipa = ipa.slice(0, start) + sound + ipa.slice(ipaBox.selectionEnd ?? ipa.length)
    await tick()
    ipaBox.focus()
    ipaBox.setSelectionRange(start + sound.length, start + sound.length)
  }

  async function save(e: SubmitEvent) {
    e.preventDefault()
    if (!ready) return
    if (everywhere) {
      const entry: Pronunciation = { word: word.trim(), say: say.trim(), ipa: cleanIPA, language: anyLanguage ? '' : language }
      const others = list.filter((p) => p !== old && !(p.word === entry.word && p.language === entry.language))
      if (!(await workspace.saveSettings({ pronunciations: [...others, entry] }))) return // the entry stays for another try
    } else {
      editor.handle?.insert(canHere ? `[${word.trim()}](/${cleanIPA}/)` : say.trim())
    }
    ui.close()
  }
</script>

<Dialog title="{old ? 'Edit' : 'Add'} pronunciation" onclose={() => ui.close()}>
  <form {id} class="tt-form" onsubmit={save}>
    <div>
      <label class="form-label" for="{id}-word">Word</label>
      <input id="{id}-word" class="form-control" maxlength="80" data-autofocus={initial ? undefined : ''} bind:value={word} />
    </div>
    <div>
      <label class="form-label" for="{id}-say">Sounds like</label>
      <input
        id="{id}-say"
        class="form-control"
        maxlength="120"
        placeholder="yoh-SEM-uh-tee"
        data-autofocus={initial ? '' : undefined}
        bind:value={say}
      />
    </div>
    <div>
      <label class="form-label" for="{id}-ipa">IPA (optional)</label>
      <input
        id="{id}-ipa"
        class="form-control"
        maxlength="120"
        placeholder="joʊˈsɛmɪti"
        bind:this={ipaBox}
        bind:value={ipa}
        aria-describedby={spec.capabilities.phonemes ? undefined : `${id}-ipa-help`}
      />
      {#if !spec.capabilities.phonemes}<small id="{id}-ipa-help">{spec.name} can't read IPA</small>{/if}
      <details>
        <summary>IPA symbols</summary>
        <div class="tt-sounds">
          {#each sounds as [sound, example] (sound)}
            <button type="button" onclick={() => add(sound)}><b>{sound}</b><small>{example}</small></button>
          {/each}
        </div>
      </details>
    </div>
    <fieldset>
      <legend class="form-label">Use it</legend>
      <div class="form-check">
        <input id="{id}-all" class="form-check-input" type="radio" name="{id}-where" checked={everywhere} onchange={() => (everywhere = true)} />
        <label class="form-check-label" for="{id}-all">Everywhere</label>
      </div>
      <div class="form-check">
        <input id="{id}-here" class="form-check-input" type="radio" name="{id}-where" checked={!everywhere} onchange={() => (everywhere = false)} />
        <label class="form-check-label" for="{id}-here">At the cursor</label>
      </div>
    </fieldset>
    {#if everywhere && language}
      <div class="form-check form-switch">
        <input id="{id}-any" class="form-check-input" type="checkbox" bind:checked={anyLanguage} />
        <label class="form-check-label" for="{id}-any">All languages</label>
      </div>
    {/if}
  </form>
  {#snippet footer()}
    <button type="button" class="btn btn-soft" onclick={() => ui.close()}>Cancel</button>
    <button type="submit" form={id} class="btn btn-primary" disabled={!ready}>{everywhere ? 'Save' : 'Insert'}</button>
  {/snippet}
</Dialog>
