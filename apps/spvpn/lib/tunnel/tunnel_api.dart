// The bridge between the GUI and the tunnel.
// Android: MainActivity answers the "spvpn/tunnel" channel with the Go core.
// Tests and the desktop preview use FakeTunnel.
import 'dart:convert';

import 'package:flutter/services.dart';

/// One peer as the engine sees it (engine.PeerStatus).
class PeerInfo {
  const PeerInfo({
    required this.id,
    required this.name,
    required this.overlayIp,
    this.allowedIps = const [],
    this.online = false,
    this.path = 'none',
    this.addr = '',
    this.latencyMs = 0,
  });

  factory PeerInfo.fromJson(Map<String, dynamic> j) => PeerInfo(
        id: '${j['id'] ?? ''}',
        name: '${j['name'] ?? ''}',
        overlayIp: '${j['overlay_ip'] ?? ''}',
        allowedIps: [for (final a in (j['allowed_ips'] as List? ?? const [])) '$a'],
        online: j['online'] == true,
        path: '${j['path'] ?? 'none'}',
        addr: '${j['addr'] ?? ''}',
        latencyMs: (j['latency_ms'] as num?)?.toInt() ?? 0,
      );

  final String id;
  final String name;
  final String overlayIp;
  final List<String> allowedIps;
  final bool online;

  /// direct, relay or none.
  final String path;
  final String addr;
  final int latencyMs;
}

/// The tunnel state: core/mobile Status() JSON.
class TunnelStatus {
  const TunnelStatus({
    this.running = false,
    this.error = '',
    this.version = '',
    this.approved = false,
    this.message = '',
    this.name = '',
    this.overlayIp = '',
    this.endpoints = const [],
    this.relayAddr = '',
    this.routes = const [],
    this.peers = const [],
    this.lastError = '',
    this.rxBytes = 0,
    this.txBytes = 0,
  });

  factory TunnelStatus.fromJson(Map<String, dynamic> j) {
    final s = (j['status'] as Map?)?.cast<String, dynamic>() ?? const {};
    List<String> strs(Object? v) => [for (final x in (v as List? ?? const [])) '$x'];
    return TunnelStatus(
      running: j['running'] == true,
      error: '${j['error'] ?? ''}',
      version: '${j['version'] ?? ''}',
      approved: s['approved'] == true,
      message: '${s['message'] ?? ''}',
      name: '${s['name'] ?? ''}',
      overlayIp: '${s['overlay_ip'] ?? ''}',
      endpoints: strs(s['endpoints']),
      relayAddr: '${s['relay_addr'] ?? ''}',
      routes: strs(s['routes']),
      peers: [
        for (final p in (s['peers'] as List? ?? const []))
          PeerInfo.fromJson((p as Map).cast<String, dynamic>()),
      ],
      lastError: '${s['last_error'] ?? ''}',
      rxBytes: (s['rx_bytes'] as num?)?.toInt() ?? 0,
      txBytes: (s['tx_bytes'] as num?)?.toInt() ?? 0,
    );
  }

  final bool running;
  final String error;
  final String version;
  final bool approved;
  final String message;
  final String name;
  final String overlayIp;
  final List<String> endpoints;
  final String relayAddr;
  final List<String> routes;
  final List<PeerInfo> peers;
  final String lastError;
  final int rxBytes;
  final int txBytes;

  /// True when the engine runs and has an overlay address.
  bool get connected => running && overlayIp.isNotEmpty;
  int get direct => peers.where((p) => p.path == 'direct').length;
  int get relay => peers.where((p) => p.path == 'relay').length;
  int get online => peers.where((p) => p.online).length;
}

/// What the GUI asks of the tunnel.
abstract class TunnelApi {
  Future<String> platform();
  Future<String> version();
  Future<bool> isEnrolled();
  Future<String> server();

  /// Enrolls this device. Returns the server message (for example
  /// "waiting for approval"). Throws on error.
  Future<String> login({required String server, required String authKey, String hostname = ''});
  Future<void> logout();

  /// Starts the tunnel. False when the user refused the VPN permission.
  Future<bool> connect();
  Future<void> disconnect();
  Future<TunnelStatus> status();
  Future<String> logs();

  /// Checks the network (UDP, NAT type, port mapping, IPv6), like
  /// "spvpn netcheck". Takes about 5 seconds. Returns the text report.
  Future<String> netcheck({bool publicStun = true});
}

/// TunnelApi on the platform channel "spvpn/tunnel".
class ChannelTunnel implements TunnelApi {
  ChannelTunnel([MethodChannel? channel]) : _ch = channel ?? const MethodChannel('spvpn/tunnel');

  final MethodChannel _ch;

  Future<T> _call<T>(String method, [Map<String, Object?>? args]) async {
    try {
      return await _ch.invokeMethod<T>(method, args) as T;
    } on PlatformException catch (e) {
      throw TunnelException(e.message ?? e.code);
    }
  }

  @override
  Future<String> platform() => _call<String>('platform');
  @override
  Future<String> version() => _call<String>('version');
  @override
  Future<bool> isEnrolled() => _call<bool>('isEnrolled');
  @override
  Future<String> server() => _call<String>('server');
  @override
  Future<String> login({required String server, required String authKey, String hostname = ''}) async =>
      await _call<String?>('login', {'server': server, 'authkey': authKey, 'hostname': hostname}) ?? '';
  @override
  Future<void> logout() => _call<void>('logout');
  @override
  Future<bool> connect() async => await _call<bool?>('connect') ?? false;
  @override
  Future<void> disconnect() => _call<void>('disconnect');
  @override
  Future<TunnelStatus> status() async {
    final s = await _call<String>('status');
    return TunnelStatus.fromJson((jsonDecode(s) as Map).cast<String, dynamic>());
  }

  @override
  Future<String> logs() => _call<String>('logs');

  @override
  Future<String> netcheck({bool publicStun = true}) async {
    final s = await _call<String>('netcheck', {'public': publicStun});
    return '${(jsonDecode(s) as Map)['text'] ?? ''}';
  }
}

class TunnelException implements Exception {
  const TunnelException(this.message);
  final String message;
  @override
  String toString() => message;
}

/// A tunnel in memory: tests and platforms without a tunnel yet.
class FakeTunnel implements TunnelApi {
  FakeTunnel({this.enrolled = false, this.serverUrl = ''});

  bool enrolled;
  String serverUrl;
  bool running = false;
  final List<String> calls = [];

  static const demoPeers = [
    PeerInfo(id: 'p1', name: 'office-gw', overlayIp: '100.64.0.2', online: true, path: 'direct', addr: '203.0.113.7:41641', latencyMs: 12, allowedIps: ['100.64.0.2/32', '100.96.0.0/24']),
    PeerInfo(id: 'p2', name: 'laptop', overlayIp: '100.64.0.5', online: true, path: 'relay', addr: '198.51.100.1:3478', latencyMs: 48),
    PeerInfo(id: 'p3', name: 'nas', overlayIp: '100.64.0.9'),
  ];

  @override
  Future<String> platform() async => 'fake';
  @override
  Future<String> version() async => 'dev';
  @override
  Future<bool> isEnrolled() async => enrolled;
  @override
  Future<String> server() async => serverUrl;
  @override
  Future<String> login({required String server, required String authKey, String hostname = ''}) async {
    calls.add('login');
    if (authKey.isEmpty) throw const TunnelException('auth key is empty');
    enrolled = true;
    serverUrl = server;
    return 'approved';
  }

  @override
  Future<void> logout() async {
    calls.add('logout');
    running = false;
    enrolled = false;
  }

  @override
  Future<bool> connect() async {
    calls.add('connect');
    running = true;
    return true;
  }

  @override
  Future<void> disconnect() async {
    calls.add('disconnect');
    running = false;
  }

  @override
  Future<TunnelStatus> status() async => running
      ? const TunnelStatus(
          running: true,
          version: 'dev',
          approved: true,
          name: 'phone',
          overlayIp: '100.64.0.3',
          endpoints: ['192.168.1.20:41641'],
          relayAddr: '198.51.100.1:3478',
          routes: ['100.64.0.0/16', '100.96.0.0/24'],
          peers: demoPeers,
          rxBytes: 123456,
          txBytes: 65432,
        )
      : const TunnelStatus(version: 'dev');

  @override
  Future<String> logs() async => 'engine: started\nengine: stopped';

  @override
  Future<String> netcheck({bool publicStun = true}) async => demoNetcheck;

  static const demoNetcheck = '''
Report:
	* UDP: true
	* IPv4: yes, 180.74.36.146:58443
	* IPv6: no, but OS has support
	* MappingVariesByDestIP: true
	* NAT: hard (a new public port for each destination)
	* PortMapping: UPnP (router WAN 180.74.36.146)
	* STUN latency:
		- vpn.example.com:3478 (SnatchPark server): 10.8ms, sees 180.74.36.146:58443
		- stun.cloudflare.com:3478: 12.1ms, sees 180.74.36.146:61022
''';
}
