import type * as app from '$go/app/models.js'
import type * as core from '$go/core/models.js'

// Go sends an empty list or map as null. The screen never wants to tell the two
// apart, so api.ts fills them in and these types say so.
type IsList<T> = NonNullable<T> extends unknown[] ? true : string extends keyof NonNullable<T> ? true : false

type Field<T> =
  NonNullable<T> extends (infer U)[]
    ? Solid<U>[]
    : string extends keyof NonNullable<T>
      ? Record<string, Solid<Exclude<NonNullable<T>[keyof NonNullable<T>], undefined>>>
      : T extends object
        ? Solid<T>
        : T

export type Solid<T> = T extends object
  ? { [K in keyof T as IsList<T[K]> extends true ? K : never]-?: Field<T[K]> } & {
      [K in keyof T as IsList<T[K]> extends true ? never : K]: Field<T[K]>
    }
  : T

export type Spec = Solid<core.ModelSpec>
export type Model = Solid<core.ModelStatus>
export type Control = Solid<core.Control>
export type Voice = Solid<core.Voice>
export type SpecFile = Solid<core.File>
export type Request = Solid<core.SynthRequest>
export type Clip = Solid<core.Clip>
export type Trace = Solid<core.JobTrace>
export type Job = Solid<core.JobUpdate>
export type Check = Solid<core.CheckResult>
export type Issue = Solid<core.Issue>
export type Settings = Solid<core.Settings>
export type Machine = Solid<core.Machine>
export type Variant = Solid<core.Variant>
export type Licence = Solid<core.Licence>
export type Take = Solid<core.Take>
export type Microphones = Solid<core.Microphones>
export type Setup = Solid<core.Setup>
export type Preset = Solid<core.Preset>
export type Presets = Solid<core.Presets>
export type Outlook = Solid<core.Outlook>
export type CompareChoice = Solid<core.CompareChoice>
export type { Choice, DownloadUpdate, Edit, Fit, Measurement, Pronunciation, Section, SectionTrace, Tag, VoiceMix } from '$go/core/models.js'
export type { ClonedVoice, NewVoice, ReadingScript, RecordingUpdate, TakeCheck } from '$go/core/models.js'
export type { AppInfo, DownloadPlan, HistoryInfo, MoveProgress, TextFile, Update } from '$go/app/models.js'
export type FilesDropped = Solid<app.FilesDropped>
