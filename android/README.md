# FTN Admin (Android)

Native admin app for the ftnbilling server (`https://odin.co.ke`, REST API `/api/v1`): home
dashboard and live router status, customers and payments, alerts, new devices on a router, router
setup (bootstrap line, checks, reset) and remote WinBox details. It signs in with the admin's
username and password (plus a second factor when the server asks for one); the access and refresh
tokens are kept encrypted with an Android Keystore key, and the phone is listed as a device that an
owner can revoke from the server or from Settings. There is no VPN or WebView in the app.

Package `ke.co.ftw.ftnadmin`, minSdk 26, targetSdk 36. Single module `app`, Kotlin, Compose,
Material 3, manual DI (`AppContainer`).

## Build

CI is the reference build (`.github/workflows/android.yml`: lint, unit tests, `assembleDebug`).
The Gradle wrapper jar is not committed; CI uses a pinned Gradle (9.3.1). Locally, open `android/` in
Android Studio (it generates the wrapper) or run:

```
gradle -p android lint testDebugUnitTest assembleDebug
```

Needs JDK 17. The debug APK is `android/app/build/outputs/apk/debug/app-debug.apk`
(application id `ke.co.ftw.ftnadmin.debug`, installs next to a release build).

If the toolchain ever fails to resolve, the fallback is AGP 8.13.x, Gradle 8.14.x,
`org.jetbrains.kotlin.android` plus the Compose plugin at Kotlin 2.2.21.

## Releases

A release is a signed APK published as a GitHub Release that is never marked "latest":
`deploy/install.sh` installs the server from `releases/latest`, so an Android release must not
become "latest" (the server workflow `release.yml` passes `--latest` for the same reason).
Each release has three assets: `odin-X.Y.Z.apk`, `odin-X.Y.Z.apk.sha256` and
`update.json` (read by the in-app update check, see below). Releases before 0.4.0 named the APK
`ftn-admin-X.Y.Z.apk`; apps 0.2.0 and 0.3.0 only accept that name in their update check (later apps accept
both). While phones are still on those versions, keep **legacy_name** on in Run workflow (the default; tag pushes always count as legacy): the release then also
carries the same APK as `ftn-admin-X.Y.Z.apk` (+ `.sha256`) and `update.json` points at that name.

**Secret.** The signing key lives in this repository, encrypted: `android/signing/ftn-admin-signing.enc`
(AES-256-CBC, PBKDF2, 600000 iterations; a tar of `release.jks` and `signing.env`). The only secret
is its passphrase, stored as the secret `ANDROID_SIGNING_PASSPHRASE` of the GitHub
environment `release` (Settings > Environments > release > Environment secrets). The release job runs in that
environment and only for commits that are on `main`. Without it the release job stops at once with a message
naming it. The job also refuses to publish unless the APK is signed with the expected certificate
(SHA-256 `B9:4C:E4:0D:7A:66:F0:7E:B3:FB:CC:56:F0:FE:9B:EA:1E:D6:CF:5A:46:B1:01:13:D7:F0:6C:96:FA:42:89:C4`).

**Cut a release from the web (no git needed).**

1. GitHub > Actions > **android** > **Run workflow**.
2. Branch `main`, `version` = for example `0.2.0` (digits `X.Y.Z`). The workflow creates the tag
   `android-v0.2.0` and the release. Leave `version` empty to only run a build. `legacy_name` is on by default
   (and always on for a pushed tag) while phones may still run app 0.2.0 or 0.3.0 (see above); switch its default
   off in `.github/workflows/android.yml` once every phone runs 0.4.0 or later.
3. Wait for the `release` job. Phones with "Check for updates automatically" on offer the update
   within about six hours; More > App settings > Check for updates does it at once.

Pushing a tag `android-vX.Y.Z` does the same. `versionName` comes from the tag; `versionCode` is the
workflow run number, so every release is higher than the one before (Android needs that to update).

**Key backup.** Keep both halves: the encrypted file (it is in the repo, so it is backed up with it;
also keep a copy elsewhere) and the passphrase in a password manager. If the passphrase is lost
the key cannot be decrypted, no further updates can be built, and installed apps cannot be updated:
Android refuses an APK signed with a different key, so every phone would have to uninstall the app
and import the tunnels again. Never commit the decrypted `release.jks` or `signing.env`.
Local `assembleRelease` without the key produces an unsigned APK.

**In-app update check.** Release builds read `https://api.github.com/repos/blacksan/ftnbilling/releases`,
take the newest published release whose tag starts with `android-v` (server releases `v*` are ignored),
and read its `update.json`. An update is offered when its `versionCode` is higher than the installed
one. The APK is downloaded with OkHttp only from `github.com`, `objects.githubusercontent.com` and
`release-assets.githubusercontent.com` over https, checked against the size and SHA-256 in
`update.json`, and its signing certificate must equal the installed app's before the system installer
is opened. Debug builds (`.debug` application id) show the section disabled.

## Install (sideload) and verify

```
sha256sum -c odin-X.Y.Z.apk.sha256
adb install odin-X.Y.Z.apk      # or open the APK on the phone (ftn-admin-X.Y.Z.apk for releases before 0.4.0)
```

## Using it

1. Install the release APK (see above), open the app and sign in with the admin account.
2. Settings: app lock (biometric or screen lock), hiding content from screenshots, theme, signed-in
   devices (revoke), updates, and Sign out (revokes this phone on the server and deletes the session).

## Apartments

An apartment is a building that one or more routers serve (many-to-many); a router is not an apartment.
More > Apartments (and the Apartments chip on Customers) lists them, with flats active/total and online now.
The detail screen shows the routers, the flats and the caretaker and landlord contacts with Call (tel:) and
WhatsApp links; the form creates or edits an apartment and links or unlinks routers. Adding a customer picks
the apartment and unit first (the router is automatic when the apartment has one). A customer can be moved to
another apartment from their page, and New devices shows "Belongs to ..." for a MAC of another apartment with
a confirmed "Move customer here". The old router contacts screen is gone: contacts live on the apartment.

## Network map (MapLibre, OpenFreeMap)

The Network tab has three views: **Map** (MapLibre Native on OpenFreeMap's calm "Positron" style, one pin per apartment
with a GPS point), **List** (the same data as cards with "Open in Google Maps") and **Live** (the router-by-router clients
and interfaces the tab showed before). Pins are Lattice Teal (all good), slate (some offline) or red (router down); pins
close together merge into a count bubble in the worst state of its members, and tapping a bubble zooms in. Tap a pin for a
bottom sheet with the summary (houses active/total, online now, routers, OLTs and ONUs online, open alerts) and the
equipment installed there, each row opening its screen (router, OLT form, customer, Equipment tab), plus Open apartment and
Open in Google Maps (a `geo:` intent, with the Google Maps link as fallback; this only opens the other app). Apartments
without a point are listed under the map ("No location yet") with Add GPS. Data comes from `GET /api/v1/network/map`.
Pin colours are the one place colours are fixed in code (`MarkerState.argb()`): a map pin must look the same on every theme.

**No key, no account.** The style, tiles, fonts and icons come from `https://tiles.openfreemap.org` (HTTPS; the network
security config needs no exception). The SDK is `org.maplibre.gl:android-sdk` (version in `gradle/libs.versions.toml`),
used through an `AndroidView` rather than the community `maplibre-compose` wrapper, which is still young and moving fast;
the screen needs one clustered GeoJSON source, four layers and three taps. The SDK's attribution button (OpenFreeMap,
OpenMapTiles, OpenStreetMap) stays on. The old `MAPS_API_KEY` Gradle property, environment variable and manifest
placeholder are gone; an old value is simply ignored. OpenFreeMap is a free community service: the map loads tiles only
while the Map view is open.

## Security notes

- Tokens and the install id are AES-256-GCM encrypted with an Android Keystore key (StrongBox when
  available) in app storage; backups and device transfer are off (`allowBackup=false`).
- All traffic is HTTPS to the server; cleartext is not permitted and only system certificate
  authorities are trusted (network security config).
- FLAG_SECURE (no screenshots or recents preview) is on by default and toggled in Settings.
- The update check talks only to GitHub with a separate OkHttp client that carries no admin token.

## Manual test checklist (needs a phone and a server)

- [ ] Sign in, then force-stop and reopen: still signed in. Sign out: the phone shows as revoked.
- [ ] App lock: biometric or PIN prompt after the lock timeout.
- [ ] Home: Today fits the screen without scrolling at the default font size (and scrolls instead of clipping in landscape,
      in split screen and at a large font size), in three labelled groups: Finance (the revenue card opens Money, Today's
      payments opens Payments), Customers (Houses and Ending soon open the Customers tab) and Network (the throughput card,
      with the routers up, the share up today and the latency in one line, opens the Network view and keeps its "N/M routers"
      note), and shows the 7-day average, offline houses, the day's peak download, and unmatched payments only when there are
      some; More > New devices lists the devices seen on any router (MAC conflicts, "no plan" and pending router tasks are
      web-only); the floating header and bottom bar are unchanged; Today / Money / Network switch the cards (the choice stays
      after rotating and after another tab); pull to refresh works.
- [ ] Network > Map: the base map loads (positron grey, attribution button bottom right); pins in teal, slate and red; zoom out and close pins merge into a count bubble, tap it to zoom in; tap a pin for the sheet; its rows open the router, OLT, customer and Equipment screens; Open in Google Maps works; apartments without GPS are under "No location yet". List and Live chips still work.
- [ ] Router page shows the tunnel address and the remote WinBox line (or the "No report" line).
- [ ] Router page (owner): "Open WebFig" opens the browser at the admin's step-up page (only when the server has WEBFIG_DOMAIN; operators and viewers do not see it).
- [ ] A release build offers an update when a higher `android-v*` release exists, downloads it,
      and the system installer opens; a debug build shows the update section as switched off.

## Theme

The app follows the owner's standard Android theme (Material 3 Expressive) with the **Odin Connect** brand: deep teal-ink
surfaces, the globe's teal (`primary`) and the thunderbolt's gold (`secondary`), the Outfit font for all text and Geist Mono
for machine identifiers. The approved mock-ups and their generator (the source of every colour, size and icon) are in
`android/design/`. Code lives in `app/src/main/kotlin/ke/co/ftw/ftnadmin/ui/theme/` (`Color.kt`, `Shape.kt`, `Type.kt`,
`Theme.kt`), brand `OdinConnectBrand`, entry point `AppTheme(...)`. Shared pieces are in `ui/common/`: the floating pill header
(`PillBars.kt`), the duotone tab icons (`OdinIcons.kt`), stat tiles, sparkline and ring gauge. On phones the tabs use a floating
pill bottom bar (`ui/nav/MainShell.kt`); from 600 dp wide the navigation rail is used. Screens never hard-code colours, shapes or
text sizes: use `MaterialTheme.colorScheme` / `shapes` / `typography`, and `AppTheme.extended` for status
(tunnel Up = success, Connecting = warning, Error = error). Dynamic colour is off by default and can be
enabled in Settings ("Use wallpaper colours (Android 12+)"). `material3` is pinned to `1.5.0-rc01` in
`gradle/libs.versions.toml` (overrides the BOM). The XML theme uses an AppCompat DayNight parent because
androidx.biometric needs it, and the launch screen uses `androidx.core:core-splashscreen`.
