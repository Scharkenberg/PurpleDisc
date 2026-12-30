# Android release signing

Android refuses to install an unsigned APK, and it refuses to *upgrade* an app
whose new APK is signed by a different key than the installed one. So a release
build must be signed with a **stable release keystore** you keep forever. Unlike
macOS/Windows there is no CA or notarization — you self-sign; the keystore *is*
the identity.

`.github/workflows/android-apk.yml` (called by `build-android.yml` for the phone and
`build-android-tv.yml` for the TV) builds **release-signed** universal and per-ABI
APKs. On a version tag it fails when any signing secret is absent, so a release never
publishes an APK signed with another key. A run by hand without the secrets signs with a
key made for that run: that APK installs, but not over a release.

## The keystore

Make it once, on your own computer, and choose a password when `keytool` asks (PowerShell, any JDK):

```powershell
keytool -genkeypair -v -keystore purpledisc-release.p12 -storetype PKCS12 -alias purpledisc -keyalg RSA -keysize 4096 -validity 12000 -dname "CN=Purple Disc"
```

Its certificate's fingerprint, the line `SHA256:`, is the variable below:

```powershell
keytool -list -v -keystore purpledisc-release.p12 -alias purpledisc
```

> ⚠️ **Never lose this keystore.** Without it there is no update for existing installs: each
> would have to be uninstalled and installed again, losing its data. Keep two copies in separate
> places, one offline, and the password apart from them. Never commit either. GitHub's secrets
> cannot be read back, so they are no backup.

## F-Droid APK

The regular Android release is built explicitly with
`-PupstreamUpdates=true`, so installs from GitHub keep the in-app update check.
The F-Droid binaries are built with `-PupstreamUpdates=false`, because F-Droid
owns updates for that installation. There is one APK per ABI:

- `PurpleDisc-android-fdroid-<version>-<versionCode>.apk`
- `armeabi-v7a`: base Android version code × 10 + 1
- `arm64-v8a`: base Android version code × 10 + 2
- `x86`: base Android version code × 10 + 3
- `x86_64`: base Android version code × 10 + 4

For version `4.0.0` (base code `27`), the four APKs therefore use codes
`271` through `274`. Normal phone and TV GitHub builds use the same mapping;
their universal APKs use the `× 10` code. A later GitHub release can therefore
still upgrade an installation that originated from F-Droid.

`.github/workflows/fdroid-reproducible.yml` builds all four unsigned F-Droid
variants at F-Droid's canonical source path, signs them with APK Signature
Schemes v2/v3, and reconstructs each result with `apksigcopier` before
publication. The workflow is manual by design. Its `source_ref` must be the full
commit hash reviewed in fdroiddata, and the main GitHub release must already
contain `SHA256SUMS.txt`.

## GitHub repository secrets

Settings → Secrets and variables → Actions. On a version tag the workflow needs all four secrets.

| Secret | Value |
| --- | --- |
| `ANDROID_KEYSTORE_BASE64` | the file as text; this copies it: `[Convert]::ToBase64String([IO.File]::ReadAllBytes("$PWD\purpledisc-release.p12")) \| Set-Clipboard` |
| `ANDROID_KEYSTORE_PASSWORD` | the keystore password |
| `ANDROID_KEY_ALIAS` | `purpledisc` |
| `ANDROID_KEY_PASSWORD` | the same password (PKCS12 has one for both) |

On the *Variables* tab, `ANDROID_EXPECTED_CERT_SHA256` holds the fingerprint; the workflows then
refuse an APK signed with any other key. The F-Droid workflow needs it, and
`AllowedAPKSigningKeys` in `packaging/fdroid/fdroiddata/dev.scharkenberg.purpledisc.yml` must name
the same one (lower case, no colons).

`gui/android/app/build.gradle.kts` reads these via environment variables set by
the workflow. CI produces a universal APK plus `armeabi-v7a`, `arm64-v8a`, `x86`
and `x86_64` APKs for both the mobile and TV flavors, all signed with the same
release key. The stable release names are `PurpleDisc-android*.apk` and
`PurpleDisc-androidtv*.apk`.

## Notes

- **Local builds**: `./gradlew assembleMobileRelease` on a dev machine with no
  keystore env produces an *unsigned* release APK (won't install) — use the debug
  variant locally, or export the four env vars to sign.
- **Play Protect**: sideloaded APKs from outside the Play Store still show an
  "unknown source" warning on install. Release-signing fixes installability,
  upgrades and integrity — it does **not** remove that Play Protect prompt (only
  Play Store distribution does, which a Deezer downloader can't use).
- **Verify** an APK's signer: `apksigner verify --print-certs app-mobile-release.apk`.
