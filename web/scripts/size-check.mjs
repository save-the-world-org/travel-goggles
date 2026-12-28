// Fails the build when the glasses' first load is 300 KB or more transferred, or 15 requests or more. It counts
// index.html, every file the built page links (scripts, styles, icons, preloads), the wearables manifest, and the
// one API call the home screen makes (/v1/airports, allowed 2 KB). Sizes are uncompressed, as the Go service sends
// them.
import { readFileSync, statSync } from 'node:fs'

const dist = new URL('../dist/', import.meta.url)
const MAX_BYTES = 300 * 1024
const MAX_REQUESTS = 15
const API_ALLOWANCE = 2 * 1024

const html = readFileSync(new URL('index.html', dist), 'utf8')
const linked = [...html.matchAll(/(?:src|href)="\/([^"]+)"/g)].map((m) => m[1])
const files = ['index.html', ...new Set(linked), '.well-known/meta-wearables-manifest.json']

let bytes = API_ALLOWANCE
const rows = []
for (const f of files) {
  const size = statSync(new URL(f, dist)).size
  bytes += size
  rows.push(`${String(size).padStart(8)}  ${f}`)
}
rows.push(`${String(API_ALLOWANCE).padStart(8)}  /v1/airports (allowance)`)
const requests = files.length + 1

console.log(rows.join('\n'))
console.log(`first load: ${(bytes / 1024).toFixed(1)} KB in ${requests} requests (limits: under 300 KB, under 15)`)
if (bytes >= MAX_BYTES || requests >= MAX_REQUESTS) {
  console.error('size check failed: the glasses need the first load under 300 KB and 15 requests')
  process.exit(1)
}
