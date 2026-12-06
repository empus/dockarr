import createClient from 'openapi-fetch'
import type { components, paths } from './schema'

export type Container = components['schemas']['Container']
export type ContainerDetail = components['schemas']['ContainerDetail']
export type Stats = components['schemas']['Stats']
export type UserInfo = components['schemas']['UserInfo']
export type PasskeyInfo = components['schemas']['PasskeyInfo']

export const api = createClient<paths>({ baseUrl: '' })

export class ApiError extends Error {
  constructor(
    public status: number,
    message: string,
  ) {
    super(message)
  }
}

type ErrorBody = { detail?: string; title?: string; errors?: { location?: string; message?: string }[] | null }

/** Returns data or throws an ApiError with the server's message, including any per-field details. */
export async function unwrap<T>(call: Promise<{ data?: T; error?: ErrorBody; response: Response }>): Promise<T> {
  const { data, error, response } = await call
  if (error || !response.ok) {
    const fields = (error?.errors ?? [])
      .map((e) => [e.location?.replace(/^body\./, ''), e.message].filter(Boolean).join(': '))
      .join('; ')
    const base = error?.detail ?? error?.title ?? response.statusText
    throw new ApiError(response.status, fields ? `${base}: ${fields}` : base)
  }
  return data as T
}
