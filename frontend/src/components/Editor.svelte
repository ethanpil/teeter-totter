<script lang="ts">
  import { autocompletion, type CompletionContext, type CompletionResult } from '@codemirror/autocomplete'
  import { defaultKeymap, history, historyKeymap } from '@codemirror/commands'
  import { lintKeymap, setDiagnostics, type Diagnostic } from '@codemirror/lint'
  import { Compartment, EditorSelection, EditorState, RangeSetBuilder } from '@codemirror/state'
  import {
    Decoration,
    drawSelection,
    EditorView,
    keymap,
    placeholder,
    ViewPlugin,
    type DecorationSet,
    type ViewUpdate,
  } from '@codemirror/view'
  import { onMount } from 'svelte'
  import { carryOver, closeGap, placesOf } from '../lib/issues'
  import { findMarks, isDeadTag, tagMark, type Vocabulary } from '../lib/markup'
  import type { Check, Edit, Tag } from '../lib/types'
  import { editor, type EditorHandle } from '../state/editor.svelte'

  interface Props {
    value: string
    words: Vocabulary
    tags: Tag[]
    check: Check | undefined
    checkedText: string
    onchange: (text: string) => void
    onsubmit: () => void
  }
  let { value, words, tags, check, checkedText, onchange, onsubmit }: Props = $props()

  let host: HTMLDivElement
  let view = $state.raw<EditorView>()
  const highlighting = new Compartment()

  /** Colours the markup in the part of the text that is on screen. */
  function highlighter(v: Vocabulary) {
    const build = (view: EditorView): DecorationSet => {
      const marks = new RangeSetBuilder<Decoration>()
      const { doc } = view.state
      let done = 0
      for (const r of view.visibleRanges) {
        const from = Math.max(done, doc.lineAt(r.from).from)
        const to = doc.lineAt(r.to).to
        for (const m of findMarks(doc.sliceString(from, to), v, from)) marks.add(m.from, m.to, Decoration.mark({ class: `cm-mark cm-mark-${m.kind}` }))
        done = to
      }
      return marks.finish()
    }
    return ViewPlugin.fromClass(
      class {
        decorations: DecorationSet
        constructor(view: EditorView) {
          this.decorations = build(view)
        }
        update(u: ViewUpdate) {
          if (u.docChanged || u.viewportChanged) this.decorations = build(u.view)
        }
      },
      { decorations: (p) => p.decorations },
    )
  }

  function complete(context: CompletionContext): CompletionResult | null {
    const typed = context.matchBefore(/\[[a-z0-9 .-]*$/i)
    if (!typed) return null
    const pauses = ['500ms', '1s', '2s'].map((t) => ({ label: `[pause ${t}]` }))
    return { from: typed.from, options: [...tags.map((t) => ({ label: tagMark(t.id), info: t.tip })), ...pauses] }
  }

  function apply(v: EditorView, edits: Edit[]) {
    v.dispatch({ changes: edits.map((e) => ({ from: e.start, to: e.end, insert: e.replace })), userEvent: 'input' })
  }

  onMount(() => {
    const v = new EditorView({
      parent: host,
      state: EditorState.create({
        doc: value,
        extensions: [
          history(),
          drawSelection(),
          EditorView.lineWrapping,
          highlighting.of(highlighter(words)),
          autocompletion({ override: [complete], icons: false }),
          placeholder('Type or paste text'),
          keymap.of([
            { key: 'Mod-Enter', run: () => (onsubmit(), true) },
            ...lintKeymap,
            ...historyKeymap,
            ...defaultKeymap,
          ]),
          // Checkers and some browsers want the tabindex spelled out before they count long text as reachable.
          EditorView.contentAttributes.of({ 'aria-label': 'Text to speak', spellcheck: 'true', tabindex: '0' }),
          EditorView.updateListener.of((u) => {
            if (u.docChanged) onchange(u.state.doc.toString())
          }),
        ],
      }),
    })
    view = v
    const handle: EditorHandle = {
      insert(text) {
        v.dispatch(v.state.replaceSelection(text), { scrollIntoView: true, userEvent: 'input' })
        v.focus()
      },
      selected: () => v.state.sliceDoc(v.state.selection.main.from, v.state.selection.main.to),
      change(text, edits) {
        const now = v.state.doc.toString()
        apply(v, carryOver(edits, text, now).map((e) => closeGap(e, now)))
        v.focus()
      },
      show(from, to) {
        const end = v.state.doc.length
        v.dispatch({ selection: EditorSelection.single(Math.min(from, end), Math.min(to, end)), scrollIntoView: true })
        v.focus()
      },
      focus: () => handle.show(v.state.doc.length, v.state.doc.length),
    }
    editor.handle = handle
    return () => {
      editor.handle = undefined
      v.destroy()
    }
  })

  // Text set from outside, such as an opened file. After typing the two are equal.
  $effect(() => {
    if (view && value !== view.state.doc.toString()) {
      view.dispatch({ changes: { from: 0, to: view.state.doc.length, insert: value }, selection: { anchor: 0 }, scrollIntoView: true })
    }
  })

  $effect(() => {
    view?.dispatch({ effects: highlighting.reconfigure(highlighter(words)) })
  })

  // Findings carry positions, so they only fit the exact text that was checked.
  $effect(() => {
    if (!view || !check || checkedText !== view.state.doc.toString()) return
    const found: Diagnostic[] = check.issues.flatMap((i) =>
      placesOf(i, checkedText.length).map((p) => ({
        from: p.start,
        to: p.end,
        severity: i.severity === 'error' || i.severity === 'warning' ? i.severity : 'info',
        message: i.message,
        markClass: isDeadTag(i, checkedText) ? 'cm-mark cm-mark-dead' : undefined,
        actions: i.fix
          ? [{ name: i.fix, apply: (v, start, end) => apply(v, [closeGap({ start, end, replace: p.replace }, v.state.doc.toString())]) }]
          : [],
      })),
    )
    view.dispatch(setDiagnostics(view.state, found))
  })
</script>

<div bind:this={host} class="tt-editor"></div>
