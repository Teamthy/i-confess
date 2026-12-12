import 'package:flutter/material.dart';
import 'package:go_router/go_router.dart';

import '../../core/routing/routes.dart';
import '../../core/theme/gradients.dart';
import '../../core/theme/theme.dart';
import '../../core/theme/tokens.dart';
import '../../core/widgets/wf.dart';

/// The top row of the home wireframe: menu, a two-line greeting, and a bell.
class HomeTopBar extends StatelessWidget {
  const HomeTopBar({required this.greeting, super.key});

  final String greeting;

  @override
  Widget build(BuildContext context) {
    final surfaces = AppSurfaces.of(context);
    return Row(
      children: [
        IconButton(
          onPressed: () => _showMenu(context),
          icon: const Icon(Icons.menu_rounded),
          tooltip: 'Menu',
        ),
        const SizedBox(width: IConfess.space1),
        Expanded(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(
                greeting,
                style: IConfess.bodySm.copyWith(
                  color: surfaces.textPrimary,
                  fontWeight: FontWeight.w700,
                  fontSize: 15,
                ),
              ),
              Text(
                'Take a moment. Speak it aloud.',
                style: IConfess.caption.copyWith(color: surfaces.textSecondary),
              ),
            ],
          ),
        ),
        IconButton(
          onPressed: () => context.push(AppRoutes.settings),
          icon: const Icon(Icons.notifications_none_rounded),
          tooltip: 'Notifications and settings',
        ),
      ],
    );
  }

  void _showMenu(BuildContext context) {
    final items = <(String, IconData, String)>[
      ('Bible', Icons.menu_book_outlined, AppRoutes.bible),
      ('Saved', Icons.bookmark_border_rounded, AppRoutes.saved),
      ('History', Icons.history_rounded, AppRoutes.history),
      ('Downloads', Icons.download_outlined, AppRoutes.downloads),
      ('Settings', Icons.settings_outlined, AppRoutes.settings),
    ];
    showModalBottomSheet<void>(
      context: context,
      showDragHandle: true,
      builder: (sheet) => SafeArea(
        child: Padding(
          padding: const EdgeInsets.fromLTRB(
            IConfess.space5,
            0,
            IConfess.space5,
            IConfess.space4,
          ),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              for (final (label, icon, route) in items)
                WfLine(
                  icon: icon,
                  label: label,
                  onTap: () {
                    Navigator.of(sheet).pop();
                    context.push(route);
                  },
                ),
            ],
          ),
        ),
      ),
    );
  }
}

/// Search field with a square filter button beside it.
class HomeSearchRow extends StatelessWidget {
  const HomeSearchRow({super.key});

  @override
  Widget build(BuildContext context) {
    final surfaces = AppSurfaces.of(context);
    return Row(
      children: [
        Expanded(
          child: Semantics(
            button: true,
            label: 'Search',
            excludeSemantics: true,
            child: InkWell(
              borderRadius: BorderRadius.circular(10),
              onTap: () => context.push(AppRoutes.search),
              child: Container(
                height: 46,
                padding: const EdgeInsets.symmetric(horizontal: 14),
                decoration: BoxDecoration(
                  border: Border.all(color: surfaces.border),
                  borderRadius: BorderRadius.circular(10),
                ),
                child: Row(
                  children: [
                    Icon(Icons.search_rounded,
                        size: 20, color: surfaces.textSecondary),
                    const SizedBox(width: 10),
                    Text(
                      'Search here…',
                      style: IConfess.bodySm
                          .copyWith(color: surfaces.textSecondary),
                    ),
                  ],
                ),
              ),
            ),
          ),
        ),
        const SizedBox(width: 10),
        Semantics(
          button: true,
          label: 'Browse by category',
          excludeSemantics: true,
          child: Material(
            color: IConfess.colorBrand800,
            borderRadius: BorderRadius.circular(10),
            child: InkWell(
              borderRadius: BorderRadius.circular(10),
              onTap: () => context.go(AppRoutes.explore),
              child: const SizedBox(
                width: 46,
                height: 46,
                child: Icon(Icons.tune_rounded,
                    color: IConfess.colorNeutral0, size: 20),
              ),
            ),
          ),
        ),
      ],
    );
  }
}

/// The banner card: a title, two lines, a small button, and a square photo.
class HomeBanner extends StatelessWidget {
  const HomeBanner({super.key});

  @override
  Widget build(BuildContext context) {
    return Material(
      color: IConfess.colorBrand900,
      borderRadius: BorderRadius.circular(wfRadius),
      clipBehavior: Clip.antiAlias,
      child: Ink(
        decoration: const BoxDecoration(gradient: AppGradients.brand),
        child: InkWell(
          onTap: () => context.go(AppRoutes.confess),
          child: Padding(
            padding: const EdgeInsets.all(18),
            child: Row(
              children: [
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(
                        'Set aside a few minutes',
                        style: IConfess.subheading
                            .copyWith(color: IConfess.colorNeutral0),
                      ),
                      const SizedBox(height: 6),
                      Text(
                        'Build a session for the time you have.',
                        style: IConfess.caption.copyWith(
                          color: IConfess.colorBrand100,
                          fontSize: 13,
                        ),
                      ),
                      const SizedBox(height: 14),
                      Container(
                        padding: const EdgeInsets.symmetric(
                            horizontal: 14, vertical: 8),
                        decoration: BoxDecoration(
                          color: IConfess.colorNeutral0,
                          borderRadius: BorderRadius.circular(8),
                        ),
                        child: Text(
                          'Start now',
                          style: IConfess.caption.copyWith(
                            color: IConfess.colorBrand800,
                            fontWeight: FontWeight.w700,
                          ),
                        ),
                      ),
                    ],
                  ),
                ),
                const SizedBox(width: 14),
                ClipRRect(
                  borderRadius: BorderRadius.circular(10),
                  child: const SizedBox(
                    width: 104,
                    height: 104,
                    child: WfPhoto(asset: 'assets/images/peace.jpg'),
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
