<script lang="ts">
  import Icon from '../../components/Icon.svelte'
  import { focusFirst } from '../../lib/focus'
  import { recorder } from '../../state/recorder.svelte'

  let { onrecord }: { onrecord: () => void } = $props()
</script>

<div id="voice-drop" class="tt-voice-page" data-file-drop-target>
  <p class="tt-hint">Recordings stay on this computer</p>
  <div class="tt-ways">
    <button type="button" onclick={onrecord} {@attach focusFirst}>
      <Icon name="mic" size={28} />
      <strong>Record</strong>
    </button>
    <button type="button" disabled={recorder.adding} onclick={() => recorder.openFile()}>
      <Icon name="folder" size={28} />
      <strong>{recorder.adding ? 'Opening…' : 'Open file'}</strong>
      <span>WAV or MP3 · One voice · 10–30 s</span>
    </button>
  </div>
</div>
