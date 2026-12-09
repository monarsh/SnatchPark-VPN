# Brand files for the Flutter app

Made from the web UI images in `server/web/img/` by `scripts/brand-icons.py`.
Do not edit these files by hand. Change the web image, then run the script.

| File | Use |
|---|---|
| `snatchpark-logo.png` | In-app logo (sign-in screen, app bar). Same file as the web UI logo |
| `snatchpark-icon.png` | Same file as the web UI icon (512 px) |
| `icon-square.png` | 1024 px, no alpha, no border: iOS and Android legacy icon |
| `icon-foreground.png` | 1024 px, transparent: Android adaptive icon foreground (background `#FFD203`) |
| `icon-rounded.png` | 1024 px, rounded with border: macOS, Windows, Linux |

`apps/spvpn/flutter_launcher_icons.yaml` makes the platform icons from these files.
