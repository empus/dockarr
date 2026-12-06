/** URL of an app's web UI on the dockarr host, given its published host port. The apps serve plain HTTP. */
export function appUrl(port: string | number): string {
  return `http://${window.location.hostname}:${port}`
}
