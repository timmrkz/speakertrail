// Where make walks builds the interface for the walks, see
// walks.config.mjs, and where mock.mjs serves it from. A plain module, so
// a walk file reads it without loading vite.config.ts, which is
// TypeScript, into Node itself.
import { fileURLToPath } from 'node:url'

export const outDir = fileURLToPath(new URL('../../node_modules/.walks', import.meta.url))
