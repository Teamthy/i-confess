import 'package:flutter/material.dart';

import '../theme/tokens.dart';

/// A tall portrait card for a person, such as a minister or narration voice.
/// The photo fills the card and fades into navy; the name, a one-line bio, a
/// meta row with an icon and a white pill action sit on the dark end. Without
/// a photo it shows a navy monogram portrait. Same design as the web
/// `PersonCard` (web/components/person-card.tsx); keep the two in step.
class PersonCard extends StatelessWidget {
  const PersonCard({
    required this.name,
    this.bio = '',
    this.photoUrl,
    this.photoAsset,
    this.meta = '',
    this.metaIcon = Icons.mic_none_rounded,
    this.badge,
    this.badgeIcon = Icons.check_rounded,
    this.actionLabel,
    this.actionIcon = Icons.add_rounded,
    this.onAction,
    this.onTap,
    this.aspectRatio = 4 / 5,
    super.key,
  });

  final String name;
  final String bio;
  final String? photoUrl;
  final String? photoAsset;
  final String meta;
  final IconData metaIcon;
  final String? badge;
  final IconData badgeIcon;
  final String? actionLabel;
  final IconData actionIcon;
  final VoidCallback? onAction;
  final VoidCallback? onTap;
  final double aspectRatio;

  static const _navy = IConfess.colorBrand900;

  Widget _photo() {
    final url = photoUrl;
    if (url != null && url.isNotEmpty) {
      return Image.network(url, fit: BoxFit.cover, alignment: const Alignment(0, -0.5),
          errorBuilder: (_, _, _) => _Monogram(name: name));
    }
    final asset = photoAsset;
    if (asset != null) {
      return Image.asset(asset, fit: BoxFit.cover, alignment: const Alignment(0, -0.5),
          errorBuilder: (_, _, _) => _Monogram(name: name));
    }
    return _Monogram(name: name);
  }

  @override
  Widget build(BuildContext context) {
    final label = actionLabel;
    return Semantics(
      container: true,
      label: [name, if (bio.isNotEmpty) bio, if (meta.isNotEmpty) meta].join('. '),
      child: AspectRatio(
        aspectRatio: aspectRatio,
        child: Material(
          color: _navy,
          borderRadius: BorderRadius.circular(24),
          clipBehavior: Clip.antiAlias,
          elevation: 0,
          child: InkWell(
            onTap: onTap,
            child: Stack(fit: StackFit.expand, children: [
              _photo(),
              DecoratedBox(
                decoration: BoxDecoration(
                  gradient: LinearGradient(
                    begin: Alignment.topCenter,
                    end: Alignment.bottomCenter,
                    colors: [_navy.withValues(alpha: 0), _navy.withValues(alpha: 0.72), _navy],
                    stops: [0.36, 0.64, 0.92],
                  ),
                ),
              ),
              if (badge != null)
                Positioned(
                  top: 14,
                  left: 14,
                  child: Container(
                    padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 5),
                    decoration: BoxDecoration(
                      color: _navy.withValues(alpha: 0.55),
                      borderRadius: BorderRadius.circular(999),
                    ),
                    child: Row(mainAxisSize: MainAxisSize.min, children: [
                      Icon(badgeIcon, size: 12, color: IConfess.colorNeutral0),
                      const SizedBox(width: 5),
                      Text(badge!,
                          style: IConfess.caption.copyWith(color: IConfess.colorNeutral0, fontWeight: FontWeight.w600)),
                    ]),
                  ),
                ),
              Positioned(
                left: 20,
                right: 20,
                bottom: 18,
                child: Column(crossAxisAlignment: CrossAxisAlignment.start, mainAxisSize: MainAxisSize.min, children: [
                  Text(name,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: IConfess.heading.copyWith(color: IConfess.colorNeutral0, fontSize: 22, height: 1.2)),
                  if (bio.isNotEmpty) ...[
                    const SizedBox(height: 6),
                    Text(bio,
                        maxLines: 2,
                        overflow: TextOverflow.ellipsis,
                        style: IConfess.bodySm.copyWith(color: IConfess.colorNeutral0.withValues(alpha: 0.8), fontSize: 14.5)),
                  ],
                  const SizedBox(height: 14),
                  Row(children: [
                    if (meta.isNotEmpty) ...[
                      Icon(metaIcon, size: 16, color: IConfess.colorNeutral0.withValues(alpha: 0.85)),
                      const SizedBox(width: 6),
                    ],
                    Expanded(
                      child: Text(meta,
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: IConfess.bodySm.copyWith(color: IConfess.colorNeutral0.withValues(alpha: 0.85))),
                    ),
                    if (label != null)
                      _Pill(label: label, icon: actionIcon, onPressed: onAction),
                  ]),
                ]),
              ),
            ]),
          ),
        ),
      ),
    );
  }
}

class _Pill extends StatelessWidget {
  const _Pill({required this.label, required this.icon, required this.onPressed});
  final String label;
  final IconData icon;
  final VoidCallback? onPressed;

  @override
  Widget build(BuildContext context) {
    final enabled = onPressed != null;
    return TextButton(
      onPressed: onPressed,
      style: TextButton.styleFrom(
        minimumSize: const Size(0, 44),
        padding: const EdgeInsets.symmetric(horizontal: 18),
        shape: const StadiumBorder(),
        backgroundColor: enabled ? IConfess.colorNeutral0 : IConfess.colorNeutral0.withValues(alpha: 0.1),
        foregroundColor: enabled ? IConfess.colorBrand900 : IConfess.colorNeutral0.withValues(alpha: 0.8),
        disabledForegroundColor: IConfess.colorNeutral0.withValues(alpha: 0.8),
        side: enabled ? null : BorderSide(color: IConfess.colorNeutral0.withValues(alpha: 0.18)),
        textStyle: IConfess.bodySm.copyWith(fontWeight: FontWeight.w600, fontSize: 14.5),
      ),
      child: Row(mainAxisSize: MainAxisSize.min, children: [
        Text(label),
        const SizedBox(width: 6),
        Icon(icon, size: 16),
      ]),
    );
  }
}

class _Monogram extends StatelessWidget {
  const _Monogram({required this.name});
  final String name;

  @override
  Widget build(BuildContext context) {
    final initials = name
        .split(RegExp(r'\s+'))
        .where((w) => w.isNotEmpty)
        .take(2)
        .map((w) => w[0].toUpperCase())
        .join();
    return DecoratedBox(
      decoration: const BoxDecoration(
        gradient: RadialGradient(
          center: Alignment(-0.4, -0.8),
          radius: 1.3,
          colors: [
            IConfess.colorBrand600,
            IConfess.colorBrand700,
            IConfess.colorBrand800,
            IConfess.colorBrand900,
          ],
          stops: [0, 0.38, 0.7, 1],
        ),
      ),
      child: Align(
        alignment: const Alignment(0, -0.35),
        child: Column(mainAxisSize: MainAxisSize.min, children: [
          Text(initials,
              style: IConfess.display.copyWith(color: IConfess.colorNeutral0.withValues(alpha: 0.92), fontSize: 64, height: 1)),
          const SizedBox(height: 10),
          Icon(Icons.mic_none_rounded, size: 20, color: IConfess.colorNeutral0.withValues(alpha: 0.55)),
        ]),
      ),
    );
  }
}
