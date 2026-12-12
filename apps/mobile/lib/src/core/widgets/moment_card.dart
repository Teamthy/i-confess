import 'package:flutter/material.dart';

import '../theme/tokens.dart';

/// A moment of the day the words are for, the same four the web shows under
/// Explore (web/lib/data.ts MOMENTS). Keep both lists in step.
class Moment {
  const Moment({
    required this.id,
    required this.title,
    required this.desc,
    required this.when,
    required this.icon,
    required this.photo,
    required this.categories,
  });

  final String id;
  final String title;
  final String desc;
  final String when;
  final IconData icon;
  final String photo;

  /// Category slugs, lead area first.
  final List<String> categories;
}

const moments = <Moment>[
  Moment(
    id: 'five-am',
    title: 'Words for 5am',
    desc: 'Before the day speaks to you.',
    when: 'Early morning',
    icon: Icons.wb_twilight_rounded,
    photo: 'assets/images/cat/hope.jpg',
    categories: ['discipline', 'purpose', 'direction', 'confidence'],
  ),
  Moment(
    id: 'hard-conversation',
    title: 'Before a hard conversation',
    desc: 'Slow the tongue, steady the heart.',
    when: 'Before you speak',
    icon: Icons.chat_bubble_outline_rounded,
    photo: 'assets/images/cat/relationships.jpg',
    categories: ['peace', 'forgiveness', 'love', 'wisdom'],
  ),
  Moment(
    id: 'bad-news',
    title: 'After bad news',
    desc: 'Hold the promise while the room is quiet.',
    when: 'When it lands',
    icon: Icons.shield_outlined,
    photo: 'assets/images/cat/emotional-strength.jpg',
    categories: ['hope', 'peace', 'prayer', 'emotional-strength'],
  ),
  Moment(
    id: 'cant-sleep',
    title: 'When you cannot sleep',
    desc: 'Set the day down out loud.',
    when: 'Late at night',
    icon: Icons.bedtime_outlined,
    photo: 'assets/images/cat/wisdom.jpg',
    categories: ['rest', 'peace', 'gratitude', 'protection'],
  ),
];

/// A moment as a photo card: when it is for, what it is, one way in.
class MomentCard extends StatelessWidget {
  const MomentCard({required this.moment, required this.onTap, this.width = 248, this.height = 300, super.key});

  final Moment moment;
  final VoidCallback? onTap;
  final double width;
  final double height;

  @override
  Widget build(BuildContext context) {
    const white = IConfess.colorNeutral0;
    return Semantics(
      button: true,
      label: '${moment.title}. ${moment.desc}',
      excludeSemantics: true,
      child: SizedBox(
        width: width,
        height: height,
        child: ClipRRect(
          borderRadius: BorderRadius.circular(IConfess.radiusLg),
          child: Material(
            color: IConfess.colorBrand900,
            child: InkWell(
              onTap: onTap,
              child: Stack(
                fit: StackFit.expand,
                children: [
                  Image.asset(moment.photo, fit: BoxFit.cover,
                      errorBuilder: (_, _, _) => const SizedBox.shrink()),
                  DecoratedBox(
                    decoration: BoxDecoration(
                      gradient: LinearGradient(
                        begin: Alignment.topCenter,
                        end: Alignment.bottomCenter,
                        colors: [
                          IConfess.colorSecondaryInk.withValues(alpha: 0.25),
                          IConfess.colorSecondaryInk.withValues(alpha: 0.5),
                          IConfess.colorSecondaryInk.withValues(alpha: 0.94),
                        ],
                        stops: const [0, 0.4, 1],
                      ),
                    ),
                  ),
                  Positioned(
                    top: IConfess.space3,
                    left: IConfess.space3,
                    child: Container(
                      padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 6),
                      decoration: BoxDecoration(
                        color: IConfess.colorSecondaryInk.withValues(alpha: 0.55),
                        borderRadius: BorderRadius.circular(IConfess.radiusFull),
                        border: Border.all(color: white.withValues(alpha: 0.2)),
                      ),
                      child: Row(
                        mainAxisSize: MainAxisSize.min,
                        children: [
                          Icon(moment.icon, size: 13, color: white),
                          const SizedBox(width: 6),
                          Text(moment.when,
                              style: IConfess.caption.copyWith(color: white, fontWeight: FontWeight.w600)),
                        ],
                      ),
                    ),
                  ),
                  Positioned(
                    left: IConfess.space4,
                    right: IConfess.space4,
                    bottom: IConfess.space4,
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      mainAxisSize: MainAxisSize.min,
                      children: [
                        Text(moment.title,
                            maxLines: 2,
                            overflow: TextOverflow.ellipsis,
                            style: IConfess.subheading.copyWith(color: white, height: 1.2)),
                        const SizedBox(height: IConfess.space1),
                        Text(moment.desc,
                            maxLines: 2,
                            overflow: TextOverflow.ellipsis,
                            style: IConfess.bodySm.copyWith(color: white.withValues(alpha: 0.85))),
                        const SizedBox(height: IConfess.space3),
                        Row(
                          children: [
                            Container(
                              padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 7),
                              decoration: BoxDecoration(
                                color: white,
                                borderRadius: BorderRadius.circular(IConfess.radiusMd),
                              ),
                              child: Row(
                                mainAxisSize: MainAxisSize.min,
                                children: [
                                  const Icon(Icons.play_arrow_rounded, size: 16, color: IConfess.colorBrand900),
                                  const SizedBox(width: 4),
                                  Text('Open',
                                      style: IConfess.label.copyWith(color: IConfess.colorBrand900)),
                                ],
                              ),
                            ),
                            const Spacer(),
                            Text('${moment.categories.length} areas',
                                style: IConfess.caption.copyWith(color: white.withValues(alpha: 0.75))),
                          ],
                        ),
                      ],
                    ),
                  ),
                ],
              ),
            ),
          ),
        ),
      ),
    );
  }
}
