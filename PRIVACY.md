# Purple Disc Privacy Policy

Effective date: December 10, 2026

This policy applies to Purple Disc applications and command-line tools published
from the official Purple Disc repository. Purple Disc is an independent,
open-source project and is not affiliated with or endorsed by Deezer.

## Summary

Purple Disc does not operate an account service or analytics backend. The project
maintainers do not receive your Deezer credential, library, listening history,
searches, downloads, or playback activity through Purple Disc. The application
processes this information on your device and communicates directly with the
services and devices described below.

Purple Disc contains no advertising SDK, behavioral analytics, or automatic
crash-reporting SDK, and the project maintainers do not sell personal data.

## Information handled by the application

### Deezer session and account data

Purple Disc uses your Deezer `arl` session cookie as a credential. Depending on
the client, you provide it directly or Purple Disc captures it after you sign in
through an embedded Deezer web page. The credential is stored in the
application's local configuration directory so that you remain signed in. It is
sent to Deezer when needed to authenticate requests; it is not sent to the
Purple Disc maintainers.

To provide its features, Purple Disc requests and processes Deezer account,
library, search, playlist, playback, entitlement, and media information. Actions
such as editing a playlist, liking a track, or reporting playback are sent
directly to Deezer. Deezer's own terms and privacy policy apply to information
processed by Deezer and to the embedded sign-in page.

### Information stored locally

Purple Disc may store the following on your device:

- your Deezer session credential;
- application preferences and optional remote-control credentials;
- listening history, one file for each account or Family profile
  (`history/<user id>.jsonl`), logs, artwork, and an encrypted media cache;
- tracks or episodes that you explicitly download; and
- local device-discovery and connection settings: whether other devices must pair
  (`control-require-pairing.txt`) and the sessions other devices gave this one
  (`peer-sessions.json`, emptied at sign-out).

These files remain on your device unless you place them in a synchronized
folder, back them up, or share them yourself. Desktop and terminal clients store
configuration under the platform's application-data or configuration directory,
commonly `~/.config/purpledisc` on Unix-like systems and
`%APPDATA%\purpledisc` on Windows.

### Update checks

Purple Disc checks the public GitHub Releases API for new versions. This request
does not include your Deezer credential or library data. GitHub receives the
ordinary connection information associated with an HTTPS request, such as your
IP address and user agent, under GitHub's privacy policy.

### Optional integrations and local-network features

- If you configure Discord Rich Presence, Purple Disc sends now-playing details
  such as track title, artist, playback state, and timestamps to the Discord
  client running on your device. Discord then processes that information under
  its own privacy policy.
- If you connect ListenBrainz (Settings › Scrobbling, off until you enter a user
  token), Purple Disc sends the title, artist, album and length of each song that
  starts (now playing) and of each song played long enough to count (a listen),
  with the time it played, to ListenBrainz (listenbrainz.org) together with your
  user token. Podcast episodes and radio stations are not sent, and a private
  session sends nothing. The token and any listens waiting to be sent are stored
  in the application's configuration directory (`scrobble.json`, or the app's
  secure storage where the app keeps its credentials itself) until you
  disconnect. ListenBrainz processes that
  information under its own terms and privacy policy.
- If you turn on lyrics from another source (Settings, off by default), the
  title, artist, album and length of a track Deezer has no lyrics for are sent
  to LRCLIB (lrclib.net) to look them up. LRCLIB processes that request under
  its own terms; no account or session data is sent.
- If you enable Purple Disc Connect, the web remote, or LAN control, playback
  state and commands can be exchanged with devices on your local network. The
  feature may use an account proof, pairing code, or locally configured access
  token. The account proof is your Deezer user id, which is public: while
  "Require pairing" is off, anyone on the network who knows it can see what plays
  and control it. A device you pair sends its name (such as "Purple Disc for
  Android"), kept in memory until the app closes. The feature is disabled or restricted to the local device unless you enable
  broader access.
- Your operating system, app store, package manager, or distribution platform
  may independently collect download, installation, or crash information under
  its own settings and privacy policy. Purple Disc does not automatically send
  that information to the project maintainers.

### Hosts the application contacts

These are all the internet hosts the Purple Disc engine connects to; a test fails when the
engine's code names or contacts any other (`TestEngineHostsArePublished`). Deezer's own sign-in
page, shown in a web view, loads what Deezer and the provider you sign in with load.

<!-- hosts: one per line, "*." matches any subdomain -->
- `www.deezer.com`, `api.deezer.com`, `auth.deezer.com`, `pipe.deezer.com`, `media.deezer.com`,
  `live.deezer.com`: Deezer's service (your session, library, catalog, streams, the live socket).
- `*.dzcdn.net`: Deezer's content network (covers, pictures, audio).
- `api.github.com`, `github.com`, `objects.githubusercontent.com`: the update check and an
  update's download (`github.com/Scharkenberg/PurpleDisc` releases).
- `lrclib.net`: lyrics from another source, only when you turn it on.
- `api.listenbrainz.org`: scrobbling, only when you connect ListenBrainz.
<!-- /hosts -->

Besides these, a podcast episode streams from the host its feed names, and Purple Disc
Connect, the web remote and LAN control talk to devices on your local network.

## Retention and deletion

The Purple Disc maintainers do not retain the application data described above
because they do not receive it. Local data remains until you clear it in the
application, sign out where that option is available, delete the Purple Disc
configuration/application-data directory, and separately remove any media you
downloaded outside that directory. You can revoke the stored session by signing
out of Deezer sessions or changing the relevant Deezer account credentials.

Uninstalling a package may not remove configuration, caches, or downloaded
media; remove those files manually if you want them deleted.

## Security

Treat the Deezer `arl` value and Purple Disc remote-control tokens like
passwords. Purple Disc restricts sensitive configuration files with local file
permissions where the platform supports it, but anyone who can access your user
account or its files may be able to read them. Do not post credentials in bug
reports, screenshots, or logs.

## Changes and contact

Material changes to this policy will be published in this file with a revised
effective date. For privacy or security reports involving credentials or other
sensitive information, report them privately through GitHub's vulnerability reporting (<https://github.com/Scharkenberg/PurpleDisc/security/advisories/new>). GitHub issues are public, so
never include a session cookie, password, access token, or other private
information in an issue.

For non-security questions, open a GitHub issue (<https://github.com/Scharkenberg/PurpleDisc/issues>).
