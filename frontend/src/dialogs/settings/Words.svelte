<script lang="ts">
  import Icon from '../../components/Icon.svelte'
  import type { Pronunciation } from '../../lib/types'
  import { ui } from '../../state/ui.svelte'
  import { workspace } from '../../state/workspace.svelte'
  import { languageName } from '../../lib/spec'

  const words = $derived([...workspace.settings.pronunciations].sort((a, b) => a.word.localeCompare(b.word)))
  const remove = (p: Pronunciation) => workspace.saveSettings({ pronunciations: workspace.settings.pronunciations.filter((x) => x !== p) })
</script>

<p>The app says these words your way, with every model.</p>
{#if words.length}
  <table class="tt-words">
    <thead><tr><th>Word</th><th>Say it like</th><th>Exact sounds</th><th>Language</th><th><span class="visually-hidden">Actions</span></th></tr></thead>
    <tbody>
      {#each words as p (p.word + p.language)}
        <tr>
          <td>{p.word}</td>
          <td>{p.say}</td>
          <td>{p.ipa}</td>
          <td>{p.language && workspace.model ? languageName(workspace.model.spec, p.language) : 'All'}</td>
          <td>
            <button type="button" class="btn btn-quiet btn-icon" aria-label="Change {p.word}" onclick={() => ui.open({ kind: 'pronounce', word: p.word, language: p.language })}><Icon name="pencil" size={13} /></button>
            <button type="button" class="btn btn-quiet btn-icon" aria-label="Remove {p.word}" onclick={() => remove(p)}><Icon name="trash" size={13} /></button>
          </td>
        </tr>
      {/each}
    </tbody>
  </table>
{:else}
  <p class="tt-empty">No words yet. Names and foreign words are good candidates.</p>
{/if}
<button type="button" class="btn btn-soft btn-sm" onclick={() => ui.open({ kind: 'pronounce', word: '' })}><Icon name="plus" size={12} />Add a word</button>
