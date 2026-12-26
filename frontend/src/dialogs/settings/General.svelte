<script lang="ts">
  import { workspace } from '../../state/workspace.svelte'
  import Switch from './Switch.svelte'

  const s = $derived(workspace.settings)
  /** For testers. Nobody else sees it, unless it is on: then it must be possible to turn it off. */
  const offerKeepTags = workspace.settings.debugTab || workspace.settings.keepTags
  const themes = [
    ['auto', 'System'],
    ['light', 'Light'],
    ['dark', 'Dark'],
  ]
</script>

<fieldset class="tt-setting">
  <legend>Theme</legend>
  <div class="btn-group" role="group">
    {#each themes as [value, label] (value)}
      <input
        type="radio"
        class="btn-check"
        name="theme"
        id="theme-{value}"
        checked={s.theme === value}
        onchange={() => workspace.saveSettings({ theme: value })}
      />
      <label class="btn btn-choice" for="theme-{value}">{label}</label>
    {/each}
  </div>
</fieldset>
<Switch
  label="Play while generating"
  checked={s.autoplay}
  onchange={(autoplay) => workspace.saveSettings({ autoplay })}
/>
<Switch
  label="Tidy text"
  hint="Writes out numbers, leaves out emoji and formatting"
  checked={s.tidy}
  onchange={(tidy) => workspace.saveSettings({ tidy })}
/>
{#if offerKeepTags}
  <Switch
    label="Keep sound tags"
    hint="The model may read unknown tags aloud"
    checked={s.keepTags}
    onchange={(keepTags) => workspace.saveSettings({ keepTags })}
  />
{/if}
<Switch
  label="Trim silence"
  checked={!s.keepSilence}
  onchange={(trim) => workspace.saveSettings({ keepSilence: !trim })}
/>
<Switch
  label="Pause between parts"
  checked={!s.noGaps}
  onchange={(pause) => workspace.saveSettings({ noGaps: !pause })}
/>
<Switch
  label="Hide “Personal use only” voices"
  help="Turn on if you publish or sell clips"
  checked={s.hideNonCommercial}
  onchange={(hideNonCommercial) => workspace.saveSettings({ hideNonCommercial })}
/>
