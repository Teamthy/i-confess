import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:iconfess_api/iconfess_api.dart';

import '../../core/error/error_mapper.dart';
import '../../core/routing/routes.dart';
import '../../core/theme/tokens.dart';
import '../../core/theme/gradients.dart';
import '../../core/widgets/category_icon.dart';
import '../../core/widgets/screen.dart';
import '../../core/widgets/states.dart';
import '../../core/widgets/wf.dart';
import 'explore_providers.dart';

/// One category's confessions.
///
/// The list leads with each confession's shortest usable line and its
/// intensity, which is what a listener actually chooses between. The full text
/// stays server-side until the confession experience (PHASE 22) needs it.
class CategoryDetailScreen extends ConsumerWidget {
  const CategoryDetailScreen({required this.categoryId, super.key});

  final String categoryId;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final confessions =
        ref.watch(categoryConfessionsProvider(categoryId));

    final name = categoryName(categoryId);
    return AppScaffold(
      title: name,
      body: confessions.when(
        loading: () => const ListSkeleton(rows: 4),
        error: (error, _) => ErrorState(
          error: const UserFacingError(
            title: 'The confessions did not load',
            message: 'Check your connection and try again.',
            primaryAction: ErrorAction.retry,
            retryable: true,
          ),
          onAction: (_) =>
              ref.invalidate(categoryConfessionsProvider(categoryId)),
        ),
        data: (loadable) {
          final list = loadable.valueOrNull ?? const <Confession>[];
          final hero = _CategoryHero(
            name: name,
            icon: categoryIcon(categoryId),
            photo: categoryPhoto(categoryId),
            count: list.length,
          );
          if (list.isEmpty) {
            return Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                hero,
                const SizedBox(height: IConfess.space6),
                EmptyState(
                  title: 'Nothing here yet',
                  message: 'This category is being written.',
                ),
              ],
            );
          }
          return Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              hero,
              const SizedBox(height: IConfess.space5),
              Text('Confessions', style: IConfess.subheading),
              const SizedBox(height: IConfess.space3),
              for (final confession in list) ...[
                WfRow(
                  title: confession.title.isNotEmpty
                      ? confession.title
                      : confession.lead,
                  subtitle: confession.title.isNotEmpty ? confession.lead : null,
                  photo: categoryPhoto(categoryId),
                  trailing: _IntensityDots(level: confession.intensity),
                  onTap: () =>
                      context.go(AppRoutes.confessionDetail(confession.id)),
                ),
                const SizedBox(height: IConfess.space3),
              ],
            ],
          );
        },
      ),
    );
  }
}

/// "emotional-strength" -> "Emotional Strength". Category ids are slugs.
String categoryName(String id) => id
    .split(RegExp(r'[-_ ]+'))
    .where((w) => w.isNotEmpty)
    .map((w) => w[0].toUpperCase() + w.substring(1))
    .join(' ');

/// The category's photo under a navy scrim, with its icon, name and count.
class _CategoryHero extends StatelessWidget {
  const _CategoryHero({required this.name, required this.icon, required this.photo, required this.count});

  final String name;
  final IconData icon;
  final String? photo;
  final int count;

  @override
  Widget build(BuildContext context) {
    return Semantics(
      header: true,
      label: '$name, $count confession${count == 1 ? '' : 's'}',
      excludeSemantics: true,
      child: ClipRRect(
        borderRadius: BorderRadius.circular(IConfess.radiusLg),
        child: SizedBox(
          height: 200,
          child: Stack(
            fit: StackFit.expand,
            children: [
              if (photo != null)
                Image.asset(photo!, fit: BoxFit.cover, excludeFromSemantics: true)
              else
                const DecoratedBox(decoration: BoxDecoration(gradient: AppGradients.brand)),
              DecoratedBox(
                decoration: BoxDecoration(
                  gradient: LinearGradient(
                    begin: Alignment.bottomLeft,
                    end: Alignment.topRight,
                    colors: [
                      IConfess.colorSecondaryInk.withValues(alpha: 0.92),
                      IConfess.colorBrand800.withValues(alpha: 0.55),
                    ],
                  ),
                ),
              ),
              Padding(
                padding: const EdgeInsets.all(IConfess.space5),
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  mainAxisAlignment: MainAxisAlignment.end,
                  children: [
                    Container(
                      width: 40,
                      height: 40,
                      decoration: BoxDecoration(
                        color: IConfess.colorNeutral0.withValues(alpha: 0.14),
                        borderRadius: BorderRadius.circular(IConfess.radiusSm + 2),
                        border: Border.all(color: IConfess.colorNeutral0.withValues(alpha: 0.24)),
                      ),
                      child: Icon(icon, color: IConfess.colorNeutral0, size: 22),
                    ),
                    const Spacer(),
                    Text('CATEGORY',
                        style: IConfess.label.copyWith(color: IConfess.colorBrand200, letterSpacing: 0.8)),
                    const SizedBox(height: 2),
                    Text(name, style: IConfess.heading.copyWith(color: IConfess.colorNeutral0)),
                    const SizedBox(height: 4),
                    Text('$count confession${count == 1 ? '' : 's'} · sessions of 5 to 15 minutes',
                        style: IConfess.bodySm.copyWith(color: IConfess.colorBrand100)),
                  ],
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }
}

/// Intensity as filled dots, because a number beside a confession reads as a
/// score, and these are not scores.
class _IntensityDots extends StatelessWidget {
  const _IntensityDots({required this.level});
  final int level;

  @override
  Widget build(BuildContext context) {
    final clamped = level.clamp(0, 5);
    return Row(
      mainAxisSize: MainAxisSize.min,
      children: [
        for (var i = 0; i < 5; i++)
          Padding(
            padding: const EdgeInsets.only(left: 2),
            child: Container(
              width: 6,
              height: 6,
              decoration: BoxDecoration(
                shape: BoxShape.circle,
                color: i < clamped
                    ? IConfess.colorBrand500
                    : IConfess.colorBrand500.withValues(alpha: 0.2),
              ),
            ),
          ),
      ],
    );
  }
}
