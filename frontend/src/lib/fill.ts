import type * as core from '$go/core/models.js'
import type { Check, Clip, Job, Machine, Microphones, Model, Outlook, Preset, Presets, Request, Settings, Setup, Spec, Take, Trace } from './types'

// Turns the generated types, where every list may be null, into the ones the
// screen uses.

const list = <T>(v: T[] | null | undefined): T[] => v ?? []

function map<T>(v: { [_ in string]?: T } | null | undefined): Record<string, T> {
  return (v ?? {}) as Record<string, T>
}

function spec(s: core.ModelSpec): Spec {
  return {
    ...s,
    licence: { ...s.licence, summary: list(s.licence.summary) },
    languages: list(s.languages),
    controls: list(s.controls).map((c) => ({ ...c, options: list(c.options) })),
    tags: list(s.tags),
    tips: list(s.tips),
    variants: list(s.variants).map((v) => ({ ...v, languages: list(v.languages), needs: list(v.needs), defaults: map(v.defaults) })),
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
  return { ...m, spec: spec(m.spec), fit: map(m.fit), measured: map(m.measured), installed: list(m.installed), partial: map(m.partial), tagNames: list(m.tagNames) }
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

export function microphones(m: core.Microphones): Microphones {
  return { ...m, list: list(m.list) }
}

export function take(t: core.Take): Take {
  return { ...t, findings: list(t.findings), peaks: list(t.peaks) }
}

export function outlook(o: core.Outlook): Outlook {
  return { ...o, notes: list(o.notes) }
}

function setup(s: core.Setup): Setup {
  return { ...s, blend: list(s.blend), settings: map(s.settings) }
}

export function preset(p: core.Preset): Preset {
  return { ...p, setup: setup(p.setup) }
}

export function presets(p: core.Presets): Presets {
  return { list: list(p.list).map(preset), damaged: list(p.damaged) }
}

export const items = list
