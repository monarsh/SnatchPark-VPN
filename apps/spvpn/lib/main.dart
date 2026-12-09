// SnatchPark VPN peer app. The tunnel screens come in v0.4.0.
// Until then the app shows the style preview: the same parts as the web UI.
import 'package:material_ui/material_ui.dart';

import 'style_preview.dart';
import 'theme/sp_theme.dart';

void main() => runApp(const SpApp());

class SpApp extends StatelessWidget {
  const SpApp({super.key});

  @override
  Widget build(BuildContext context) {
    return MaterialApp(
      title: 'SnatchPark VPN',
      debugShowCheckedModeBanner: false,
      theme: SpTheme.dark(),
      darkTheme: SpTheme.dark(),
      themeMode: ThemeMode.dark,
      home: const StylePreview(),
    );
  }
}
