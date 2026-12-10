// Material theme that matches the web UI: dark background, yellow accent,
// cards with a thin border, 7 px controls, 10 px cards, 12 px dialogs.
import 'package:material_ui/material_ui.dart';

import 'sp_colors.dart';

class SpTheme {
  SpTheme._();

  static const _scheme = ColorScheme(
    brightness: Brightness.dark,
    primary: SpColors.accent,
    onPrimary: SpColors.onAccent,
    primaryContainer: SpColors.accent2,
    onPrimaryContainer: SpColors.onAccent,
    secondary: SpColors.accent2,
    onSecondary: SpColors.onAccent,
    tertiary: SpColors.info,
    onTertiary: SpColors.text,
    error: SpColors.danger,
    onError: SpColors.text,
    surface: SpColors.bg2,
    onSurface: SpColors.text,
    onSurfaceVariant: SpColors.textDim,
    surfaceContainerLowest: SpColors.bg,
    surfaceContainerLow: SpColors.bg,
    surfaceContainer: SpColors.bg2,
    surfaceContainerHigh: SpColors.bg3,
    surfaceContainerHighest: SpColors.bg3,
    outline: SpColors.border,
    outlineVariant: SpColors.border,
    shadow: Colors.black,
    inverseSurface: SpColors.text,
    onInverseSurface: SpColors.bg,
  );

  static OutlineInputBorder _inputBorder(Color c) => OutlineInputBorder(
        borderRadius: BorderRadius.circular(SpSizes.radiusControl),
        borderSide: BorderSide(color: c),
      );

  static RoundedRectangleBorder _shape(double r, [Color c = SpColors.border]) =>
      RoundedRectangleBorder(
        borderRadius: BorderRadius.circular(r),
        side: BorderSide(color: c),
      );

  static const _buttonPadding = EdgeInsets.symmetric(horizontal: 14, vertical: 8);
  static const _buttonText = TextStyle(fontSize: 13, fontWeight: FontWeight.w600);

  /// The app theme. Use it in MaterialApp(theme: SpTheme.dark()).
  static ThemeData dark() {
    final base = ThemeData(
      useMaterial3: true,
      colorScheme: _scheme,
      brightness: Brightness.dark,
    );
    // Keep the platform font of the Material typography (Roboto, Segoe UI,
    // SF, ...) in every style of this theme.
    final fam = base.textTheme.bodyMedium?.fontFamily;
    final fb = base.textTheme.bodyMedium?.fontFamilyFallback;
    TextStyle t(TextStyle st) => st.copyWith(fontFamily: fam, fontFamilyFallback: fb);
    final buttonText = t(_buttonText);
    final text = base.textTheme
        .apply(bodyColor: SpColors.text, displayColor: SpColors.text)
        .copyWith(
          headlineSmall: t(const TextStyle(fontSize: 22, fontWeight: FontWeight.w700, color: SpColors.text)), // .page-head h1
          titleLarge: t(const TextStyle(fontSize: 17, fontWeight: FontWeight.w700, color: SpColors.text)), // .modal h3
          titleMedium: t(const TextStyle(fontSize: 15, fontWeight: FontWeight.w700, color: SpColors.text)), // .card h2
          bodyMedium: t(const TextStyle(fontSize: 14, color: SpColors.text)), // body
          bodySmall: t(const TextStyle(fontSize: 12, color: SpColors.textDim)), // .subtext
          labelLarge: buttonText, // .btn
          labelSmall: t(const TextStyle(fontSize: 12, fontWeight: FontWeight.w700, letterSpacing: 0.4)), // .chip
        );

    return base.copyWith(
      scaffoldBackgroundColor: SpColors.bg,
      canvasColor: SpColors.bg,
      dividerColor: SpColors.border,
      textTheme: text,
      appBarTheme: AppBarTheme(
        backgroundColor: SpColors.bg2,
        foregroundColor: SpColors.text,
        elevation: 0,
        scrolledUnderElevation: 0,
        centerTitle: false,
        shape: const Border(bottom: BorderSide(color: SpColors.border)),
        titleTextStyle: t(const TextStyle(fontSize: 15, fontWeight: FontWeight.w700, color: SpColors.text)),
      ),
      cardTheme: CardThemeData(
        color: SpColors.bg2,
        elevation: 0,
        margin: const EdgeInsets.only(bottom: 18),
        shape: _shape(SpSizes.radius),
      ),
      dividerTheme: const DividerThemeData(color: SpColors.border, thickness: 1, space: 1),
      // .btn-primary
      filledButtonTheme: FilledButtonThemeData(
        style: FilledButton.styleFrom(
          backgroundColor: SpColors.accent,
          foregroundColor: SpColors.onAccent,
          disabledBackgroundColor: SpColors.accent.withValues(alpha: 0.4),
          disabledForegroundColor: SpColors.onAccent.withValues(alpha: 0.6),
          padding: _buttonPadding,
          textStyle: buttonText,
          shape: _shape(SpSizes.radiusControl, SpColors.accent2),
        ),
      ),
      // .btn (default)
      elevatedButtonTheme: ElevatedButtonThemeData(
        style: ElevatedButton.styleFrom(
          backgroundColor: SpColors.bg3,
          foregroundColor: SpColors.text,
          elevation: 0,
          padding: _buttonPadding,
          textStyle: buttonText,
          shape: _shape(SpSizes.radiusControl),
        ),
      ),
      // .btn-ghost
      outlinedButtonTheme: OutlinedButtonThemeData(
        style: OutlinedButton.styleFrom(
          foregroundColor: SpColors.text,
          side: const BorderSide(color: SpColors.border),
          padding: _buttonPadding,
          textStyle: buttonText,
          shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(SpSizes.radiusControl)),
        ),
      ),
      textButtonTheme: TextButtonThemeData(
        style: TextButton.styleFrom(
          foregroundColor: SpColors.accent,
          padding: _buttonPadding,
          textStyle: buttonText,
          shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(SpSizes.radiusControl)),
        ),
      ),
      // inputs: bg-3, border, accent on focus
      inputDecorationTheme: InputDecorationTheme(
        filled: true,
        fillColor: SpColors.bg3,
        isDense: true,
        contentPadding: const EdgeInsets.symmetric(horizontal: 11, vertical: 10),
        hintStyle: t(const TextStyle(color: SpColors.textDim, fontSize: 13)),
        labelStyle: t(const TextStyle(color: SpColors.textDim, fontSize: 12.5, fontWeight: FontWeight.w600)),
        floatingLabelStyle: t(const TextStyle(color: SpColors.accent, fontWeight: FontWeight.w600)),
        border: _inputBorder(SpColors.border),
        enabledBorder: _inputBorder(SpColors.border),
        focusedBorder: _inputBorder(SpColors.accent),
        errorBorder: _inputBorder(SpColors.danger),
        focusedErrorBorder: _inputBorder(SpColors.danger),
      ),
      textSelectionTheme: const TextSelectionThemeData(
        cursorColor: SpColors.accent,
        selectionHandleColor: SpColors.accent,
      ),
      // .modal
      dialogTheme: DialogThemeData(
        backgroundColor: SpColors.bg2,
        surfaceTintColor: Colors.transparent,
        barrierColor: const Color(0xB3000000),
        shape: _shape(SpSizes.radiusModal),
        titleTextStyle: text.titleLarge,
      ),
      bottomSheetTheme: const BottomSheetThemeData(
        backgroundColor: SpColors.bg2,
        surfaceTintColor: Colors.transparent,
        shape: RoundedRectangleBorder(
          borderRadius: BorderRadius.vertical(top: Radius.circular(SpSizes.radiusModal)),
          side: BorderSide(color: SpColors.border),
        ),
      ),
      // .toast
      snackBarTheme: SnackBarThemeData(
        backgroundColor: SpColors.bg3,
        contentTextStyle: t(const TextStyle(color: SpColors.text, fontSize: 13)),
        actionTextColor: SpColors.accent,
        behavior: SnackBarBehavior.floating,
        elevation: 0,
        shape: RoundedRectangleBorder(
          borderRadius: BorderRadius.circular(9),
          side: const BorderSide(color: SpColors.border),
        ),
      ),
      // .nav (sidebar on wide screens, bottom bar on phones)
      navigationRailTheme: NavigationRailThemeData(
        backgroundColor: SpColors.bg2,
        indicatorColor: SpColors.accent.withValues(alpha: 0.14),
        selectedIconTheme: const IconThemeData(color: SpColors.accent),
        unselectedIconTheme: const IconThemeData(color: SpColors.textDim),
        selectedLabelTextStyle: t(const TextStyle(color: SpColors.accent, fontWeight: FontWeight.w600, fontSize: 13)),
        unselectedLabelTextStyle: t(const TextStyle(color: SpColors.textDim, fontWeight: FontWeight.w600, fontSize: 13)),
      ),
      navigationBarTheme: NavigationBarThemeData(
        backgroundColor: SpColors.bg2,
        surfaceTintColor: Colors.transparent,
        indicatorColor: SpColors.accent.withValues(alpha: 0.14),
        iconTheme: WidgetStateProperty.resolveWith(
          (s) => IconThemeData(color: s.contains(WidgetState.selected) ? SpColors.accent : SpColors.textDim),
        ),
        labelTextStyle: WidgetStateProperty.resolveWith(
          (s) => t(TextStyle(
            fontSize: 12,
            fontWeight: FontWeight.w600,
            color: s.contains(WidgetState.selected) ? SpColors.accent : SpColors.textDim,
          )),
        ),
      ),
      listTileTheme: const ListTileThemeData(
        iconColor: SpColors.textDim,
        textColor: SpColors.text,
        selectedColor: SpColors.accent,
        selectedTileColor: Color(0x24FFE30A),
        shape: RoundedRectangleBorder(borderRadius: BorderRadius.all(Radius.circular(SpSizes.radiusNav))),
      ),
      switchTheme: SwitchThemeData(
        thumbColor: WidgetStateProperty.resolveWith(
          (s) => s.contains(WidgetState.selected) ? SpColors.onAccent : SpColors.textDim,
        ),
        trackColor: WidgetStateProperty.resolveWith(
          (s) => s.contains(WidgetState.selected) ? SpColors.accent : SpColors.bg3,
        ),
        trackOutlineColor: const WidgetStatePropertyAll(SpColors.border),
      ),
      checkboxTheme: CheckboxThemeData(
        fillColor: WidgetStateProperty.resolveWith(
          (s) => s.contains(WidgetState.selected) ? SpColors.accent : Colors.transparent,
        ),
        checkColor: const WidgetStatePropertyAll(SpColors.onAccent),
        side: const BorderSide(color: SpColors.border, width: 1.5),
      ),
      // .progress
      progressIndicatorTheme: const ProgressIndicatorThemeData(
        color: SpColors.accent,
        linearTrackColor: SpColors.bg3,
        circularTrackColor: SpColors.bg3,
      ),
      tooltipTheme: TooltipThemeData(
        decoration: BoxDecoration(
          color: SpColors.bg3,
          borderRadius: BorderRadius.circular(SpSizes.radiusSmall),
          border: Border.all(color: SpColors.border),
        ),
        textStyle: t(const TextStyle(color: SpColors.text, fontSize: 12)),
      ),
    );
  }
}
