import { Events, Stream } from '@wailsio/runtime'
import { HistoryService, ModelService, SettingsService, SynthService, SystemService } from '$go/app/index.js'
import * as fill from './fill'
import type { Choice, DownloadUpdate, FilesDropped, Job, Machine, MoveProgress, Request, Settings } from './types'

/** Everything the screen asks of the Go side, with lists that are never null. */
export const api = {
  models: {
    list: async () => fill.items(await ModelService.List()).map(fill.model),
    status: async (id: string) => fill.model(await ModelService.Status(id)),
    plan: (id: string, c: Choice) => ModelService.Plan(id, c),
    download: (id: string, c: Choice) => ModelService.Download(id, c),
    cancelDownload: (id: string) => ModelService.CancelDownload(id),
    acceptTerms: (id: string) => ModelService.AcceptTerms(id),
    remove: (id: string, c: Choice) => ModelService.Remove(id, c),
    measure: (id: string, c: Choice) => ModelService.Measure(id, c),
    reload: async () => fill.items(await ModelService.Reload()),
    openCatalogFolder: () => ModelService.OpenCatalogFolder(),
  },
  synth: {
    check: async (r: Request) => fill.check(await SynthService.Check(r)),
    generate: (r: Request) => SynthService.Generate(r),
    cancel: (job: string) => SynthService.Cancel(job),
    redo: (clip: string, section: number, newSeed: boolean) => SynthService.Redo(clip, section, newSeed),
    pauseLive: (paused: boolean) => SynthService.PauseLive(paused),
    stopLive: () => SynthService.StopLive(),
    setVolume: (v: number) => SynthService.SetVolume(v),
  },
  history: {
    list: async () => fill.items(await HistoryService.List()).map(fill.clip),
    info: () => HistoryService.Info(),
    get: async (id: string) => fill.clip(await HistoryService.Get(id)),
    rename: async (id: string, name: string) => fill.clip(await HistoryService.Rename(id, name)),
    remove: (ids: string[]) => HistoryService.Delete(ids),
    saveCopy: (id: string) => HistoryService.SaveCopy(id),
    showInFolder: (id: string) => HistoryService.ShowInFolder(id),
    openFolder: () => HistoryService.OpenFolder(),
  },
  settings: {
    get: async () => fill.settings(await SettingsService.Get()),
    save: async (s: Settings) => fill.settings(await SettingsService.Save(s)),
    uiState: () => SettingsService.UIState(),
    saveUIState: (json: string) => SettingsService.SaveUIState(json),
    chooseHistoryFolder: async () => fill.settings(await SettingsService.ChooseHistoryFolder()),
    chooseModelsFolder: async (move: boolean) => fill.settings(await SettingsService.ChooseModelsFolder(move)),
  },
  system: {
    info: () => SystemService.Info(),
    machine: async () => fill.machine(await SystemService.Machine()),
    recheck: async () => fill.machine(await SystemService.Recheck()),
    openText: () => SystemService.OpenText(),
    readText: (path: string) => SystemService.ReadText(path),
    openLink: (url: string) => SystemService.OpenLink(url),
    checkUpdate: () => SystemService.CheckUpdate(),
    lookForUpdate: () => SystemService.LookForUpdate(),
    licences: () => SystemService.Licences(),
  },
}

export interface Handlers {
  job(j: Job): void
  download(d: DownloadUpdate): void
  models(id: string): void
  moving(p: MoveProgress): void
  history(id: string): void
  machine(m: Machine): void
  dark(dark: boolean): void
  filesDropped(f: FilesDropped): void
  level(seconds: number, peak: number): void
}

/** Subscribes to everything Go sends by itself. Returns the way to stop. */
export function listen(on: Handlers): () => void {
  const off = [
    Events.On('job', (e) => on.job(fill.job(e.data))),
    Events.On('download', (e) => on.download(e.data)),
    Events.On('models', (e) => on.models(e.data)),
    Events.On('models:moving', (e) => on.moving(e.data)),
    Events.On('history', (e) => on.history(e.data)),
    Events.On('machine', (e) => on.machine(fill.machine(e.data))),
    Events.On('system:dark', (e) => on.dark(e.data)),
    Events.On('files:dropped', (e) => on.filesDropped({ ...e.data, files: fill.items(e.data.files) })),
  ]
  const levels = Stream('levels')
  levels.onmessage = (e) => {
    const [seconds, peak] = new Float32Array(e.data as ArrayBuffer)
    on.level(seconds, peak)
  }
  return () => {
    off.forEach((stop) => stop())
    levels.close()
  }
}
