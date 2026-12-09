// SnatchPark VPN peer app. The GUI follows the web UI theme.
// Android: the Go core through the "spvpn/tunnel" channel.
// Windows: the SnatchPark VPN service through its local API.
// Linux: the spvpn daemon through its local API on a unix socket.
import 'dart:io' show Platform;

import 'package:material_ui/material_ui.dart';

import 'screens/home_shell.dart';
import 'screens/sign_in.dart';
import 'theme/sp_theme.dart';
import 'tunnel/local_api_tunnel.dart';
import 'tunnel/tunnel_api.dart';
import 'tunnel/tunnel_controller.dart';

void main() => runApp(SpApp(api: tunnelForPlatform()));

/// Android: the Go core in the app (platform channel).
/// Windows: the SnatchPark VPN service (local API).
/// Linux: the spvpn daemon (local API on /run/spvpn/spvpn.sock).
TunnelApi tunnelForPlatform() {
  if (Platform.isWindows) return LocalApiTunnel();
  if (Platform.isLinux) return LocalApiTunnel.unix(unixSocket: Platform.environment['SPVPN_SOCKET'] ?? '/run/spvpn/spvpn.sock');
  return ChannelTunnel();
}

class SpApp extends StatefulWidget {
  const SpApp({super.key, required this.api, this.pollEvery = const Duration(seconds: 1)});

  final TunnelApi api;
  final Duration pollEvery;

  @override
  State<SpApp> createState() => _SpAppState();
}

class _SpAppState extends State<SpApp> {
  late final TunnelController _c = TunnelController(widget.api, pollEvery: widget.pollEvery)..load();

  @override
  void dispose() {
    _c.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    return MaterialApp(
      title: 'SnatchPark VPN',
      debugShowCheckedModeBanner: false,
      theme: SpTheme.dark(),
      darkTheme: SpTheme.dark(),
      themeMode: ThemeMode.dark,
      home: ListenableBuilder(
        listenable: _c,
        builder: (context, _) {
          if (!_c.loaded) return const Scaffold(body: Center(child: CircularProgressIndicator()));
          return _c.enrolled ? HomeShell(controller: _c) : SignInScreen(controller: _c);
        },
      ),
    );
  }
}
