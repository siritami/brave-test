# TuiBrave

On-device MITM proxy for Brave Origin, ported from `brave-origin-proxy` to
Android and Windows. Both builds share one Go core: it answers Brave's Origin
order / receipt / credential requests locally with the Purchase ID you enter,
and terminates TLS only for `payment.rewards.brave.com` and
`account.brave.com`.

```
go/            shared Go module — proxy core, certificates, interception
android/       Android app (VpnService, CA installer, Purchase ID UI)
windows/       Windows desktop app (system proxy, per-user Root store)
.github/       CI: debug APK + TuiBrave.exe
```

## Platform behaviour

| | Android | Windows |
|---|---|---|
| Traffic path | `VpnService` + tun2socks → loopback SOCKS5 | Windows system proxy → loopback HTTP proxy |
| CA store | User trusted credentials | Current-user Trusted Root |
| Install/remove | KeyChain intent + manual fallback | CryptoAPI, no admin prompt |
| Branding | `TuiBrave` | `TuiBrave` |
| Theme | Material3 DayNight (system) | Windows app mode (system) |

## CI

- `.github/workflows/android-debug.yml` — builds the gomobile AAR, then a
  debug-signed APK (artifact `brave-origin-proxy-debug-apk`).
- `.github/workflows/windows-build.yml` — builds `tuibrave.exe`
  (artifact `tuibrave-windows-exe`).

Both workflows also trigger when `go/**` changes.

## Use (both platforms)

1. Install the CA.
2. Turn the proxy / VPN on.
3. In Brave open **Settings → General → Brave Origin** and enter the same
   Purchase ID (default `TuiBrave-123`).
4. Restore from `https://account.brave.com/?intent=recover&product=origin`.

See [android/README.md](./android/README.md) and
[windows/README.md](./windows/README.md) for details.

The synthetic order and token are local test data; they do not grant a real
purchase. Debug builds only — do not distribute.
