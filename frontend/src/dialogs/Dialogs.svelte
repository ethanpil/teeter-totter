<script lang="ts">
  import { ui } from '../state/ui.svelte'
  import { workspace } from '../state/workspace.svelte'
  import AddVoiceDialog from './AddVoiceDialog.svelte'
  import DeleteDialog from './DeleteDialog.svelte'
  import DeleteVoiceDialog from './DeleteVoiceDialog.svelte'
  import DownloadDialog from './DownloadDialog.svelte'
  import ErrorDialog from './ErrorDialog.svelte'
  import LicencesDialog from './LicencesDialog.svelte'
  import PronounceDialog from './PronounceDialog.svelte'
  import RemoveModelDialog from './RemoveModelDialog.svelte'
  import RenameDialog from './RenameDialog.svelte'
  import RenameVoiceDialog from './RenameVoiceDialog.svelte'
  import SettingsDialog from './SettingsDialog.svelte'
  import WelcomeDialog from './WelcomeDialog.svelte'

  const dialog = $derived(ui.dialog)
</script>

{#if dialog}
  {#if dialog.kind === 'welcome'}<WelcomeDialog />
  {:else if dialog.kind === 'settings'}<SettingsDialog page={dialog.page} />
  {:else if dialog.kind === 'download' && workspace.model && workspace.selection}
    <DownloadDialog model={workspace.model} choice={workspace.selection.choice} />
  {:else if dialog.kind === 'pronounce'}<PronounceDialog word={dialog.word} language={dialog.language} />
  {:else if dialog.kind === 'rename'}<RenameDialog clip={dialog.clip} />
  {:else if dialog.kind === 'delete'}<DeleteDialog clip={dialog.clip} />
  {:else if dialog.kind === 'remove-model'}<RemoveModelDialog id={dialog.model} />
  {:else if dialog.kind === 'licences'}<LicencesDialog />
  {:else if dialog.kind === 'add-voice'}<AddVoiceDialog />
  {:else if dialog.kind === 'rename-voice'}<RenameVoiceDialog voice={dialog.voice} />
  {:else if dialog.kind === 'delete-voice'}<DeleteVoiceDialog voice={dialog.voice} />
  {/if}
{/if}
{#if ui.error}<ErrorDialog title={ui.error.title} problem={ui.error.problem} />{/if}
