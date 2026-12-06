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

/** Returns data or throws an ApiError with the server's detail message. */
export async function unwrap<T>(
  call: Promise<{ data?: T; error?: { detail?: string; title?: string }; response: Response }>,
): Promise<T> {
  const { data, error, response } = await call
  if (error || !response.ok) {
    throw new ApiError(response.status, error?.detail ?? error?.title ?? response.statusText)
  }
  return data as T
}
