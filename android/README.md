# Brave Origin Proxy — Android

On-device port of `brave-origin-proxy`. The app runs the proxy inside Android,
exposes a VPN on/off switch, and installs the local CA needed to terminate TLS
for Brave's Origin endpoints.

## How it works

- `go/mobile` builds the proxy core as a gomobile AAR. It serves an HTTP forward
  proxy and a SOCKS5 proxy on random loopback ports.
- `ProxyVpnService` establishes a full-tunnel `VpnService` and hands the TUN
  file descriptor to `tun2socks` (gVisor netstack), which forwards TCP and UDP
  to the local SOCKS5 listener.
- The SOCKS5 server inspects the TLS ClientHello (SNI). Connections for
  `payment.rewards.brave.com` and `account.brave.com` are terminated with the
  local CA; everything else is relayed to the real destination.
- Receipt submissions and the order / credential GETs are answered locally with
  the purchase ID configured in the UI. `account.brave.com/?intent=recover&product=origin`
  serves a local restore page that calls Brave's own restore API.
- UDP/443 (QUIC) is dropped on purpose so the intercepted hosts stay on TCP and
  can be terminated locally. Browsers fall back to TCP automatically.
- The CA private key stays in the app's private storage. Only the public CA is
  handed to Android's certificate installer.

The app excludes its own package from the VPN, so the proxy's upstream sockets
use the regular network instead of looping back into the tunnel.

## Project layout

```
android/
  app/                    Kotlin UI, VpnService, certificate helpers
  go/mobile/              proxy core + gomobile entry points
  go/go.mod               Go module (tun2socks + gVisor)
  gradle/ gradlew         Gradle 8.14.3 wrapper
.github/workflows/android-debug.yml
```

## Build with GitHub Actions

The workflow `.github/workflows/android-debug.yml` runs on pushes that touch
`android/**`, on pull requests, and manually (`workflow_dispatch`).

It installs JDK 17, Go, the Android SDK (platforms 24 and 35), and NDK
27.2.12479018, builds the gomobile AAR, runs `:app:assembleDebug`, verifies the
APK signature, and uploads the APK as the `brave-origin-proxy-debug-apk`
artifact.

Platform 24 is required by `gomobile bind -androidapi 24` because gomobile
compiles its Java stubs against `platforms/android-24/android.jar`.

The APK is signed with the standard Android debug key that the Android Gradle
plugin creates at `~/.android/debug.keystore` (`androiddebugkey` / `android`).
The workflow prints the key's SHA-1 and SHA-256 fingerprints.

Supported ABIs: `arm64-v8a` and `x86_64` (gVisor requires a 64-bit target).

## Build locally

Requirements: Go 1.26+, JDK 17, Android SDK platforms 24 and 35, NDK
27.2.12479018.

```powershell
cd android\go
go test ./...
$mobile = go list -m -f '{{.Version}}' golang.org/x/mobile
go install "golang.org/x/mobile/cmd/gomobile@$mobile"
go install "golang.org/x/mobile/cmd/gobind@$mobile"
gomobile init
gomobile bind -target=android/arm64,android/amd64 -androidapi 24 -o ..\app\libs\proxy.aar .\mobile
cd ..
.\gradlew :app:assembleDebug
```

The APK is written to `android/app/build/outputs/apk/debug/app-debug.apk`.
`android/app/libs/proxy.aar` is generated and intentionally ignored by git.

## Use

1. Enter a purchase ID (letters, digits, `. _ ~ -`). Use the same ID inside
   Brave.
2. Tap **Install certificate**. Android's certificate installer opens; confirm
   the CA. If the installer cannot be launched, the app falls back to
   `ACTION_CREATE_DOCUMENT`, saves `brave-origin-ca.crt` where you choose, and
   shows the manual steps:
   **Settings → Security → Encryption & credentials → Install a certificate →
   CA certificate**.
3. Turn on **Android VPN** and accept the system prompt.
4. Open `https://account.brave.com/?intent=recover&product=origin` in Brave and
   tap **Restore**. The proxy log should show the synthetic order, receipt, and
   credential responses.
5. Turn the VPN off when you are done. The CA stays installed until you
   remove it (see below).

The certificate card shows the CA's display name, expiry date, SHA-256
fingerprint, and whether the exact CA is present in Android's trusted
credential store. The name shown is the certificate's `CN`
(`Brave Origin local proxy CA`) — the same name Android lists under
**Trusted credentials → User**.

Both the CA and the leaf certificate issued for the intercepted hosts are
valid for ten years (the leaf never outlives the CA).

## Reinstall and the saved CA copy

Android deletes app-private files on uninstall, so a fresh install would
otherwise generate a new CA and break the certificate you already trusted.

On Android 10+ the app writes a copy of the CA (certificate + private key) to:

```
Download/BraveOriginProxy/brave-origin-proxy-ca.p12
```

The file is a PKCS#12 bundle with the fixed password
`brave-origin-proxy-ca`. On the first launch after a reinstall the app imports
it back into private storage and re-issues the leaf, so the CA that is already
installed in **Trusted credentials → User** keeps working.

Notes:

- The saved copy contains the CA private key. It is a convenience copy, not a
  security boundary. Delete it when you no longer need the proxy.
- The app recreates the copy on launch if it is missing.
- API 28 and older have no permission-free Downloads access; the saved copy is
  not used there.
- If you already trusted a CA from a build that did not create this copy, you
  must install the CA once more after updating. Later reinstalls reuse the
  saved copy.

## Remove the CA

Android does not let apps delete a trusted CA. The app shows the exact steps and
opens the credential screen for you:

1. Tap **Remove certificate…** in the certificate card.
2. Tap **Open credential settings**. On AOSP this opens
   **Settings → Security → Encryption & credentials → Trusted credentials →
   User** directly; OEM builds may land on the Security dashboard instead.
3. Tap **Brave Origin local proxy CA**, then **Remove** / **Uninstall**.

Manual path: **Settings → Security → Encryption & credentials → Trusted
credentials → User → Brave Origin local proxy CA → Remove**.

The card refreshes when you return to the app and switches back to
"Not installed" once the CA is gone. Remove the CA when you no longer need the
local proxy; Brave will reject the proxy's certificates afterwards.

## Caveats

- Debug builds only; do not distribute the APK.
- Brave must trust user-installed CAs. The stock Android Chromium stack does,
  but verify against the Brave build you use.
- The synthetic order and token are local test data. They are not issued by
  Brave's servers and do not grant a real purchase.
- The VPN routes all device traffic while enabled. The proxy keeps working when
  the app is in the background because Android binds the VPN service, but the
  activity shows the state only while it is open.
- Certificate installation on Android 11+ requires a screen lock.
- Some OEM builds restrict the CA installer intent; use **Save .crt file** in
  that case.
