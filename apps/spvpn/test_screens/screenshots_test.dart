// Screenshots of the app for docs/manual.md (not part of `flutter test`).
//   SHOT_FONTS=DIR flutter test --update-goldens test_screens/
// DIR holds Roboto-*.ttf, MaterialIcons-Regular.otf and a mono font
// (CI copies them from the Flutter cache and the system). The PNGs go to
// test_screens/shots/. The data comes from a demo tunnel, not a real server.
import 'dart:io';

import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:spvpn/main.dart';
import 'package:spvpn/tunnel/tunnel_api.dart';

class DemoTunnel extends FakeTunnel {
  DemoTunnel(this.os, {super.enrolled, super.serverUrl});
  final String os;

  @override
  Future<String> platform() async => os;
  @override
  Future<String> version() async => '0.8.3';
  @override
  Future<TunnelStatus> status() async {
    final s = await super.status();
    return s.running
        ? TunnelStatus(
            running: true,
            version: '0.8.3',
            approved: true,
            name: os == 'linux' ? 'office-pc' : 'phone',
            overlayIp: s.overlayIp,
            endpoints: s.endpoints,
            relayAddr: s.relayAddr,
            routes: s.routes,
            peers: s.peers,
            rxBytes: s.rxBytes,
            txBytes: s.txBytes,
          )
        : const TunnelStatus(version: '0.8.3');
  }

  @override
  Future<String> logs() async => [
        '09:02:10 engine: started, overlay 100.64.0.3',
        '09:02:10 magicsock: endpoints 192.168.1.20:41641',
        '09:02:11 disco: office-gw direct 203.0.113.7:41641 (12 ms)',
        '09:02:17 disco: laptop no direct path after 6 s: relay',
      ].join('\n');
}

Future<void> loadFonts() async {
  final dir = Platform.environment['SHOT_FONTS'];
  if (dir == null) fail('set SHOT_FONTS to the font folder');
  Future<void> family(String name, bool Function(String) pick) async {
    final l = FontLoader(name);
    final files = Directory(dir).listSync().whereType<File>().where((f) => pick(f.uri.pathSegments.last));
    if (files.isEmpty) fail('no font for $name in $dir');
    for (final f in files) {
      l.addFont(Future.value(ByteData.sublistView(f.readAsBytesSync())));
    }
    await l.load();
  }

  await family('Roboto', (n) => n.startsWith('Roboto'));
  // Styles with no family use the test default font ("FlutterTest", boxes).
  // On a device they use the system font: show Roboto instead.
  await family('FlutterTest', (n) => n.startsWith('Roboto'));
  await family('MaterialIcons', (n) => n.startsWith('MaterialIcons'));
  await family('monospace', (n) => n.toLowerCase().contains('mono'));
}

void main() {
  const phone = Size(390, 844);
  const desktop = Size(1100, 760);
  const car = Size(1024, 600);
  const server = 'https://vpn.example.com';

  setUpAll(loadFonts);

  Future<void> pumpApp(WidgetTester tester, Size size, FakeTunnel api) async {
    tester.view.physicalSize = size * 2;
    tester.view.devicePixelRatio = 2;
    addTearDown(tester.view.reset);
    await tester.pumpWidget(SpApp(api: api, pollEvery: const Duration(hours: 1)));
    await tester.pumpAndSettle();
  }

  // Let snackbars close, then take the picture.
  Future<void> snap(WidgetTester tester, String name) async {
    await tester.pump(const Duration(seconds: 6));
    await tester.pumpAndSettle();
    await expectLater(find.byType(SpApp), matchesGoldenFile('shots/$name.png'));
  }

  Future<void> go(WidgetTester tester, String page, {required bool phoneLayout}) async {
    if (phoneLayout) {
      await tester.tap(find.descendant(of: find.byType(NavigationBar), matching: find.text(page)));
    } else {
      await tester.tap(find.byKey(Key('nav-${page.toLowerCase()}')));
    }
    await tester.pumpAndSettle();
  }

  Future<void> signIn(WidgetTester tester) async {
    await tester.enterText(find.byKey(const Key('signin-server')), server);
    await tester.enterText(find.byKey(const Key('signin-key')), 'spk_ZUFAH-tN4RIg-K_smpzfxE');
    await tester.pumpAndSettle();
  }

  testWidgets('phone', (tester) async {
    final api = DemoTunnel('android');
    await pumpApp(tester, phone, api);
    await signIn(tester);
    await snap(tester, 'app-phone-signin');
    await tester.tap(find.byKey(const Key('signin-submit')));
    await tester.pumpAndSettle();
    await snap(tester, 'app-phone-disconnected');
    await tester.tap(find.byKey(const Key('connect')));
    await tester.pumpAndSettle();
    await snap(tester, 'app-phone-status');
    await go(tester, 'Peers', phoneLayout: true);
    await snap(tester, 'app-phone-peers');
    await go(tester, 'Settings', phoneLayout: true);
    await tester.tap(find.byKey(const Key('logs-load')));
    await tester.pumpAndSettle();
    await snap(tester, 'app-phone-settings');
  });

  testWidgets('desktop (Windows, Linux, macOS, tablet)', (tester) async {
    final api = DemoTunnel('linux');
    await pumpApp(tester, desktop, api);
    await signIn(tester);
    await snap(tester, 'app-desktop-signin');
    await tester.tap(find.byKey(const Key('signin-submit')));
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const Key('connect')));
    await tester.pumpAndSettle();
    await snap(tester, 'app-desktop-status');
    await go(tester, 'Peers', phoneLayout: false);
    await snap(tester, 'app-desktop-peers');
    await go(tester, 'Settings', phoneLayout: false);
    await tester.tap(find.byKey(const Key('logs-load')));
    await tester.pumpAndSettle();
    await snap(tester, 'app-desktop-settings');
  });

  testWidgets('car head unit', (tester) async {
    final api = DemoTunnel('android', enrolled: true, serverUrl: server);
    await pumpApp(tester, car, api);
    await tester.tap(find.byKey(const Key('connect')));
    await tester.pumpAndSettle();
    await snap(tester, 'app-car-status');
  });
}
