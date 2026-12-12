import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../core/theme/theme.dart';
import '../../core/theme/tokens.dart';
import '../../core/theme/gradients.dart';
import '../../core/widgets/screen.dart';
import '../../core/widgets/states.dart';
import 'downloads_providers.dart';
import '../../core/di/providers.dart';

/// Downloads: offline licences, expiry, renew.
class DownloadsScreen extends ConsumerWidget {
  const DownloadsScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final async = ref.watch(downloadsProvider);
    final expiring = ref.watch(expiringDownloadsProvider);
    final surfaces = AppSurfaces.of(context);

    return AppScaffold(
      title: 'Downloads',
      body: async.when(
        loading: () => const Center(child: CircularProgressIndicator()),
        error: (e, _) => Center(child: Text('Failed: $e')),
        data: (loadable) {
          final lib = loadable.valueOrNull;
          if (lib == null || lib.downloads.isEmpty) {
            return ListView(
              children: [
                _OfflineHero(used: lib?.used ?? 0, limit: lib?.limit ?? 0),
                const EmptyState(
                  icon: Icons.download_outlined,
                  title: 'Nothing saved offline yet',
                  message: 'Tap the download icon on any confession and it will be kept here for flights, commutes and bad-network mornings.',
                ),
              ],
            );
          }
          return Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              _OfflineHero(used: lib.used, limit: lib.limit),
              const SizedBox(height: IConfess.space4),
              if (expiring.isNotEmpty)
                Container(
                  width: double.infinity,
                  padding: const EdgeInsets.all(IConfess.space4),
                  decoration: BoxDecoration(
                    color: IConfess.colorSemanticWarningLight.withValues(alpha: 0.15),
                    borderRadius: BorderRadius.circular(IConfess.radiusMd),
                  ),
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text('${expiring.length} expiring soon',
                          style: IConfess.subheading.copyWith(color: surfaces.textPrimary)),
                      Text('Renew before your next flight',
                          style: IConfess.bodySm.copyWith(color: surfaces.textSecondary)),
                    ],
                  ),
                ),
              const SizedBox(height: IConfess.space3),
              Text('${lib.used} / ${lib.limit} used • ${lib.offlineHoursAllowed}h offline allowed',
                  style: IConfess.caption.copyWith(color: surfaces.textSecondary)),
              const SizedBox(height: IConfess.space3),
              Expanded(
                child: ListView.separated(
                  itemCount: lib.downloads.length,
                  separatorBuilder: (_, _) => const Divider(height: 1),
                  itemBuilder: (context, i) {
                    final d = lib.downloads[i];
                    return ListTile(
                      leading: Icon(d.expired ? Icons.error_outline_rounded : Icons.audiotrack_rounded),
                      title: Text(d.title.isNotEmpty ? d.title : d.confessionId),
                      subtitle: Text(
                        d.expired
                            ? 'Expired'
                            : d.expiresAt != null
                                ? 'Expires ${d.expiresAt!.toLocal().toString().split(' ').first}'
                                : d.status,
                        style: IConfess.caption.copyWith(color: surfaces.textSecondary),
                      ),
                      trailing: PopupMenuButton(
                        itemBuilder: (context) => [
                          const PopupMenuItem(value: 'renew', child: Text('Renew')),
                          const PopupMenuItem(value: 'remove', child: Text('Remove')),
                        ],
                        onSelected: (value) async {
                          if (value == 'renew') {
                            await ref.read(libraryRepositoryProvider).renewDownload(d.id);
                            ref.invalidate(downloadsProvider);
                          } else if (value == 'remove') {
                            await ref.read(libraryRepositoryProvider).removeDownload(d.id);
                            ref.invalidate(downloadsProvider);
                          }
                        },
                      ),
                    );
                  },
                ),
              ),
            ],
          );
        },
      ),
    );
  }
}

/// The offline promise and the slot meter, on the brand gradient.
class _OfflineHero extends StatelessWidget {
  const _OfflineHero({required this.used, required this.limit});
  final int used;
  final int limit;

  @override
  Widget build(BuildContext context) {
    const white = IConfess.colorNeutral0;
    final pct = limit > 0 ? (used / limit).clamp(0.0, 1.0) : 0.0;
    return Container(
      key: const ValueKey('downloads-hero'),
      width: double.infinity,
      padding: const EdgeInsets.all(IConfess.space5),
      decoration: BoxDecoration(
        gradient: AppGradients.brand,
        borderRadius: BorderRadius.circular(IConfess.radiusLg),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              const Icon(Icons.download_rounded, size: 16, color: white),
              const SizedBox(width: 6),
              Text('OFFLINE LISTENING',
                  style: IConfess.caption.copyWith(color: white, fontWeight: FontWeight.w600, letterSpacing: 1.1)),
            ],
          ),
          const SizedBox(height: IConfess.space2),
          Text('Keep the words when the signal drops.',
              style: IConfess.heading.copyWith(color: white, height: 1.2)),
          if (limit > 0) ...[
            const SizedBox(height: IConfess.space4),
            Text('$used of $limit offline slots used',
                style: IConfess.bodySm.copyWith(color: white.withValues(alpha: 0.85))),
            const SizedBox(height: IConfess.space2),
            ClipRRect(
              borderRadius: BorderRadius.circular(IConfess.radiusFull),
              child: LinearProgressIndicator(
                value: pct,
                minHeight: 6,
                color: white,
                backgroundColor: white.withValues(alpha: 0.2),
              ),
            ),
          ],
        ],
      ),
    );
  }
}
