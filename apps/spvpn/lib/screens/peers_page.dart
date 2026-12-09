// Peers page: each peer with its path (direct, relay, none) and latency.
import 'package:material_ui/material_ui.dart';

import '../theme/sp_colors.dart';
import '../tunnel/tunnel_api.dart';
import '../tunnel/tunnel_controller.dart';
import '../widgets/sp_widgets.dart';
import 'layout.dart';

class PeersPage extends StatelessWidget {
  const PeersPage({super.key, required this.controller});

  final TunnelController controller;

  static (String, SpTone) pathChip(PeerInfo p) => switch (p.path) {
        'direct' => ('direct', SpTone.ok),
        'relay' => ('relay', SpTone.warn),
        _ => (p.online ? 'connecting' : 'offline', p.online ? SpTone.dim : SpTone.err),
      };

  @override
  Widget build(BuildContext context) {
    final s = controller.status;
    final peers = [...s.peers]..sort((a, b) => a.name.compareTo(b.name));
    return SpPage(children: [
      SpPageHead(title: 'Peers', sub: '${s.online} online, ${s.direct} direct, ${s.relay} through the TURN relay'),
      if (peers.isEmpty)
        SpCard(
          child: Text(
            s.running ? 'No peers. The ACL rules give this device no peers.' : 'Connect to see the peers.',
            style: const TextStyle(color: SpColors.textDim),
          ),
        ),
      for (final p in peers)
        SpCard(
          child: Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
            Row(children: [
              SpConnDot(label: '', tone: p.online ? SpTone.ok : SpTone.dim),
              Expanded(child: Text(p.name, style: const TextStyle(fontSize: 15, fontWeight: FontWeight.w700))),
              SpChip(pathChip(p).$1, tone: pathChip(p).$2),
            ]),
            const SizedBox(height: 8),
            SpKv('Overlay IP', p.overlayIp, mono: true),
            if (p.addr.isNotEmpty) SpKv('Address', p.addr, mono: true),
            if (p.latencyMs > 0) SpKv('Latency', '${p.latencyMs} ms'),
            if (p.allowedIps.length > 1) SpKv('Routes', p.allowedIps.skip(1).join('\n'), mono: true),
          ]),
        ),
    ]);
  }
}
