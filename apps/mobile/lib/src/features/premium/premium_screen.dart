import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:iconfess_api/iconfess_api.dart';

import '../../core/theme/gradients.dart';
import '../../core/theme/theme.dart';
import '../../core/theme/tokens.dart';
import '../../core/widgets/screen.dart';
import '../../core/widgets/toast.dart';
import 'premium_providers.dart';
import 'purchase_controller.dart';

/// Premium paywall: plans with regional pricing (NGN/USD/GBP/EUR/PHP), trial journey, entitlements.
///
/// Prices come from server, never hard-coded. Verification is server-side.
class PremiumScreen extends ConsumerWidget {
  const PremiumScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final plansAsync = ref.watch(plansProvider);
    final subAsync = ref.watch(subscriptionProvider);
    final entAsync = ref.watch(entitlementsProvider);
    final trialAsync = ref.watch(trialProvider);
    final engagementAsync = ref.watch(trialEngagementProvider);
    final surfaces = AppSurfaces.of(context);

    // Purchase outcomes arrive on their own stream, minutes after the tap when
    // a bank confirmation is involved, so they are surfaced as they happen
    // rather than returned from the button press.
    ref.listen<PurchaseState>(premiumPurchaseControllerProvider, (_, next) {
      final message = next.error ?? next.message;
      if (message == null) return;
      ScaffoldMessenger.of(context).toast(message, tone: ToastTone.info);
      ref.read(premiumPurchaseControllerProvider.notifier).clear();
    });

    return AppScaffold(
      title: 'Premium',
      body: SingleChildScrollView(
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            // Current plan
            subAsync.when(
              loading: () => const LinearProgressIndicator(),
              error: (_, _) => const SizedBox.shrink(),
              data: (loadable) {
                final sub = loadable.valueOrNull;
                if (sub == null) return const SizedBox.shrink();
                return Container(
                  width: double.infinity,
                  padding: const EdgeInsets.all(IConfess.space4),
                  decoration: BoxDecoration(
                    color: sub.isPremium ? IConfess.colorAccentGold.withValues(alpha: 0.15) : surfaces.surfaceRaised,
                    borderRadius: BorderRadius.circular(IConfess.radiusLg),
                  ),
                  child: Row(
                    children: [
                      Icon(sub.isPremium ? Icons.workspace_premium_rounded : Icons.person_rounded,
                          color: sub.isPremium ? IConfess.colorAccentGold : surfaces.textSecondary),
                      const SizedBox(width: IConfess.space3),
                      Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Text('Current plan: ${sub.plan}',
                              style: IConfess.subheading.copyWith(color: surfaces.textPrimary)),
                          Text('${sub.maxSessionSeconds ~/ 60} min max • ${sub.status}',
                              style: IConfess.caption.copyWith(color: surfaces.textSecondary)),
                        ],
                      ),
                    ],
                  ),
                );
              },
            ),
            const SizedBox(height: IConfess.space5),
            Container(
              width: double.infinity,
              padding: const EdgeInsets.all(IConfess.space5),
              decoration: BoxDecoration(
                gradient: AppGradients.brand,
                borderRadius: BorderRadius.circular(IConfess.radiusMd),
              ),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  const Icon(Icons.workspace_premium_rounded,
                      color: IConfess.colorAccentGold, size: 28),
                  const SizedBox(height: IConfess.space3),
                  Text('Unlock the full practice',
                      style: IConfess.heading.copyWith(color: IConfess.colorNeutral0)),
                  const SizedBox(height: IConfess.space2),
                  Text('Longer sessions, premium voices, offline listening, and your own confessions.',
                      style: IConfess.bodySm.copyWith(color: IConfess.colorBrand100, height: 1.55)),
                  const SizedBox(height: IConfess.space4),
                  // Entitlements
                  entAsync.when(
                    loading: () => const SizedBox.shrink(),
                    error: (_, _) => const SizedBox.shrink(),
                    data: (loadable) {
                      final ent = loadable.valueOrNull;
                      if (ent == null) return const SizedBox.shrink();
                      return Wrap(
                        spacing: IConfess.space2,
                        runSpacing: IConfess.space2,
                        children: [
                          _EntChip(label: 'Premium voices', enabled: ent.premiumVoices),
                          _EntChip(label: 'Premium content', enabled: ent.premiumContent),
                          _EntChip(label: 'Offline', enabled: ent.offlineDownloads),
                          _EntChip(label: 'Personal', enabled: ent.personalConfessions),
                        ],
                      );
                    },
                  ),
                ],
              ),
            ),
            const SizedBox(height: IConfess.space5),
            // Plans
            plansAsync.when(
              loading: () => const Center(child: CircularProgressIndicator()),
              error: (e, _) => Text('Could not load plans: $e'),
              data: (loadable) {
                final plans = loadable.valueOrNull ?? [];
                if (plans.isEmpty) return Text('Plans are on the way.');
                return Column(
                  children: [
                    for (final plan in plans)
                      Padding(
                        padding: const EdgeInsets.only(bottom: IConfess.space3),
                        child: _PlanCard(plan: plan),
                      ),
                    // Required by App Store review for a non-consumable, and
                    // the only way back for someone who reinstalled: without
                    // it a paying subscriber sees a paywall and no route to
                    // the subscription they already own.
                    Align(
                      alignment: Alignment.centerRight,
                      child: TextButton(
                        onPressed: ref.watch(premiumPurchaseControllerProvider).busy ? null
                            : () => ref.read(premiumPurchaseControllerProvider.notifier).restore(),
                        child: const Text('Restore purchases'),
                      ),
                    ),
                  ],
                );
              },
            ),
            const SizedBox(height: IConfess.space5),
            // Trial journey
            trialAsync.when(
              loading: () => const SizedBox.shrink(),
              error: (_, _) => const SizedBox.shrink(),
              data: (loadable) {
                final days = loadable.valueOrNull ?? [];
                if (days.isEmpty) return const SizedBox.shrink();
                // Completed days come from real session completions, so a tick
                // here means the listener listened - not that a clock moved.
                // AsyncValue exposes asData in Riverpod 3, and Loadable is
                // what carries the value - the same two-step the activity
                // providers use.
                final completed = engagementAsync.asData?.value.valueOrNull
                        ?.completedDays ??
                    const <int>[];
                return Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Row(
                      children: [
                        Expanded(
                          child: Text('Your first week',
                              style: IConfess.subheading
                                  .copyWith(color: surfaces.textPrimary)),
                        ),
                        if (completed.isNotEmpty)
                          Text('${completed.length}/7 done',
                              style: IConfess.caption
                                  .copyWith(color: surfaces.textSecondary)),
                      ],
                    ),
                    const SizedBox(height: IConfess.space3),
                    for (final day in days.take(7))
                      ListTile(
                        leading: CircleAvatar(
                          backgroundColor: completed.contains(day.day)
                              ? IConfess.colorBrand50
                              : null,
                          child: completed.contains(day.day)
                              ? const Icon(Icons.check_rounded, size: 18)
                              : Text('${day.day}'),
                        ),
                        title: Text(day.title),
                        // The call to action is the day's actual ask. It was
                        // declared on the client and never sent, so every row
                        // rendered without one.
                        subtitle: Text(
                            day.cta.isEmpty ? day.description : '${day.description}\n${day.cta}'),
                        isThreeLine: day.cta.isNotEmpty,
                      ),
                  ],
                );
              },
            ),
          ],
        ),
      ),
    );
  }
}

class _EntChip extends StatelessWidget {
  const _EntChip({required this.label, required this.enabled});
  final String label;
  final bool enabled;

  @override
  Widget build(BuildContext context) {
    // Sits on the brand gradient: a quiet translucent pill, white text.
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 6),
      decoration: BoxDecoration(
        color: IConfess.colorNeutral0.withValues(alpha: enabled ? 0.16 : 0.06),
        borderRadius: BorderRadius.circular(IConfess.radiusSm),
        border: Border.all(color: IConfess.colorNeutral0.withValues(alpha: 0.18)),
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          Icon(enabled ? Icons.check_rounded : Icons.lock_outline_rounded,
              size: 14, color: IConfess.colorNeutral0),
          const SizedBox(width: 6),
          Text(label,
              style: IConfess.caption.copyWith(
                  color: IConfess.colorNeutral0, fontWeight: FontWeight.w600)),
        ],
      ),
    );
  }
}

class _PlanCard extends ConsumerWidget {
  const _PlanCard({required this.plan});
  final Plan plan;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final surfaces = AppSurfaces.of(context);
    final purchase = ref.watch(premiumPurchaseControllerProvider);
    final gateway = ref.watch(purchaseGatewayProvider);
    final id = storeProductIdFor(plan.id, apple: gateway.provider == 'apple');
    final products = ref.watch(storeProductsProvider);
    final product = products.asData?.value[id];
    // The annual plan carries the gradient; the others stay plain cards.
    final featured = plan.interval.toLowerCase().startsWith('year');
    final ink = featured ? IConfess.colorNeutral0 : surfaces.textPrimary;
    final muted = featured ? IConfess.colorBrand100 : surfaces.textSecondary;
    return Container(
      width: double.infinity,
      padding: const EdgeInsets.all(IConfess.space5),
      decoration: BoxDecoration(
        color: featured ? null : surfaces.surfaceRaised,
        gradient: featured ? AppGradients.premium : null,
        borderRadius: BorderRadius.circular(IConfess.radiusMd),
        border: featured ? null : Border.all(color: surfaces.border),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              Expanded(
                child: Text(plan.name.isNotEmpty ? plan.name : plan.id,
                    style: IConfess.subheading.copyWith(color: ink)),
              ),
              Container(
                padding: const EdgeInsets.symmetric(horizontal: IConfess.space2, vertical: IConfess.space1),
                decoration: BoxDecoration(
                  color: IConfess.colorAccentGold,
                  borderRadius: BorderRadius.circular(IConfess.radiusSm),
                ),
                child: Text(plan.interval.toUpperCase(),
                    style: IConfess.label.copyWith(color: IConfess.colorNeutral950)),
              ),
            ],
          ),
          const SizedBox(height: IConfess.space2),
          Text(plan.description, style: IConfess.bodySm.copyWith(color: muted)),
          const SizedBox(height: IConfess.space3),
          Text(product?.price ?? (products.isLoading
              ? 'Loading store price…' : 'Unavailable in this store'),
              style: product == null
                  ? IConfess.bodySm.copyWith(color: muted)
                  : IConfess.metric.copyWith(color: ink, fontSize: 24)),
          const SizedBox(height: IConfess.space3),
          if (plan.features.isNotEmpty)
            Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                for (final f in plan.features)
                  Padding(
                    padding: const EdgeInsets.only(bottom: IConfess.space1),
                    child: Row(
                      children: [
                        Icon(Icons.check_rounded, size: 16, color: featured ? IConfess.colorBrand100 : Theme.of(context).colorScheme.primary),
                        const SizedBox(width: IConfess.space2),
                        Expanded(child: Text(f, style: IConfess.bodySm.copyWith(color: ink))),
                      ],
                    ),
                  ),
              ],
            ),
          const SizedBox(height: IConfess.space4),
          FilledButton(
            style: featured
                ? FilledButton.styleFrom(
                    backgroundColor: IConfess.colorNeutral0,
                    foregroundColor: IConfess.colorBrand800,
                  )
                : null,
            // Disabled while the store is deciding: two taps on a slow
            // connection is how a user ends up buying twice.
            onPressed: purchase.busy || product == null
                ? null
                : () => ref.read(premiumPurchaseControllerProvider.notifier).purchase(plan.id),
            child: purchase.busy
                ? const SizedBox(
                    height: 18,
                    width: 18,
                    child: CircularProgressIndicator(strokeWidth: 2),
                  )
                : const Text('Subscribe'),
          ),
          const SizedBox(height: IConfess.space2),
          Text(
            'Payment is taken by the App Store or Google Play. Premium is activated '
            'by our server once the store confirms the purchase.',
            style: IConfess.caption.copyWith(color: muted),
          ),
        ],
      ),
    );
  }
}
