import type { components, paths } from '../../src/api/schema.d.ts'

export type Schemas = components['schemas']

/** Every GET path in the API. */
export type GetPath = { [P in keyof paths]: paths[P]['get'] extends { responses: unknown } ? P : never }[keyof paths]

/** The JSON body a GET path answers with. */
export type GetBody<P extends GetPath> = paths[P]['get'] extends {
  responses: { 200: { content: { 'application/json': infer B } } }
}
  ? B
  : never

/** A fixture: the body itself, or a function of the query string and path parameters. */
export type Fixture<P extends GetPath> = GetBody<P> | ((query: URLSearchParams, params: Record<string, string>) => GetBody<P>)

/** The demo's answers, checked against the OpenAPI types. */
export type Fixtures = { [P in GetPath]?: Fixture<P> }

/** The moment every screenshot is taken at. */
export const now = Date.parse('2026-11-19T01:40:00Z')

/** An ISO time the given number of seconds before now. */
export const ago = (seconds: number) => new Date(now - seconds * 1000).toISOString()

/** Unix seconds the given number of seconds before now. */
export const unixAgo = (seconds: number) => Math.round(now / 1000 - seconds)

export const minute = 60
export const hour = 3600
export const day = 86400
export const GB = 1024 ** 3
export const MB = 1024 ** 2
