// TunnelController keeps the GUI state and polls the tunnel status.
import 'dart:async';

import 'package:flutter/foundation.dart';

import 'tunnel_api.dart';

class TunnelController extends ChangeNotifier {
  TunnelController(this.api, {this.pollEvery = const Duration(seconds: 1)});

  final TunnelApi api;
  final Duration pollEvery;

  bool loaded = false;
  bool enrolled = false;
  bool busy = false;
  String server = '';
  String version = '';
  String platform = '';
  TunnelStatus status = const TunnelStatus();
  Timer? _timer;

  Future<void> load() async {
    try {
      platform = await api.platform();
      version = await api.version();
      enrolled = await api.isEnrolled();
      server = await api.server();
      status = await api.status();
    } catch (_) {
      // No tunnel on this platform: show the sign-in screen.
    }
    loaded = true;
    notifyListeners();
    _timer ??= Timer.periodic(pollEvery, (_) => refresh());
  }

  Future<void> refresh() async {
    try {
      status = await api.status();
      notifyListeners();
    } catch (_) {}
  }

  Future<T> _busy<T>(Future<T> Function() f) async {
    busy = true;
    notifyListeners();
    try {
      return await f();
    } finally {
      busy = false;
      notifyListeners();
    }
  }

  /// Enrolls the device. Returns the server message.
  Future<String> login(String serverUrl, String authKey, {String hostname = ''}) => _busy(() async {
        final msg = await api.login(server: serverUrl.trim(), authKey: authKey.trim(), hostname: hostname.trim());
        enrolled = true;
        server = await api.server();
        return msg;
      });

  Future<void> logout() => _busy(() async {
        await api.logout();
        enrolled = false;
        status = const TunnelStatus();
      });

  /// Starts the tunnel. False when the user refused the VPN permission.
  Future<bool> connect() => _busy(() async {
        final ok = await api.connect();
        await refresh();
        return ok;
      });

  Future<void> disconnect() => _busy(() async {
        await api.disconnect();
        await refresh();
      });

  @override
  void dispose() {
    _timer?.cancel();
    super.dispose();
  }
}
