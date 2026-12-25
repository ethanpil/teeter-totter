<script lang="ts">
  import { duration, memory } from '../lib/format'
  import type { SectionTrace } from '../lib/types'
  import type { Report } from '../state/jobs.svelte'

  let { report }: { report: Report | undefined } = $props()

  const trace = $derived(report?.trace)
  const facts = $derived(
    trace
      ? [
          ['Loading the model', duration(trace.loadSecs)],
          ['First sound after', duration(trace.firstSound)],
          ['Most memory used', memory(trace.peakMemory)],
          ['Processor threads', String(trace.threads)],
          ['Settings', trace.settings],
        ]
      : [],
  )
  /** Taking in a recording is worth a word, looking up a ready-made voice is not. */
  const preparation = (s: SectionTrace) => ((s.prepareSecs ?? 0) >= 0.1 ? `, after ${duration(s.prepareSecs!)} to take in the voice` : '')
</script>

{#if !report}
  <p class="tt-empty">Make a clip to see exactly what the model received, how long it took and how much memory it used.</p>
{:else}
  <div class="tt-debug">
    <h3>{report.title}</h3>
    {#if report.error}<pre class="error">{report.error}</pre>{/if}
    {#if trace}
      <dl>
        {#each facts as [name, value] (name)}<dt>{name}</dt><dd>{value || 'none'}</dd>{/each}
      </dl>
      {#each trace.sections as s, i (i)}
        <h4>
          Part {i + 1}
          <small>{duration(s.audioSecs)} of speech in {duration(s.spentSecs)}{s.tokens ? `, ${s.tokens} tokens` : ''}{preparation(s)}</small>
        </h4>
        <dl>
          <dt>Your text</dt><dd>{s.source}</dd>
          <dt>Sent</dt><dd><code>{s.sent}</code></dd>
          {#if s.phonemes}<dt>Phonemes</dt><dd><code>{s.phonemes}</code></dd>{/if}
          {#if s.notes.length}<dt>Notes</dt><dd>{s.notes.join('\n')}</dd>{/if}
        </dl>
      {/each}
    {:else if !report.error}
      <p class="tt-empty">No details were kept for this clip.</p>
    {/if}
  </div>
{/if}
