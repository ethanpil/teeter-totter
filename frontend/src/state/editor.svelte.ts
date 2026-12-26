import { placesOf } from '../lib/issues'
import type { Edit, Issue } from '../lib/types'

/** What the rest of the screen can do with the text box. */
export interface EditorHandle {
  /** Puts text at the cursor, in place of any selection. */
  insert(text: string): void
  selected(): string
  /** Makes changes that were worked out for the given text, as far as they still fit. */
  change(text: string, edits: Edit[]): void
  show(from: number, to: number): void
  /** Puts the cursor at the end of the text. */
  focus(): void
}

class EditorRef {
  handle = $state.raw<EditorHandle>()

  /** Fixes an issue everywhere it was found in the checked text. */
  fix(issue: Issue, checked: string) {
    this.handle?.change(checked, placesOf(issue, checked.length))
  }
}

export const editor = new EditorRef()
