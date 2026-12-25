<script lang="ts" module>
  import { trialText } from '../lib/takes'
  import type { ClonedVoice } from '../lib/types'
  import { sampler } from '../state/sampler.svelte'
  import { workspace } from '../state/workspace.svelte'

  const spoken = (v: ClonedVoice) => `voice ${v.id}`
  const recorded = (v: ClonedVoice) => `recording ${v.id}`

  export const hearVoice = (v: ClonedVoice) =>
    sampler.preview(spoken(v), workspace.trial(v.id, trialText(workspace.selection!.choice.language)))
  export const hearRecording = (v: ClonedVoice) => sampler.recording(recorded(v), v.url)
  export const isSpeaking = (v: ClonedVoice) => (sampler.loading || sampler.playing) === spoken(v)
  export const isHeard = (v: ClonedVoice) => [spoken(v), recorded(v)].includes(sampler.loading || sampler.playing)
</script>

<script lang="ts">
  import { duration, when } from '../lib/format'
  import { jobs } from '../state/jobs.svelte'
  import ListenButton from './ListenButton.svelte'

  let { voice }: { voice: ClonedVoice } = $props()
</script>

<div class="tt-voice-details">
  <p>Made {when(voice.created)} from {duration(voice.seconds)} of speech.</p>
  <p class="links">
    <ListenButton
      name={spoken(voice)}
      label="Hear a preview"
      icon="speech"
      class="btn btn-link"
      blocker={jobs.previewBlocker}
      onclick={() => hearVoice(voice)}
    />
    <ListenButton name={recorded(voice)} label="Hear the recording" icon="headphones" class="btn btn-link" onclick={() => hearRecording(voice)} />
  </p>
</div>
