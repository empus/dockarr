# Security

dockarr holds the keys to your stack: VPN, tracker, Usenet and Plex credentials, and Docker on the host. Please report a security problem privately, not in a public issue.

## Reporting

Use **[Report a vulnerability](https://github.com/empus/dockarr/security/advisories/new)** (the repository's **Security** tab). Include the version (`docker inspect dockarr --format '{{.Config.Image}}'`), what an attacker needs (access to the LAN, an account, a role), and the steps to show it.

You'll get a reply within a week. A fix ships as a new patch release, with an advisory once it's out.

## Supported versions

Only the newest release gets fixes. Upgrade by running the installer again ([installation](docs/installation.md)).

## Scope

dockarr's admin UI is meant for your LAN and still requires a login. Reports about dockarr's own code, its installer and its image are in scope. Problems in the apps it runs (Sonarr, qBittorrent and so on) belong with those projects.
