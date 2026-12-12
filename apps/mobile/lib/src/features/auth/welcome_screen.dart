import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';

import '../../core/routing/routes.dart';
import '../../core/theme/tokens.dart';
import 'widgets/auth_form.dart';

/// The first screen a new listener sees.
///
/// Two ways forward: create an account (with the tour) or sign in. There is
/// no browse-without-an-account path any more: every member screen needs a
/// session (owner decision, Dec 2026; see [AppRoutes.openWithoutSession]).
class WelcomeScreen extends ConsumerWidget {
  const WelcomeScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final theme = Theme.of(context);

    return Scaffold(
      backgroundColor: IConfess.colorBrand900,
      body: BrandBackdrop(
        photo: 'assets/images/listening.jpg',
        child: Column(
          children: [
            Expanded(
              child: SafeArea(
                bottom: false,
                child: SingleChildScrollView(
                  padding: const EdgeInsets.fromLTRB(
                    IConfess.space5,
                    IConfess.space6,
                    IConfess.space5,
                    IConfess.space6,
                  ),
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      const BrandMark(large: true, onDark: true),
                      const SizedBox(height: IConfess.space8),
                      Text(
                        'Speak it. Believe it.',
                        style: IConfess.heading.copyWith(
                          color: IConfess.colorNeutral0,
                          fontSize: 28,
                        ),
                      ),
                      const SizedBox(height: IConfess.space3),
                      Text(
                        'Confessions, Scripture meditation and prayer — spoken aloud, '
                        'in the voice you choose, for as long as you have.',
                        style: IConfess.body.copyWith(
                          color: IConfess.colorBrand100,
                          height: 1.6,
                        ),
                      ),
                      const SizedBox(height: IConfess.space7),
                      const _WelcomePoint(
                        icon: Icons.auto_stories_rounded,
                        text: 'Thirty-nine categories, from anxiety to gratitude.',
                      ),
                      const _WelcomePoint(
                        icon: Icons.schedule_rounded,
                        text: 'Sessions planned for the time you actually have.',
                      ),
                      const _WelcomePoint(
                        icon: Icons.record_voice_over_rounded,
                        text: 'Spoken, not scrolled — listen while you do anything else.',
                      ),
                    ],
                  ),
                ),
              ),
            ),
            // The actions sit on a light sheet, so the choice reads as the
            // thing to do next rather than more of the poster.
            DecoratedBox(
              decoration: BoxDecoration(
                color: theme.scaffoldBackgroundColor,
              ),
              child: SafeArea(
                top: false,
                minimum: const EdgeInsets.only(bottom: IConfess.space4),
                child: Padding(
                  padding: const EdgeInsets.fromLTRB(
                    IConfess.space5,
                    IConfess.space6,
                    IConfess.space5,
                    0,
                  ),
                  child: Column(
                    mainAxisSize: MainAxisSize.min,
                    children: [
                      PrimaryActionButton(
                        label: 'Create your account',
                        onPressed: () => context.go(AppRoutes.onboarding),
                      ),
                      const SizedBox(height: IConfess.space2),
                      SizedBox(
                        width: double.infinity,
                        child: OutlinedButton(
                          onPressed: () => context.go(AppRoutes.signIn),
                          child: const Text('I already have an account'),
                        ),
                      ),
                    ],
                  ),
                ),
              ),
            ),
          ],
        ),
      ),
    );
  }
}

class _WelcomePoint extends StatelessWidget {
  const _WelcomePoint({required this.icon, required this.text});

  final IconData icon;
  final String text;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.only(bottom: IConfess.space3),
      child: Row(
        children: [
          Container(
            width: 40,
            height: 40,
            decoration: BoxDecoration(
              color: IConfess.colorNeutral0.withValues(alpha: 0.08),
              borderRadius: BorderRadius.circular(IConfess.radiusMd),
              border: Border.all(
                color: IConfess.colorNeutral0.withValues(alpha: 0.14),
              ),
            ),
            child: Icon(icon, size: 20, color: IConfess.colorNeutral0),
          ),
          const SizedBox(width: IConfess.space3),
          Expanded(
            child: Text(
              text,
              style: IConfess.bodySm.copyWith(
                color: IConfess.colorNeutral0,
                height: 1.5,
              ),
            ),
          ),
        ],
      ),
    );
  }
}
