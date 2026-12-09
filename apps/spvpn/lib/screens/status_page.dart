// Status page: connect button, counts, this device and traffic.
import 'package:material_ui/material_ui.dart';

import '../tunnel/tunnel_controller.dart';
import '../widgets/sp_widgets.dart';
import 'layout.dart';

class StatusPage extends StatelessWidget {
  const StatusPage({super.key, required this.controller});

  final TunnelController controller;

  Future<void> _toggle(BuildContext context) async {
    final c = controller;
    try {
      if (c.status.running) {
        await c.disconnect();
      } else if (!await c.connect()) {
        if (context.mounted) showSpToast(context, 'VPN permission was refused', tone: SpTone.warn);
      }
    } catch (e) {
      if (context.mounted) showSpToast(context, '$e', tone: SpTone.err);
    }
  }

  @override
  Widget build(BuildContext context) {
    final c = controller;
    final s = c.status;
    final car = layoutOf(context) == SpLayout.car;
    final running = s.running;
    final button = running
        ? OutlinedButton(
            key: const Key('disconnect'),
            onPressed: c.busy ? null : () => _toggle(context),
            style: car ? OutlinedButton.styleFrom(minimumSize: const Size(200, 64)) : null,
            child: const Text('Disconnect'),
          )
        : FilledButton(
            key: const Key('connect'),
            onPressed: c.busy ? null : () => _toggle(context),
            style: car ? FilledButton.styleFrom(minimumSize: const Size(200, 64)) : null,
            child: const Text('Connect'),
          );
    final (stateText, tone) = switch (s) {
      _ when s.connected && !s.approved => ('Waiting for approval', SpTone.warn),
      _ when s.connected => ('Connected', SpTone.ok),
      _ when running => ('Connecting', SpTone.warn),
      _ when s.error.isNotEmpty => ('Error', SpTone.err),
      _ => ('Disconnected', SpTone.dim),
    };
    return SpPage(children: [
      SpPageHead(title: 'Status', sub: 'This device and its paths to other peers', actions: [button]),
      SpCard(
        child: Wrap(
          spacing: 12,
          runSpacing: 8,
          crossAxisAlignment: WrapCrossAlignment.center,
          children: [
            SpChip(stateText, tone: tone),
            if (s.overlayIp.isNotEmpty) Text(s.overlayIp, key: const Key('overlay-ip'), style: const TextStyle(fontSize: 18, fontWeight: FontWeight.w700)),
            if (s.message.isNotEmpty) Text(s.message),
            if (s.error.isNotEmpty) Text(s.error, style: const TextStyle(color: Color(0xFFF07D7D))),
          ],
        ),
      ),
      SpStatGrid(children: [
        SpStat(label: 'Peers', value: '${s.peers.length}'),
        SpStat(label: 'Direct', value: '${s.direct}', tone: SpTone.ok),
        SpStat(label: 'Relay', value: '${s.relay}', tone: SpTone.warn),
        SpStat(label: 'Routes', value: '${s.routes.length}', tone: SpTone.info),
      ]),
      const SizedBox(height: 18),
      SpCard(
        title: 'This device',
        child: Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
          SpKv('Name', s.name),
          SpKv('Overlay IP', s.overlayIp, mono: true),
          SpKv('Server', c.server, mono: true),
          SpKv('Endpoints', s.endpoints.join('\n'), mono: true),
          SpKv('TURN relay', s.relayAddr, mono: true),
          SpKv('Received', formatBytes(s.rxBytes)),
          SpKv('Sent', formatBytes(s.txBytes)),
          if (s.lastError.isNotEmpty) SpKv('Last error', s.lastError),
        ]),
      ),
      if (s.routes.isNotEmpty)
        SpCard(
          title: 'Routes',
          child: Wrap(spacing: 8, runSpacing: 8, children: [for (final r in s.routes) SpChip(r, tone: SpTone.info)]),
        ),
    ]);
  }
}
