import 'package:flutter/material.dart';
import 'package:go_router/go_router.dart';

import '../../core/routing/routes.dart';
import '../../core/theme/tokens.dart';

/// The five-destination shell.
///
/// A dark, rounded dock lifted off the screen edge, with the confession builder
/// as a raised circle in the middle. Icons only, because five labels at this
/// size crowd the bar; every target still carries its name for screen readers.
/// The dock sits inside the safe area, so a home indicator or a rounded screen
/// corner never cuts into it.
class AppShell extends StatelessWidget {
  const AppShell({required this.navigationShell, super.key});

  final StatefulNavigationShell navigationShell;

  /// Bar height, and how far the centre button rises above it.
  static const double barHeight = 66;
  static const double rise = 24;

  @override
  Widget build(BuildContext context) {
    final background = Theme.of(context).scaffoldBackgroundColor;
    return Scaffold(
      body: navigationShell,
      bottomNavigationBar: SafeArea(
        top: false,
        minimum: const EdgeInsets.fromLTRB(
          IConfess.space4,
          0,
          IConfess.space4,
          IConfess.space3,
        ),
        child: SizedBox(
          // Keyed so tests can scope "the tab targets" to the bar now that real
          // screens (home) contribute their own InkWells to the tree.
          key: const ValueKey('app-shell-bar'),
          height: barHeight + rise,
          child: Stack(
            clipBehavior: Clip.none,
            children: [
              Positioned(
                left: 0,
                right: 0,
                bottom: 0,
                height: barHeight,
                child: DecoratedBox(
                  decoration: BoxDecoration(
                    gradient: const LinearGradient(
                      begin: Alignment.topLeft,
                      end: Alignment.bottomRight,
                      colors: [IConfess.colorBrand800, IConfess.colorBrand900],
                    ),
                    borderRadius: BorderRadius.circular(28),
                    border: Border.all(
                      color: IConfess.colorNeutral0.withValues(alpha: 0.06),
                    ),
                    boxShadow: [
                      BoxShadow(
                        color: IConfess.colorBrand900.withValues(alpha: 0.28),
                        blurRadius: 28,
                        offset: const Offset(0, 12),
                      ),
                    ],
                  ),
                ),
              ),
              Positioned.fill(
                child: Row(
                  crossAxisAlignment: CrossAxisAlignment.end,
                  children: [
                    _Tab(
                      index: 0,
                      icon: Icons.home_outlined,
                      activeIcon: Icons.home_rounded,
                      label: 'Home',
                      shell: navigationShell,
                    ),
                    _Tab(
                      index: 1,
                      icon: Icons.explore_outlined,
                      activeIcon: Icons.explore_rounded,
                      label: 'Explore',
                      shell: navigationShell,
                    ),
                    _ConfessAction(ring: background),
                    _Tab(
                      index: 3,
                      icon: Icons.insights_outlined,
                      activeIcon: Icons.insights_rounded,
                      label: 'Activity',
                      shell: navigationShell,
                    ),
                    _Tab(
                      index: 4,
                      icon: Icons.person_outline,
                      activeIcon: Icons.person_rounded,
                      label: 'Me',
                      shell: navigationShell,
                    ),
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

class _Tab extends StatelessWidget {
  const _Tab({
    required this.index,
    required this.icon,
    required this.activeIcon,
    required this.label,
    required this.shell,
  });

  final int index;
  final IconData icon;
  final IconData activeIcon;
  final String label;
  final StatefulNavigationShell shell;

  @override
  Widget build(BuildContext context) {
    final selected = shell.currentIndex == index;

    return Expanded(
      child: Semantics(
        button: true,
        selected: selected,
        label: label,
        excludeSemantics: true,
        child: Tooltip(
          message: label,
          excludeFromSemantics: true,
          child: InkWell(
            customBorder: const CircleBorder(),
            onTap: () => shell.goBranch(
              index,
              initialLocation: index == shell.currentIndex,
            ),
            child: SizedBox(
              height: AppShell.barHeight,
              child: Column(
                mainAxisAlignment: MainAxisAlignment.center,
                children: [
                  AnimatedContainer(
                    duration: const Duration(milliseconds: 240),
                    curve: Curves.easeOutCubic,
                    width: 44,
                    height: 36,
                    decoration: BoxDecoration(
                      color: selected
                          ? IConfess.colorNeutral0.withValues(alpha: 0.12)
                          : Colors.transparent,
                      borderRadius: BorderRadius.circular(IConfess.radiusFull),
                    ),
                    child: Icon(
                      selected ? activeIcon : icon,
                      size: 23,
                      color: selected
                          ? IConfess.colorNeutral0
                          : IConfess.colorBrand200,
                    ),
                  ),
                  const SizedBox(height: 4),
                  // The active marker: a small dot, as in the reference.
                  AnimatedOpacity(
                    duration: const Duration(milliseconds: 240),
                    opacity: selected ? 1 : 0,
                    child: Container(
                      width: 5,
                      height: 5,
                      decoration: const BoxDecoration(
                        color: IConfess.colorNeutral0,
                        shape: BoxShape.circle,
                      ),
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

/// The centre action: a raised gradient circle, ringed in the page colour so it
/// reads as cut into the dock.
///
/// It navigates rather than switching a branch: the session builder is a flow,
/// not a destination the listener lives in.
class _ConfessAction extends StatelessWidget {
  const _ConfessAction({required this.ring});

  final Color ring;

  @override
  Widget build(BuildContext context) {
    return Expanded(
      child: Semantics(
        button: true,
        label: 'Create a confession session',
        excludeSemantics: true,
        child: Padding(
          padding: const EdgeInsets.only(bottom: 18),
          child: Center(
            heightFactor: 1,
            child: Container(
              width: 64,
              height: 64,
              decoration: BoxDecoration(
                shape: BoxShape.circle,
                color: ring,
              ),
              padding: const EdgeInsets.all(5),
              child: DecoratedBox(
                decoration: BoxDecoration(
                  gradient: const LinearGradient(
                    begin: Alignment.topLeft,
                    end: Alignment.bottomRight,
                    colors: [IConfess.colorBrand400, IConfess.colorBrand700],
                  ),
                  shape: BoxShape.circle,
                  boxShadow: [
                    BoxShadow(
                      color: IConfess.colorBrand500.withValues(alpha: 0.45),
                      blurRadius: 16,
                      offset: const Offset(0, 6),
                    ),
                  ],
                ),
                child: Material(
                  color: Colors.transparent,
                  shape: const CircleBorder(),
                  clipBehavior: Clip.antiAlias,
                  child: InkWell(
                    onTap: () => context.goNamed(AppRouteNames.confess),
                    child: const Center(
                      child: Icon(
                        Icons.add_rounded,
                        color: IConfess.colorNeutral0,
                        size: 28,
                      ),
                    ),
                  ),
                ),
              ),
            ),
          ),
        ),
      ),
    );
  }
}
