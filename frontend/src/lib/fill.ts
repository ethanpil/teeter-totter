import type * as core from '$go/core/models.js'
import type { Check, Clip, Job, Machine, Model, Request, Settings, Spec, Trace } from './types'

// Turns the generated types, where every list may be null, into the ones the
// screen uses.

const list = <T>(v: T[] | null | undefined): T[] => v ?? []

function map<T>(v: { [_ in string]?: T } | null | undefined): Record<string, T> {
  return (v ?? {}) as Record<string, T>
}

function spec(s: core.ModelSpec): Spec {
  return {
    ...s,
    languages: list(s.languages),
    controls: list(s.controls).map((c) => ({ ...c, options: list(c.options) })),
    tags: list(s.tags),
    tips: list(s.tips),
    variants: list(s.variants),
    voices: list(s.voices).map((v) => ({
      ...v,
      languages: list(v.languages),
      speakers: list(v.speakers),
      defaults: map(v.defaults),
      options: map(v.options),
    })),
    sources: map(s.sources),
    files: list(s.files).map((f) => ({
      ...f,
      urls: list(f.urls),
      variants: list(f.variants),
      languages: list(f.languages),
      voices: list(f.voices),
    })),
    options: map(s.options),
  }
}

export function model(m: core.ModelStatus): Model {
  return { ...m, spec: spec(m.spec), fit: map(m.fit), measured: map(m.measured), installed: list(m.installed) }
}

export function request(r: core.SynthRequest): Request {
  return { ...r, blend: list(r.blend), settings: map(r.settings) }
}

function trace(t: core.JobTrace | null | undefined): Trace | null {
  return t ? { ...t, sections: list(t.sections).map((s) => ({ ...s, notes: list(s.notes) })) } : null
}

export function clip(c: core.Clip): Clip {
  return { ...c, request: request(c.request), sections: list(c.sections), trace: trace(c.trace) }
}

export function job(j: core.JobUpdate): Job {
  return { ...j, clip: j.clip && clip(j.clip), trace: trace(j.trace) }
}

export function check(c: core.CheckResult): Check {
  return { ...c, issues: list(c.issues).map((i) => ({ ...i, more: list(i.more) })) }
}

export function settings(s: core.Settings): Settings {
  return { ...s, pronunciations: list(s.pronunciations), acceptedTerms: list(s.acceptedTerms) }
}

export function machine(m: core.Machine): Machine {
  return { ...m, features: list(m.features) }
}

export const items = list
