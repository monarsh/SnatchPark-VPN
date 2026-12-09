// Screen classes: phone (bottom bar), tablet and car (sidebar).
// Car head units are wide and short; they get larger touch targets.
import 'package:material_ui/material_ui.dart';

import '../theme/sp_colors.dart';

enum SpLayout { phone, tablet, car }

const double wideWidth = 720;

SpLayout layoutOf(BuildContext context) {
  final s = MediaQuery.sizeOf(context);
  if (s.width < wideWidth) return SpLayout.phone;
  return s.height <= 600 ? SpLayout.car : SpLayout.tablet;
}

/// Page body: scrolls, keeps the web content width.
class SpPage extends StatelessWidget {
  const SpPage({super.key, required this.children});

  final List<Widget> children;

  @override
  Widget build(BuildContext context) {
    return SingleChildScrollView(
      padding: const EdgeInsets.fromLTRB(20, 24, 20, 60),
      child: Center(
        child: ConstrainedBox(
          constraints: const BoxConstraints(maxWidth: SpSizes.contentMaxWidth),
          child: Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: children),
        ),
      ),
    );
  }
}

/// Stat tiles in 1 to 4 columns, like the web .stats grid.
class SpStatGrid extends StatelessWidget {
  const SpStatGrid({super.key, required this.children});

  final List<Widget> children;

  @override
  Widget build(BuildContext context) {
    return LayoutBuilder(builder: (context, c) {
      final cols = (c.maxWidth / 170).floor().clamp(1, 4);
      final w = (c.maxWidth - 14 * (cols - 1)) / cols;
      return Wrap(spacing: 14, runSpacing: 14, children: [for (final x in children) SizedBox(width: w, child: x)]);
    });
  }
}

/// A label and a value on one row (the web "kv" lists).
class SpKv extends StatelessWidget {
  const SpKv(this.label, this.value, {super.key, this.mono = false});

  final String label;
  final String value;
  final bool mono;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.symmetric(vertical: 5),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          SizedBox(
            width: 120,
            child: Text(label, style: const TextStyle(fontSize: 13, color: SpColors.textDim)),
          ),
          Expanded(
            child: SelectableText(
              value.isEmpty ? '-' : value,
              style: TextStyle(
                fontSize: 13,
                fontFamily: mono ? SpSizes.mono : null,
                fontFamilyFallback: mono ? SpSizes.monoFallback : null,
              ),
            ),
          ),
        ],
      ),
    );
  }
}

String formatBytes(int n) {
  const units = ['B', 'KB', 'MB', 'GB', 'TB'];
  var v = n.toDouble();
  var i = 0;
  while (v >= 1024 && i < units.length - 1) {
    v /= 1024;
    i++;
  }
  return i == 0 ? '$n B' : '${v.toStringAsFixed(1)} ${units[i]}';
}
