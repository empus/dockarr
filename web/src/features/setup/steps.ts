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
  /** A step-specific panel shown under the settings. */
  panel?: 'indexers' | 'vpn'
}

export const stepConfig: Record<string, StepConfig> = {
  host: {
    intro: 'Checks that the machine dockarr runs on is ready for the stack. Nothing here changes anything.',
    points: [
      ['Docker and Compose', 'are recent enough.'],
      ['CPU, memory and disk', 'are enough for the stack, including free space where Docker keeps images.'],
      ['Ports', "the stack needs aren't used by another program."],
      ['The clock', "is accurate. Trackers and the VPN reject a clock that's far off."],
    ],
    actions: [],
  },
  scratch: {
    intro: "A fast local disk holds downloads while they're in progress, so the NAS only sees finished files.",
    points: [
      ['Mount it on the host first:', '100–150 GB is plenty. Then enter its folder below.'],
      ['Prepare folder', 'creates incomplete/ in it for qBittorrent.'],
      ['Downloads pause', "when it gets too full, and resume when there's room again."],
    ],
    global: ['scratch_dir', 'scratch_pause_pct', 'scratch_resume_pct'],
    actions: [{ action: 'prepare', label: 'Prepare folder', keys: 'p' }],
  },
  nas: {
    intro:
      'One NAS share holds downloads and the media library, so finished downloads are hardlinked into the library instead of copied.',
    points: [
      [
        'Mounting:',
        'on Linux, dockarr mounts the share and adds it to /etc/fstab; on a Mac, it mounts it into /Volumes.',
      ],
      [
        'Your folders:',
        'name the ones you already have below. dockarr uses them as they are, in any upper or lower case.',
      ],
      [
        'Nothing existing is changed:',
        'dockarr only creates folders that are missing, and never moves, deletes or changes the owner of your files.',
      ],
      ['The checks test', 'writing, reading, hardlinks, ownership and free space, in a temporary folder of their own.'],
    ],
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
    intro: 'qBittorrent only ever reaches the internet through gluetun, a ProtonVPN WireGuard tunnel.',
    points: [
      [
        'Your key:',
        'paste the private key from a ProtonVPN WireGuard config created with "NAT-PMP (Port Forwarding)" on, for a P2P server.',
      ],
      ['Connect', 'starts the tunnel and waits for a forwarded port, so peers can reach you.'],
      ['The checks', "confirm your traffic leaves with the VPN's IP, not your own."],
      ['Test kill switch', 'drops the tunnel for a moment to prove nothing gets out without it.'],
      [
        'One pinned server:',
        'dockarr pins the server the VPN connects to, so your exit IP stays the same across restarts. Private trackers can refuse a torrent whose IP changes mid-download. It moves to another server only if this one keeps failing for 5 minutes, or no longer fits your countries.',
      ],
      ['Switch server', 'moves to another server now, in the same city or country where it can.'],
    ],
    service: { id: 'gluetun', keys: ['wireguard_private_key', 'server_countries', 'server_hostname'] },
    panel: 'vpn',
    actions: [
      { action: 'deploy', label: 'Connect', keys: 'd' },
      {
        action: 'killswitch',
        label: 'Test kill switch',
        keys: 'k',
        confirm:
          'This stops the tunnel for a few seconds to prove nothing leaks, then reconnects. Torrents pause meanwhile.',
      },
      {
        action: 'switch',
        label: 'Switch server',
        keys: 's',
        confirm:
          "This moves the VPN to another server and pins it. Your exit IP changes, and private trackers may refuse torrents started on the old IP until they're restarted.",
      },
    ],
  },
  downloads: {
    intro: 'dockarr deploys qBittorrent inside the VPN and configures it.',
    points: [
      [
        'Downloads in progress',
        "go to the scratch disk; finished ones to the share's torrents folder, in a folder per category (TV and movies).",
      ],
      ['A few at a time:', 'at most the number of downloads below are active at once; the rest wait in the queue.'],
      ['The listen port', "follows the VPN's forwarded port."],
      ['The app login', "below is the one username and password for every app's web UI, qBittorrent's included."],
    ],
    global: ['app_username', 'app_password'],
    service: { id: 'qbittorrent', keys: ['max_active_downloads'] },
    actions: [
      {
        action: 'deploy',
        label: 'Deploy and configure',
        keys: 'd',
        confirm: 'qBittorrent restarts once while dockarr writes its settings.',
      },
      { action: 'syncport', label: 'Sync port', keys: 'y' },
    ],
    links: ['qbittorrent'],
  },
  apps: {
    intro: 'dockarr deploys the apps, then connects them so they work together. It does this again after every Apply.',
    points: [
      ['Every app', 'uses the app login below for its web UI.'],
      ['Sonarr and Radarr', 'get their library folder, and qBittorrent with their download category.'],
      [
        'Prowlarr',
        'sends its indexers to Sonarr and Radarr, and sends indexers tagged "flaresolverr" through FlareSolverr.',
      ],
      [
        'Bazarr',
        'follows Sonarr and Radarr and fetches English subtitles from sources that need no account. Add an OpenSubtitles.com login below for more.',
      ],
      ['Unpackerr', 'unpacks archived downloads for Sonarr and Radarr.'],
      [
        'Your files stay safe:',
        'deleted media goes to the recycle bin, imports use hardlinks, and no app changes file permissions.',
      ],
    ],
    global: ['app_username', 'app_password'],
    service: { id: 'bazarr', keys: ['opensubtitles_username', 'opensubtitles_password'] },
    actions: [{ action: 'deploy', label: 'Deploy and connect', keys: 'd' }],
    links: ['prowlarr', 'sonarr', 'radarr', 'bazarr', 'qbittorrent'],
  },
  indexers: {
    intro: "Add the private trackers you have accounts with. You don't need to open Prowlarr.",
    points: [
      [
        'Pick a tracker',
        "from Prowlarr's list and fill in what it asks for: usually a username and password, an API key, or a cookie.",
      ],
      ['Prowlarr syncs it', "to Sonarr and Radarr as soon as it's added."],
      ['Prowlarr signs in to test it', "before it's added. A wrong login shows the site's own message."],
      ['Behind Cloudflare?', 'dockarr sends that tracker through FlareSolverr and tries again.'],
      ['Your logins', 'go straight to Prowlarr. dockarr never stores or shows them.'],
    ],
    actions: [{ action: 'sync', label: 'Sync now', keys: 's', onlyAsFix: true }],
    links: ['prowlarr'],
    panel: 'indexers',
  },
}
