// Colors and sizes of the web UI (server/web/css/style.css, :root).
// Keep the two files in step: change a value here when the CSS changes.
import 'package:flutter/widgets.dart';

class SpColors {
  SpColors._();

  static const bg = Color(0xFF1E1E1D); // --bg
  static const bg2 = Color(0xFF262626); // --bg-2 (cards, sidebar top)
  static const bg3 = Color(0xFF2E2E2E); // --bg-3 (inputs, buttons, table head)
  static const border = Color(0xFF3A3A3A); // --border
  static const text = Color(0xFFF5F5F5); // --text
  static const textDim = Color(0xFFF5F5F5); // --text-dim
  static const accent = Color(0xFFFFE30A); // --accent
  static const accent2 = Color(0xFFFFD100); // --accent-2
  static const onAccent = Color(0xFF1B1B1B); // .btn-primary text
  static const danger = Color(0xFFE05555); // --danger
  static const warn = Color(0xFFE0A13C); // --warn
  static const info = Color(0xFF4F9CF0); // --info
  static const ok = Color(0xFF2F9E6E); // --ok
  static const violet = Color(0xFFA78BFA); // .chip.violet
  static const brandYellow = Color(0xFFFFD203); // app icon background

  // Chip text colors (.chip.*).
  static const okText = Color(0xFF4FD59A);
  static const warnText = Color(0xFFEDB46A);
  static const errText = Color(0xFFF07D7D);
  static const infoText = Color(0xFF7DB4F7);
  static const violetText = Color(0xFFC4B5FD);
}

class SpSizes {
  SpSizes._();

  static const radius = 10.0; // --radius (cards, stats, tables)
  static const radiusModal = 12.0; // .modal, .login-card
  static const radiusControl = 7.0; // .btn, inputs
  static const radiusSmall = 6.0; // .btn-sm
  static const radiusNav = 8.0; // .nav a
  static const sidebarWidth = 224.0; // --sidebar-w
  static const contentMaxWidth = 1480.0; // .content
  static const modalMaxWidth = 560.0; // .modal
  static const loginMaxWidth = 360.0; // .login-card

  static const mono = 'monospace';
  static const monoFallback = [
    'SFMono-Regular',
    'Consolas',
    'Liberation Mono',
    'Menlo',
  ];

  /// --shadow: 0 4px 18px rgba(0,0,0,.35)
  static const shadow = [
    BoxShadow(color: Color(0x59000000), offset: Offset(0, 4), blurRadius: 18),
  ];
}
