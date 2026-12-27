/** Fehler mit einem Text, den man so anzeigen kann. status 0 = Server nicht erreichbar. */
export class ApiError extends Error {
  readonly status: number
  readonly codeRequired: boolean
  constructor(status: number, message: string, codeRequired = false) {
    super(message)
    this.status = status
    this.codeRequired = codeRequired
  }
}

const unreachable = () => new ApiError(0, 'Der Server ist nicht erreichbar.')

/** body wird als JSON geschickt, ein Formular mit Datei so, wie es ist. Dateien dürfen länger brauchen. */
export async function api<T = void>(method: string, path: string, body?: unknown): Promise<T> {
  const form = body instanceof FormData
  let response: Response
  try {
    response = await fetch(`/api${path}`, {
      method,
      headers: body === undefined || form ? {} : { 'Content-Type': 'application/json' },
      body: body === undefined ? null : form ? body : JSON.stringify(body),
      signal: AbortSignal.timeout(form ? 60_000 : 20_000),
    })
  } catch {
    throw unreachable()
  }
  if (response.status === 204) return undefined as T
  let data: unknown
  try {
    data = await response.json()
  } catch {
    // Fehlerseiten des Proxys sind kein JSON: Der Server selbst hat nicht geantwortet.
    throw unreachable()
  }
  if (!response.ok) {
    const e = data as { error?: string; codeRequired?: boolean }
    throw new ApiError(response.status, e.error ?? 'Unbekannter Fehler', e.codeRequired)
  }
  return data as T
}

export const message = (err: unknown) => (err instanceof ApiError ? `${err.message.replace(/\.$/, '')}.` : 'Etwas ist schiefgegangen.')
