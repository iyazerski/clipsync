# clipsync for iOS

Requires **Xcode 16+** and an iPhone running **iOS 18+**.

## Run on your iPhone

1. Open `ios/Clipsync.xcodeproj` in Xcode.
2. Check **Signing & Capabilities** on all three targets (`Clipsync`, `ClipsyncControl`, `ClipsyncShare`):
   - Team is pre-filled with `78AKVJ55P3` (change if using another team).
   - Automatic signing will register the bundle IDs and App Group (`group.dev.iyazerski.clipsync`).
3. Select your iPhone as the run destination and press **Run** (`⌘R`).
4. On your iPhone:
   - Pair by tapping **Scan QR Code** (or **Enter a code**) from desktop **Add device**.
   - Swipe down Control Center → tap **+** → **Add a Control** → search **clipsync** → add **Sync Clipboard**.
   - Optional: in iOS **Settings → Apps → clipsync → Paste from Other Apps**, choose **Allow** to skip the iOS paste confirmation when pushing from Control Center.

## Core tests (no Xcode required)

```sh
cd ios/ClipsyncCore && swift test
```
