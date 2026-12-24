import { afterEach, expect, test, vi } from 'vitest'

const toasts: string[] = []
// The field goes when the test says so.
let close = () => {}
vi.mock('svelte', () => ({ onDestroy: (gone: () => void) => (close = gone) }))
vi.mock('./toast.svelte', () => ({ toast: { show: (text: string) => toasts.push(text) } }))

const { Typed, settled, underWay } = await import('./typed.svelte')

afterEach(() => void (toasts.length = 0))

// An app that answers each save when the test says so.
function field(saved = '') {
  const sent: { text: string; answer: (holds: string) => void; refuse: (why: string) => void }[] = []
  const refused: string[] = []
  const typed = new Typed(saved, {
    write: (text) => new Promise((answer, fail) => sent.push({ text, answer, refuse: (why) => fail(new Error(why)) })),
    refused: (e) => refused.push((e as Error).message),
    what: () => 'A note',
    of: 'person-1',
  })
  return { typed, sent, refused }
}
// Every step of a save that needs no answer has run.
const run = async () => {
  for (let i = 0; i < 20; i++) await Promise.resolve()
}

test('what is typed while a save is on its way stays and is sent after it, never beside it', async () => {
  const { typed, sent } = field()
  typed.text = 'one'
  const first = typed.save()
  typed.text = 'one two'
  const second = typed.save()
  await run()
  expect(sent.map((s) => s.text)).toEqual(['one'])
  sent[0].answer('one')
  await run()
  expect(typed.text).toBe('one two')
  expect(sent.map((s) => s.text)).toEqual(['one', 'one two'])
  sent[1].answer('one two')
  expect(await Promise.all([first, second])).toEqual([true, true])
  expect(typed.state).toBe('saved')
})

test('the field shows what the app made of the text', async () => {
  const { typed, sent } = field('3')
  typed.text = '07'
  const saving = typed.save()
  await run()
  sent[0].answer('7')
  await saving
  expect([typed.text, typed.saved]).toEqual(['7', '7'])
})

test('a refusal leaves what was typed, and the next save sends it again', async () => {
  const { typed, sent, refused } = field('old')
  typed.text = 'wrong'
  const saving = typed.save()
  await run()
  sent[0].refuse('not this')
  expect(await saving).toBe(false)
  expect([typed.text, typed.saved, typed.state]).toEqual(['wrong', 'old', 'error'])
  expect(refused).toEqual(['not this'])
  const again = typed.save()
  await run()
  sent[1].answer('wrong')
  expect(await again).toBe(true)
  expect(toasts).toEqual([])
})

test('what the app holds now shows, but never over words not saved yet', () => {
  const { typed } = field('old')
  typed.hold('undone')
  expect(typed.text).toBe('undone')
  typed.text = 'undone and more'
  typed.hold('redone')
  expect([typed.text, typed.saved]).toEqual(['undone and more', 'redone'])
})

test('a field that goes saves what it holds, and says when that failed', async () => {
  const { typed, sent } = field()
  typed.text = 'typed as it went'
  close()
  await run()
  expect(sent.map((s) => s.text)).toEqual(['typed as it went'])
  sent[0].refuse('the disk is full')
  await run()
  expect(toasts).toEqual(['A note was not saved. the disk is full'])
})

test('settled waits for every save, one queued behind another too, and for no one else', async () => {
  const { typed, sent } = field()
  expect(settled('person-1')).toBeNull()
  typed.text = 'one'
  void typed.save()
  typed.text = 'two'
  void typed.save()
  underWay(new Promise(() => {}), 'person-2')
  expect(settled('person-3')).toBeNull()
  let done = false
  void settled('person-1')!.then(() => (done = true))
  await run()
  sent[0].answer('one')
  await run()
  expect(done).toBe(false)
  sent[1].answer('two')
  await run()
  expect(done).toBe(true)
})
