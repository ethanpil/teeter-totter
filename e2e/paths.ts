import path from 'node:path'

export const root = path.resolve(import.meta.dirname, '..')
/** The app under test; TT_APP points to another build. */
export const program = path.resolve(process.env.TT_APP ?? path.join(root, 'build/out/teeter-totter-server'))
/** Real model files, in the folder layout of the app. */
export const testModels = path.join(root, 'third_party/test-models')
