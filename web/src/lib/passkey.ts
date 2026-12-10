/** Browser side of WebAuthn, using the native JSON helpers (no library needed). */

export const passkeysSupported =
  typeof window !== 'undefined' &&
  'PublicKeyCredential' in window &&
  'parseCreationOptionsFromJSON' in PublicKeyCredential &&
  window.isSecureContext

/** Whether this page is at the address passkeys are bound to. */
export const atPasskeyOrigin = (origin?: string) => !!origin && window.location.origin === origin

/** Runs navigator.credentials.create with server options; returns the JSON to send back. */
export async function createPasskey(options: unknown): Promise<unknown> {
  const publicKey = PublicKeyCredential.parseCreationOptionsFromJSON(options as PublicKeyCredentialCreationOptionsJSON)
  return ceremony(() => navigator.credentials.create({ publicKey }))
}

/** Runs navigator.credentials.get with server options; returns the JSON to send back. */
export async function getPasskey(options: unknown): Promise<unknown> {
  const publicKey = PublicKeyCredential.parseRequestOptionsFromJSON(options as PublicKeyCredentialRequestOptionsJSON)
  return ceremony(() => navigator.credentials.get({ publicKey }))
}

async function ceremony(run: () => Promise<Credential | null>): Promise<unknown> {
  try {
    const cred = await run()
    if (!(cred instanceof PublicKeyCredential)) throw new Error('No passkey was returned.')
    return cred.toJSON()
  } catch (e) {
    if (e instanceof DOMException && e.name === 'NotAllowedError')
      throw new Error('Passkey request was cancelled or timed out.')
    if (e instanceof DOMException && e.name === 'InvalidStateError')
      throw new Error('This authenticator already has a passkey for your account.')
    throw e
  }
}

/** A sensible default name for a passkey created on this device. */
export function deviceName(): string {
  const ua = navigator.userAgent
  const os = [
    ['iPhone', 'iPhone'],
    ['iPad', 'iPad'],
    ['Android', 'Android'],
    ['Mac OS', 'Mac'],
    ['Windows', 'Windows'],
    ['Linux', 'Linux'],
  ].find(([needle]) => ua.includes(needle))?.[1]
  return os ? `${os} passkey` : 'Passkey'
}
