import { parse } from 'svelte/compiler'
import { expect, test } from 'vitest'

// The window shows what Exa and the language model said about people,
// and none of it may ever be read as HTML: a tag in a profile's text
// would run in the window, which can call into the Mac through Go. So no
// file of the window writes HTML from text, by any of the ways the
// browser offers, see "A page that can call native code" in the
// security skill. Svelte escapes everything else it shows.
//
// Every file is read by Svelte's own parser, a .ts file as the script of
// a component, so a sink is found by what the code is and not by how it
// is spelt, and a word in a comment or a string is never one.

// Every file of the window, as text.
const sources = import.meta.glob<string>('/src/**/*.{ts,svelte}', { query: '?raw', import: 'default', eager: true })

// Properties that turn text into HTML when set or called.
const htmlProperties = new Set([
  'innerHTML',
  'outerHTML',
  'insertAdjacentHTML',
  'createContextualFragment',
  'setHTMLUnsafe',
  'parseHTMLUnsafe',
  'srcdoc',
])

type Node = { type?: string; [key: string]: unknown }

function nameOf(node: unknown): string | undefined {
  const n = node as Node | undefined
  if (n?.type === 'Identifier') return n.name as string
  if (n?.type === 'Literal' && typeof n.value === 'string') return n.value
  return undefined
}

// What in node writes HTML from text, one line for each.
function sinks(node: unknown, found: string[] = [], seen = new WeakSet<object>()): string[] {
  if (node === null || typeof node !== 'object' || seen.has(node)) return found
  seen.add(node)
  if (Array.isArray(node)) {
    for (const n of node) sinks(n, found, seen)
    return found
  }
  const n = node as Node
  switch (n.type) {
    case 'HtmlTag':
      found.push('{@html}')
      break
    case 'MemberExpression': {
      const property = nameOf(n.property)
      if (property && htmlProperties.has(property)) found.push(property)
      if ((property === 'write' || property === 'writeln') && nameOf(n.object) === 'document') {
        found.push(`document.${property}`)
      }
      break
    }
    case 'CallExpression':
      if (nameOf(n.callee) === 'eval') found.push('eval')
      break
    case 'NewExpression':
      if (nameOf(n.callee) === 'Function') found.push('new Function')
      break
    case 'Attribute':
      if (n.name === 'srcdoc') found.push('srcdoc')
      break
  }
  for (const [key, value] of Object.entries(n)) {
    if (key !== 'parent' && key !== 'metadata') sinks(value, found, seen)
  }
  return found
}

function sinksIn(path: string, text: string): string[] {
  const component = path.endsWith('.svelte') ? text : `<script lang="ts">\n${text}\n</script>`
  return sinks(parse(component, { modern: true, filename: path }))
}

test('no file of the window writes HTML from text', () => {
  const files = Object.entries(sources).filter(([path]) => !path.endsWith('.test.ts'))
  expect(files.length).toBeGreaterThan(40)
  const found = files.flatMap(([path, text]) => sinksIn(path, text).map((s) => `${path}: ${s}`))
  expect(found).toEqual([])
})

// The check finds each way in, in a component and in a .ts file, and
// passes the same words where they are only text.
test('the check finds every sink', () => {
  const component = `<script lang="ts">
    let el: HTMLElement, said = ''
    el.innerHTML = said
    el['outerHTML'] = said
    el.insertAdjacentHTML('beforeend', said)
    document.write(said)
    eval(said)
    new Function(said)
  </script>
  {@html said}
  <iframe srcdoc={said} title="x"></iframe>
  <p>innerHTML and {'outerHTML'} are only words here</p>`
  expect(sinksIn('a.svelte', component).sort()).toEqual(
    ['innerHTML', 'outerHTML', 'insertAdjacentHTML', 'document.write', 'eval', 'new Function', '{@html}', 'srcdoc'].sort(),
  )
  expect(sinksIn('b.ts', 'export function f(el: Element, s: string) { el.innerHTML = s }')).toEqual(['innerHTML'])
  expect(sinksIn('c.ts', "// el.innerHTML = s\nexport const word = 'innerHTML'")).toEqual([])
})
