// Widgets that copy the web UI parts (server/web/css/style.css):
// .card, .stat, .chip, .conn, .brand, .page-head and .toast.
import 'package:material_ui/material_ui.dart';

import '../theme/sp_colors.dart';

/// .card: bg-2, 1 px border, 10 px radius, shadow, 18 px padding.
class SpCard extends StatelessWidget {
  const SpCard({super.key, this.title, required this.child, this.padding = const EdgeInsets.all(18)});

  final String? title;
  final Widget child;
  final EdgeInsetsGeometry padding;

  @override
  Widget build(BuildContext context) {
    return Container(
      margin: const EdgeInsets.only(bottom: 18),
      padding: padding,
      decoration: BoxDecoration(
        color: SpColors.bg2,
        border: Border.all(color: SpColors.border),
        borderRadius: BorderRadius.circular(SpSizes.radius),
        boxShadow: SpSizes.shadow,
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        mainAxisSize: MainAxisSize.min,
        children: [
          if (title != null) ...[
            Text(title!, style: Theme.of(context).textTheme.titleMedium),
            const SizedBox(height: 14),
          ],
          child,
        ],
      ),
    );
  }
}

/// Tone of a chip, stat value, toast or connection dot.
enum SpTone { ok, warn, err, info, violet, dim }

class _ToneColors {
  const _ToneColors(this.base, this.text);
  final Color base;
  final Color text;
}

_ToneColors _tone(SpTone t) => switch (t) {
      SpTone.ok => const _ToneColors(SpColors.ok, SpColors.okText),
      SpTone.warn => const _ToneColors(SpColors.warn, SpColors.warnText),
      SpTone.err => const _ToneColors(SpColors.danger, SpColors.errText),
      SpTone.info => const _ToneColors(SpColors.info, SpColors.infoText),
      SpTone.violet => const _ToneColors(SpColors.violet, SpColors.violetText),
      SpTone.dim => const _ToneColors(SpColors.border, SpColors.textDim),
    };

/// .stat: label in caps, big value in a tone color.
class SpStat extends StatelessWidget {
  const SpStat({super.key, required this.label, required this.value, this.tone});

  final String label;
  final String value;
  final SpTone? tone;

  @override
  Widget build(BuildContext context) {
    final color = switch (tone) {
      null || SpTone.dim => SpColors.text,
      SpTone.ok => SpColors.ok,
      SpTone.warn => SpColors.warn,
      SpTone.err => SpColors.danger,
      SpTone.info => SpColors.info,
      SpTone.violet => SpColors.violet,
    };
    return Container(
      padding: const EdgeInsets.all(16),
      decoration: BoxDecoration(
        color: SpColors.bg2,
        border: Border.all(color: SpColors.border),
        borderRadius: BorderRadius.circular(SpSizes.radius),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        mainAxisSize: MainAxisSize.min,
        children: [
          Text(label.toUpperCase(),
              style: const TextStyle(fontSize: 12, color: SpColors.textDim, letterSpacing: 0.4)),
          const SizedBox(height: 6),
          Text(value, style: TextStyle(fontSize: 28, fontWeight: FontWeight.w800, color: color)),
        ],
      ),
    );
  }
}

/// .chip: pill with a 15 % tint, a 40 % border and a light text color.
class SpChip extends StatelessWidget {
  const SpChip(this.label, {super.key, this.tone = SpTone.dim});

  final String label;
  final SpTone tone;

  @override
  Widget build(BuildContext context) {
    final c = _tone(tone);
    final dim = tone == SpTone.dim;
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 3),
      decoration: BoxDecoration(
        color: dim ? SpColors.bg3 : c.base.withValues(alpha: 0.15),
        borderRadius: BorderRadius.circular(999),
        border: Border.all(color: dim ? SpColors.border : c.base.withValues(alpha: 0.4)),
      ),
      child: Text(label, style: TextStyle(fontSize: 12, fontWeight: FontWeight.w700, color: c.text)),
    );
  }
}

/// .conn: a 9 px dot and a label. Online has a glow.
class SpConnDot extends StatelessWidget {
  const SpConnDot({super.key, required this.label, this.tone = SpTone.dim});

  final String label;
  final SpTone tone;

  @override
  Widget build(BuildContext context) {
    final color = switch (tone) {
      SpTone.ok => SpColors.ok,
      SpTone.err => SpColors.danger,
      SpTone.warn => SpColors.warn,
      _ => SpColors.textDim,
    };
    return Row(
      mainAxisSize: MainAxisSize.min,
      children: [
        Container(
          width: 9,
          height: 9,
          decoration: BoxDecoration(
            color: color,
            shape: BoxShape.circle,
            boxShadow: tone == SpTone.ok ? [BoxShadow(color: color, blurRadius: 6)] : null,
          ),
        ),
        const SizedBox(width: 7),
        Text(label, style: const TextStyle(fontSize: 12, color: SpColors.textDim)),
      ],
    );
  }
}

/// .brand / .login-brand: the web logo, the name and a sub line.
class SpBrand extends StatelessWidget {
  const SpBrand({super.key, this.sub = 'VPN', this.logoHeight = 30});

  final String sub;
  final double logoHeight;

  @override
  Widget build(BuildContext context) {
    return Row(
      mainAxisSize: MainAxisSize.min,
      children: [
        Image.asset('assets/brand/snatchpark-logo.png', height: logoHeight, semanticLabel: 'Snatch Park'),
        const SizedBox(width: 10),
        Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          mainAxisSize: MainAxisSize.min,
          children: [
            const Text('SnatchPark', style: TextStyle(fontSize: 15, fontWeight: FontWeight.w700, height: 1.15)),
            Text(sub, style: const TextStyle(fontSize: 11, color: SpColors.textDim, height: 1.15)),
          ],
        ),
      ],
    );
  }
}

/// .page-head: title, sub line and actions on the right.
class SpPageHead extends StatelessWidget {
  const SpPageHead({super.key, required this.title, this.sub, this.actions = const []});

  final String title;
  final String? sub;
  final List<Widget> actions;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.only(bottom: 20),
      child: Wrap(
        alignment: WrapAlignment.spaceBetween,
        crossAxisAlignment: WrapCrossAlignment.end,
        spacing: 16,
        runSpacing: 10,
        children: [
          Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            mainAxisSize: MainAxisSize.min,
            children: [
              Text(title, style: Theme.of(context).textTheme.headlineSmall),
              if (sub != null) ...[
                const SizedBox(height: 4),
                Text(sub!, style: const TextStyle(fontSize: 13, color: SpColors.textDim)),
              ],
            ],
          ),
          if (actions.isNotEmpty) Wrap(spacing: 10, runSpacing: 10, children: actions),
        ],
      ),
    );
  }
}

/// .toast: bg-3 box with a 3 px colored left edge.
void showSpToast(BuildContext context, String message, {SpTone tone = SpTone.info}) {
  final edge = _tone(tone).base;
  ScaffoldMessenger.of(context).showSnackBar(
    SnackBar(
      backgroundColor: Colors.transparent,
      elevation: 0,
      padding: EdgeInsets.zero,
      content: Container(
        clipBehavior: Clip.antiAlias,
        decoration: BoxDecoration(
          color: SpColors.bg3,
          borderRadius: BorderRadius.circular(9),
          border: Border.all(color: SpColors.border),
          boxShadow: SpSizes.shadow,
        ),
        child: IntrinsicHeight(
          child: Row(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              Container(width: 3, color: edge),
              Expanded(
                child: Padding(
                  padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 12),
                  child: Text(message, style: const TextStyle(color: SpColors.text, fontSize: 13)),
                ),
              ),
            ],
          ),
        ),
      ),
    ),
  );
}
