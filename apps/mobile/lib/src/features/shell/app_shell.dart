import 'package:flutter/material.dart';
import 'package:go_router/go_router.dart';

import '../../core/routing/routes.dart';
import '../../core/theme/theme.dart';
import '../../core/theme/tokens.dart';

/// The five-destination shell.
///
/// A flat tab bar, as in the reference wireframes: five equal targets, each an
/// icon over its label, on the page surface with a hairline above. The centre
/// tab opens the confession builder. The bar sits inside the safe area, so a
/// home indicator or rounded screen corner never cuts into it.
class AppShell extends StatelessWidget {
  const AppShell({required this.navigationShell, super.key});

  final StatefulNavigationShell navigationShell;

  static const double barHeight = 60;

  @override
  Widget build(BuildContext context) {
    final surfaces = AppSurfaces.of(context);
    return Scaffold(
      body: navigationShell,
      bottomNavigationBar: DecoratedBox(
        decoration: BoxDecoration(
          color: surfaces.surfaceRaised,
          border: Border(top: BorderSide(color: surfaces.border)),
        ),
        child: SafeArea(
          top: false,
          child: SizedBox(
            // Keyed so tests can scope "the tab targets" to the bar now that
            // real screens (home) contribute their own InkWells to the tree.
            key: const ValueKey('app-shell-bar'),
            height: barHeight,
            child: Row(
              children: [
                _Tab(
                  icon: Icons.home_outlined,
                  activeIcon: Icons.home_rounded,
                  label: 'Home',
                  selected: navigationShell.currentIndex == 0,
                  onTap: () => _go(0),
                ),
                _Tab(
                  icon: Icons.explore_outlined,
                  activeIcon: Icons.explore_rounded,
                  label: 'Explore',
                  selected: navigationShell.currentIndex == 1,
                  onTap: () => _go(1),
                ),
                // It navigates rather than switching a branch: the session
                // builder is a flow, not a destination the listener lives in.
                _Tab(
                  icon: Icons.add_circle_outline_rounded,
                  activeIcon: Icons.add_circle_rounded,
                  label: 'Confess',
                  semanticLabel: 'Create a confession session',
                  selected: navigationShell.currentIndex == 2,
                  onTap: () => context.goNamed(AppRouteNames.confess),
                ),
                _Tab(
                  icon: Icons.insights_outlined,
                  activeIcon: Icons.insights_rounded,
                  label: 'Activity',
                  selected: navigationShell.currentIndex == 3,
                  onTap: () => _go(3),
                ),
                _Tab(
                  icon: Icons.person_outline,
                  activeIcon: Icons.person_rounded,
                  label: 'Me',
                  selected: navigationShell.currentIndex == 4,
                  onTap: () => _go(4),
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }

  void _go(int index) => navigationShell.goBranch(
        index,
        initialLocation: index == navigationShell.currentIndex,
      );
}

class _Tab extends StatelessWidget {
  const _Tab({
    required this.icon,
    required this.activeIcon,
    required this.label,
    required this.selected,
    required this.onTap,
    this.semanticLabel,
  });

  final IconData icon;
  final IconData activeIcon;
  final String label;
  final String? semanticLabel;
  final bool selected;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final surfaces = AppSurfaces.of(context);
    final color = selected ? surfaces.primary : surfaces.textSecondary;

    return Expanded(
      child: Semantics(
        button: true,
        selected: selected,
        label: semanticLabel ?? label,
        excludeSemantics: true,
        child: InkWell(
          onTap: onTap,
          // 44pt is the practical minimum for a thumb; the bar is 60 tall.
          child: SizedBox(
            height: AppShell.barHeight,
            child: Column(
              mainAxisAlignment: MainAxisAlignment.center,
              children: [
                Icon(selected ? activeIcon : icon, size: 23, color: color),
                const SizedBox(height: 3),
                Text(
                  label,
                  style: IConfess.label.copyWith(
                    color: color,
                    fontWeight: selected ? FontWeight.w700 : FontWeight.w500,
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
