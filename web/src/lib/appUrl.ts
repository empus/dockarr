/** URL of an app's web UI on the dockarr host, given its published host port. */
export function appUrl(port: string | number): string {
  return `${window.location.protocol}//${window.location.hostname}:${port}`
}
