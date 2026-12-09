import 'package:material_ui/material_ui.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:spvpn/theme/sp_colors.dart';
import 'package:spvpn/theme/sp_theme.dart';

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
}
