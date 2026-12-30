# Security policy

## Reporting a vulnerability

Please do not open a public issue for a security problem. Report it privately
through GitHub's **Security → Report a vulnerability** form on
[sndgth/torre](https://github.com/sndgth/torre/security/advisories/new), or
email the maintainer listed on the GitHub profile.

Include the affected version, platform, reproduction steps and impact. We aim
to acknowledge reports within 72 hours and publish a fix and advisory as soon
as is practical.

Torre runs entirely on your machine. It has no accounts, telemetry or server
component. The main attack surface is untrusted torrent metadata and media
parsed by the local BitTorrent client, ffmpeg and the system media stack, so
keep those dependencies up to date.
