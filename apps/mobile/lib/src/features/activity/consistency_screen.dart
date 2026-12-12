import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:iconfess_api/iconfess_api.dart';

import '../../core/di/providers.dart';
import '../../core/routing/routes.dart';
import '../../core/theme/theme.dart';
import '../../core/theme/tokens.dart';
import '../../core/widgets/screen.dart';

/// The listener's consistency: streak, rank ladder and leaderboards.
///
/// Every number comes from GET /v1/me/consistency. The server credits a day
/// from verified listening only, so the phone, the web and the leaderboard
/// always agree, and nothing here can be edited into a longer streak.
final consistencyProvider = FutureProvider.autoDispose<ConsistencyOverview>((ref) {
  return ref.watch(consistencyRepositoryProvider).mine();
});

/// metric, or `cat:<slug>` for a category board.
final leaderboardProvider = FutureProvider.autoDispose.family<Leaderboard, String>((ref, key) {
  final repo = ref.watch(consistencyRepositoryProvider);
  return key.startsWith('cat:')
      ? repo.leaderboard(category: key.substring(4))
      : repo.leaderboard(metric: key);
});

Color _tierColor(ConsistencyTier? t) {
  final hex = t?.color ?? '';
  if (hex.length == 7 && hex.startsWith('#')) {
    final v = int.tryParse(hex.substring(1), radix: 16);
    if (v != null) return Color(0xFF000000 | v);
  }
  return IConfess.colorBrand500;
}

String _minutes(int s) => s >= 60 ? '${s ~/ 60} min' : '$s s';

class ConsistencyScreen extends ConsumerWidget {
  const ConsistencyScreen({this.initialTab = 0, super.key});

  /// 0 practice, 1 ladder, 2 leaderboard.
  final int initialTab;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final async = ref.watch(consistencyProvider);
    return AppScaffold(
      title: 'Consistency',
      scrollable: false,
      body: async.when(
        loading: () => const Center(child: CircularProgressIndicator()),
        error: (e, _) => Center(
          child: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              const Text('Could not load your consistency.'),
              const SizedBox(height: IConfess.space3),
              OutlinedButton(onPressed: () => ref.invalidate(consistencyProvider), child: const Text('Try again')),
            ],
          ),
        ),
        data: (me) => DefaultTabController(
          length: 3,
          initialIndex: initialTab.clamp(0, 2),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              const TabBar(tabs: [Tab(text: 'Practice'), Tab(text: 'Ladder'), Tab(text: 'Leaderboard')]),
              const SizedBox(height: IConfess.space3),
              Expanded(
                child: TabBarView(
                  children: [
                    _PracticeTab(me: me),
                    _LadderTab(me: me),
                    _LeaderboardTab(me: me),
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

/// Navy gradient card with the streak and rank; mobile may use gradients.
class ConsistencyHeroCard extends StatelessWidget {
  const ConsistencyHeroCard({required this.me, this.onTap, super.key});
  final ConsistencyOverview me;
  final VoidCallback? onTap;

  @override
  Widget build(BuildContext context) {
    final rank = me.rank;
    final next = me.nextRank;
    return Material(
      color: Colors.transparent,
      child: InkWell(
        borderRadius: BorderRadius.circular(IConfess.radiusLg),
        onTap: onTap,
        child: Ink(
          padding: const EdgeInsets.all(IConfess.space5),
          decoration: BoxDecoration(
            borderRadius: BorderRadius.circular(IConfess.radiusLg),
            gradient: const LinearGradient(
              begin: Alignment.topLeft,
              end: Alignment.bottomRight,
              colors: [IConfess.colorBrand600, IConfess.colorBrand800, IConfess.colorBrand900],
            ),
          ),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Row(
                children: [
                  Container(
                    width: 44,
                    height: 44,
                    decoration: BoxDecoration(
                      color: IConfess.colorNeutral0.withValues(alpha: 0.12),
                      borderRadius: BorderRadius.circular(IConfess.radiusMd),
                    ),
                    child: const Icon(Icons.local_fire_department_rounded, color: IConfess.colorAccentGold),
                  ),
                  const SizedBox(width: IConfess.space3),
                  Expanded(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Text('${me.streak} day streak',
                            style: IConfess.subheading.copyWith(color: IConfess.colorNeutral0)),
                        Text(
                          me.todayCounts
                              ? 'Today counts. Well done.'
                              : me.streak > 0
                                  ? 'Listen today to keep it going'
                                  : 'Start today with ${_minutes(me.neededSeconds)} of confession',
                          style: IConfess.bodySm.copyWith(color: IConfess.colorBrand200),
                        ),
                      ],
                    ),
                  ),
                  _RankBadge(tier: rank, size: 40),
                ],
              ),
              const SizedBox(height: IConfess.space4),
              Text(rank?.name ?? 'Not ranked yet',
                  style: IConfess.label.copyWith(color: IConfess.colorNeutral0)),
              const SizedBox(height: IConfess.space2),
              ClipRRect(
                borderRadius: BorderRadius.circular(IConfess.radiusFull),
                child: LinearProgressIndicator(
                  value: next == null ? 1 : me.percentToNext / 100,
                  minHeight: 6,
                  color: IConfess.colorAccentGold,
                  backgroundColor: IConfess.colorNeutral0.withValues(alpha: 0.14),
                ),
              ),
              const SizedBox(height: IConfess.space2),
              Text(
                next == null
                    ? 'Top of the ladder'
                    : '${me.daysToNext} more day${me.daysToNext == 1 ? '' : 's'} in a row to ${next.name}',
                style: IConfess.caption.copyWith(color: IConfess.colorBrand200),
              ),
            ],
          ),
        ),
      ),
    );
  }
}

class _RankBadge extends StatelessWidget {
  const _RankBadge({required this.tier, this.size = 36, this.dim = false});
  final ConsistencyTier? tier;
  final double size;
  final bool dim;

  @override
  Widget build(BuildContext context) {
    return Opacity(
      opacity: dim ? 0.45 : 1,
      child: Container(
        width: size,
        height: size,
        alignment: Alignment.center,
        decoration: BoxDecoration(
          color: tier == null ? IConfess.colorNeutral400 : _tierColor(tier),
          borderRadius: BorderRadius.circular(IConfess.radiusMd),
          border: Border.all(color: IConfess.colorNeutral0.withValues(alpha: 0.3), width: 1.5),
        ),
        child: Text(tier == null ? '–' : '${tier!.rank}',
            style: IConfess.label.copyWith(color: IConfess.colorNeutral0, fontWeight: FontWeight.w700)),
      ),
    );
  }
}

class _PracticeTab extends ConsumerWidget {
  const _PracticeTab({required this.me});
  final ConsistencyOverview me;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final surfaces = AppSurfaces.of(context);
    final byDay = {for (final d in me.calendar) d.day: d};
    final today = DateTime.tryParse(me.todayKey) ?? DateTime.now();
    final cells = List.generate(35, (i) {
      final d = today.subtract(Duration(days: 34 - i));
      final key = '${d.year.toString().padLeft(4, '0')}-${d.month.toString().padLeft(2, '0')}-${d.day.toString().padLeft(2, '0')}';
      final status = byDay[key]?.status ?? 'none';
      final color = switch (status) {
        'qualified' => IConfess.colorBrand500,
        'frozen' => IConfess.colorBrand200,
        'partial' => IConfess.colorBrand50,
        _ => surfaces.surfaceRaised,
      };
      return Container(
        decoration: BoxDecoration(
          color: color,
          borderRadius: BorderRadius.circular(6),
          border: Border.all(color: key == me.todayKey ? IConfess.colorAccentGold : surfaces.border, width: key == me.todayKey ? 2 : 1),
        ),
      );
    });

    return RefreshIndicator(
      onRefresh: () async => ref.invalidate(consistencyProvider),
      child: ListView(
        children: [
          ConsistencyHeroCard(me: me),
          const SizedBox(height: IConfess.space4),
          if (!me.todayCounts)
            _Panel(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text('Today: ${_minutes(me.todaySeconds)} of ${_minutes(me.neededSeconds)}',
                      style: IConfess.label.copyWith(color: surfaces.textPrimary)),
                  const SizedBox(height: IConfess.space2),
                  LinearProgressIndicator(
                    value: me.neededSeconds == 0 ? 0 : (me.todaySeconds / me.neededSeconds).clamp(0, 1).toDouble(),
                    minHeight: 6,
                  ),
                  const SizedBox(height: IConfess.space2),
                  Text(
                    me.freezesNeeded > 0
                        ? 'A streak freeze will cover the ${me.freezesNeeded} missed day${me.freezesNeeded == 1 ? '' : 's'} when you listen today.'
                        : 'Listening before ${me.graceHours} AM counts for the day before.',
                    style: IConfess.bodySm.copyWith(color: surfaces.textSecondary),
                  ),
                  const SizedBox(height: IConfess.space3),
                  FilledButton(onPressed: () => context.go(AppRoutes.confess), child: const Text('Start a confession')),
                ],
              ),
            ),
          const SizedBox(height: IConfess.space4),
          Row(
            children: [
              _Stat(label: 'Best streak', value: '${me.longestStreak}'),
              const SizedBox(width: IConfess.space3),
              _Stat(label: 'Days', value: '${me.totalDays}'),
              const SizedBox(width: IConfess.space3),
              _Stat(label: 'Points', value: '${me.points}'),
              const SizedBox(width: IConfess.space3),
              _Stat(label: 'Freezes', value: '${me.freezesAvailable}'),
            ],
          ),
          const SizedBox(height: IConfess.space4),
          _Panel(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text('Last five weeks', style: IConfess.label.copyWith(color: surfaces.textPrimary)),
                const SizedBox(height: IConfess.space3),
                GridView.count(
                  crossAxisCount: 7,
                  shrinkWrap: true,
                  physics: const NeverScrollableScrollPhysics(),
                  mainAxisSpacing: 6,
                  crossAxisSpacing: 6,
                  children: cells,
                ),
                const SizedBox(height: IConfess.space3),
                Text('Dark: counted · Light: covered by a freeze · Outline: rest day',
                    style: IConfess.caption.copyWith(color: surfaces.textSecondary)),
              ],
            ),
          ),
          if (me.rewards.isNotEmpty) ...[
            const SizedBox(height: IConfess.space4),
            _Panel(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text('Your rewards', style: IConfess.label.copyWith(color: surfaces.textPrimary)),
                  for (final r in me.rewards)
                    ListTile(
                      contentPadding: EdgeInsets.zero,
                      dense: true,
                      leading: Icon(
                        r['kind'] == 'gift'
                            ? Icons.card_giftcard_rounded
                            : r['kind'] == 'perk'
                                ? Icons.workspace_premium_rounded
                                : Icons.add_circle_outline_rounded,
                        color: IConfess.colorBrand500,
                      ),
                      title: Text(
                        r['kind'] == 'points'
                            ? '${r['amount']} points'
                            : r['kind'] == 'perk'
                                ? perkLabel('${r['item']}', (r['amount'] as num?)?.toInt() ?? 0)
                                : '${r['item']}',
                      ),
                      subtitle: Text(
                        [
                          '${r['detail'] ?? ''}',
                          if (r['kind'] == 'gift') r['status'] == 'fulfilled' ? 'sent' : 'on its way',
                          if (r['status'] == 'skipped') 'converted to points',
                        ].where((s) => s.isNotEmpty).join(' · '),
                      ),
                    ),
                ],
              ),
            ),
          ],
          const SizedBox(height: IConfess.space6),
        ],
      ),
    );
  }
}

class _Panel extends StatelessWidget {
  const _Panel({required this.child});
  final Widget child;

  @override
  Widget build(BuildContext context) {
    final surfaces = AppSurfaces.of(context);
    return Container(
      padding: const EdgeInsets.all(IConfess.space4),
      decoration: BoxDecoration(
        color: surfaces.surface,
        borderRadius: BorderRadius.circular(IConfess.radiusLg),
        border: Border.all(color: surfaces.border),
      ),
      child: child,
    );
  }
}

class _Stat extends StatelessWidget {
  const _Stat({required this.label, required this.value});
  final String label;
  final String value;

  @override
  Widget build(BuildContext context) {
    final surfaces = AppSurfaces.of(context);
    return Expanded(
      child: Container(
        padding: const EdgeInsets.symmetric(vertical: IConfess.space3, horizontal: IConfess.space2),
        decoration: BoxDecoration(
          color: IConfess.colorBrand50.withValues(alpha: Theme.of(context).brightness == Brightness.dark ? 0.08 : 1),
          borderRadius: BorderRadius.circular(IConfess.radiusMd),
        ),
        child: Column(
          children: [
            Text(value, style: IConfess.subheading.copyWith(color: surfaces.textPrimary)),
            Text(label, style: IConfess.caption.copyWith(color: surfaces.textSecondary), textAlign: TextAlign.center),
          ],
        ),
      ),
    );
  }
}

class _LadderTab extends StatelessWidget {
  const _LadderTab({required this.me});
  final ConsistencyOverview me;

  @override
  Widget build(BuildContext context) {
    final surfaces = AppSurfaces.of(context);
    final current = me.rank?.rank ?? 0;
    final ladder = me.ladder;
    return ListView.separated(
      itemCount: ladder.length,
      separatorBuilder: (_, _) => const SizedBox(height: IConfess.space2),
      itemBuilder: (context, i) {
        final t = ladder[i];
        final isCurrent = t.rank == current;
        final rewards = t.rewardLabels();
        return Container(
          padding: const EdgeInsets.all(IConfess.space4),
          decoration: BoxDecoration(
            color: isCurrent ? IConfess.colorBrand50.withValues(alpha: Theme.of(context).brightness == Brightness.dark ? 0.1 : 1) : surfaces.surface,
            borderRadius: BorderRadius.circular(IConfess.radiusLg),
            border: Border.all(color: isCurrent ? IConfess.colorBrand500 : surfaces.border),
          ),
          child: Row(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              _RankBadge(tier: t, dim: !t.reached),
              const SizedBox(width: IConfess.space3),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(t.name, style: IConfess.label.copyWith(color: surfaces.textPrimary)),
                    Text(
                      '${t.minStreakDays} day${t.minStreakDays == 1 ? '' : 's'} in a row'
                      '${t.minTotalDays > 0 ? ' · ${t.minTotalDays} days total' : ''}',
                      style: IConfess.caption.copyWith(color: surfaces.textSecondary),
                    ),
                    if (rewards.isNotEmpty) ...[
                      const SizedBox(height: IConfess.space2),
                      Wrap(
                        spacing: 6,
                        runSpacing: 6,
                        children: [
                          for (final r in rewards)
                            Container(
                              padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 4),
                              decoration: BoxDecoration(
                                color: IConfess.colorBrand50.withValues(alpha: Theme.of(context).brightness == Brightness.dark ? 0.12 : 1),
                                borderRadius: BorderRadius.circular(IConfess.radiusSm),
                              ),
                              child: Text(r, style: IConfess.caption.copyWith(color: surfaces.textPrimary)),
                            ),
                        ],
                      ),
                    ],
                  ],
                ),
              ),
              Icon(
                isCurrent ? Icons.place_rounded : t.reached ? Icons.check_circle_rounded : Icons.lock_outline_rounded,
                color: t.reached ? IConfess.colorBrand500 : surfaces.textDisabled,
                size: 20,
              ),
            ],
          ),
        );
      },
    );
  }
}

class _LeaderboardTab extends ConsumerStatefulWidget {
  const _LeaderboardTab({required this.me});
  final ConsistencyOverview me;

  @override
  ConsumerState<_LeaderboardTab> createState() => _LeaderboardTabState();
}

class _LeaderboardTabState extends ConsumerState<_LeaderboardTab> {
  String _metric = 'streak';
  late final TextEditingController _alias = TextEditingController(text: widget.me.alias);
  late bool _catBoards = widget.me.categoryBoards;
  bool _busy = false;
  String _message = '';

  @override
  void dispose() {
    _alias.dispose();
    super.dispose();
  }

  Future<void> _save(bool optIn) async {
    setState(() => _busy = true);
    try {
      await ref.read(consistencyRepositoryProvider).setLeaderboard(optIn: optIn, alias: _alias.text.trim(), categoryBoards: _catBoards);
      _message = optIn ? "You're on the leaderboard." : "You're off the leaderboard.";
      ref.invalidate(consistencyProvider);
      ref.invalidate(leaderboardProvider);
    } on ApiError catch (e) {
      _message = e.message;
    } catch (_) {
      _message = 'Could not save. Try again.';
    }
    if (mounted) setState(() => _busy = false);
  }

  @override
  Widget build(BuildContext context) {
    final me = widget.me;
    final surfaces = AppSurfaces.of(context);
    if (!me.leaderboardsEnabled) {
      return const Center(child: Text('Leaderboards are switched off for now.'));
    }
    final board = ref.watch(leaderboardProvider(_metric));
    final unit = _metric == 'points' ? 'pts' : _metric == 'days' ? 'days' : 'days';
    return ListView(
      children: [
        _Panel(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(me.optedIn ? "You're on the leaderboard" : 'Join the leaderboard',
                  style: IConfess.label.copyWith(color: surfaces.textPrimary)),
              const SizedBox(height: IConfess.space1),
              Text(
                'Only the alias you choose is shown, with your rank. Nobody sees your name, email or what you listen to.',
                style: IConfess.bodySm.copyWith(color: surfaces.textSecondary),
              ),
              if (me.hiddenFromBoards)
                Padding(
                  padding: const EdgeInsets.only(top: IConfess.space2),
                  child: Text('Your profile is under review and hidden from boards for now.',
                      style: IConfess.bodySm.copyWith(color: surfaces.danger)),
                ),
              const SizedBox(height: IConfess.space3),
              TextField(
                controller: _alias,
                maxLength: 24,
                decoration: const InputDecoration(labelText: 'Alias', hintText: 'e.g. Faith Walker', counterText: ''),
              ),
              if (me.categoryBoardsEnabled)
                CheckboxListTile(
                  contentPadding: EdgeInsets.zero,
                  value: _catBoards,
                  onChanged: (v) => setState(() => _catBoards = v ?? false),
                  title: const Text('Also show me on category boards'),
                ),
              Row(
                children: [
                  FilledButton(onPressed: _busy ? null : () => _save(true), child: Text(me.optedIn ? 'Save' : 'Join')),
                  if (me.optedIn) ...[
                    const SizedBox(width: IConfess.space2),
                    OutlinedButton(onPressed: _busy ? null : () => _save(false), child: const Text('Leave')),
                  ],
                ],
              ),
              if (_message.isNotEmpty)
                Padding(
                  padding: const EdgeInsets.only(top: IConfess.space2),
                  child: Text(_message, style: IConfess.bodySm.copyWith(color: surfaces.textSecondary)),
                ),
            ],
          ),
        ),
        const SizedBox(height: IConfess.space4),
        SegmentedButton<String>(
          segments: const [
            ButtonSegment(value: 'streak', label: Text('Streak')),
            ButtonSegment(value: 'days', label: Text('30 days')),
            ButtonSegment(value: 'points', label: Text('Points')),
          ],
          selected: {_metric},
          onSelectionChanged: (s) => setState(() => _metric = s.first),
        ),
        const SizedBox(height: IConfess.space3),
        board.when(
          loading: () => const Padding(padding: EdgeInsets.all(IConfess.space6), child: Center(child: CircularProgressIndicator())),
          error: (e, _) => const Padding(padding: EdgeInsets.all(IConfess.space4), child: Text('Could not load the leaderboard.')),
          data: (b) => _Panel(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                if (b.entries.isEmpty)
                  Padding(
                    padding: const EdgeInsets.all(IConfess.space5),
                    child: Column(
                      children: [
                        Icon(Icons.emoji_events_outlined, size: 40, color: surfaces.textSecondary),
                        const SizedBox(height: IConfess.space2),
                        Text('No one here yet. Join and be the first.',
                            style: IConfess.bodySm.copyWith(color: surfaces.textSecondary)),
                      ],
                    ),
                  ),
                for (final e in b.entries)
                  Container(
                    margin: const EdgeInsets.symmetric(vertical: 2),
                    padding: const EdgeInsets.symmetric(vertical: IConfess.space3, horizontal: IConfess.space2),
                    decoration: BoxDecoration(
                      color: e.isMe ? IConfess.colorBrand50.withValues(alpha: Theme.of(context).brightness == Brightness.dark ? 0.1 : 1) : null,
                      borderRadius: BorderRadius.circular(IConfess.radiusMd),
                    ),
                    child: Row(
                      children: [
                        SizedBox(
                          width: 32,
                          child: Text('${e.position}',
                              textAlign: TextAlign.center,
                              style: IConfess.subheading.copyWith(
                                  color: e.position <= 3 ? IConfess.colorAccentGold : surfaces.textSecondary)),
                        ),
                        const SizedBox(width: IConfess.space3),
                        Expanded(
                          child: Column(
                            crossAxisAlignment: CrossAxisAlignment.start,
                            children: [
                              Container(
                                padding: e.frame ? const EdgeInsets.symmetric(horizontal: 6) : EdgeInsets.zero,
                                decoration: e.frame
                                    ? BoxDecoration(
                                        border: Border.all(color: IConfess.colorAccentGold, width: 1.5),
                                        borderRadius: BorderRadius.circular(IConfess.radiusSm),
                                      )
                                    : null,
                                child: Text(e.alias, style: IConfess.label.copyWith(color: surfaces.textPrimary)),
                              ),
                              if (e.tierName.isNotEmpty)
                                Text(e.tierName, style: IConfess.caption.copyWith(color: surfaces.textSecondary)),
                            ],
                          ),
                        ),
                        Text('${e.value} $unit', style: IConfess.label.copyWith(color: surfaces.textPrimary)),
                      ],
                    ),
                  ),
                if (!b.listed)
                  Padding(
                    padding: const EdgeInsets.only(top: IConfess.space3),
                    child: Text(
                      'You: ${b.myValue} $unit${b.myPosition > 0 ? ' · position ${b.myPosition}' : me.optedIn ? '' : ' · join to be ranked'}',
                      style: IConfess.bodySm.copyWith(color: surfaces.textSecondary),
                    ),
                  ),
              ],
            ),
          ),
        ),
        const SizedBox(height: IConfess.space6),
      ],
    );
  }
}
