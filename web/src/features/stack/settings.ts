import type { ServiceView, SettingView } from '../../api/stack'

/** Whether a setting applies, given its service's values: it shows (and
 *  counts) only while each setting in its `when` has one of the listed values. */
export function visible(s: SettingView, values: Record<string, string>) {
  return Object.entries(s.when ?? {}).every(([k, allowed]) => (allowed ?? []).includes(values[k] ?? ''))
}

/** The saved values of a service's settings (secrets are never sent, so they're empty). */
export function savedValues(settings: SettingView[]): Record<string, string> {
  return Object.fromEntries(settings.map((s) => [s.key, s.value]))
}

/** The switch that sends an app through the VPN, if it has one. */
export function vpnSetting(svc: ServiceView) {
  return svc.vpn ? svc.settings.find((s) => s.key === 'vpn') : undefined
}

/** Whether a service is set to go through its VPN (applied or not). */
export function routed(svc: ServiceView | undefined) {
  return !!svc && vpnSetting(svc)?.value === 'true'
}

/** A bool setting that warns while it's off, and is off. */
export function warnsOff(s: SettingView | undefined, value = s?.value) {
  return !!s?.confirmOff && value === 'false'
}

/** A setting counts as filled in once it has a value (a secret once saved). */
export const filled = (s: SettingView) =>
  s.type === 'bool' || !!s.generate || (s.type === 'secret' ? s.isSet : s.value !== '')
