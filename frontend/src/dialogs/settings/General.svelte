<script lang="ts">
  import { workspace } from '../../state/workspace.svelte'
  import Switch from './Switch.svelte'

  const s = $derived(workspace.settings)
  const themes = [
    ['auto', 'Same as system'],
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
  label="Play while the clip is being made"
  help="You hear the first part as soon as it is ready."
  checked={s.autoplay}
  onchange={(autoplay) => workspace.saveSettings({ autoplay })}
/>
<Switch
  label="Tidy English text before speaking"
  help="Writes out prices, dates, abbreviations and web addresses. The text you typed does not change."
  checked={s.tidy}
  onchange={(tidy) => workspace.saveSettings({ tidy })}
/>
<Switch
  label="Hand sound tags over exactly as typed"
  help="Normally a tag such as [laugh] is changed to the form the model knows, or left out if it has no such sound."
  checked={s.keepTags}
  onchange={(keepTags) => workspace.saveSettings({ keepTags })}
/>
<Switch
  label="Shorten the silence around each part"
  help="Models often leave silence at the start and end. Off keeps the silence as the model made it."
  checked={!s.keepSilence}
  onchange={(shorten) => workspace.saveSettings({ keepSilence: !shorten })}
/>
<Switch
  label="Leave a short pause between parts"
  help="Long texts are spoken in parts. Pauses you type, such as [pause 1s], are always kept."
  checked={!s.noGaps}
  onchange={(pause) => workspace.saveSettings({ noGaps: !pause })}
/>
<Switch
  label="Hide voices for personal use only"
  help="Also hides voices whose licence is not clear. Turn this on if you publish or sell what you make."
  checked={s.hideNonCommercial}
  onchange={(hideNonCommercial) => workspace.saveSettings({ hideNonCommercial })}
/>
