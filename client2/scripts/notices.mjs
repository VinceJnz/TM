import { readFileSync, readdirSync, writeFileSync } from 'node:fs'

const { packages } = JSON.parse(readFileSync('package-lock.json', 'utf8'))
const allowed = new Set(['MIT', 'ISC', 'Apache-2.0', 'BSD-2-Clause', 'BSD-3-Clause'])
const notices = []
for (const [path, pkg] of Object.entries(packages)) {
  if (!path) continue
  if (!allowed.has(pkg.license)) throw Error('Review licence for ' + path)
  if (pkg.dev) continue
  // https://github.com/vuejs/devtools-v6/blob/v6.6.4/LICENSE is absent from npm.
  if (path === 'node_modules/@vue/devtools-api' && pkg.version === '6.6.4') {
    notices.push('@vue/devtools-api 6.6.4', readFileSync('scripts/devtools-LICENSE', 'utf8'))
    continue
  }
  const files = readdirSync(path).filter(f => /^(licen[cs]e|notice|copyright)(\.|$)/i.test(f))
  if (!files.length) throw Error('Missing licence file in ' + path)
  notices.push(path.split('node_modules/').at(-1) + ' ' + pkg.version,
    ...files.map(file => readFileSync(path + '/' + file, 'utf8')))
}
writeFileSync('../api-server/client2-dist/THIRD-PARTY-NOTICES.txt', notices.join('\n\n'))
