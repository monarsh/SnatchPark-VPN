import 'package:material_ui/material_ui.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:spvpn/main.dart';
import 'package:spvpn/screens/sign_in.dart';
import 'package:spvpn/tunnel/tunnel_api.dart';
import 'package:spvpn/widgets/sp_widgets.dart';

void main() {
  const phone = Size(390, 844);
  const tablet = Size(1280, 800);
  const car = Size(1024, 600);

  Future<void> pumpApp(WidgetTester tester, Size size, FakeTunnel api) async {
    tester.view.physicalSize = size;
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.reset);
    await tester.pumpWidget(SpApp(api: api, pollEvery: const Duration(hours: 1)));
    await tester.pumpAndSettle();
  }

  testWidgets('not enrolled: the sign-in screen shows', (tester) async {
    await pumpApp(tester, phone, FakeTunnel());
    expect(find.byType(SignInScreen), findsOneWidget);
    expect(find.byType(SpBrand), findsOneWidget);
    expect(tester.takeException(), isNull);
  });

  testWidgets('sign in needs server and key', (tester) async {
    final api = FakeTunnel();
    await pumpApp(tester, phone, api);
    await tester.tap(find.byKey(const Key('signin-submit')));
    await tester.pumpAndSettle();
    expect(find.byKey(const Key('signin-error')), findsOneWidget);
    expect(api.calls, isEmpty);
  });

  testWidgets('sign in, connect, see peers, sign out', (tester) async {
    final api = FakeTunnel();
    await pumpApp(tester, phone, api);
    await tester.enterText(find.byKey(const Key('signin-server')), 'https://vpn.example.com');
    await tester.enterText(find.byKey(const Key('signin-key')), 'spk_test');
    await tester.tap(find.byKey(const Key('signin-submit')));
    await tester.pumpAndSettle();
    expect(api.calls, ['login']);
    expect(find.byType(NavigationBar), findsOneWidget);
    expect(find.text('Disconnected'), findsOneWidget);

    await tester.tap(find.byKey(const Key('connect')));
    await tester.pumpAndSettle();
    expect(api.calls.last, 'connect');
    expect(find.byKey(const Key('overlay-ip')), findsOneWidget);
    expect(find.text('Connected'), findsWidgets);
    expect(find.byKey(const Key('disconnect')), findsOneWidget);

    await tester.tap(find.text('Peers'));
    await tester.pumpAndSettle();
    expect(find.text('office-gw'), findsOneWidget);
    expect(find.text('direct'), findsOneWidget);
    expect(find.text('relay'), findsOneWidget);
    expect(find.text('offline'), findsOneWidget);

    await tester.tap(find.text('Settings'));
    await tester.pumpAndSettle();
    await tester.ensureVisible(find.byKey(const Key('netcheck-run')));
    await tester.tap(find.byKey(const Key('netcheck-run')));
    await tester.pumpAndSettle();
    expect(find.byKey(const Key('netcheck-report')), findsOneWidget);
    expect(find.textContaining('MappingVariesByDestIP: true'), findsOneWidget);
    await tester.ensureVisible(find.byKey(const Key('signout')));
    await tester.tap(find.byKey(const Key('signout')));
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const Key('signout-confirm')));
    await tester.pumpAndSettle();
    expect(api.calls.last, 'logout');
    expect(find.byType(SignInScreen), findsOneWidget);
    expect(tester.takeException(), isNull);
  });

  testWidgets('tablet layout has the sidebar', (tester) async {
    await pumpApp(tester, tablet, FakeTunnel(enrolled: true, serverUrl: 'https://vpn.example.com'));
    expect(find.byType(NavigationBar), findsNothing);
    expect(find.byKey(const Key('nav-peers')), findsOneWidget);
    expect(find.byKey(const Key('connect')), findsOneWidget);
    expect(tester.takeException(), isNull);
  });

  testWidgets('car layout has large touch targets', (tester) async {
    await pumpApp(tester, car, FakeTunnel(enrolled: true));
    expect(find.byType(NavigationBar), findsNothing);
    expect(tester.getSize(find.byKey(const Key('connect'))).height, greaterThanOrEqualTo(64));
    expect(tester.getSize(find.byKey(const Key('nav-status'))).height, greaterThanOrEqualTo(60));
    expect(tester.takeException(), isNull);
  });

  test('status JSON parses', () {
    final s = TunnelStatus.fromJson({
      'running': true,
      'version': '0.5.0',
      'status': {
        'approved': true,
        'overlay_ip': '100.64.0.3',
        'routes': ['100.64.0.0/16'],
        'peers': [
          {'id': 'a', 'name': 'gw', 'overlay_ip': '100.64.0.2', 'online': true, 'path': 'direct', 'latency_ms': 9},
          {'id': 'b', 'name': 'nas', 'overlay_ip': '100.64.0.4', 'online': true, 'path': 'relay'},
        ],
        'rx_bytes': 2048,
      },
    });
    expect(s.connected, isTrue);
    expect(s.direct, 1);
    expect(s.relay, 1);
    expect(s.peers.first.latencyMs, 9);
    expect(s.rxBytes, 2048);
    expect(TunnelStatus.fromJson({'running': false}).connected, isFalse);
  });
}
