import 'dart:convert';
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:spvpn/tunnel/local_api_tunnel.dart';
import 'package:spvpn/tunnel/tunnel_api.dart';

// A stand-in for core/localapi: checks the token (when given) and keeps a
// small state. unixPath: listen on a unix socket, as the Linux daemon does.
Future<HttpServer> fakeService(String? token, {String? unixPath}) async {
  var enrolled = false;
  var up = false;
  final srv = unixPath == null
      ? await HttpServer.bind(InternetAddress.loopbackIPv4, 0)
      : await HttpServer.bind(InternetAddress(unixPath, type: InternetAddressType.unix), 0);
  srv.listen((req) async {
    final res = req.response..headers.contentType = ContentType.json;
    if (token != null && req.headers.value('X-SPVPN-Token') != token) {
      res.statusCode = 401;
      res.write(jsonEncode({'error': 'bad or missing token'}));
      await res.close();
      return;
    }
    final body = await utf8.decoder.bind(req).join();
    Object out = {'ok': true};
    switch ('${req.method} ${req.uri.path}') {
      case 'GET /status':
        out = {
          'running': up,
          'enrolled': enrolled,
          'version': '0.6.0',
          'server': enrolled ? 'https://vpn.example.com' : '',
          if (up) 'status': {'approved': true, 'overlay_ip': '100.64.0.7', 'peers': []},
        };
      case 'POST /login':
        final j = jsonDecode(body) as Map;
        if (j['authkey'] == '') {
          res.statusCode = 400;
          out = {'error': 'server and auth key are required'};
        } else {
          enrolled = up = true;
          out = {'peer_id': 7, 'approved': true, 'message': 'approved'};
        }
      case 'POST /up':
        up = true;
      case 'POST /down':
        up = false;
      case 'POST /logout':
        enrolled = up = false;
      case 'GET /logs':
        out = {'lines': ['a', 'b']};
      case 'GET /netcheck':
        out = {'text': 'Report: public=${req.uri.queryParameters['public']}', 'report': {}};
    }
    res.write(jsonEncode(out));
    await res.close();
  });
  return srv;
}

void main() {
  late HttpServer srv;
  late Directory dir;
  late LocalApiTunnel api;

  setUp(() async {
    srv = await fakeService('tok');
    dir = await Directory.systemTemp.createTemp('spvpn');
    final tokenFile = File('${dir.path}/localapi.token')..writeAsStringSync('tok\n');
    api = LocalApiTunnel(baseUrl: 'http://127.0.0.1:${srv.port}', tokenPath: tokenFile.path);
  });

  tearDown(() async {
    await srv.close(force: true);
    await dir.delete(recursive: true);
  });

  test('login, connect, status, logs, logout', () async {
    expect(await api.isEnrolled(), isFalse);
    expect(await api.version(), '0.6.0');
    expect(() => api.login(server: 'x', authKey: ''), throwsA(isA<TunnelException>()));
    expect(await api.login(server: 'https://vpn.example.com', authKey: 'spk_x'), 'approved');
    expect(await api.server(), 'https://vpn.example.com');
    var s = await api.status();
    expect(s.connected, isTrue);
    expect(s.overlayIp, '100.64.0.7');
    await api.disconnect();
    expect((await api.status()).running, isFalse);
    expect(await api.connect(), isTrue);
    expect(await api.logs(), 'a\nb');
    expect(await api.netcheck(), 'Report: public=1');
    expect(await api.netcheck(publicStun: false), 'Report: public=0');
    await api.logout();
    s = await api.status();
    expect(s.running, isFalse);
    expect(await api.isEnrolled(), isFalse);
  });

  test('no token file: clear error', () async {
    final none = LocalApiTunnel(baseUrl: 'http://127.0.0.1:${srv.port}', tokenPath: '${dir.path}/missing');
    expect(none.status(), throwsA(isA<TunnelException>().having((e) => e.message, 'message', contains('not running'))));
  });

  test('wrong token: error from the service', () async {
    File(api.tokenPath!).writeAsStringSync('bad');
    expect(api.status(), throwsA(isA<TunnelException>().having((e) => e.message, 'message', contains('token'))));
  });

  group('unix socket (Linux daemon)', () {
    test('login, connect, status, logout over the socket', () async {
      final sock = '${dir.path}/spvpn.sock';
      final us = await fakeService(null, unixPath: sock);
      final u = LocalApiTunnel.unix(unixSocket: sock);
      try {
        expect(await u.platform(), 'linux');
        expect(await u.isEnrolled(), isFalse);
        expect(await u.login(server: 'https://vpn.example.com', authKey: 'spk_x'), 'approved');
        expect((await u.status()).overlayIp, '100.64.0.7');
        await u.disconnect();
        expect((await u.status()).running, isFalse);
        await u.logout();
        expect(await u.isEnrolled(), isFalse);
      } finally {
        await us.close(force: true);
      }
    });

    test('no socket: the daemon is not running', () async {
      final u = LocalApiTunnel.unix(unixSocket: '${dir.path}/none.sock');
      expect(u.status(), throwsA(isA<TunnelException>().having((e) => e.message, 'message', contains('systemctl enable --now spvpn'))));
    });
  }, skip: Platform.isWindows ? 'no unix sockets' : null);
}
