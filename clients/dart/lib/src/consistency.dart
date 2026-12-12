import 'api_client.dart';

/// The consistency engine: streak, rank ladder, rewards and leaderboards.
///
/// Every number is computed by the server from verified listening; the app
/// never sends a streak, a day or a rank. See server/internal/consistency.

/// One rung of the rank ladder.
final class ConsistencyTier {
  const ConsistencyTier({
    required this.rank,
    required this.slug,
    required this.name,
    required this.description,
    required this.minStreakDays,
    required this.minTotalDays,
    required this.color,
    required this.rewardPoints,
    required this.gifts,
    required this.perks,
    required this.reached,
  });

  final int rank;
  final String slug;
  final String name;
  final String description;
  final int minStreakDays;
  final int minTotalDays;

  /// `#RRGGBB`, set by admins; empty when unset.
  final String color;
  final int rewardPoints;
  final List<String> gifts;

  /// Special access: `{key, amount}` (premium_voices, premium_days, …).
  final List<Map<String, dynamic>> perks;
  final bool reached;

  factory ConsistencyTier.fromJson(Map<String, dynamic> j) => ConsistencyTier(
        rank: _int(j['rank']),
        slug: '${j['slug'] ?? ''}',
        name: '${j['name'] ?? ''}',
        description: '${j['description'] ?? ''}',
        minStreakDays: _int(j['min_streak_days']),
        minTotalDays: _int(j['min_total_days']),
        color: '${j['color'] ?? ''}',
        rewardPoints: _int(j['reward_points']),
        gifts: (j['gifts'] as List? ?? const []).map((g) => '$g').toList(growable: false),
        perks: _maps(j['perks']),
        reached: j['reached'] == true,
      );

  /// Human labels for this rank's rewards, in display order.
  List<String> rewardLabels() => [
        if (rewardPoints > 0) '$rewardPoints points',
        ...gifts,
        for (final p in perks) perkLabel('${p['key']}', _int(p['amount'])),
      ];
}

String perkLabel(String key, int amount) => switch (key) {
      'premium_voices' => 'Premium minister voices',
      'premium_days' => '$amount days of Premium',
      'streak_freeze' => '$amount extra streak freeze${amount == 1 ? '' : 's'}',
      'early_access' => 'Early access to new features',
      'profile_frame' => 'Leaderboard frame',
      _ => key,
    };

/// One day on the practice calendar.
final class ConsistencyDay {
  const ConsistencyDay(this.day, this.seconds, this.status);
  final String day;
  final int seconds;

  /// partial | qualified | frozen
  final String status;
}

/// The listener's own consistency dashboard (GET /v1/me/consistency).
final class ConsistencyOverview {
  const ConsistencyOverview(this.json);
  final Map<String, dynamic> json;

  Map<String, dynamic> get _today => Map<String, dynamic>.from(json['today'] as Map? ?? const {});
  Map<String, dynamic> get _streak => Map<String, dynamic>.from(json['streak'] as Map? ?? const {});
  Map<String, dynamic> get _progress => Map<String, dynamic>.from(json['progress'] as Map? ?? const {});
  Map<String, dynamic> get _freezes => Map<String, dynamic>.from(json['freezes'] as Map? ?? const {});
  Map<String, dynamic> get _board => Map<String, dynamic>.from(json['leaderboard'] as Map? ?? const {});
  Map<String, dynamic> get _rules => Map<String, dynamic>.from(json['rules'] as Map? ?? const {});

  int get streak => _int(_streak['streak']);
  bool get doneToday => _streak['done_today'] == true;
  bool get atRisk => _streak['at_risk'] == true;
  int get freezesNeeded => _int(_streak['freezes_needed']);
  int get longestStreak => _int(json['longest_streak']);
  int get totalDays => _int(json['total_days']);
  int get todaySeconds => _int(_today['seconds']);
  int get neededSeconds => _int(_today['needed_seconds']);
  bool get todayCounts => _today['qualified'] == true;
  String get todayKey => '${_today['day'] ?? ''}';
  int get points => _int((json['points'] as Map?)?['balance']);
  int get freezesAvailable => _int(_freezes['available']) + _int(_freezes['bonus']);
  int get freezesMonthly => _int(_freezes['monthly']);
  bool get premium => json['premium'] == true;
  int get graceHours => _int(_rules['grace_hours']);
  bool get leaderboardsEnabled => _rules['leaderboards_enabled'] != false;
  bool get categoryBoardsEnabled => _rules['category_boards_enabled'] == true;
  int get leaderboardMinDays => _int(_rules['leaderboard_min_days']);

  ConsistencyTier? get rank =>
      json['rank'] is Map ? ConsistencyTier.fromJson(Map<String, dynamic>.from(json['rank'] as Map)) : null;
  ConsistencyTier? get nextRank => _progress['next'] is Map
      ? ConsistencyTier.fromJson(Map<String, dynamic>.from(_progress['next'] as Map))
      : null;
  int get daysToNext => _int(_progress['days_to_next']);
  int get percentToNext => _int(_progress['percent_to_next']);

  List<ConsistencyTier> get ladder =>
      _maps(json['ladder']).map(ConsistencyTier.fromJson).toList(growable: false);
  List<ConsistencyDay> get calendar => _maps(json['calendar'])
      .map((d) => ConsistencyDay('${d['day']}', _int(d['seconds']), '${d['status']}'))
      .toList(growable: false);
  List<Map<String, dynamic>> get rewards => _maps(json['rewards']);

  bool get optedIn => _board['opt_in'] == true;
  String get alias => '${_board['alias'] ?? ''}';
  bool get categoryBoards => _board['category_boards'] == true;
  bool get hiddenFromBoards => _board['hidden'] == true;
}

/// One public leaderboard row: an alias, a rank and a number. Never a name,
/// an email or anything listened to.
final class LeaderboardEntry {
  const LeaderboardEntry({
    required this.position,
    required this.alias,
    required this.tierName,
    required this.value,
    required this.frame,
    required this.isMe,
  });
  final int position;
  final String alias;
  final String tierName;
  final int value;
  final bool frame;
  final bool isMe;
}

final class Leaderboard {
  const Leaderboard({required this.enabled, required this.entries, required this.myValue, required this.myPosition, required this.listed});
  final bool enabled;
  final List<LeaderboardEntry> entries;
  final int myValue;
  final int myPosition;
  final bool listed;
}

final class ConsistencyRepository {
  const ConsistencyRepository(this.api);
  final ApiClient api;

  Future<ConsistencyOverview> mine() async => ConsistencyOverview(await api.get('/v1/me/consistency'));

  /// [metric] is streak, days or points; [category] (slug) selects a
  /// category board, which always ranks days in the last 30.
  Future<Leaderboard> leaderboard({String metric = 'streak', String category = ''}) async {
    final json = await api.get('/v1/consistency/leaderboard', query: {
      if (category.isEmpty) 'metric': metric,
      if (category.isNotEmpty) 'category': category,
    });
    final me = Map<String, dynamic>.from(json['me'] as Map? ?? const {});
    return Leaderboard(
      enabled: json['enabled'] != false,
      entries: _maps(json['entries'])
          .map((e) => LeaderboardEntry(
                position: _int(e['rank']),
                alias: '${e['alias'] ?? ''}',
                tierName: '${e['tier_name'] ?? ''}',
                value: _int(e['value']),
                frame: e['frame'] == true,
                isMe: e['is_me'] == true,
              ))
          .toList(growable: false),
      myValue: _int(me['value']),
      myPosition: _int(me['rank']),
      listed: me['listed'] == true,
    );
  }

  Future<Map<String, dynamic>> setLeaderboard({required bool optIn, required String alias, bool categoryBoards = false}) =>
      api.put('/v1/me/consistency/leaderboard', {
        'opt_in': optIn,
        'alias': alias,
        'category_boards': categoryBoards,
      });
}

int _int(Object? v) => v is num ? v.toInt() : int.tryParse('$v') ?? 0;

List<Map<String, dynamic>> _maps(Object? v) => (v as List? ?? const [])
    .whereType<Map<dynamic, dynamic>>()
    .map((m) => Map<String, dynamic>.from(m))
    .toList(growable: false);
