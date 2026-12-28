// The client for Health by Mighty's stateless B2B enrichment API (docs/openapi/enrich.yaml):
// exercise and food matching, workout/routine/meal text parsing, meal photo and nutrition label
// reading under an app's own OAuth 2.1 client_credentials token.
import createClient, { type Client } from 'openapi-fetch'

import type { components, paths } from './enrich-api.js'
import { ApiError, authorizing, fetchOptions, unwrap, type ClientOptions } from './shared.js'

export type { components, paths }
export { ApiError, isBearerError, isProblem, retryAfter, unwrap, type ClientOptions } from './shared.js'

/** Health by Mighty's production enrichment API origin. */
export const defaultEnrichBaseUrl = 'https://health-api.runmighty.dev'

/** Health by Mighty's OAuth 2.1 token endpoint. */
export const defaultTokenUrl = 'https://api.lifterclub.com/oauth/token'

/** The openapi-fetch client over the enrichment API's paths. */
export type EnrichClient = Client<paths>

export interface ClientCredentialsOptions {
  /** OAuth client ID from the Health by Mighty developer page (`lcc_…`). */
  clientId: string
  /** OAuth client secret (`lcs_…`). */
  clientSecret: string
  /** Space-separated scopes, e.g. `"catalogue:match enrich:workouts enrich:meals"`. */
  scope?: string
  /** Token endpoint URL. Default `https://api.lifterclub.com/oauth/token`. */
  tokenUrl?: string
  /** RFC 8707 resource indicator. Default `https://health-api.runmighty.dev`. */
  resource?: string
  /** Replaces `globalThis.fetch`, for tests and other runtimes. */
  fetch?: (request: Request) => Promise<Response>
  /** Clock for tests (milliseconds since epoch). Default `Date.now`. */
  now?: () => number
}

/**
 * Creates a cached OAuth 2.1 `client_credentials` token provider that refreshes 30 seconds before
 * expiry and deduplicates concurrent refreshes. Pass its return value as `token` to
 * `createEnrichClient` or `createA2AClient`.
 */
export function createClientCredentialsTokenSource(options: ClientCredentialsOptions): () => Promise<string> {
  const tokenUrl = options.tokenUrl ?? defaultTokenUrl
  const resource = (options.resource ?? defaultEnrichBaseUrl).replace(/\/$/, '')
  const scope = options.scope ?? 'catalogue:match enrich:workouts enrich:meals'
  const doFetch = options.fetch ?? ((request: Request) => globalThis.fetch(request))
  const now = options.now ?? (() => Date.now())

  let cachedToken = ''
  let expiresAt = 0
  let inflight: Promise<string> | undefined

  const refresh = async (): Promise<string> => {
    const body = new URLSearchParams({
      grant_type: 'client_credentials',
      scope,
      resource,
    })
    const basic = btoa(`${encodeURIComponent(options.clientId)}:${encodeURIComponent(options.clientSecret)}`)
    const req = new Request(tokenUrl, {
      method: 'POST',
      headers: {
        'Content-Type': 'application/x-www-form-urlencoded',
        Authorization: `Basic ${basic}`,
      },
      body: body.toString(),
    })
    const res = await doFetch(req)
    const json = (await res.json().catch(() => ({}))) as {
      access_token?: string
      expires_in?: number
      error?: string
      error_description?: string
    }
    if (!res.ok || !json.access_token) {
      throw new ApiError(json, res)
    }
    cachedToken = json.access_token
    const ttlMs = Math.max(10, (json.expires_in ?? 3600) - 30) * 1000
    expiresAt = now() + ttlMs
    return cachedToken
  }

  return async () => {
    if (cachedToken && now() < expiresAt) {
      return cachedToken
    }
    if (!inflight) {
      inflight = refresh().finally(() => {
        inflight = undefined
      })
    }
    return inflight
  }
}

export type EnrichClientOptions =
  | (ClientOptions & { baseUrl?: string })
  | (ClientCredentialsOptions & { baseUrl?: string; idempotencyKey?: () => string })

/**
 * Makes a typed client for Health by Mighty's stateless B2B enrichment API. Accepts either an
 * explicit `token` / token provider, or `clientId` + `clientSecret` for automatic OAuth 2.1
 * `client_credentials` authentication.
 */
export function createEnrichClient(options: EnrichClientOptions): EnrichClient {
  const baseUrl = (options.baseUrl ?? defaultEnrichBaseUrl).replace(/\/$/, '')
  const token =
    'token' in options
      ? options.token
      : createClientCredentialsTokenSource({ ...options, resource: options.resource ?? baseUrl })
  const clientOpts: ClientOptions = {
    baseUrl,
    token,
    fetch: options.fetch,
    idempotencyKey: options.idempotencyKey,
  }
  const client = createClient<paths>(fetchOptions(clientOpts, baseUrl))
  client.use(authorizing(clientOpts))
  return client
}

export interface MealPhotoUpload {
  /** Image bytes as a Blob or File (JPEG, PNG, HEIC, HEIF or WebP, up to 8 MB). */
  image: Blob
  filename?: string
  text?: string
  timezone?: string
}

/** Uploads a meal photo as multipart/form-data to `POST /v1/enrich/meal-photo`. */
export async function enrichMealPhoto(api: EnrichClient, input: MealPhotoUpload) {
  const form = new FormData()
  form.append('image', input.image, input.filename ?? 'meal.jpg')
  if (input.text) form.append('text', input.text)
  if (input.timezone) form.append('timezone', input.timezone)
  // openapi-fetch passes FormData through when bodySerializer returns it unchanged.
  return unwrap(
    await api.POST('/v1/enrich/meal-photo', {
      body: form as never,
      bodySerializer: (b: unknown) => b as FormData,
    }),
  )
}

export interface FoodLabelUpload {
  /** Nutrition panel image bytes as a Blob or File. */
  image: Blob
  filename?: string
  /** Optional front-of-package image for product name and brand. */
  frontImage?: Blob
  frontFilename?: string
  barcode?: string
  text?: string
}

/** Uploads a food label photo (and optional front-of-pack photo) to `POST /v1/enrich/food-label`. */
export async function enrichFoodLabel(api: EnrichClient, input: FoodLabelUpload) {
  const form = new FormData()
  form.append('image', input.image, input.filename ?? 'label.jpg')
  if (input.frontImage) form.append('front_image', input.frontImage, input.frontFilename ?? 'front.jpg')
  if (input.barcode) form.append('barcode', input.barcode)
  if (input.text) form.append('text', input.text)
  return unwrap(
    await api.POST('/v1/enrich/food-label', {
      body: form as never,
      bodySerializer: (b: unknown) => b as FormData,
    }),
  )
}
