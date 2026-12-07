/** Cloudflare's permission group IDs for what dockarr needs. They're the
 *  same on every account. */
const cloudflarePermissions = {
  zoneRead: 'c8fed203ed3043cba015a93ad1616f1f',
  dnsWrite: '4755a26eedb94da69e1066d98aa820be',
  tunnelWrite: 'c07321b023e944ff818fec44d8203567',
}

/** Cloudflare's create-token page for an account-owned token, with dockarr's
 *  three permissions filled in. Only account token links take permission
 *  group IDs, and the tunnel permission has no short key, so this is the
 *  link that can fill it in. The dashboard asks which account. */
export function accountTokenUrl() {
  const perms = Object.values(cloudflarePermissions).map((key) => ({ key, type: 'edit' }))
  const q = new URLSearchParams({ permissionGroupKeys: JSON.stringify(perms), name: 'dockarr' })
  return `https://dash.cloudflare.com/?to=/:account/api-tokens&${q}`
}

/** Cloudflare's create-token page for a user token, with the zone
 *  permissions filled in (user token links take only short keys, and there
 *  is none for the tunnel). */
export function userTokenUrl() {
  const perms = [
    { key: 'dns', type: 'edit' },
    { key: 'zone', type: 'read' },
  ]
  const q = new URLSearchParams({
    permissionGroupKeys: JSON.stringify(perms),
    accountId: '*',
    zoneId: 'all',
    name: 'dockarr',
  })
  return `https://dash.cloudflare.com/profile/api-tokens?${q}`
}
