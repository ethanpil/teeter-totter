<script lang="ts">
  import { ui } from '../state/ui.svelte'
  import { workspace } from '../state/workspace.svelte'
  import AddVoiceDialog from './AddVoiceDialog.svelte'
  import DeleteDialog from './DeleteDialog.svelte'
  import DeletePresetDialog from './DeletePresetDialog.svelte'
  import DeleteVoiceDialog from './DeleteVoiceDialog.svelte'
  import DownloadDialog from './DownloadDialog.svelte'
  import ErrorDialog from './ErrorDialog.svelte'
  import LicencesDialog from './LicencesDialog.svelte'
  import PresetsDialog from './PresetsDialog.svelte'
  import PronounceDialog from './PronounceDialog.svelte'
  import RemoveModelDialog from './RemoveModelDialog.svelte'
  import RenameDialog from './RenameDialog.svelte'
  import RenamePresetDialog from './RenamePresetDialog.svelte'
  import RenameVoiceDialog from './RenameVoiceDialog.svelte'
  import SavePresetDialog from './SavePresetDialog.svelte'
  import SettingsDialog from './SettingsDialog.svelte'
  import WelcomeDialog from './WelcomeDialog.svelte'

  const dialog = $derived(ui.dialog)
  /** What a download is for: the model and voice on the main screen, or another one from Compare. */
  const wanted = $derived.by(() => {
    if (dialog?.kind !== 'download') return undefined
    const model = dialog.model ? workspace.models.find((m) => m.spec.id === dialog.model) : workspace.model
    const choice = dialog.choice ?? workspace.selection?.choice
    return model && choice && { model, choice }
  })
</script>

{#if dialog}
  {#if dialog.kind === 'welcome'}<WelcomeDialog />
  {:else if dialog.kind === 'settings'}<SettingsDialog page={dialog.page} />
  {:else if wanted}<DownloadDialog model={wanted.model} choice={wanted.choice} />
  {:else if dialog.kind === 'pronounce'}<PronounceDialog word={dialog.word} language={dialog.language} />
  {:else if dialog.kind === 'rename'}<RenameDialog clip={dialog.clip} />
  {:else if dialog.kind === 'delete'}<DeleteDialog clip={dialog.clip} />
  {:else if dialog.kind === 'remove-model'}<RemoveModelDialog id={dialog.model} />
  {:else if dialog.kind === 'licences'}<LicencesDialog />
  {:else if dialog.kind === 'add-voice'}<AddVoiceDialog />
  {:else if dialog.kind === 'rename-voice'}<RenameVoiceDialog voice={dialog.voice} />
  {:else if dialog.kind === 'delete-voice'}<DeleteVoiceDialog voice={dialog.voice} />
  {:else if dialog.kind === 'presets'}<PresetsDialog />
  {:else if dialog.kind === 'save-preset'}<SavePresetDialog setup={dialog.setup} modelName={dialog.modelName} voiceName={dialog.voiceName} />
  {:else if dialog.kind === 'rename-preset'}<RenamePresetDialog preset={dialog.preset} />
  {:else if dialog.kind === 'delete-preset'}<DeletePresetDialog preset={dialog.preset} />
  {/if}
{/if}
{#if ui.error}<ErrorDialog title={ui.error.title} problem={ui.error.problem} />{/if}
