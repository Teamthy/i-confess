import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';

import '../../core/routing/routes.dart';
import '../../core/theme/tokens.dart';
import 'widgets/auth_form.dart';

/// The first screen a new listener sees.
///
/// Three ways forward, because there are three kinds of person arriving here and
/// they are not interchangeable:
///
///  - someone who has never used the product, who needs the tour;
///  - someone who already has an account, for whom the tour is an obstacle;
///  - someone who wants to look before committing anything, who must be able to.
///
/// The third is a deliberate product decision recorded in [AppRoutes.requiresAuth]:
/// Home and Explore are open. Requiring an account to see what the product is
/// loses the curious, and a listener who cannot hear the catalogue cannot be
/// told what it sounds like.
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
                borderRadius: const BorderRadius.vertical(top: Radius.circular(28)),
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
                      // Browsing is a real path, so it is a real button — but it
                      // is the third one, because an account is what makes a
                      // session possible and the app should say what it wants.
                      Center(
                        child: TextButton(
                          onPressed: () => context.go(AppRoutes.home),
                          child: const Text('Just look around for now'),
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
