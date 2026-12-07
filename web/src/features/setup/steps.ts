/** What each wizard step shows besides its checks. Steps come from the API; this adds the words and controls. */
export type StepAction = {
  action: string
  label: string
  keys: string
  confirm?: string
  /** Shown only when a check offers it as a fix (e.g. a macOS-only action). */
  onlyAsFix?: boolean
}

/** A group of settings, shown as one numbered stage with its own Save. */
export type FormStage = {
  title: string
  /** Shared settings by key. */
  global?: string[]
  /** Settings of the step's service by key. */
  keys?: string[]
  /** Another service whose settings the keys are, instead of the step's. */
  service?: string
  /** The stage is done only when all of its settings are filled in. Without
   *  it, only settings marked required need to be. */
  needed?: boolean
  /** Numbered instructions above the fields; {domain} is the saved domain. */
  steps?: string[]
  /** Outside pages that give the value, e.g. where to create a token. The
   *  first is the main way; the others are alternatives. */
  links?: { label: string; url: string }[]
}

export type StepConfig = {
  intro: string
  /** Shown as a list under the intro: a bold lead-in, then the rest of the sentence. */
  points?: [string, string][]
  /** The service whose settings the forms' keys are. */
  service?: string
  /** Settings to fill in, in order, before the step's actions. */
  forms?: FormStage[]
  /** Run in the last stage; the first is the step's main action. */
  actions: StepAction[]
  /** The last stage's title; by default the main action's label, or Check. */
  finish?: string
  /** Services whose web UIs this step links to, once running. */
  links?: string[]
  /** A step-specific panel: its own stage before the actions (the Plex
   *  panel brings all its stages, including the actions). */
  panel?: 'indexers' | 'vpn' | 'services' | 'plex' | 'domain' | 'livetv'
  panelTitle?: string
  /** Show the panel after the actions, when it needs what they deploy. */
  panelLast?: boolean
}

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
function accountTokenUrl() {
  const perms = Object.values(cloudflarePermissions).map((key) => ({ key, type: 'edit' }))
  const q = new URLSearchParams({ permissionGroupKeys: JSON.stringify(perms), name: 'dockarr' })
  return `https://dash.cloudflare.com/?to=/:account/api-tokens&${q}`
}

/** Cloudflare's create-token page for a user token, with the zone
 *  permissions filled in (user token links take only short keys, and there
 *  is none for the tunnel). */
function userTokenUrl() {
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

export const stepConfig: Record<string, StepConfig> = {
  services: {
    intro: 'Choose what goes in your stack. The rest of setup deploys and configures only what is turned on.',
    points: [
      ['Turn on', 'the apps you want; each has a short description. You can change this later on the Stack page.'],
      [
        'The core:',
        'Sonarr (TV) and/or Radarr (movies), a download client (qBittorrent and/or SABnzbd), and Prowlarr for indexers.',
      ],
      [
        'Plex:',
        'turn it on to run Plex Media Server in the stack, or leave it off to connect your existing Plex server later.',
      ],
    ],
    panel: 'services',
    panelTitle: 'Choose your services',
    actions: [],
    finish: 'Check your choice',
  },
  host: {
    intro: 'Checks that the machine dockarr runs on is ready for the stack. Nothing here changes anything.',
    points: [
      ['Docker and Compose', 'are recent enough.'],
      ['CPU, memory and disk', 'are enough for the stack, including free space where Docker keeps images.'],
      ['Ports', "the stack needs aren't used by another program."],
      ['The clock', "is accurate. Trackers and the VPN reject a clock that's far off."],
    ],
    actions: [],
    finish: 'Check this machine',
  },
  scratch: {
    intro: "A fast local disk holds downloads while they're in progress, so the NAS only sees finished files.",
    points: [
      ['Mount it on the host first:', '100–150 GB is plenty. Then enter its folder below.'],
      ['Prepare folder', 'creates incomplete/ in it for qBittorrent.'],
      ['Downloads pause', "when it gets too full, and resume when there's room again."],
    ],
    forms: [{ title: 'Your scratch disk', global: ['scratch_dir', 'scratch_pause_pct', 'scratch_resume_pct'] }],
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
    forms: [
      { title: 'Where the share is mounted', global: ['data_dir'], needed: true },
      {
        title: 'Your folders on the share',
        global: [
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
      { title: 'Who owns the files', global: ['puid', 'pgid'] },
      { title: 'Space alerts', global: ['share_warn_pct', 'share_full_pct'] },
      {
        title: 'NAS monitoring',
        global: [
          'nas_type',
          'nas_url',
          'nas_username',
          'nas_api_key',
          'nas_password',
          'nas_skip_tls_verify',
          'nas_disk_temp_max',
          'nas_forward_alerts',
        ],
      },
    ],
    actions: [
      { action: 'prepare', label: 'Create folders', keys: 'p' },
      { action: 'startup', label: 'Mount at startup', keys: 'u', onlyAsFix: true },
    ],
  },
  vpn: {
    intro:
      'gluetun is a VPN tunnel with a kill switch: the apps you route through it (qBittorrent by default) only ever reach the internet through it.',
    points: [
      [
        'Your provider:',
        'ProtonVPN, Private Internet Access, AirVPN, Mullvad, NordVPN, Surfshark, Windscribe or IVPN, or any WireGuard server of your own. WireGuard is the default; OpenVPN works for most providers too.',
      ],
      [
        'Connect',
        'starts the tunnel and, with ProtonVPN or Private Internet Access, waits for a forwarded port, so peers can reach you.',
      ],
      ['The checks', "confirm your traffic leaves with the VPN's IP, not your own."],
      ['Test kill switch', 'drops the tunnel for a moment to prove nothing gets out without it.'],
      [
        'One pinned server:',
        'dockarr pins the server the VPN connects to, so your exit IP stays the same across restarts. Private trackers can refuse a torrent whose IP changes mid-download. It moves to another server only if this one keeps failing for 5 minutes, or no longer fits your locations.',
      ],
      ['Switch server', 'moves to another server now, in the same city or country where it can.'],
    ],
    service: 'gluetun',
    forms: [
      {
        title: 'Your VPN',
        keys: [
          'vpn_provider',
          'vpn_type',
          'wireguard_private_key',
          'wireguard_addresses',
          'wireguard_preshared_key',
          'wireguard_endpoint_ip',
          'wireguard_endpoint_port',
          'wireguard_public_key',
          'openvpn_user',
          'openvpn_password',
        ],
      },
      { title: 'Which servers', keys: ['server_countries', 'server_hostname', 'forwarded_port'] },
    ],
    panel: 'vpn',
    panelTitle: 'Which apps use it',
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
    intro: 'dockarr deploys qBittorrent, inside the VPN unless you turn that off, and configures it.',
    points: [
      [
        'Downloads in progress',
        "go to the scratch disk; finished ones to the share's torrents folder, in a folder per category (TV and movies).",
      ],
      ['A few at a time:', 'at most the number of downloads below are active at once; the rest wait in the queue.'],
      ['The listen port', "follows the VPN's forwarded port, when your provider gives one."],
      ['The app login', "below is the one username and password for every app's web UI, qBittorrent's included."],
    ],
    service: 'qbittorrent',
    forms: [
      { title: 'The app login', global: ['app_username', 'app_password'], needed: true },
      { title: 'Downloads', keys: ['max_active_downloads'] },
      { title: 'Through the VPN', keys: ['vpn'] },
    ],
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
  usenet: {
    intro: 'SABnzbd downloads from your Usenet provider. dockarr sets it up and adds it to Sonarr and Radarr.',
    points: [
      [
        'Your provider:',
        'enter its news server and your login below. dockarr connects over SSL, from your own connection unless you route SABnzbd through the VPN.',
      ],
      [
        'Downloads in progress',
        "go to the scratch disk; finished ones to the share's Usenet folder, in a folder per category (TV and movies).",
      ],
      ['Sonarr and Radarr', 'get SABnzbd as a second download client, next to qBittorrent.'],
    ],
    service: 'sabnzbd',
    forms: [
      {
        title: 'Your Usenet provider',
        keys: ['server_host', 'server_port', 'server_username', 'server_password', 'server_connections'],
        needed: true,
      },
      { title: 'Through the VPN', keys: ['vpn'] },
    ],
    actions: [{ action: 'deploy', label: 'Deploy and connect', keys: 'd' }],
    links: ['sabnzbd'],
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
        'Recyclarr',
        "adds the quality profile below to Sonarr and Radarr, with its file sizes, and keeps it current. CAMs, Remux, 4K and disc images aren't allowed.",
      ],
      [
        'qbit_manage and Cleanuparr',
        'are connected with everything that deletes or moves files turned off. qbit_manage only tags torrents.',
      ],
      [
        'Your files stay safe:',
        'deleted media goes to the recycle bin, imports use hardlinks, and no app changes file permissions.',
      ],
    ],
    service: 'bazarr',
    forms: [
      { title: 'The app login', global: ['app_username', 'app_password'], needed: true },
      { title: 'OpenSubtitles.com (optional)', keys: ['opensubtitles_username', 'opensubtitles_password'] },
      { title: 'Quality and file size', service: 'recyclarr', keys: ['quality', 'movie_size_gb', 'episode_size_gb'] },
      { title: 'Seeding', service: 'qbit_manage', keys: ['seeding'] },
      { title: 'Stalled downloads', service: 'cleanuparr', keys: ['replace_stalled'] },
    ],
    actions: [
      { action: 'deploy', label: 'Deploy and connect', keys: 'd' },
      {
        action: 'moveshows',
        label: 'Move shows to the profile',
        keys: 'm',
        onlyAsFix: true,
        confirm:
          "Sonarr moves every show to the quality profile. Files stay as they are; Sonarr replaces those below the profile's cutoff when it finds a better release.",
      },
      {
        action: 'movemovies',
        label: 'Move movies to the profile',
        keys: 'v',
        onlyAsFix: true,
        confirm:
          "Radarr moves every movie to the quality profile. Files stay as they are; Radarr replaces those below the profile's cutoff (CAMs, 720p, blocked formats) when it finds a better release.",
      },
    ],
    links: ['prowlarr', 'sonarr', 'radarr', 'bazarr', 'qbittorrent', 'cleanuparr', 'qbit_manage'],
  },
  indexers: {
    intro:
      "Add the private trackers and Usenet indexers you have accounts with. You don't need to open Prowlarr, Sonarr or Radarr.",
    points: [
      [
        'Torrent or Usenet:',
        "choose the kind, then pick the site from Prowlarr's list. Usenet indexers need SABnzbd, set up in the Usenet step.",
      ],
      [
        'Fill in what it asks for:',
        "usually a username and password, an API key, or a cookie. For a Newznab site Prowlarr doesn't list, enter its address.",
      ],
      ['Prowlarr tests it', "before saving. A wrong login shows the site's own message."],
      ['Prowlarr syncs it', "to Sonarr and Radarr as soon as it's added, changed or removed."],
      ['Behind Cloudflare?', 'dockarr sends that tracker through FlareSolverr and tries again.'],
      ['Your logins', 'go straight to Prowlarr. dockarr never stores or shows them.'],
    ],
    actions: [{ action: 'sync', label: 'Sync now', keys: 's', onlyAsFix: true }],
    links: ['prowlarr'],
    panel: 'indexers',
    panelTitle: 'Add your indexers',
    finish: 'Check the indexers',
  },
  plex: {
    intro: 'Connect your Plex server, or run a new one in the stack. Sonarr, Radarr, Tautulli and Seerr then use it.',
    points: [
      ['Sign in with Plex', "in the window that opens. dockarr keeps the token encrypted; it's never shown."],
      ['Your server:', 'the apps connect to it on your network. Sonarr and Radarr have Plex rescan what they import.'],
      ['A new server:', 'dockarr runs Plex in the stack, signs it in to your account and adds the libraries.'],
      ['Tautulli', 'watches the server, with the app login.'],
    ],
    panel: 'plex',
    actions: [{ action: 'connect', label: 'Set up Plex', keys: 'd' }], // shown by the panel
    links: ['tautulli'],
  },
  livetv: {
    intro:
      'Watch 24/7 channels of your own shows and movies, your IPTV channels and your live streams in Plex, with a guide.',
    points: [
      [
        'Tunarr',
        'makes channels from your Plex libraries, playing the files straight from the share. You choose what each channel shows in Tunarr.',
      ],
      [
        'Dispatcharr',
        "brings in your IPTV provider's channels and guide: an M3U playlist, or an Xtream Codes login (a server, username and password).",
      ],
      ['MediaMTX', 'receives live video from OBS or a camera. Each stream becomes a channel, from 900 up.'],
      [
        'Plex',
        "gets each as a tuner with its guide, at this server's address, whether Plex runs here or on another machine. Live TV in Plex needs Plex Pass.",
      ],
      ['Without a GPU,', 'Tunarr transcodes at 720p, which most CPUs keep up with for two viewers at once.'],
      ['Your logins', 'go straight to Dispatcharr. dockarr never keeps or shows them, nor your streaming password.'],
    ],
    forms: [
      { title: 'Your live streams', service: 'mediamtx', keys: ['stream_password', 'streams'] },
      { title: 'Dispatcharr through the VPN', service: 'dispatcharr', keys: ['vpn'] },
    ],
    actions: [
      { action: 'deploy', label: 'Deploy and connect', keys: 'd' },
      { action: 'register', label: 'Register in Plex', keys: 'r' },
    ],
    links: ['tunarr', 'dispatcharr'],
    panel: 'livetv',
    panelTitle: 'Your channels',
    panelLast: true,
  },
  domain: {
    intro:
      'Give every app an HTTPS name on your domain, like sonarr.example.com, and, if you like, publish Seerr for your Plex users.',
    points: [
      ['Your domain', 'must use Cloudflare for its DNS. dockarr uses a Cloudflare API token to manage it.'],
      [
        'On your network:',
        "each app's name points to this server, and Traefik serves it over HTTPS. The names work only on your network.",
      ],
      [
        'On the internet (optional):',
        'only Seerr, through a Cloudflare tunnel, so no ports are opened on your router.',
      ],
      [
        'Your DNS records are safe:',
        'dockarr changes only the records it created, and asks before replacing any others in the way.',
      ],
    ],
    forms: [
      { title: 'Your domain', global: ['domain'], needed: true },
      {
        title: 'A Cloudflare API token',
        global: ['cloudflare_api_token'],
        needed: true,
        links: [
          { label: 'Create the token in Cloudflare', url: accountTokenUrl() },
          { label: 'User token (names on your network only)', url: userTokenUrl() },
        ],
        steps: [
          "Open Cloudflare with the button below and pick your account. The token's name and permissions are ticked for you: Zone → Read, DNS → Edit, and Argo Tunnel (Legacy) → Edit for public access.",
          "Limit it to {domain}: under the zone resources, choose Specific zone → {domain}. Cloudflare can't pre-select a zone from a link.",
          'Create the token, then copy it and paste it below.',
          "Can't create account tokens (that needs Super Administrator)? A user token works for the names on your network, but Cloudflare doesn't offer the tunnel permission on user tokens, so it can't publish Seerr.",
        ],
      },
    ],
    panel: 'domain',
    actions: [
      { action: 'connect', label: 'Set up names', keys: 'd' }, // shown by the panel
      { action: 'tunnel', label: 'Set up public access', keys: 'p' },
    ],
  },
  requests: {
    intro: 'Seerr lets your Plex users request shows and movies. dockarr sets it up completely.',
    points: [
      ['Your Plex account', "becomes Seerr's admin. Your Plex users sign in with their own Plex accounts."],
      ['Plex', 'is connected with its TV and Movies libraries.'],
      ['Sonarr and Radarr', 'receive requests, with the quality profile Recyclarr adds (Setup → Apps).'],
      ['From anywhere:', 'with the tunnel on, users open its name on your domain; otherwise its port on this server.'],
    ],
    actions: [{ action: 'connect', label: 'Set up Seerr', keys: 'd' }],
    links: ['seerr'],
  },
  notify: {
    intro: "Hear about it when something breaks that dockarr can't fix by itself. Set up Discord, Pushover or both.",
    points: [
      [
        'What you hear about:',
        "an app that stays unhealthy or keeps restarting, the VPN going down, and anything the self-heal job can't fix. Then again when it's over.",
      ],
      ['Each problem once,', "not every minute while it lasts. It's on the Overview too."],
      ['Your webhook and keys', 'are kept encrypted, and checked without sending anything.'],
    ],
    forms: [
      {
        title: 'Discord',
        global: ['discord_webhook'],
        links: [{ label: 'How to make a webhook', url: 'https://support.discord.com/hc/en-us/articles/228383668' }],
      },
      {
        title: 'Pushover',
        global: ['pushover_user', 'pushover_token'],
        links: [{ label: 'Create the application token', url: 'https://pushover.net/apps/build' }],
      },
      { title: 'What to send', global: ['notify_repairs'] },
    ],
    actions: [
      { action: 'test', label: 'Send a test', keys: 't' },
      { action: 'seerr', label: 'Send Seerr’s requests here', keys: 's', onlyAsFix: true },
    ],
  },
}

/** The Setup step that sets up each service, for links from its app page. */
export const serviceStep: Record<string, string> = {
  gluetun: 'vpn',
  qbittorrent: 'downloads',
  sabnzbd: 'usenet',
  sonarr: 'apps',
  radarr: 'apps',
  bazarr: 'apps',
  flaresolverr: 'apps',
  unpackerr: 'apps',
  qbit_manage: 'apps',
  cleanuparr: 'apps',
  recyclarr: 'apps',
  prowlarr: 'indexers',
  plex: 'plex',
  tautulli: 'plex',
  traefik: 'domain',
  cloudflared: 'domain',
  seerr: 'requests',
  tunarr: 'livetv',
  dispatcharr: 'livetv',
  mediamtx: 'livetv',
}
