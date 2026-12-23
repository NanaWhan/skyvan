import '@fontsource/inter/400.css'
import '@fontsource/inter/600.css'
import '@fontsource/space-grotesk/600.css'
import './phone.css'
import { humanBytes, etaText } from '../format'
import { Link, readKey, type Offer, type Reply } from './link'

const CHUNK = 1 << 20
const TYPES: Record<string, string> = { jpg: 'image/jpeg', jpeg: 'image/jpeg', png: 'image/png', heic: 'image/heic', gif: 'image/gif', webp: 'image/webp', mp4: 'video/mp4', mov: 'video/quicktime', pdf: 'application/pdf' }
const $ = <T extends HTMLElement>(id: string) => document.getElementById(id) as T
const wait = (ms: number) => new Promise((r) => setTimeout(r, ms))

class Over extends Error {}

let link: Link
let computer = 'your computer'
let busy = false
let stopped = false

const say = (s: string) => { $('status').textContent = s }

function show() {
  $('home').hidden = busy
  $('job').hidden = !busy
  $('offers').hidden = busy
}

// Keeps trying through Wi-Fi drops and a locked screen, and gives up only when
// the computer says the session is over or stays away for two minutes.
async function call(op: string, fields: object = {}, data?: Uint8Array): Promise<[Reply, Uint8Array]> {
  const from = Date.now()
  for (;;) {
    try {
      const out = await link.call(op, fields, data)
      const e = out[0].error
      if (e === 'taken') throw new Over('This code is already in use by another phone. Make a new one on the computer.')
      if (e === 'ended') throw new Over('This code has expired. Make a new one on the computer.')
      return out
    } catch (e) {
      if (e instanceof Over) throw e
      if (Date.now() - from > 120000) throw new Over('Lost the connection to ' + computer + '. Scan a new code to carry on.')
      say('Trying to reach ' + computer + '…')
      await wait(1000)
    }
  }
}

function progress(name: string, done: number, size: number, since: number) {
  const bps = done / Math.max(0.001, (Date.now() - since) / 1000)
  $('jobname').textContent = name
  $<HTMLProgressElement>('bar').value = size ? done / size : 1
  $('jobinfo').textContent = [`${humanBytes(done)} of ${humanBytes(size)}`, etaText(done, size, bps)].filter(Boolean).join(', ')
}

async function run(work: () => Promise<string>) {
  if (busy) return
  busy = true; stopped = false
  show()
  try { say(await work()) } finally { busy = false; draw([]); show() }
}

const guard = (p: Promise<unknown>) => p.catch((e) => {
  busy = true; show()
  $('job').hidden = true
  say(e instanceof Over ? e.message : 'Something went wrong. Reload this page to try again.')
})

async function upload(files: File[]): Promise<string> {
  const total = files.reduce((n, f) => n + f.size, 0)
  $('jobname').textContent = files.length === 1 ? files[0].name : files.length + ' files'
  $('jobinfo').textContent = humanBytes(total)
  $<HTMLProgressElement>('bar').value = 0
  const [offer] = await call('offer', { files: files.map((f) => ({ name: f.name, size: f.size })) })
  if (!offer.id) return offer.error === 'count' ? 'That is too many files at once. Send up to 5,000.' : offer.error === 'busy' ? 'The computer is still busy with the last files. Try again in a moment.' : 'Those files could not be sent.'
  const id = offer.id
  say(`Waiting for ${computer} to accept…`)
  let at: Reply = { state: 'asking', file: 0, have: 0 }
  while (at.state === 'asking') {
    if (stopped) { await call('cancel', { id }); return 'Cancelled.' }
    await wait(700)
    at = (await call('poll', { id }))[0]
  }
  if (at.state !== 'accepted') return `${computer} did not accept the files.`
  at = { file: 0, have: 0 }
  let since = Date.now(), before = 0, file = 0
  for (;;) {
    if (stopped) { await call('cancel', { id }); return 'Cancelled.' }
    const f = files[at.file]
    if (at.file !== file) { before += files[file].size; file = at.file }
    say(`Sending to ${computer}`)
    progress(f.name, before + at.have, total, since)
    let part: Uint8Array
    try { part = new Uint8Array(await f.slice(at.have, at.have + CHUNK).arrayBuffer()) } catch {
      await call('cancel', { id })
      return `Your phone could not read ${f.name}. Nothing after it was sent.`
    }
    const [r] = await call('put', { id, file: at.file, off: at.have }, part)
    if (r.state === 'done') return files.length === 1 ? 'Sent.' : `Sent ${files.length} files.`
    if (r.state !== 'accepted') return `${computer} stopped the transfer.`
    at = r
  }
}

async function download(offer: Offer): Promise<string> {
  const total = offer.files.reduce((n, f) => n + f.size, 0)
  const since = Date.now()
  let before = 0
  const saved: [string, Blob][] = []
  for (let i = 0; i < offer.files.length; i++) {
    const f = offer.files[i]
    let whole = new Blob([]), parts: Uint8Array[] = [], off = 0
    do {
      if (stopped) { await call('decline', { id: offer.id }); return 'Cancelled.' }
      say(`Receiving from ${computer}`)
      progress(f.name, before + off, total, since)
      const [r, data] = await call('get', { id: offer.id, file: i, off })
      if (r.error) return `${computer} stopped the transfer.`
      parts.push(data)
      off += data.length
      if (parts.length === 32) { whole = new Blob([whole, ...parts as BlobPart[]]); parts = [] }
    } while (off < f.size)
    before += f.size
    saved.push([f.name, new Blob([whole, ...parts as BlobPart[]], { type: TYPES[f.name.split('.').pop()!.toLowerCase()] || 'application/octet-stream' })])
  }
  await call('done', { id: offer.id })
  const box = $('ready')
  if (!box.firstChild) {
    const h = document.createElement('h2')
    h.textContent = 'Tap to save on this phone'
    box.append(h)
  }
  for (const [name, blob] of saved) {
    const a = document.createElement('a')
    a.className = 'btn'
    a.textContent = `Save ${name}`
    a.href = URL.createObjectURL(blob)
    a.download = name
    box.append(a)
  }
  return 'Received. Save the files before you close this page.'
}

function button(label: string, primary: boolean, act: () => void) {
  const b = document.createElement('button')
  b.type = 'button'
  b.className = primary ? 'btn primary' : 'btn'
  b.textContent = label
  b.onclick = act
  return b
}

let shown = ''
function draw(offers: Offer[]) {
  const key = offers.map((o) => o.id).join()
  if (key === shown) return
  shown = key
  $('offers').replaceChildren(...offers.map((o) => {
    const card = document.createElement('div')
    card.className = 'card'
    const h = document.createElement('h2')
    h.textContent = `${computer} wants to send you ${o.files.length === 1 ? 'a file' : o.files.length + ' files'}`
    const list = document.createElement('ul')
    for (const f of o.files.slice(0, 6)) {
      const li = document.createElement('li')
      li.textContent = `${f.name}, ${humanBytes(f.size)}`
      list.append(li)
    }
    if (o.files.length > 6) {
      const li = document.createElement('li')
      li.textContent = `and ${o.files.length - 6} more`
      list.append(li)
    }
    card.append(h, list, button('Accept', true, () => guard(run(() => download(o)))), button('Decline', false, () => guard(call('decline', { id: o.id }))))
    return card
  }))
}

async function start() {
  const key = readKey(location.hash)
  if (!key) throw new Over('This link is incomplete. Scan the code on your computer again.')
  link = new Link(key)
  const ua = navigator.userAgent
  const name = /iPhone/.test(ua) ? 'iPhone' : /iPad/.test(ua) ? 'iPad' : /Android/.test(ua) ? 'Android phone' : 'Browser'
  const [hi] = await call('hello', { name })
  if (hi.error) throw new Error(hi.error)
  computer = hi.computer || computer
  const ready = `Connected to ${computer}`
  say(ready)
  show()
  for (;;) {
    await wait(1500)
    if (busy) continue
    const [r] = await call('poll')
    if (busy) continue
    if ($('status').textContent!.startsWith('Trying')) say(ready)
    draw(r.offers || [])
  }
}

$<HTMLInputElement>('pick').onchange = (e) => {
  const input = e.target as HTMLInputElement
  const files = Array.from(input.files || [])
  input.value = ''
  if (files.length) guard(run(() => upload(files)))
}
$('stop').onclick = () => { stopped = true }
window.onbeforeunload = (e) => { if (busy && !$('job').hidden) e.preventDefault() }
guard(start())
