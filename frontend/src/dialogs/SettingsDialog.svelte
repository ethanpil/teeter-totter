<script lang="ts">
  import Dialog from '../components/Dialog.svelte'
  import { ui } from '../state/ui.svelte'
  import About from './settings/About.svelte'
  import Computer from './settings/Computer.svelte'
  import Files from './settings/Files.svelte'
  import General from './settings/General.svelte'
  import Words from './settings/Words.svelte'

  let { page = 'general' }: { page?: string } = $props()

  const id = $props.id()
  const pages = [
    { id: 'general', label: 'General', body: General },
    { id: 'files', label: 'Files and folders', body: Files },
    { id: 'words', label: 'Pronunciation', body: Words },
    { id: 'computer', label: 'This computer', body: Computer },
    { id: 'about', label: 'Updates and about', body: About },
  ]
  // svelte-ignore state_referenced_locally
  let current = $state.raw(pages.find((p) => p.id === page) ?? pages[0])
  const Body = $derived(current.body)

  function onkeydown(e: KeyboardEvent) {
    const at = pages.indexOf(current)
    const to = { ArrowDown: at + 1, ArrowUp: at - 1 }[e.key]
    if (to === undefined) return
    e.preventDefault()
    current = pages[(to + pages.length) % pages.length]
    document.getElementById(`${id}-${current.id}`)?.focus()
  }
</script>

<Dialog title="Settings" onclose={() => ui.close()} size="large">
  <div class="tt-settings">
    <div role="tablist" aria-orientation="vertical" aria-label="Settings pages" tabindex="-1" {onkeydown}>
      {#each pages as p (p.id)}
        <button
          type="button"
          role="tab"
          id="{id}-{p.id}"
          aria-selected={p === current}
          aria-controls="{id}-page"
          tabindex={p === current ? 0 : -1}
          data-autofocus={p === current ? '' : undefined}
          onclick={() => (current = p)}>{p.label}</button
        >
      {/each}
    </div>
    <div class="page" role="tabpanel" id="{id}-page" aria-labelledby="{id}-{current.id}"><Body /></div>
  </div>
</Dialog>
