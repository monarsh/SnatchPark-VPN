// Main screen frame. Phone: app bar and bottom bar.
// Tablet and car: the web sidebar with the connection state at the foot.
import 'package:material_ui/material_ui.dart';

import '../theme/sp_colors.dart';
import '../tunnel/tunnel_controller.dart';
import '../widgets/sp_widgets.dart';
import 'layout.dart';
import 'peers_page.dart';
import 'settings_page.dart';
import 'status_page.dart';

class HomeShell extends StatefulWidget {
  const HomeShell({super.key, required this.controller});

  final TunnelController controller;

  @override
  State<HomeShell> createState() => _HomeShellState();
}

class _HomeShellState extends State<HomeShell> {
  int _page = 0;

  static const _dests = [
    (Icons.dashboard_outlined, 'Status'),
    (Icons.devices_outlined, 'Peers'),
    (Icons.settings_outlined, 'Settings'),
  ];

  Widget _body() {
    final c = widget.controller;
    return switch (_page) {
      1 => PeersPage(controller: c),
      2 => SettingsPage(controller: c),
      _ => StatusPage(controller: c),
    };
  }

  SpConnDot _conn() {
    final s = widget.controller.status;
    if (s.connected) return const SpConnDot(label: 'Connected', tone: SpTone.ok);
    if (s.running) return const SpConnDot(label: 'Connecting', tone: SpTone.warn);
    return const SpConnDot(label: 'Disconnected');
  }

  @override
  Widget build(BuildContext context) {
    final layout = layoutOf(context);
    if (layout == SpLayout.phone) {
      return Scaffold(
        appBar: AppBar(
          title: const FittedBox(
            fit: BoxFit.scaleDown,
            alignment: Alignment.centerLeft,
            child: SpBrand(logoHeight: 26),
          ),
          actions: [
            Padding(
              padding: const EdgeInsets.only(right: 16),
              child: Tooltip(message: _conn().label, child: SpConnDot(label: '', tone: _conn().tone)),
            ),
          ],
        ),
        body: _body(),
        bottomNavigationBar: NavigationBar(
          selectedIndex: _page,
          onDestinationSelected: (i) => setState(() => _page = i),
          destinations: [for (final d in _dests) NavigationDestination(icon: Icon(d.$1), label: d.$2)],
        ),
      );
    }
    final car = layout == SpLayout.car;
    return Scaffold(
      body: SafeArea(
        child: Row(children: [
          Container(
            width: SpSizes.sidebarWidth,
            padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 16),
            decoration: const BoxDecoration(
              gradient: LinearGradient(
                begin: Alignment.topCenter,
                end: Alignment.bottomCenter,
                colors: [SpColors.bg2, SpColors.bg],
              ),
            ),
            child: Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
              const SpBrand(),
              const SizedBox(height: 12),
              for (var i = 0; i < _dests.length; i++)
                Padding(
                  padding: const EdgeInsets.only(bottom: 4),
                  child: ListTile(
                    key: Key('nav-${_dests[i].$2.toLowerCase()}'),
                    dense: !car,
                    minTileHeight: car ? 60 : null,
                    selected: i == _page,
                    leading: Icon(_dests[i].$1, size: car ? 28 : 20),
                    title: Text(_dests[i].$2,
                        style: TextStyle(fontWeight: FontWeight.w600, fontSize: car ? 18 : null)),
                    onTap: () => setState(() => _page = i),
                  ),
                ),
              const Spacer(),
              const Divider(),
              const SizedBox(height: 12),
              _conn(),
            ]),
          ),
          const VerticalDivider(width: 1),
          Expanded(child: _body()),
        ]),
      ),
    );
  }
}
