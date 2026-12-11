// Settings page: account, app version, network check, logs and sign out.
import 'package:material_ui/material_ui.dart';

import '../theme/sp_colors.dart';
import '../tunnel/tunnel_controller.dart';
import '../widgets/sp_widgets.dart';
import 'layout.dart';

class SettingsPage extends StatefulWidget {
  const SettingsPage({super.key, required this.controller});

  final TunnelController controller;

  @override
  State<SettingsPage> createState() => _SettingsPageState();
}

class _SettingsPageState extends State<SettingsPage> {
  String _logs = '';
  String _netcheck = '';
  bool _checking = false;

  Future<void> _runNetcheck() async {
    setState(() => _checking = true);
    String out;
    try {
      out = await widget.controller.api.netcheck();
    } catch (e) {
      out = 'Network check failed: $e';
    }
    if (mounted) {
      setState(() {
        _netcheck = out.trim();
        _checking = false;
      });
    }
  }

  Future<void> _loadLogs() async {
    final l = await widget.controller.api.logs();
    if (mounted) setState(() => _logs = l);
  }

  Future<void> _signOut() async {
    final ok = await showDialog<bool>(
      context: context,
      builder: (context) => AlertDialog(
        title: const Text('Sign out'),
        content: const Text('This stops the VPN and removes this device key. You need a new auth key to sign in again.'),
        actions: [
          ElevatedButton(onPressed: () => Navigator.pop(context, false), child: const Text('Cancel')),
          FilledButton(
            key: const Key('signout-confirm'),
            style: FilledButton.styleFrom(backgroundColor: SpColors.danger, foregroundColor: SpColors.text),
            onPressed: () => Navigator.pop(context, true),
            child: const Text('Sign out'),
          ),
        ],
      ),
    );
    if (ok == true) await widget.controller.logout();
  }

  @override
  Widget build(BuildContext context) {
    final c = widget.controller;
    return SpPage(children: [
      const SpPageHead(title: 'Settings', sub: 'Account, version, network check and logs'),
      SpCard(
        title: 'Account',
        child: Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
          SpKv('Server', c.server, mono: true),
          SpKv('Device', c.status.name),
          SpKv('App version', c.version),
          SpKv('Platform', c.platform),
          const SizedBox(height: 12),
          Align(
            alignment: Alignment.centerRight,
            child: OutlinedButton(key: const Key('signout'), onPressed: c.busy ? null : _signOut, child: const Text('Sign out')),
          ),
        ]),
      ),
      SpCard(
        title: 'Network check',
        child: Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
          const Text('Checks UDP, the NAT type, port mapping on the router and IPv6. '
              'A hard NAT with no port mapping and no IPv6 gives relay paths.',
              style: TextStyle(color: SpColors.textDim)),
          const SizedBox(height: 12),
          Align(
            alignment: Alignment.centerLeft,
            child: ElevatedButton(
              key: const Key('netcheck-run'),
              onPressed: _checking ? null : _runNetcheck,
              child: Text(_checking ? 'Checking...' : 'Check network'),
            ),
          ),
          if (_netcheck.isNotEmpty) ...[
            const SizedBox(height: 12),
            Container(
              key: const Key('netcheck-report'),
              padding: const EdgeInsets.all(12),
              decoration: BoxDecoration(color: SpColors.bg3, borderRadius: BorderRadius.circular(SpSizes.radiusControl)),
              child: SelectableText(_netcheck.replaceAll('\t', '  '),
                  style: const TextStyle(fontSize: 12, fontFamily: SpSizes.mono, fontFamilyFallback: SpSizes.monoFallback)),
            ),
          ],
        ]),
      ),
      SpCard(
        title: 'Logs',
        child: Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
          Align(
            alignment: Alignment.centerLeft,
            child: ElevatedButton(key: const Key('logs-load'), onPressed: _loadLogs, child: const Text('Show logs')),
          ),
          if (_logs.isNotEmpty) ...[
            const SizedBox(height: 12),
            Container(
              padding: const EdgeInsets.all(12),
              decoration: BoxDecoration(color: SpColors.bg3, borderRadius: BorderRadius.circular(SpSizes.radiusControl)),
              child: SelectableText(_logs,
                  style: const TextStyle(fontSize: 12, fontFamily: SpSizes.mono, fontFamilyFallback: SpSizes.monoFallback)),
            ),
          ],
        ]),
      ),
    ]);
  }
}
