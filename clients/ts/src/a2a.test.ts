import { describe, expect, it } from 'vitest'

import { A2AError, createA2AClient } from './a2a.js'

describe('A2A 1.0 client', () => {
  it('sends skill messages, handles confirmations, and maps RPC errors', async () => {
    const seen: Array<{ method: string; url: string; version: string | null; body: Record<string, unknown> }> = []
    const client = createA2AClient({
      url: 'https://health-api.example.test/a2a',
      token: () => 'tok_abc',
      fetch: async (req) => {
        if (req.method === 'GET') {
          expect(req.url).toBe('https://health-api.example.test/.well-known/agent-card.json')
          return new Response(JSON.stringify({ name: 'Health by Mighty enrichment agent' }), { status: 200 })
        }
        const body = (await req.json()) as Record<string, unknown>
        seen.push({ method: req.method, url: req.url, version: req.headers.get('A2A-Version'), body })
        if (body.method === 'CancelTask') {
          return new Response(
            JSON.stringify({ jsonrpc: '2.0', id: body.id, error: { code: -32001, message: 'task not found', data: { code: 'not_found' } } }),
            { status: 200 },
          )
        }
        return new Response(
          JSON.stringify({
            jsonrpc: '2.0',
            id: body.id,
            result: { message: { role: 'ROLE_AGENT', parts: [{ text: '1 of 1 matched' }] } },
          }),
          { status: 200 },
        )
      },
    })

    const card = await client.card()
    expect(card.name).toBe('Health by Mighty enrichment agent')

    const res = await client.send({ skill: 'match-exercises', data: { names: ['bench press'] } })
    expect(res.message?.parts[0]?.text).toBe('1 of 1 matched')
    expect(seen[0]?.version).toBe('1.0')

    await expect(client.cancelTask('missing')).rejects.toThrow(A2AError)
  })
})
