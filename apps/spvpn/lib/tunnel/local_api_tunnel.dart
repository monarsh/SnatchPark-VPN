// TunnelApi for desktop: the SnatchPark VPN service runs the tunnel and
// answers a local HTTP API (core/localapi). Windows: 127.0.0.1:41112 with
// the token in %ProgramData%\SnatchPark\localapi.token.
import 'dart:convert';
import 'dart:io';

import 'tunnel_api.dart';

class LocalApiTunnel implements TunnelApi {
  LocalApiTunnel({String? baseUrl, String? tokenPath, this.platformName = 'windows'})
      : baseUrl = baseUrl ?? 'http://127.0.0.1:41112',
        tokenPath = tokenPath ?? _defaultTokenPath();

  final String baseUrl;
  final String tokenPath;
  final String platformName;
  final HttpClient _http = HttpClient()..connectionTimeout = const Duration(seconds: 3);

  static String _defaultTokenPath() {
    final pd = Platform.environment['ProgramData'] ?? r'C:\ProgramData';
    return '$pd\\SnatchPark\\localapi.token';
  }

  Future<Map<String, dynamic>> _call(String method, String path, [Map<String, Object?>? body]) async {
    final String token;
    try {
      token = (await File(tokenPath).readAsString()).trim();
    } on FileSystemException {
      throw const TunnelException('The SnatchPark VPN service is not running. Start it in Windows Services, or reinstall the app.');
    }
    try {
      final req = await _http.openUrl(method, Uri.parse('$baseUrl$path'));
      req.headers.set('X-SPVPN-Token', token);
      req.headers.contentType = ContentType.json;
      if (body != null) req.write(jsonEncode(body));
      final res = await req.close().timeout(const Duration(seconds: 60));
      final text = await res.transform(utf8.decoder).join();
      final data = text.isEmpty ? <String, dynamic>{} : (jsonDecode(text) as Map).cast<String, dynamic>();
      if (res.statusCode != 200) {
        throw TunnelException('${data['error'] ?? 'error ${res.statusCode}'}');
      }
      return data;
    } on SocketException {
      throw const TunnelException('The SnatchPark VPN service does not answer. Restart it in Windows Services.');
    }
  }

  @override
  Future<String> platform() async => platformName;

  @override
  Future<String> version() async => '${(await _call('GET', '/status'))['version'] ?? ''}';

  @override
  Future<bool> isEnrolled() async => (await _call('GET', '/status'))['enrolled'] == true;

  @override
  Future<String> server() async => '${(await _call('GET', '/status'))['server'] ?? ''}';

  @override
  Future<String> login({required String server, required String authKey, String hostname = ''}) async {
    final r = await _call('POST', '/login', {'server': server, 'authkey': authKey, 'hostname': hostname});
    return '${r['message'] ?? ''}';
  }

  @override
  Future<void> logout() async => _call('POST', '/logout');

  @override
  Future<bool> connect() async {
    await _call('POST', '/up');
    return true;
  }

  @override
  Future<void> disconnect() async => _call('POST', '/down');

  @override
  Future<TunnelStatus> status() async => TunnelStatus.fromJson(await _call('GET', '/status'));

  @override
  Future<String> logs() async {
    final r = await _call('GET', '/logs');
    return [for (final l in (r['lines'] as List? ?? const [])) '$l'].join('\n');
  }
}
