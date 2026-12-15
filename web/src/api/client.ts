import createClient from 'openapi-fetch'
import type { components, paths } from './schema'

export type Container = components['schemas']['Container']
export type ContainerDetail = components['schemas']['ContainerDetail']
export type Stats = components['schemas']['Stats']
export type UserInfo = components['schemas']['UserInfo']
export type PasskeyInfo = components['schemas']['PasskeyInfo']

export const api = createClient<paths>({ baseUrl: '' })

/** The compose project of the media stack. */
export const stackProject = 'dockarr-stack'

/** The app a container is: its stack service (the container may have been
 *  renamed), else its name. */
export const appOf = (c: Pick<Container, 'project' | 'service' | 'name'>) =>
  (c.project === stackProject && c.service) || c.name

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
    // A detail that already says what the field details say isn't repeated.
    throw new ApiError(response.status, fields && !base.includes(fields) ? `${base}: ${fields}` : base)
  }
  return data as T
}
