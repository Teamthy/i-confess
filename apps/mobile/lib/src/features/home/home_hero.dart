import 'package:flutter/material.dart';
import 'package:go_router/go_router.dart';

import '../../core/routing/routes.dart';
import '../../core/theme/theme.dart';
import '../../core/theme/tokens.dart';

/// The home banner: a short carousel of the three things the app is for.
///
/// Swiped, not auto-advanced. A banner that moves while someone is reading it
/// takes the decision away from them, and a periodic timer on the first
/// signed-in screen would keep tests and the GPU busy for nothing.
class HomeHeroCarousel extends StatefulWidget {
  const HomeHeroCarousel({super.key});

  @override
  State<HomeHeroCarousel> createState() => _HomeHeroCarouselState();
}

class _HomeHeroCarouselState extends State<HomeHeroCarousel> {
  final _controller = PageController();
  int _page = 0;

  @override
  void dispose() {
    _controller.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final surfaces = AppSurfaces.of(context);
    final slides = <_Slide>[
      _Slide(
        eyebrow: 'TODAY',
        title: 'Set aside a few minutes',
        line: 'Build a session for the time you have.',
        cta: 'Start',
        icon: Icons.graphic_eq_rounded,
        onTap: () => context.go(AppRoutes.confess),
      ),
      _Slide(
        eyebrow: 'SCRIPTURE',
        title: 'Open the Bible',
        line: 'Every confession stands on a verse. Read it in full.',
        cta: 'Read',
        icon: Icons.menu_book_rounded,
        onTap: () => context.push(AppRoutes.bible),
      ),
      _Slide(
        eyebrow: 'EXPLORE',
        title: 'Thirty-nine areas of life',
        line: 'From anxiety to gratitude, find the words you need.',
        cta: 'Browse',
        icon: Icons.explore_rounded,
        onTap: () => context.go(AppRoutes.explore),
      ),
    ];

    return Column(
      children: [
        SizedBox(
          height: 188,
          child: PageView.builder(
            controller: _controller,
            itemCount: slides.length,
            onPageChanged: (i) => setState(() => _page = i),
            itemBuilder: (context, i) => _HeroSlide(slide: slides[i]),
          ),
        ),
        const SizedBox(height: IConfess.space3),
        Row(
          mainAxisAlignment: MainAxisAlignment.center,
          children: [
            for (var i = 0; i < slides.length; i++)
              Semantics(
                button: true,
                selected: i == _page,
                label: 'Slide ${i + 1} of ${slides.length}',
                child: GestureDetector(
                  onTap: () => _controller.animateToPage(
                    i,
                    duration: IConfess.motionDurationDeliberate,
                    curve: Curves.easeOutCubic,
                  ),
                  child: AnimatedContainer(
                    duration: const Duration(milliseconds: 240),
                    margin: const EdgeInsets.symmetric(horizontal: 3),
                    width: i == _page ? 22 : 7,
                    height: 7,
                    decoration: BoxDecoration(
                      color: i == _page ? surfaces.primary : surfaces.border,
                      borderRadius: BorderRadius.circular(IConfess.radiusFull),
                    ),
                  ),
                ),
              ),
          ],
        ),
      ],
    );
  }
}

class _Slide {
  const _Slide({
    required this.eyebrow,
    required this.title,
    required this.line,
    required this.cta,
    required this.icon,
    required this.onTap,
  });

  final String eyebrow;
  final String title;
  final String line;
  final String cta;
  final IconData icon;
  final VoidCallback onTap;
}

class _HeroSlide extends StatelessWidget {
  const _HeroSlide({required this.slide});

  final _Slide slide;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.symmetric(horizontal: 2),
      child: Material(
        color: Colors.transparent,
        child: Ink(
          decoration: BoxDecoration(
            borderRadius: BorderRadius.circular(26),
            gradient: const LinearGradient(
              begin: Alignment.topLeft,
              end: Alignment.bottomRight,
              colors: [IConfess.colorBrand600, IConfess.colorBrand900],
            ),
            boxShadow: [
              BoxShadow(
                color: IConfess.colorBrand900.withValues(alpha: 0.25),
                blurRadius: 24,
                offset: const Offset(0, 10),
              ),
            ],
          ),
          child: InkWell(
            borderRadius: BorderRadius.circular(26),
            onTap: slide.onTap,
            child: Stack(
              children: [
                // The art: a glowing disc carrying the slide's icon, standing in
                // for the product photo in the reference without shipping images.
                Positioned(
                  right: -18,
                  top: 18,
                  child: Container(
                    width: 150,
                    height: 150,
                    decoration: BoxDecoration(
                      shape: BoxShape.circle,
                      gradient: RadialGradient(
                        colors: [
                          IConfess.colorBrand400.withValues(alpha: 0.9),
                          IConfess.colorBrand600.withValues(alpha: 0.2),
                        ],
                      ),
                      border: Border.all(
                        color: IConfess.colorNeutral0.withValues(alpha: 0.12),
                        width: 6,
                      ),
                    ),
                    child: Icon(
                      slide.icon,
                      size: 54,
                      color: IConfess.colorNeutral0.withValues(alpha: 0.92),
                    ),
                  ),
                ),
                Padding(
                  padding: const EdgeInsets.fromLTRB(20, 20, 140, 18),
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(
                        slide.eyebrow,
                        style: IConfess.label.copyWith(
                          color: IConfess.colorBrand200,
                          letterSpacing: 2,
                          fontWeight: FontWeight.w700,
                        ),
                      ),
                      const SizedBox(height: IConfess.space2),
                      Text(
                        slide.title,
                        maxLines: 2,
                        overflow: TextOverflow.ellipsis,
                        style: IConfess.subheading.copyWith(
                          color: IConfess.colorNeutral0,
                          fontSize: 20,
                          height: 1.2,
                        ),
                      ),
                      const SizedBox(height: IConfess.space1),
                      Text(
                        slide.line,
                        maxLines: 2,
                        overflow: TextOverflow.ellipsis,
                        style: IConfess.caption.copyWith(color: IConfess.colorBrand100),
                      ),
                      const Spacer(),
                      Container(
                        padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 8),
                        decoration: BoxDecoration(
                          color: IConfess.colorNeutral0,
                          borderRadius: BorderRadius.circular(IConfess.radiusFull),
                        ),
                        child: Row(
                          mainAxisSize: MainAxisSize.min,
                          children: [
                            const Icon(
                              Icons.play_arrow_rounded,
                              size: 18,
                              color: IConfess.colorBrand800,
                            ),
                            const SizedBox(width: 4),
                            Text(
                              slide.cta,
                              style: IConfess.bodySm.copyWith(
                                color: IConfess.colorBrand800,
                                fontWeight: FontWeight.w700,
                              ),
                            ),
                          ],
                        ),
                      ),
                    ],
                  ),
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }
}

/// A row of round icon shortcuts under the banner. The first is filled so the
/// row reads as a set with a starting point, as in the reference.
class QuickChips extends StatelessWidget {
  const QuickChips({super.key});

  @override
  Widget build(BuildContext context) {
    final chips = <(String, IconData, VoidCallback)>[
      ('Explore', Icons.explore_rounded, () => context.go(AppRoutes.explore)),
      ('Bible', Icons.menu_book_rounded, () => context.push(AppRoutes.bible)),
      ('Saved', Icons.favorite_rounded, () => context.push(AppRoutes.saved)),
      ('History', Icons.history_rounded, () => context.push(AppRoutes.history)),
      ('Offline', Icons.download_rounded, () => context.push(AppRoutes.downloads)),
    ];
    return SizedBox(
      height: 92,
      child: ListView.separated(
        scrollDirection: Axis.horizontal,
        itemCount: chips.length,
        separatorBuilder: (_, _) => const SizedBox(width: IConfess.space2),
        itemBuilder: (context, i) {
          final (label, icon, onTap) = chips[i];
          return _Chip(label: label, icon: icon, onTap: onTap, filled: i == 0);
        },
      ),
    );
  }
}

class _Chip extends StatelessWidget {
  const _Chip({
    required this.label,
    required this.icon,
    required this.onTap,
    required this.filled,
  });

  final String label;
  final IconData icon;
  final VoidCallback onTap;
  final bool filled;

  @override
  Widget build(BuildContext context) {
    final surfaces = AppSurfaces.of(context);
    final fg = filled ? IConfess.colorNeutral0 : surfaces.textPrimary;
    return Semantics(
      button: true,
      label: label,
      excludeSemantics: true,
      child: Material(
        color: Colors.transparent,
        child: Ink(
          width: 72,
          decoration: BoxDecoration(
            borderRadius: BorderRadius.circular(22),
            gradient: filled
                ? const LinearGradient(
                    begin: Alignment.topLeft,
                    end: Alignment.bottomRight,
                    colors: [IConfess.colorBrand700, IConfess.colorBrand900],
                  )
                : null,
            color: filled ? null : surfaces.surfaceRaised,
            border: filled ? null : Border.all(color: surfaces.border),
          ),
          child: InkWell(
            borderRadius: BorderRadius.circular(22),
            onTap: onTap,
            child: Column(
              mainAxisAlignment: MainAxisAlignment.center,
              children: [
                Icon(icon, size: 22, color: filled ? fg : surfaces.primary),
                const SizedBox(height: 6),
                Text(
                  label,
                  style: IConfess.label.copyWith(
                    color: fg,
                    fontWeight: FontWeight.w600,
                  ),
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }
}
