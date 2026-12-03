<div align="center">

<img src="docs/icon.png" width="96" alt="clipsync icon">

# clipsync

Copy on one device, paste on another.

[![Latest release](https://img.shields.io/github/v/release/iyazerski/clipsync?color=3b6cf6)](https://github.com/iyazerski/clipsync/releases/latest)
[![Mac · Windows · Android](https://img.shields.io/badge/Mac%20·%20Windows%20·%20Android-black)](#install)
[![License: MIT](https://img.shields.io/badge/license-MIT-green)](LICENSE)
[![Buy me a coffee](https://img.shields.io/badge/buy%20me%20a%20coffee-FFDD00?logo=buymeacoffee&logoColor=black)](https://buymeacoffee.com/iyazerski)

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/hero-dark.png">
  <img src="docs/assets/hero-light.png" width="840" alt="clipsync running on desktop and Android, syncing MacBook Air, Pixel 9, and Office PC">
</picture>

</div>

Universal Clipboard is Apple-only, Phone Link needs a Microsoft account, and KDE Connect needs the same Wi-Fi. clipsync syncs your clipboard across Mac, Windows, and Android over any network.

- **Any network.** Works across home Wi-Fi, office networks, and mobile data.
- **End-to-end encrypted.** Encrypted with AES-256-GCM using a shared 256-bit key. Password manager copies are skipped automatically.
- **No account, self-hostable.** No sign-up or tracking. Use the free public relay (`clip.iyazerski.dev`) or [host your own](docs/self-hosting.md).
- **Open source.** Free and MIT licensed.

<a id="get-started"></a>
## Install

Download from the [website](https://iyazerski.github.io/clipsync/) or install directly:

- **macOS (13+, Apple silicon & Intel):** [GitHub Releases](https://github.com/iyazerski/clipsync/releases/latest) (`.dmg`) · `brew install --cask iyazerski/tap/clipsync`
- **Android (14+):** [clipsync.apk](https://github.com/iyazerski/clipsync/releases/latest/download/clipsync.apk)
- **Windows (10/11, 64-bit):** [GitHub Releases](https://github.com/iyazerski/clipsync/releases/latest) (`.exe`) or PowerShell (verifies `SHA256SUMS` and skips SmartScreen):

  ```powershell
  irm https://github.com/iyazerski/clipsync/releases/latest/download/install.ps1 | iex
  ```

Mac and Windows builds aren't signed yet: on Mac, open clipsync once and allow it under **System Settings → Privacy & Security → Open Anyway**; on Windows, click **More info → Run anyway** in SmartScreen (the PowerShell command skips this). Every release is built by GitHub Actions ([verify a download](SECURITY.md#check-a-download)).

<details>
<summary><b>Windows Defender blocked the install?</b></summary>

New builds don't have Defender reputation yet. If **Use advanced protection against ransomware** is on, allow clipsync's folder in an administrator PowerShell, then install again:

```powershell
Add-MpPreference -AttackSurfaceReductionOnlyExclusions "$env:LOCALAPPDATA\Programs\clipsync"
```

On a work PC, ask IT to allow that folder.

</details>

## Pair

1. **First computer:** Open clipsync and click **Set up my first device**.
2. **Other computers:** Click **Add device → Computer** on the first computer, then **Join my other devices** on the other and enter the code.
3. **Android:** Click **Add device** on your computer and scan the QR code to download, then scan again to pair (or tap **Enter a code**).

- **Mac:** Click **Allow** if macOS asks whether clipsync can paste.
- **Android:** Allow background activity when prompted (on OPPO/OnePlus ColorOS, also enable **Allow background activity** and **Allow auto launch** under App info → Battery usage). Copies from computers arrive automatically. To send from Android, tap the **Send clipboard** Quick Settings tile, share text to clipsync, or highlight text and pick **Send to computer**.

## FAQ

<details>
<summary><b>Is my clipboard private?</b></summary>

Yes. Your devices share a 256-bit key and encrypt every copy with AES-256-GCM before sending. The relay can't read it, keeps only the latest encrypted copy in memory for 2 minutes, and only sees connection times, IP addresses, and clip sizes.

</details>
<details>
<summary><b>Does it sync images or files?</b></summary>

No. Text only, up to 256 KB. No history, and the latest copy wins.

</details>
<details>
<summary><b>What if a device was offline?</b></summary>

If it reconnects within 2 minutes, it gets the latest copy. After that, it starts fresh.

</details>
<details>
<summary><b>Does it work on iPhone or Linux?</b></summary>

Not yet. Currently supports macOS (Apple silicon and Intel), Windows, and Android.

</details>
<details>
<summary><b>How do I remove a lost or old device?</b></summary>

On desktop, open **Devices**, click **⋯** next to the device, and pick **Remove…**. That creates a new pairing key, so re-add your other devices with the new code. (On a private relay with `CLIPSYNC_TOKEN`, update its token from **Settings** and restart it before clicking **New code**.) **Hide from list** only hides it on that computer.

</details>
<details>
<summary><b>How do I update or uninstall?</b></summary>

- **Update:** Open **Settings** on desktop for auto-updates, or **⋮ → Check for updates** on Android.
- **Uninstall:** Unpair in **Settings** (or **⋮ → Unpair** on Android), quit, then remove the app (`brew uninstall --cask clipsync` on Mac, **Settings → Apps** on Windows, or standard uninstall on Android).

</details>

## Host your own relay

By default, clipsync uses the free public relay at `clip.iyazerski.dev` (no uptime guarantee). To run your own with Docker, see the [self-hosting guide](docs/self-hosting.md).

## Build from source

Requires [Go](https://go.dev/dl/) 1.27.4+ (desktop built with [MyGo](https://mygo.run)) and, for Android, JDK 21 + Android SDK (`ANDROID_HOME`).

```sh
make dev                                  # run desktop app with reload
make app                                  # build desktop app into desktop/build
make test                                 # run Go and Android checks
cd android && ./gradlew assembleRelease   # build Android APK
```

See [CONTRIBUTING.md](.github/CONTRIBUTING.md) for details and pre-commit hooks (`prek install`).

## License

[MIT](LICENSE) © Ihar Yazerski · [Privacy](PRIVACY.md) · [Security](SECURITY.md) · [Third-party licenses](THIRD_PARTY_LICENSES.md) · [Contributing](.github/CONTRIBUTING.md)

clipsync isn't affiliated with or endorsed by Apple, Microsoft, or Google. Mac, Windows, and Android are trademarks of their owners.
