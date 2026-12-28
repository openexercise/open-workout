// Thin A2A 1.0 JSON-RPC client for Health by Mighty's three A2A agents:
// - B2B Enrichment agent (https://health-api.runmighty.dev/a2a, client_credentials)
// - Nutrition agent (https://mcp.lifterclub.com/a2a, OAuth PKCE meals:*)
// - Workout agent (https://mcp.lifterclub.com/a2a/workouts, OAuth PKCE workouts:*)

export interface A2AClientOptions {
  /** The agent's JSON-RPC endpoint URL, e.g. `https://health-api.runmighty.dev/a2a`. */
  url: string
  /** Access token or async token provider (e.g. `createClientCredentialsTokenSource`). */
  token: string | (() => string | Promise<string>)
  /** Replaces `globalThis.fetch`, for tests and other runtimes. */
  fetch?: (request: Request) => Promise<Response>
}

export interface A2ARawFile {
  /** Raw bytes (Uint8Array) encoded as base64 in the A2A raw part. */
  bytes: Uint8Array
  mediaType: string
  filename?: string
}

export interface A2ASendOptions {
  /** Skill ID from the agent card (sent in `metadata.skill`). */
  skill?: string
  /** Plain-text part. */
  text?: string
  /** Structured JSON object part. */
  data?: Record<string, unknown>
  /** Raw binary parts (e.g. meal or food label photos). */
  files?: A2ARawFile[]
  /** Continue an existing task (e.g. answering an `input-required` confirmation). */
  taskId?: string
  /** Idempotency key for the message; defaults to `crypto.randomUUID()`. */
  messageId?: string
  /** Additional message metadata (e.g. `{ save: true, date: "2026-11-12" }`). */
  metadata?: Record<string, unknown>
}

export interface A2APart {
  text?: string
  data?: Record<string, unknown>
  raw?: string
  mediaType?: string
  metadata?: Record<string, unknown>
}

export interface A2AMessage {
  role: string
  messageId?: string
  taskId?: string
  contextId?: string
  parts: A2APart[]
  metadata?: Record<string, unknown>
}

export interface A2AArtifact {
  artifactId: string
  name?: string
  description?: string
  parts: A2APart[]
}

export interface A2ATask {
  id: string
  contextId?: string
  status: {
    state: string
    timestamp?: string
    message?: A2AMessage
  }
  artifacts?: A2AArtifact[]
}

export interface A2ASendResult {
  task?: A2ATask
  message?: A2AMessage
}

/** An A2A protocol or HTTP error. */
export class A2AError extends Error {
  readonly status: number
  readonly code: string
  readonly rpcCode: number | undefined

  constructor(status: number, code: string, message: string, rpcCode?: number) {
    super(message)
    this.name = 'A2AError'
    this.status = status
    this.code = code
    this.rpcCode = rpcCode
  }
}

function toBase64(bytes: Uint8Array): string {
  let bin = ''
  for (let i = 0; i < bytes.length; i++) {
    bin += String.fromCharCode(bytes[i]!)
  }
  return btoa(bin)
}

export interface A2AClient {
  /** Fetches the agent's `/.well-known/agent-card.json` discovery card. */
  card(): Promise<Record<string, unknown>>
  /** Sends a message via A2A 1.0 `SendMessage`. */
  send(options: A2ASendOptions): Promise<A2ASendResult>
  /** Reads a task by ID via `GetTask`. */
  getTask(id: string): Promise<A2ATask>
  /** Cancels a task by ID via `CancelTask`. */
  cancelTask(id: string): Promise<A2ATask>
  /** Answers a workout `input-required` task with exercise confirmations. */
  confirmWorkout(taskId: string, confirmations: Array<{ entry_id: string; exercise_id: string }>): Promise<A2ASendResult>
  /** Answers a nutrition `input-required` task with food confirmations. */
  confirmMeal(taskId: string, confirmations: Array<{ item_id: string; food_id: string }>): Promise<A2ASendResult>
}

/** Creates a thin A2A 1.0 JSON-RPC client for any Health by Mighty or OWS/OFL A2A agent. */
export function createA2AClient(options: A2AClientOptions): A2AClient {
  const endpoint = options.url.replace(/\/$/, '')
  const doFetch = options.fetch ?? ((request: Request) => globalThis.fetch(request))
  let nextId = 0

  async function rpc<T>(method: string, params: Record<string, unknown>): Promise<T> {
    const token = typeof options.token === 'function' ? await options.token() : options.token
    nextId++
    const req = new Request(endpoint, {
      method: 'POST',
      headers: {
        'Content-Type': 'application/json',
        'A2A-Version': '1.0',
        Authorization: `Bearer ${token}`,
      },
      body: JSON.stringify({ jsonrpc: '2.0', id: nextId, method, params }),
    })
    const res = await doFetch(req)
    const body = (await res.json().catch(() => ({}))) as {
      result?: T
      error?: { code?: number; message?: string; data?: { code?: string } }
    }
    if (!res.ok || body.error) {
      const code = body.error?.data?.code ?? `http_${res.status}`
      const msg = body.error?.message ?? `A2A ${method} failed (${res.status})`
      throw new A2AError(res.status, code, msg, body.error?.code)
    }
    return body.result as T
  }

  return {
    async card() {
      // If endpoint ends in /a2a, the host card is at origin/.well-known/agent-card.json;
      // subpath agents (e.g. /a2a/workouts) serve at <endpoint>/.well-known/agent-card.json.
      const u = new URL(endpoint)
      const cardUrl = u.pathname === '/a2a' ? `${u.origin}/.well-known/agent-card.json` : `${endpoint}/.well-known/agent-card.json`
      const res = await doFetch(new Request(cardUrl, { method: 'GET' }))
      if (!res.ok) {
        throw new A2AError(res.status, `http_${res.status}`, `GET ${cardUrl} failed (${res.status})`)
      }
      return (await res.json()) as Record<string, unknown>
    },

    async send(opts: A2ASendOptions) {
      const parts: Record<string, unknown>[] = []
      if (opts.text) parts.push({ text: opts.text })
      if (opts.data) parts.push({ data: opts.data })
      for (const f of opts.files ?? []) {
        const rawPart: Record<string, unknown> = { raw: toBase64(f.bytes), mediaType: f.mediaType }
        if (f.filename) rawPart.filename = f.filename
        parts.push(rawPart)
      }
      const metadata: Record<string, unknown> = { ...opts.metadata }
      if (opts.skill) metadata.skill = opts.skill
      const message: Record<string, unknown> = {
        role: 'ROLE_USER',
        messageId: opts.messageId ?? crypto.randomUUID(),
        parts,
      }
      if (opts.taskId) message.taskId = opts.taskId
      if (Object.keys(metadata).length > 0) message.metadata = metadata
      return rpc<A2ASendResult>('SendMessage', { message })
    },

    getTask(id: string) {
      return rpc<A2ATask>('GetTask', { id })
    },

    cancelTask(id: string) {
      return rpc<A2ATask>('CancelTask', { id })
    },

    confirmWorkout(taskId, confirmations) {
      return this.send({ taskId, data: { confirmations } })
    },

    confirmMeal(taskId, confirmations) {
      return this.send({ taskId, data: { confirmations } })
    },
  }
}
