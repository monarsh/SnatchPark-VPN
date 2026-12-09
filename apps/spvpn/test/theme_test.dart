import 'package:material_ui/material_ui.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:spvpn/main.dart';
import 'package:spvpn/style_preview.dart';
import 'package:spvpn/theme/sp_colors.dart';
import 'package:spvpn/theme/sp_theme.dart';
import 'package:spvpn/widgets/sp_widgets.dart';

void main() {
  test('theme uses the web UI colors', () {
    final t = SpTheme.dark();
    expect(t.brightness, Brightness.dark);
    expect(t.scaffoldBackgroundColor, const Color(0xFF1E1E1D));
    expect(t.colorScheme.primary, const Color(0xFFFFE30A));
    expect(t.colorScheme.onPrimary, const Color(0xFF1B1B1B));
    expect(t.colorScheme.surface, const Color(0xFF262626));
    expect(t.colorScheme.error, const Color(0xFFE05555));
    expect(t.cardTheme.color, SpColors.bg2);
    expect(t.inputDecorationTheme.fillColor, SpColors.bg3);
  });

  Future<void> pumpAt(WidgetTester tester, Size size) async {
    tester.view.physicalSize = size;
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.reset);
    await tester.pumpWidget(const SpApp());
    await tester.pumpAndSettle();
  }

  testWidgets('phone layout has a bottom bar', (tester) async {
    await pumpAt(tester, const Size(390, 844));
    expect(find.byType(NavigationBar), findsOneWidget);
    expect(find.byType(SpBrand), findsOneWidget);
    expect(tester.takeException(), isNull);
  });

  testWidgets('tablet and car layout has the sidebar', (tester) async {
    await pumpAt(tester, const Size(1280, 720));
    expect(find.byType(NavigationBar), findsNothing);
    expect(find.text('Connected'), findsOneWidget);
    expect(find.byType(StylePreview), findsOneWidget);
    expect(tester.takeException(), isNull);
  });

  testWidgets('toast shows', (tester) async {
    await pumpAt(tester, const Size(1280, 720));
    await tester.tap(find.text('Connect'));
    await tester.pump(const Duration(milliseconds: 300));
    expect(find.text('Connected'), findsNWidgets(2));
  });
}
