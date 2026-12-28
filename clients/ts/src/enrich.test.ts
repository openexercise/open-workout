import { describe, expect, it } from 'vitest'

import { createClientCredentialsTokenSource, createEnrichClient, unwrap } from './enrich.js'

describe('enrich client & client_credentials', () => {
  it('caches and refreshes client_credentials tokens', async () => {
    let tokenCalls = 0
    let clock = 1_000_000
    const getToken = createClientCredentialsTokenSource({
      clientId: 'lcc_test',
      clientSecret: 'lcs_secret',
      tokenUrl: 'https://api.example.test/oauth/token',
      resource: 'https://health-api.example.test',
      now: () => clock,
      fetch: async (req) => {
        tokenCalls++
        expect(req.headers.get('Authorization')).toMatch(/^Basic /)
        const body = await req.text()
        expect(body).toContain('grant_type=client_credentials')
        expect(body).toContain('resource=https%3A%2F%2Fhealth-api.example.test')
        return new Response(JSON.stringify({ access_token: `tok_${tokenCalls}`, expires_in: 60 }), {
          status: 200,
          headers: { 'Content-Type': 'application/json' },
        })
      },
    })

    expect(await getToken()).toBe('tok_1')
    expect(await getToken()).toBe('tok_1')
    expect(tokenCalls).toBe(1)

    // Advance past (60 - 30)s buffer -> refreshes.
    clock += 31_000
    expect(await getToken()).toBe('tok_2')
    expect(tokenCalls).toBe(2)
  })

  it('calls /v1/enrich/workout-text with automatic app token', async () => {
    const api = createEnrichClient({
      baseUrl: 'https://health-api.example.test',
      clientId: 'lcc_test',
      clientSecret: 'lcs_secret',
      tokenUrl: 'https://api.example.test/oauth/token',
      fetch: async (req) => {
        if (req.url.endsWith('/oauth/token')) {
          return new Response(JSON.stringify({ access_token: 'app_tok', expires_in: 3600 }), {
            status: 200,
            headers: { 'Content-Type': 'application/json' },
          })
        }
        expect(req.url).toBe('https://health-api.example.test/v1/enrich/workout-text')
        expect(req.headers.get('Authorization')).toBe('Bearer app_tok')
        return new Response(JSON.stringify({ exercises: [], warnings: [], method: 'grammar' }), {
          status: 200,
          headers: { 'Content-Type': 'application/json' },
        })
      },
    })

    const draft = unwrap(await api.POST('/v1/enrich/workout-text', { body: { text: 'squat 5x5 at 225' } }))
    expect(draft.exercises).toEqual([])
  })
})
