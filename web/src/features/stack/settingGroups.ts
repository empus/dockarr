import type { SettingView } from '../../api/stack'

/** A titled part of a group, saved on its own like a Setup stage. */
export type SettingSection = { title: string; keys: string[] }

/** Shared settings that belong together, with the Setup step that sets them up. */
export type SettingGroup = {
  id: string
  label: string
  about: string
  /** The Setup step whose actions and checks go with these settings. */
  step: string
  sections: SettingSection[]
  /** A short line about the saved values; v gives a value, or "set" for a saved secret. */
  summary: (v: (key: string) => string) => string
}

/**
 * Every shared setting, in groups. The Stack page shows them all; the
 * Storage and Backups pages show their own groups. A Go test
 * (TestSettingsHaveAHome) fails if a setting is missing from these groups
 * or from Setup.
 */
export const settingGroups: SettingGroup[] = [
  {
    id: 'general',
    label: 'General',
    about: 'This machine, the login dockarr sets in the apps, and when CPU and memory show as busy.',
    step: 'host',
    sections: [
      { title: 'Time zone', keys: ['tz'] },
      { title: 'The app login', keys: ['app_username', 'app_password'] },
      { title: 'Busy warnings', keys: ['usage_warn_pct', 'usage_crit_pct'] },
    ],
    summary: (v) => v('tz'),
  },
  {
    id: 'share',
    label: 'Media share & NAS',
    about: 'The NAS share with your downloads and library, and the NAS itself.',
    step: 'nas',
    sections: [
      { title: 'Where the share is mounted', keys: ['data_dir'] },
      {
        title: 'Your folders on the share',
        keys: [
          'torrents_dir',
          'tv_category',
          'movies_category',
          'tv_dir',
          'movies_dir',
          'usenet_dir',
          'recycle_dir',
          'recycle_days',
        ],
      },
      { title: 'Who owns the files', keys: ['puid', 'pgid'] },
      {
        title: 'NAS monitoring',
        keys: ['nas_type', 'nas_url', 'nas_username', 'nas_api_key', 'nas_password', 'nas_skip_tls_verify'],
      },
      { title: 'Alerts', keys: ['share_warn_pct', 'share_full_pct', 'nas_disk_temp_max', 'nas_forward_alerts'] },
    ],
    summary: (v) => [v('data_dir'), v('nas_type') !== 'none' && v('nas_url')].filter(Boolean).join(' · '),
  },
  {
    id: 'scratch',
    label: 'Scratch disk',
    about: "The fast local disk downloads use while they're in progress.",
    step: 'scratch',
    sections: [{ title: 'Your scratch disk', keys: ['scratch_dir', 'scratch_pause_pct', 'scratch_resume_pct'] }],
    summary: (v) => v('scratch_dir'),
  },
  {
    id: 'domain',
    label: 'Domain & remote access',
    about: "Your domain's names for the apps, and Seerr's public address through Cloudflare.",
    step: 'domain',
    sections: [
      { title: 'Your domain', keys: ['domain', 'cloudflare_api_token'] },
      { title: 'On your network', keys: ['lan_ip', 'dockarr_subdomain'] },
    ],
    summary: (v) => v('domain'),
  },
  {
    id: 'plex',
    label: 'Plex',
    about: 'The Plex server Sonarr, Radarr, Tautulli and Seerr use. Signing in to Plex in Setup fills these in.',
    step: 'plex',
    sections: [{ title: 'Your Plex server', keys: ['plex_host', 'plex_port', 'plex_token', 'plex_subdomain'] }],
    summary: (v) => (v('plex_host') ? `${v('plex_host')}:${v('plex_port')}` : ''),
  },
  {
    id: 'notify',
    label: 'Notifications',
    about: "Where dockarr tells you about problems it can't fix.",
    step: 'notify',
    sections: [
      { title: 'Discord', keys: ['discord_webhook'] },
      { title: 'Pushover', keys: ['pushover_user', 'pushover_token'] },
      { title: 'What to send', keys: ['notify_repairs'] },
    ],
    summary: (v) =>
      [v('discord_webhook') && 'Discord', v('pushover_user') && 'Pushover'].filter(Boolean).join(', ') || 'off',
  },
  {
    id: 'backups',
    label: 'Backups',
    about: "Daily backups of every app's data and dockarr's own database.",
    step: 'backups',
    sections: [
      { title: 'Schedule', keys: ['backup_daily', 'backup_hour', 'backup_keep'] },
      { title: 'A copy on the share', keys: ['backup_share', 'backup_share_dir'] },
    ],
    summary: (v) =>
      v('backup_daily') === 'true' ? `daily at ${v('backup_hour')}:00, keep ${v('backup_keep')}` : 'off',
  },
]

/** The group's settings, section by section, in order. */
export function groupSettings(g: SettingGroup, global: SettingView[]) {
  return g.sections.map((sec) => ({
    ...sec,
    settings: sec.keys.flatMap((k) => global.filter((s) => s.key === k)),
  }))
}
