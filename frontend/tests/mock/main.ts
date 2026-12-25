import { Backend } from './backend'
import { connect } from './transport'

const backend = new Backend(new URLSearchParams(location.search))
connect(backend)
Object.assign(window, { mock: backend })
await import('../../src/main')
