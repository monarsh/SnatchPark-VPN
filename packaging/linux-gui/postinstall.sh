#!/bin/sh
# spvpn-gui: refresh the menu and icon caches.
command -v update-desktop-database >/dev/null 2>&1 && update-desktop-database -q /usr/share/applications || true
command -v gtk-update-icon-cache >/dev/null 2>&1 && gtk-update-icon-cache -q -t /usr/share/icons/hicolor || true
echo "SnatchPark VPN GUI installed. Open it from the menu, or run: spvpn-gui"
echo "To change the VPN as a normal user, your user must be in the group snatchpark."
exit 0
