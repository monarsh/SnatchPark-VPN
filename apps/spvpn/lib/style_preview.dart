// Style preview: every web UI part in the app theme, on one screen.
// Wide screens (tablet, car, desktop) get the sidebar like the web UI.
// Phones get a bottom navigation bar.
import 'package:material_ui/material_ui.dart';

import 'theme/sp_colors.dart';
import 'widgets/sp_widgets.dart';

class StylePreview extends StatefulWidget {
  const StylePreview({super.key});

  /// Width at which the sidebar replaces the bottom bar.
  static const wide = 720.0;

  @override
  State<StylePreview> createState() => _StylePreviewState();
}

class _StylePreviewState extends State<StylePreview> {
  int _page = 0;

  static const _dests = [
    (Icons.dashboard_outlined, 'Status'),
    (Icons.devices_outlined, 'Peers'),
    (Icons.settings_outlined, 'Settings'),
  ];

  @override
  Widget build(BuildContext context) {
    final wide = MediaQuery.sizeOf(context).width >= StylePreview.wide;
    final body = _content(context);
    if (!wide) {
      return Scaffold(
        appBar: AppBar(title: const SpBrand(logoHeight: 26)),
        body: body,
        bottomNavigationBar: NavigationBar(
          selectedIndex: _page,
          onDestinationSelected: (i) => setState(() => _page = i),
          destinations: [for (final d in _dests) NavigationDestination(icon: Icon(d.$1), label: d.$2)],
        ),
      );
    }
    return Scaffold(
      body: Row(
        children: [
          _sidebar(),
          const VerticalDivider(width: 1),
          Expanded(child: body),
        ],
      ),
    );
  }

  // .sidebar: gradient, brand, nav, connection state at the foot.
  Widget _sidebar() {
    return Container(
      width: SpSizes.sidebarWidth,
      padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 16),
      decoration: const BoxDecoration(
        gradient: LinearGradient(
          begin: Alignment.topCenter,
          end: Alignment.bottomCenter,
          colors: [SpColors.bg2, SpColors.bg],
        ),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          const SpBrand(),
          const SizedBox(height: 12),
          for (var i = 0; i < _dests.length; i++)
            Padding(
              padding: const EdgeInsets.only(bottom: 4),
              child: ListTile(
                dense: true,
                selected: i == _page,
                leading: Icon(_dests[i].$1, size: 20),
                title: Text(_dests[i].$2, style: const TextStyle(fontWeight: FontWeight.w600)),
                onTap: () => setState(() => _page = i),
              ),
            ),
          const Spacer(),
          const Divider(),
          const SizedBox(height: 12),
          const SpConnDot(label: 'Connected', tone: SpTone.ok),
        ],
      ),
    );
  }

  Widget _content(BuildContext context) {
    return SingleChildScrollView(
      padding: const EdgeInsets.fromLTRB(20, 24, 20, 60),
      child: Center(
        child: ConstrainedBox(
          constraints: const BoxConstraints(maxWidth: SpSizes.contentMaxWidth),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              SpPageHead(
                title: 'Status',
                sub: 'This device and its paths to other peers',
                actions: [
                  OutlinedButton(onPressed: () {}, child: const Text('Disconnect')),
                  FilledButton(
                    onPressed: () => showSpToast(context, 'Connected', tone: SpTone.ok),
                    child: const Text('Connect'),
                  ),
                ],
              ),
              LayoutBuilder(
                builder: (context, c) {
                  final cols = (c.maxWidth / 170).floor().clamp(1, 4);
                  final w = (c.maxWidth - 14 * (cols - 1)) / cols;
                  return Wrap(
                    spacing: 14,
                    runSpacing: 14,
                    children: [
                      SizedBox(width: w, child: const SpStat(label: 'Peers', value: '5')),
                      SizedBox(width: w, child: const SpStat(label: 'Direct', value: '4', tone: SpTone.ok)),
                      SizedBox(width: w, child: const SpStat(label: 'Relay', value: '1', tone: SpTone.warn)),
                      SizedBox(width: w, child: const SpStat(label: 'Sites', value: '2', tone: SpTone.info)),
                    ],
                  );
                },
              ),
              const SizedBox(height: 18),
              const SpCard(
                title: 'Peers',
                child: Wrap(
                  spacing: 8,
                  runSpacing: 8,
                  children: [
                    SpChip('direct', tone: SpTone.ok),
                    SpChip('relay', tone: SpTone.warn),
                    SpChip('offline', tone: SpTone.err),
                    SpChip('site router', tone: SpTone.info),
                    SpChip('tag:admin', tone: SpTone.violet),
                    SpChip('pending'),
                  ],
                ),
              ),
              SpCard(
                title: 'Sign in',
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  children: [
                    const TextField(decoration: InputDecoration(labelText: 'Server', hintText: 'https://vpn.example.com')),
                    const SizedBox(height: 14),
                    const TextField(decoration: InputDecoration(labelText: 'Auth key', hintText: 'spk_...')),
                    const SizedBox(height: 14),
                    const LinearProgressIndicator(value: 0.6, minHeight: 8, borderRadius: BorderRadius.all(Radius.circular(999))),
                    const SizedBox(height: 20),
                    Row(
                      mainAxisAlignment: MainAxisAlignment.end,
                      children: [
                        ElevatedButton(onPressed: () {}, child: const Text('Cancel')),
                        const SizedBox(width: 10),
                        FilledButton(onPressed: () {}, child: const Text('Sign in')),
                      ],
                    ),
                  ],
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }
}
