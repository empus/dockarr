/** What each wizard step shows besides its checks. Steps come from the API; this adds the words and controls. */
export type StepAction = {
  action: string
  label: string
  keys: string
  confirm?: string
  /** Shown only when a check offers it as a fix (e.g. a macOS-only action). */
  onlyAsFix?: boolean
}

export type StepConfig = {
  intro: string
  /** Shown as a list under the intro: a bold lead-in, then the rest of the sentence. */
  points?: [string, string][]
  /** Settings edited on this step: shared settings by key, and a service's settings. */
  global?: string[]
  service?: { id: string; keys: string[] }
  actions: StepAction[]
  /** Services whose web UIs this step links to, once running. */
  links?: string[]
}

export const stepConfig: Record<string, StepConfig> = {
  host: {
    intro:
      'Checks the machine dockarr runs on: Docker and Compose versions, CPU, memory, free disk space, the clock, and that no other program already uses the ports the stack needs.',
    actions: [],
  },
  scratch: {
    intro:
      'A fast local disk holds downloads while they are in progress, so the NAS only sees finished files. Mount it on the host first (100–150 GB is plenty), then point dockarr at it. Downloads pause when it gets too full.',
    global: ['scratch_dir', 'scratch_pause_pct', 'scratch_resume_pct'],
    actions: [{ action: 'prepare', label: 'Prepare folder', keys: 'p' }],
  },
  nas: {
    intro:
      'One NAS share holds downloads and the media library, so finished downloads are hardlinked into the library instead of copied. On Linux dockarr mounts it and adds it to /etc/fstab; on a Mac it mounts it into /Volumes. Name the folders you already have: dockarr uses them as they are and only creates ones that are missing.',
    global: [
      'data_dir',
      'torrents_dir',
      'tv_category',
      'movies_category',
      'tv_dir',
      'movies_dir',
      'usenet_dir',
      'recycle_dir',
      'recycle_days',
      'puid',
      'pgid',
    ],
    actions: [
      { action: 'prepare', label: 'Create folders', keys: 'p' },
      { action: 'startup', label: 'Mount at startup', keys: 'u', onlyAsFix: true },
    ],
  },
  vpn: {
    intro:
      'qBittorrent only ever talks to the internet through gluetun, a ProtonVPN WireGuard tunnel with a kill switch and a forwarded port. Paste the private key from a ProtonVPN WireGuard config created with "NAT-PMP (Port Forwarding)" on.',
    service: { id: 'gluetun', keys: ['wireguard_private_key', 'server_countries'] },
    actions: [
      { action: 'deploy', label: 'Connect', keys: 'd' },
      {
        action: 'killswitch',
        label: 'Test kill switch',
        keys: 'k',
        confirm: 'This stops the tunnel for a few seconds to prove nothing leaks, then reconnects. Torrents pause meanwhile.',
      },
    ],
  },
  downloads: {
    intro:
      'dockarr deploys qBittorrent inside the VPN, then configures it: downloads in progress go to the scratch disk, finished ones to the share\'s torrents folder, into a folder per category (TV and movies), at most a few download at once, and the listen port follows the VPN\'s forwarded port. Choose the one login you\'ll use for every app\'s web UI.',
    global: ['app_username', 'app_password'],
    service: { id: 'qbittorrent', keys: ['max_active_downloads'] },
    actions: [
      { action: 'deploy', label: 'Deploy and configure', keys: 'd', confirm: 'qBittorrent restarts once while dockarr writes its settings.' },
      { action: 'syncport', label: 'Sync port', keys: 'y' },
    ],
    links: ['qbittorrent'],
  },
  apps: {
    intro: 'dockarr deploys the apps, then connects them so they work together. It does this again after every Apply.',
    points: [
      ['Every app', 'uses the app login below for its web UI.'],
      ['Sonarr and Radarr', 'get their library folder, and qBittorrent with their download category.'],
      ['Prowlarr', 'sends its indexers to Sonarr and Radarr, and sends indexers tagged "flaresolverr" through FlareSolverr.'],
      ['Bazarr and Unpackerr', 'follow Sonarr and Radarr.'],
      ['Your files stay safe:', 'deleted media goes to the recycle bin, imports use hardlinks, and no app changes file permissions.'],
      ['Your part', 'is adding indexers in Prowlarr.'],
    ],
    global: ['app_username', 'app_password'],
    actions: [{ action: 'deploy', label: 'Deploy and connect', keys: 'd' }],
    links: ['prowlarr', 'sonarr', 'radarr', 'bazarr', 'qbittorrent'],
  },
}
