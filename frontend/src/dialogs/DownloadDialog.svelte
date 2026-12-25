<script lang="ts">
  import { onMount } from 'svelte'
  import Dialog from '../components/Dialog.svelte'
  import FitBadge from '../components/FitBadge.svelte'
  import Icon from '../components/Icon.svelte'
  import { api } from '../lib/api'
  import { bytes, capital, count } from '../lib/format'
  import { cloningDownload, findVoice, fitOf, languageName } from '../lib/spec'
  import type { Choice, DownloadPlan, Model } from '../lib/types'
  import { downloads } from '../state/downloads.svelte'
  import { ui } from '../state/ui.svelte'
  import { workspace } from '../state/workspace.svelte'
  import TermsText from './TermsText.svelte'

  let { model, choice }: { model: Model; choice: Choice } = $props()

  const spec = $derived(model.spec)
  const voice = $derived(findVoice(spec, choice.voice))
  const variant = $derived(spec.variants.find((v) => v.id === choice.variant))
  /** The part of the download that only cloned voices need. */
  const copying = $derived(choice.cloning ? cloningDownload(model, choice) : 0)
  /** What this download is for, when the model comes in pieces. */
  const covers = $derived(
    [
      spec.files.some((f) => f.voices.length) && voice ? `voice ${voice.name}` : '',
      copying > 0 ? `speaking with your own voices (${bytes(copying)})` : '',
      spec.files.some((f) => f.languages.length || f.voices.length) ? languageName(spec, choice.language) : '',
      spec.variants.length > 1 ? variant?.label.toLowerCase() : '',
    ]
      .filter(Boolean)
      .join(', '),
  )
  const licence = $derived(voice?.licence ? { name: voice.licence, url: voice.licenceUrl } : spec.licence)
  const askTerms = $derived(Boolean(spec.licence.terms) && !model.termsAccepted)

  let plan = $state.raw<DownloadPlan>()
  let agreed = $state(false)
  let working = $state(false)

  onMount(async () => {
    plan = await ui.try('The download could not be prepared', () => api.models.plan(spec.id, choice))
    if (!plan) ui.close()
  })

  async function start() {
    working = true
    if (askTerms) {
      try {
        await api.models.acceptTerms(spec.id)
      } catch (e) {
        working = false
        ui.fail(e, 'Your answer could not be saved')
        return
      }
      await workspace.refreshModel(spec.id)
    }
    ui.close()
    await downloads.start(spec.id, choice)
  }
</script>

<Dialog title="Download {spec.name}" onclose={() => ui.close()} size={askTerms ? 'large' : 'small'}>
  <p>{spec.description}</p>
  <dl class="tt-facts">
    {#if covers}<dt>For</dt><dd>{capital(covers)}</dd>{/if}
    <dt>Size</dt>
    <dd>{plan ? `${bytes(plan.bytes)} in ${count(plan.files, 'file')}` : 'Checking'}</dd>
    <dt>Free space</dt>
    <dd>{plan ? bytes(plan.freeBytes) : 'Checking'}</dd>
    <dt>This computer</dt>
    <dd><FitBadge fit={fitOf(model, choice.variant)} /></dd>
    <dt>Licence</dt>
    <dd>
      {#if licence.url}
        {const url = $derived(licence.url)}
        <button type="button" class="btn btn-link" onclick={() => ui.try('The link could not be opened', () => api.system.openLink(url))}>{licence.name}</button>
      {:else}{licence.name}{/if}
      {#if voice?.nonCommercial || spec.licence.nonCommercial}<span class="tt-badge warm">Personal use only</span>
      {:else if voice?.licenceUnsure}<span class="tt-badge warm">Licence unclear</span>{/if}
    </dd>
  </dl>
  {#if plan && !plan.fits}
    <p class="tt-note bad">
      <Icon name="warning" size={14} />
      <span>There is not enough free space. Free some up, or choose another models folder in Settings.</span>
    </p>
  {/if}
  {#if askTerms}
    <TermsText licence={spec.licence} />
  {/if}
  {#snippet footer()}
    {#if askTerms}
      <div class="form-check first">
        <input id="agree" class="form-check-input" type="checkbox" bind:checked={agreed} />
        <label class="form-check-label" for="agree">I have read these terms and accept them</label>
      </div>
    {/if}
    <button type="button" class="btn btn-soft" onclick={() => ui.close()}>Not now</button>
    <button
      type="button"
      class="btn btn-primary"
      data-autofocus
      disabled={!plan?.fits || working || (askTerms && !agreed)}
      onclick={start}>Download {plan ? bytes(plan.bytes) : ''}</button
    >
  {/snippet}
</Dialog>
