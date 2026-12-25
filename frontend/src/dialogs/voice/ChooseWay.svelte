<script lang="ts">
  import Icon from '../../components/Icon.svelte'
  import { focusFirst } from '../../lib/focus'
  import { recorder } from '../../state/recorder.svelte'

  let { onrecord }: { onrecord: () => void } = $props()
</script>

<div id="voice-drop" class="tt-voice-page" data-file-drop-target>
  <h3 tabindex="-1" {@attach focusFirst}>How do you want to start?</h3>
  <p>
    10 to 30 seconds of speech are enough for a copy of a voice. The recording stays on this computer, and you can delete it at any
    time.
  </p>
  <div class="tt-ways">
    <button type="button" onclick={onrecord}>
      <Icon name="mic" size={28} />
      <strong>Record</strong>
      <span>Read a short text aloud. You need a microphone and a quiet room.</span>
    </button>
    <button type="button" disabled={recorder.adding} onclick={() => recorder.openFile()}>
      <Icon name="folder" size={28} />
      <strong>{recorder.adding ? 'Reading the file' : 'Open a file'}</strong>
      <span>Use a WAV or MP3 file with one voice and no music, 10 to 30 seconds long. You can also drop it here.</span>
    </button>
  </div>
</div>
