import { xchacha20poly1305 } from '@noble/ciphers/chacha.js'

export interface FileInfo { name: string; size: number }
export interface Offer { id: number; files: FileInfo[] }
export interface Reply { error?: string; computer?: string; id?: number; state?: string; file: number; have: number; offers?: Offer[] }

const text = new TextEncoder()
const NONCE = 24

function join(...parts: Uint8Array[]): Uint8Array {
  const out = new Uint8Array(parts.reduce((n, p) => n + p.length, 0))
  let at = 0
  for (const p of parts) { out.set(p, at); at += p.length }
  return out
}

export function readKey(hash: string): Uint8Array | null {
  try {
    const raw = atob(hash.replace(/^#/, '').replace(/-/g, '+').replace(/_/g, '/'))
    return raw.length === 32 ? Uint8Array.from(raw, (c) => c.charCodeAt(0)) : null
  } catch { return null }
}

// Link sends sealed messages to the computer, one at a time.
export class Link {
  private client: string
  private seq: number
  private last: Promise<unknown> = Promise.resolve()

  constructor(private key: Uint8Array) {
    const slot = 'skyvan.' + location.host
    const saved = JSON.parse(sessionStorage.getItem(slot) || 'null')
    const same = saved && saved.key === location.hash
    this.client = same ? saved.client : Array.from(crypto.getRandomValues(new Uint8Array(16)), (b) => b.toString(16).padStart(2, '0')).join('')
    this.seq = same ? saved.seq : 0
  }

  call(op: string, fields: object = {}, data: Uint8Array = new Uint8Array(0)): Promise<[Reply, Uint8Array]> {
    const next = this.last.then(() => this.send(op, fields, data))
    this.last = next.catch(() => {})
    return next
  }

  private async send(op: string, fields: object, data: Uint8Array): Promise<[Reply, Uint8Array]> {
    this.seq++
    sessionStorage.setItem('skyvan.' + location.host, JSON.stringify({ key: location.hash, client: this.client, seq: this.seq }))
    const head = text.encode(JSON.stringify({ ...fields, op, client: this.client, seq: this.seq }))
    const size = new Uint8Array(4)
    new DataView(size.buffer).setUint32(0, head.length)
    const nonce = crypto.getRandomValues(new Uint8Array(NONCE))
    const body = join(nonce, xchacha20poly1305(this.key, nonce, text.encode('skyvan-phone-1 to computer')).encrypt(join(size, head, data)))

    const stop = new AbortController()
    const timer = setTimeout(() => stop.abort(), 30000)
    try {
      const res = await fetch('/rpc', { method: 'POST', body: body as BodyInit, signal: stop.signal })
      if (!res.ok) throw new Error('status ' + res.status)
      const msg = new Uint8Array(await res.arrayBuffer())
      const plain = xchacha20poly1305(this.key, msg.subarray(0, NONCE), join(text.encode('skyvan-phone-1 to phone'), nonce)).decrypt(msg.subarray(NONCE))
      const n = new DataView(plain.buffer, plain.byteOffset).getUint32(0)
      return [JSON.parse(new TextDecoder().decode(plain.subarray(4, 4 + n))), plain.subarray(4 + n)]
    } finally { clearTimeout(timer) }
  }
}
