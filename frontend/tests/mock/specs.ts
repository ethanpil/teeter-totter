import type { ModelSpec } from '$go/core/models.js'

/** The descriptions of the app itself. */
export const specs = Object.values(import.meta.glob<ModelSpec>('../../../catalog/*.json', { eager: true, import: 'default' }))
