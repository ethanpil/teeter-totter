<script lang="ts">
  import Dialog from '../components/Dialog.svelte'
  import { baseLanguage, findPronunciation, languageName } from '../lib/spec'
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

  function add(sound: string) {
    const { selectionStart, selectionEnd } = ipaBox
    ipa = ipa.slice(0, selectionStart ?? ipa.length) + sound + ipa.slice(selectionEnd ?? ipa.length)
    ipaBox.focus()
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

<Dialog title="Teach a pronunciation" onclose={() => ui.close()}>
  <form {id} class="tt-form" onsubmit={save}>
    <div>
      <label class="form-label" for="{id}-word">Word</label>
      <input id="{id}-word" class="form-control" maxlength="80" data-autofocus={initial ? undefined : ''} bind:value={word} />
    </div>
    <div>
      <label class="form-label" for="{id}-say">Say it like</label>
      <input
        id="{id}-say"
        class="form-control"
        maxlength="120"
        placeholder="yoh-SEM-uh-tee"
        data-autofocus={initial ? '' : undefined}
        bind:value={say}
        aria-describedby="{id}-say-help"
      />
      <small id="{id}-say-help">Spell it the way it sounds. This works with every model.</small>
    </div>
    <div>
      <label class="form-label" for="{id}-ipa">Exact sounds (optional)</label>
      <input
        id="{id}-ipa"
        class="form-control"
        maxlength="120"
        placeholder="joʊˈsɛmɪti"
        bind:this={ipaBox}
        bind:value={ipa}
        aria-describedby="{id}-ipa-help"
      />
      <small id="{id}-ipa-help">
        The phonetic alphabet (IPA), as in a dictionary.
        {spec.capabilities.phonemes ? `${spec.name} can read it.` : `${spec.name} cannot read it, but other models can.`}
      </small>
      <details>
        <summary>Symbols for English sounds</summary>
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
        <label class="form-check-label" for="{id}-all">Every time this word appears</label>
      </div>
      <div class="form-check">
        <input id="{id}-here" class="form-check-input" type="radio" name="{id}-where" checked={!everywhere} onchange={() => (everywhere = false)} />
        <label class="form-check-label" for="{id}-here">Only at the cursor</label>
      </div>
    </fieldset>
    {#if everywhere && language}
      <div class="form-check form-switch">
        <input id="{id}-any" class="form-check-input" type="checkbox" bind:checked={anyLanguage} />
        <label class="form-check-label" for="{id}-any">Also in other languages than {languageName(spec, language)}</label>
      </div>
    {/if}
  </form>
  {#snippet footer()}
    <button type="button" class="btn btn-soft" onclick={() => ui.close()}>Cancel</button>
    <button type="submit" form={id} class="btn btn-primary" disabled={!ready}>{everywhere ? 'Save' : 'Insert'}</button>
  {/snippet}
</Dialog>
