# Management

How to use dockarr day to day. Features land phase by phase; this page covers what exists today.

## Signing in

- The first visit asks you to create the admin account. After that you sign in with it.
- Sessions last 30 days per browser. **Sign out** is in Settings and in the command palette.
- After 5 failed sign-ins (password or passkey) from the same IP, that IP is locked out for 15 minutes.
- With passkeys set up, choose **Sign in with a passkey**. No username is needed.

## Passkeys

Passkeys let you sign in with Touch ID, Face ID, Windows Hello, your phone or a security key instead of typing a password. They need dockarr on an HTTPS address ([setup](installation.md#https-and-passkeys)).

- **Add:** Settings → Passkeys, give it a name (for example "MacBook" or "iPhone"), then choose **Add passkey** and confirm on your device. Add one for each device you use. Passkeys stored in iCloud Keychain or Google Password Manager sync to your other devices automatically.
- **View:** each passkey shows when it was added and when it was last used.
- **Remove:** choose **Remove** and confirm. Do this for a lost or retired device. Your password and other passkeys keep working.

## Overview

The landing page shows:

- **Headline:** "All systems nominal", or how many apps need attention (unhealthy, restarting, or dead), or "Docker is unreachable".
- **Headline numbers:** running containers, total CPU, memory, and network-in rate across all containers.
- **Services:** a tile per container with a status light, CPU sparkline, CPU and memory. Click a tile, or select it with `j`/`k` and press `↵`, to open its detail page.

Stats refresh every 3 seconds over a live stream. The container list refreshes every 5 seconds.

## Apps

- **Apps** lists every container with status, CPU, memory, image and published ports.
- Press `/` to filter by name or image, and `Esc` to clear the filter.

Selecting an app opens its detail page:

| Tab | Contents |
|---|---|
| **Logs** (`1`) | The last 500 lines, then new lines as they arrive. Filter text with highlighted matches, level chips (info, warn, error, debug), follow (`f`), wrap (`w`), and download. Scrolling up pauses follow. |
| **Info** (`2`) | Networks, published ports, restart policy, and mounts |

- The **Resources** panel shows live CPU (with a sparkline) and memory against its limit.
- **Open ↗** (`o`) opens the app's own web UI on its first published port.

> Starting, stopping, restarting and updating apps comes in Phase 2.

## Keyboard shortcuts

Press `?` anywhere to see the shortcuts active on the current screen. Every shortcut has a clickable equivalent.

| Keys | Action |
|---|---|
| `⌘K` / `Ctrl K` | Command palette: jump to any app or page, change preferences, sign out |
| `g o` / `g a` / `g s` | Go to Overview / Apps / Settings |
| `j` `k` (or `↓` `↑`) | Move through tiles and lists |
| `↵` | Open the focused item |
| `1`–`9` | Focus a numbered panel (on app pages, `1`/`2` switch tabs) |
| `/` | Focus the page's filter box |
| `[` | Collapse or expand the sidebar |
| `?` | Show all shortcuts |
| `Esc` | Close a dialog or clear a filter |

## Settings

- **Density:** *Comfortable* or *Compact*. Compact tightens spacing and type so more fits on screen.
- **Sidebar:** expanded, or icons only.
- **Account:** shows who is signed in, with a sign-out button.
- **Passkeys:** see [Passkeys](#passkeys).

Appearance settings are saved per browser.

## On a phone

On narrow screens, the sidebar becomes a bottom tab bar (Overview, Apps, Settings, Search), and tiles and tables reflow to fit. Everything available on desktop works on mobile.

## Lost the admin password

If you have a passkey, sign in with it. Otherwise, until account management arrives, reset dockarr by deleting its database. **This removes all dockarr settings and accounts**; your containers are unaffected.

```sh
docker stop dockarr
sudo rm /opt/dockarr/dockarr.db*
docker start dockarr
```

The next visit shows the first-run account setup again.
