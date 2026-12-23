import { parse } from 'svelte/compiler'
import { expect, test } from 'vitest'

// The window shows what Exa and the language model said about people,
// and none of it may ever be read as HTML or run as code: a tag in a
// profile's text would run in the window, which can call into the Mac
// through Go. So no file of the window uses the ways the browser offers
// to do that, the ones listed below, see "A page that can call native
// code" in the security skill. Svelte escapes everything else it shows.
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
    case 'Identifier':
      // eval, called alone or as window.eval, and Function, with new or
      // without, run text as code.
      if (n.name === 'eval') found.push('eval')
      break
    case 'CallExpression':
    case 'NewExpression': {
      const callee = n.callee as Node
      const args = n.arguments as Node[]
      const called = nameOf(callee) ?? (callee.type === 'MemberExpression' ? nameOf(callee.property) : undefined)
      if (called === 'Function') found.push(n.type === 'NewExpression' ? 'new Function' : 'Function')
      // A timer handed text runs it as code.
      if ((called === 'setTimeout' || called === 'setInterval') && args[0] && args[0].type !== 'ArrowFunctionExpression' &&
        args[0].type !== 'FunctionExpression' && args[0].type !== 'Identifier' && args[0].type !== 'MemberExpression') {
        found.push(`${called} with text`)
      }
      // An attribute set from text that the browser reads as HTML or code.
      const attribute = args[0] ? nameOf(args[0]) : undefined
      if (called === 'setAttribute' && attribute !== undefined && (attribute === 'srcdoc' || attribute.toLowerCase().startsWith('on'))) {
        found.push(`setAttribute ${attribute}`)
      }
      break
    }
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
// passes the same words where they are only text, and a timer or an
// attribute that takes none.
test('the check finds every sink', () => {
  const component = `<script lang="ts">
    let el: HTMLElement, said = ''
    el.innerHTML = said
    el['outerHTML'] = said
    el.insertAdjacentHTML('beforeend', said)
    document.write(said)
    eval(said)
    window.eval(said)
    new Function(said)
    Function(said)
    setTimeout('go()', 10)
    setTimeout(\`go(\${said})\`)
    el.setAttribute('srcdoc', said)
    el.setAttribute('onclick', said)
    setTimeout(() => said, 10)
    setInterval(tick, 10)
    el.setAttribute('title', said)
  </script>
  {@html said}
  <iframe srcdoc={said} title="x"></iframe>
  <p>innerHTML and {'outerHTML'} are only words here</p>`
  expect(sinksIn('a.svelte', component).sort()).toEqual(
    [
      'innerHTML', 'outerHTML', 'insertAdjacentHTML', 'document.write', 'eval', 'eval', 'new Function', 'Function',
      'setTimeout with text', 'setTimeout with text', 'setAttribute srcdoc', 'setAttribute onclick', '{@html}', 'srcdoc',
    ].sort(),
  )
  expect(sinksIn('b.ts', 'export function f(el: Element, s: string) { el.innerHTML = s }')).toEqual(['innerHTML'])
  expect(sinksIn('c.ts', "// el.innerHTML = s\nexport const word = 'innerHTML'")).toEqual([])
})
