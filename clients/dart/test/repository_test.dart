import 'dart:convert';
import 'dart:io';

import 'package:iconfess_api/iconfess_api.dart';
import 'package:test/test.dart';

/// Repository behaviour, tested against a real local HTTP server.
///
/// The interesting cases are the unhappy ones: offline, stale cache, partial
/// entitlement. Those are where an app either degrades gracefully or lies to
/// the user, and they are exactly what a mocked transport cannot exercise.
void main() {
  late _Api api;
  late ApiClient client;
  late InMemoryCache raw;
  late JsonCache cache;
  late InMemoryTokenStore tokens;

  setUp(() async {
    api = await _Api.start();
    tokens = InMemoryTokenStore();
    client = ApiClient(baseUrl: api.baseUrl, tokens: tokens);
    raw = InMemoryCache();
    cache = JsonCache(raw);
  });

  tearDown(() async {
    client.close();
    await api.stop();
  });

  ProfileRepository profileRepo() => ProfileRepository(client, cache);
  LibraryRepository libraryRepo() => LibraryRepository(client, cache);
  AuthRepository authRepo() => AuthRepository(client, cache);

  group('offline reads', () {
    test('serves cache when the network is unavailable, and says so', () async {
      api.respond('/me/profile', 200, {'display_name': 'Grace', 'timezone': 'Africa/Lagos'});

      // Warm the cache while online.
      final online = await profileRepo().profile();
      expect((online as LoadLoaded<Profile>).value.displayName, 'Grace');
      expect(online.fromCache, isFalse);

      // Now go offline entirely.
      final offlineClient = ApiClient(
        baseUrl: 'http://127.0.0.1:1',
        tokens: InMemoryTokenStore(),
      );
      addTearDown(offlineClient.close);

      final offline = await ProfileRepository(offlineClient, cache).profile();

      final loaded = offline as LoadLoaded<Profile>;
      expect(loaded.value.displayName, 'Grace');
      // The flag is the point: presenting cached data as live is how an app
      // shows someone a subscription state that lapsed days ago.
      expect(loaded.fromCache, isTrue);
    });

    test('flags cache older than its TTL as stale', () async {
      // Write a cache entry dated well in the past.
      final old = JsonCache(raw, now: () => DateTime.now().subtract(const Duration(days: 30)));
      await old.write(CacheKeys.profile, {'display_name': 'Stale Grace'});

      final offlineClient = ApiClient(
        baseUrl: 'http://127.0.0.1:1',
        tokens: InMemoryTokenStore(),
      );
      addTearDown(offlineClient.close);

      final result = await ProfileRepository(offlineClient, cache).profile();

      final loaded = result as LoadLoaded<Profile>;
      expect(loaded.value.displayName, 'Stale Grace');
      expect(loaded.stale, isTrue, reason: 'a month-old profile is not fresh');
    });

    test('fails cleanly when offline with no cache', () async {
      final offlineClient = ApiClient(
        baseUrl: 'http://127.0.0.1:1',
        tokens: InMemoryTokenStore(),
      );
      addTearDown(offlineClient.close);

      final result = await ProfileRepository(offlineClient, cache).profile();

      final failed = result as LoadFailed<Profile>;
      expect(failed.error, isA<NetworkException>());
      expect(failed.isRetryable, isTrue, reason: 'coming back online should be retried');
    });

    test('does NOT fall back to cache on a 403', () async {
      api.respond('/me/profile', 200, {'display_name': 'Grace'});
      await profileRepo().profile(); // warm cache

      api.respond('/me/profile', 403, {'error': 'forbidden'});
      final result = await profileRepo().profile();

      // Serving cache on an authorisation failure would show content the user
      // is no longer permitted to see.
      expect(result, isA<LoadFailed<Profile>>());
    });

    test('does fall back to cache on a 5xx', () async {
      api.respond('/me/profile', 200, {'display_name': 'Grace'});
      await profileRepo().profile();

      api.respond('/me/profile', 503, {'error': 'unavailable'});
      final result = await profileRepo().profile();

      // Our outage should not blank the user's screen.
      final loaded = result as LoadLoaded<Profile>;
      expect(loaded.value.displayName, 'Grace');
      expect(loaded.fromCache, isTrue);
    });

    test('a corrupt cache entry is a miss, not a crash', () async {
      await raw.write(CacheKeys.profile, 'not json{{{');
      api.respond('/me/profile', 200, {'display_name': 'Recovered'});

      final result = await profileRepo().profile();

      expect((result as LoadLoaded<Profile>).value.displayName, 'Recovered');
    });
  });

  group('two-factor', () {
    TwoFactorRepository repo() => TwoFactorRepository(client);

    test('confirm with the password stores the upgraded session', () async {
      await tokens.save('old-session');
      api.respond('/auth/mfa/confirm', 200, {
        'enabled': true,
        'recovery_codes': ['AAAA-BBBB', 'CCCC-DDDD'],
        'token': 'mfa-session',
        'mfa_verified': true,
      });

      final result = await repo().confirm(code: ' 123456 ', password: 'pw');

      final confirmed = (result as WriteSuccess<TwoFactorConfirmed>).value;
      expect(confirmed.sessionUpgraded, isTrue);
      expect(confirmed.recoveryCodes, ['AAAA-BBBB', 'CCCC-DDDD']);
      expect(await tokens.read(), 'mfa-session');
      final sent = jsonDecode(api.lastBody!) as Map<String, dynamic>;
      expect(sent, {'code': '123456', 'password': 'pw'});
    });

    test('confirm without an upgrade keeps the old session', () async {
      await tokens.save('old-session');
      api.respond('/auth/mfa/confirm', 200, {
        'enabled': true,
        'recovery_codes': ['AAAA-BBBB'],
        'mfa_verified': false,
      });

      final result = await repo().confirm(code: '123456');

      expect((result as WriteSuccess<TwoFactorConfirmed>).value.sessionUpgraded, isFalse);
      expect(await tokens.read(), 'old-session');
    });

    test('a wrong code comes back as a failure with its code', () async {
      api.respond('/auth/mfa/recovery-codes', 401,
          {'error': 'that code is not valid', 'code': 'MFA_CODE_INVALID'});

      final result = await repo().regenerateRecoveryCodes('000000');

      final failure = result as WriteFailure<List<String>>;
      expect((failure.error as ApiError).code, ErrorCodes.mfaCodeInvalid);
    });

    test('status reads remaining codes and trusted devices', () async {
      api.respond('/auth/mfa', 200, {
        'enabled': true,
        'pending': false,
        'recovery_codes_remaining': 2,
        'trusted_devices': 1,
      });

      final status = (await repo().status() as WriteSuccess<TwoFactorStatus>).value;

      expect(status.enabled, isTrue);
      expect(status.recoveryCodesRemaining, 2);
      expect(status.recoveryCodesLow, isTrue);
      expect(status.trustedDevices, 1);
    });
  });

  group('server-drawn QR code', () {
    test('reads the modules back out of the SVG', () {
      const svg = '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 29 29" '
          'shape-rendering="crispEdges"><rect width="29" height="29" fill="#fff"/>'
          '<path fill="#000" d="M4 4h1v1h-1zM5 4h1v1h-1zM24 24h1v1h-1z"/></svg>';

      final qr = QrModules.parse(svg)!;

      expect(qr.size, 29);
      expect(qr.dark, [(4, 4), (5, 4), (24, 24)]);
    });

    test('anything else is refused rather than drawn wrong', () {
      expect(QrModules.parse(''), isNull);
      expect(QrModules.parse('<svg viewBox="0 0 10 10"><path d="M40 4h1v1h-1z"/></svg>'), isNull);
      expect(QrModules.parse('<svg viewBox="0 0 10 12"><path d="M1 1h1v1h-1z"/></svg>'), isNull);
    });

    test('the key is grouped in fours for typing', () {
      const setup = TwoFactorSetup(
          secret: 'JBSWY3DPEHPK3PXPAB', provisioningUri: '', qrSvg: '', digits: 6, periodSeconds: 30);
      expect(setup.groupedSecret, 'JBSW Y3DP EHPK 3PXP AB');
    });
  });

  group('sign-in', () {
    test('an MFA challenge is not reported as a failure', () async {
      api.respond('/auth/login', 200, {'mfa_required': true});

      final outcome = await authRepo().signIn(email: 'a@b.com', password: 'pw');

      expect(outcome, isA<MfaRequired>());
    });

    test('offline is distinguished from bad credentials', () async {
      final offlineClient = ApiClient(
        baseUrl: 'http://127.0.0.1:1',
        tokens: InMemoryTokenStore(),
      );
      addTearDown(offlineClient.close);

      final outcome = await AuthRepository(offlineClient, cache)
          .signIn(email: 'a@b.com', password: 'pw');

      final failed = outcome as SignInFailed;
      expect(failed.isOffline, isTrue,
          reason: 'telling a user on a train that their password is wrong '
              'makes them change one that was never wrong');
    });

    test('rate limiting is surfaced as such', () async {
      api.respond('/auth/login', 429,
          {'error': 'too many attempts', 'code': 'AUTH_RATE_LIMITED'});

      final outcome = await authRepo().signIn(email: 'a@b.com', password: 'pw');

      expect((outcome as SignInFailed).isRateLimited, isTrue);
    });

    test('a successful sign-in persists the session', () async {
      // The regression this pins: sign-in used to hand the token to the caller
      // and nothing wrote it down, so the app was "signed in" for the life of
      // the process and signed out on the next launch - with every request in
      // between sent with no Authorization header at all.
      api.respond('/auth/login', 200, {
        'token': 'session-token',
        'user': {'id': 'u-1', 'email': 'a@b.com'},
      });

      final outcome = await authRepo().signIn(email: 'a@b.com', password: 'pw');

      expect(outcome, isA<SignedIn>());
      expect((outcome as SignedIn).userId, 'u-1');
      expect(await tokens.read(), 'session-token',
          reason: 'a token nobody stored cannot be sent on the next request');
      expect(await client.hasSession(), isTrue);
    });

    test('trusting a device sends trust_device with the code and returns the device token', () async {
      api.respond('/auth/login', 200, {
        'token': 'session-token',
        'user': {'id': 'u-1'},
        'device_token': 'dev-123',
        'device_trusted_until': '2026-12-19T10:00:00Z',
      });

      final outcome = await authRepo().signIn(
          email: 'a@b.com', password: 'pw', code: '123456', trustDevice: true);

      final sent = jsonDecode(api.lastBody!) as Map<String, dynamic>;
      expect(sent['trust_device'], isTrue);
      expect(sent['code'], '123456');
      final signedIn = outcome as SignedIn;
      expect(signedIn.deviceToken, 'dev-123');
      expect(signedIn.deviceTrustedUntil, DateTime.utc(2026, 12, 19, 10));
    });

    test('trust_device is not sent without a code', () async {
      api.respond('/auth/login', 200, {'mfa_required': true});

      await authRepo().signIn(email: 'a@b.com', password: 'pw', trustDevice: true);

      final sent = jsonDecode(api.lastBody!) as Map<String, dynamic>;
      expect(sent.containsKey('trust_device'), isFalse);
    });

    test('a refused device token is reported so the app can forget it', () async {
      api.respond('/auth/login', 200, {'mfa_required': true});

      final outcome =
          await authRepo().signIn(email: 'a@b.com', password: 'pw', deviceToken: 'stale');

      final sent = jsonDecode(api.lastBody!) as Map<String, dynamic>;
      expect(sent['device_token'], 'stale');
      expect((outcome as MfaRequired).deviceTokenRejected, isTrue);
    });

    test('an MFA challenge stores no session', () async {
      api.respond('/auth/login', 200, {'mfa_required': true});

      await authRepo().signIn(email: 'a@b.com', password: 'pw');

      // A half-finished sign-in must not leave a token behind: the second
      // factor is exactly the thing that gates the session (S41).
      expect(await tokens.hasSession(), isFalse);
    });

    test('a new account is signed in and its session persisted', () async {
      api.respond('/auth/register', 200, {
        'token': 'new-session',
        'user': {'id': 'u-9'},
      });

      final outcome =
          await authRepo().register(email: 'new@b.com', password: 'pw');

      expect(outcome, isA<AccountCreated>());
      expect((outcome as AccountCreated).userId, 'u-9');
      expect(await tokens.read(), 'new-session');
    });

    test('a duplicate registration is not treated as an error', () async {
      // The server answers 200 with no token so the endpoint cannot be used to
      // discover who has an account.
      api.respond('/auth/register', 200, {
        'message': 'Check your email to continue setting up your account.',
        'pending': true,
      });

      final outcome =
          await authRepo().register(email: 'taken@b.com', password: 'pw');

      expect(outcome, isA<CheckYourEmail>(),
          reason: 'no token means "check your email", not a failure');
      expect((outcome as CheckYourEmail).message, contains('Check your email'));
      expect(await tokens.hasSession(), isFalse,
          reason: 'no session was issued, so none may be invented');
    });

    test('registration sends only fields the server accepts', () async {
      api.respond('/auth/register', 200, {'token': 't', 'user': {'id': 'u'}});

      await authRepo().register(email: 'x@y.z', password: 'pw');

      // The server decodes with DisallowUnknownFields, so an extra key is a 400
      // rather than something it quietly ignores.
      final sent = jsonDecode(api.lastBody!) as Map<String, dynamic>;
      expect(sent.keys.toSet(), {'email', 'password'});
    });

    test('a rejected registration leaves no session behind', () async {
      api.respond('/auth/register', 400, {'error': 'password must be at least 8 characters'});

      final outcome =
          await authRepo().register(email: 'x@y.z', password: 'short');

      expect(outcome, isA<RegisterFailed>());
      expect(await tokens.hasSession(), isFalse);
    });

    test('verification, resend and reset send the fields the server reads',
        () async {
      api.respond('/auth/verify-email', 200, {'message': 'email verified'});
      await authRepo().verifyEmail('tok-1');
      expect(jsonDecode(api.lastBody!), {'token': 'tok-1'});

      api.respond('/auth/resend-verification', 200, {'message': 'sent'});
      await authRepo().resendVerification('a@b.com');
      expect(jsonDecode(api.lastBody!), {'email': 'a@b.com'});

      api.respond('/auth/reset-password', 200, {'message': 'password reset'});
      final result = await authRepo().resetPassword(token: 'tok-2', password: 'new-password');
      expect(jsonDecode(api.lastBody!), {'token': 'tok-2', 'password': 'new-password'});
      expect(result.succeeded, isTrue);
    });

    test('an expired reset token is reported, not swallowed', () async {
      api.respond('/auth/reset-password', 401,
          {'error': 'invalid or expired reset token'});

      final result = await authRepo().resetPassword(token: 'old', password: 'new-password');

      final failure = result as WriteFailure<void>;
      expect((failure.error as ApiError).status, 401);
    });

    test('sign-out clears local state even when the call fails', () async {
      api.respond('/me/profile', 200, {'display_name': 'Grace'});
      await profileRepo().profile();
      expect(await raw.read(CacheKeys.profile), isNotNull);

      api.respond('/auth/logout', 500, {'error': 'boom'});
      await authRepo().signOut();

      // A user who taps sign-out must end up signed out.
      expect(await raw.read(CacheKeys.profile), isNull);
      expect(await tokens.hasSession(), isFalse,
          reason: 'a failed revoke must not leave the token on the device');
    });
  });

  group('entitlement', () {
    test('a 402 on download is an upgrade prompt, not a crash', () async {
      api.respond('/me/downloads', 402, {
        'error': 'offline downloads are available on Premium',
        'code': 'ENTITLEMENT_REQUIRED',
      });

      final result = await libraryRepo().download('conf-1');

      final failure = result as WriteFailure<DownloadTicket>;
      expect((failure.error as ApiError).requiresSubscription, isTrue);
    });

    test('locked session items are kept, not hidden', () async {
      api.respond('/sessions', 201, {
        'id': 's1',
        'duration_seconds': 600,
        'voice_downgraded': true,
        'voice_downgrade_reason': 'premium_voice_requires_subscription',
        'items': [
          {'confession_id': 'c1', 'audio_url': '/media/x?sig=a', 'duration_seconds': 300},
          {'confession_id': 'c2', 'audio_url': '', 'locked': true, 'lock_reason': 'premium_voice_requires_subscription'},
        ],
      });

      final result = await ContentRepository(client, cache)
          .createSession(categoryIds: ['cat1'], durationSeconds: 600);

      final session = (result as WriteSuccess<ListeningSession>).value;
      expect(session.items, hasLength(2));
      expect(session.playable, hasLength(1),
          reason: 'only the unlocked item can be played');
      expect(session.hasLockedItems, isTrue,
          reason: 'the UI needs this to show an upgrade prompt instead of a gap');
      // A silently substituted voice looks like a bug; a declared one is a
      // paywall the user can act on.
      expect(session.voiceDowngraded, isTrue);
    });
  });

  test("mySessions lists the listener's sessions without caching them", () async {
    api.respond('/sessions', 200, {
      'sessions': [
        {'id': 'a', 'status': 'PAUSED', 'duration_seconds': 900},
        {'id': 'b', 'status': 'COMPLETED', 'duration_seconds': 600},
      ],
    });

    final repo = ContentRepository(client, cache);
    final loadable = await repo.mySessions();

    final sessions = loadable.valueOrNull!;
    expect(sessions, hasLength(2));
    expect(sessions.map((s) => s.status), ['PAUSED', 'COMPLETED']);

    // A second read must hit the server again: a cached list would show
    // "continue" for a session that has since finished.
    await repo.mySessions();
    await repo.mySessions();
    expect(api.callCount('/sessions'), 3,
        reason: 'session lists are never served from the client cache');
  });

  group('voices', () {
    test('decodes catalogue voices and marks the unlicensed unselectable',
        () async {
      api.respond('/voices', 200, {
        'data': [
          {'id': 'grace', 'name': 'Grace', 'description': 'Warm, calm professional narration voice.', 'gender': 'female', 'premium': false, 'status': 'active'},
          {'id': 'solace', 'name': 'Solace', 'premium': true, 'status': 'active'},
          {'id': 'retired', 'name': 'Old Voice', 'premium': false, 'status': 'retired'},
        ],
      });

      final loadable = await ContentRepository(client, cache).voices();
      final voices = loadable.valueOrNull!;

      expect(voices, hasLength(3));
      expect(voices.first.description,
          'Warm, calm professional narration voice.');
      // The picker filters on this: a retired voice cannot be licensed, so
      // offering it would build a session that fails at generation time.
      expect(voices[0].isSelectable, isTrue);
      expect(voices[2].isSelectable, isFalse);
    });
  });

  group('session preview', () {
    test('sends the same shape as create and decodes the would-be plan',
        () async {
      api.respond('/sessions/preview', 200, {
        'target_seconds': 1800,
        'actual_seconds': 1740,
        'total_items': 12,
        'items_preview': [
          {'confession_id': 'c1', 'title': 'I am healed', 'duration_seconds': 300},
          {'confession_id': 'c2', 'title': 'Peace, be still', 'duration_seconds': 180},
          {'confession_id': 'c3', 'title': 'Fear not', 'duration_seconds': 300},
        ],
        'voice_id': 'grace',
        'voice_downgraded': false,
        'strategy': 'BALANCED',
        'display': '30 MIN • 12 • grace',
      });

      final result = await ContentRepository(client, cache).previewSession(
        categoryIds: ['cat1', 'cat2'],
        durationSeconds: 1800,
        voiceId: 'grace',
        strategy: 'BALANCED',
      );

      final preview = (result as WriteSuccess<SessionPreview>).value;
      expect(preview.targetSeconds, 1800);
      expect(preview.actualSeconds, 1740,
          reason: 'the builder shows why 30 minutes came back as 29');
      expect(preview.totalItems, 12);
      expect(preview.itemsPreview, hasLength(3));
      expect(preview.display, '30 MIN • 12 • grace');
      expect(preview.voiceDowngraded, isFalse);

      // The dry-run must carry the same fields the create would: a preview
      // that sends less than the create is a preview of a different session.
      final sent = jsonDecode(api.lastBody!) as Map<String, dynamic>;
      expect(sent['category_ids'], ['cat1', 'cat2']);
      expect(sent['duration_seconds'], 1800);
      expect(sent['voice_id'], 'grace');
      expect(sent['strategy'], 'BALANCED');
    });

    test('a plan-capped length is a typed failure, not an exception', () async {
      api.respond('/sessions/preview', 402, {
        'error': 'your plan allows sessions up to 30 minutes',
        'reason': 'plan_limit',
      });

      final result = await ContentRepository(client, cache)
          .previewSession(categoryIds: ['cat1'], durationSeconds: 10800);

      final failure = result as WriteFailure<SessionPreview>;
      expect((failure.error as ApiError).requiresSubscription, isTrue,
          reason: 'the builder must be able to tell "shorter, please" from '
              '"you are offline"');
    });
  });

  group('templates', () {
    test('create sends shape fields and decodes the wrapped response',
        () async {
      api.respond('/templates', 201, {
        'template': {
          'id': 't1',
          'user_id': 'u1',
          'name': 'Morning on fear',
          'category_ids': ['cat1'],
          'voice_id': 'grace',
          'is_public': false,
          'share_token': 'tok-1',
        },
        'share_url': 'https://iconfess.app/t/tok-1',
        'deeplink': 'iconfess://t/tok-1',
      });

      final result = await ContentRepository(client, cache).createTemplate(
        name: 'Morning on fear',
        categoryIds: ['cat1'],
        voiceId: 'grace',
      );

      final template = (result as WriteSuccess<SessionTemplate>).value;
      expect(template.id, 't1');
      expect(template.name, 'Morning on fear');
      expect(template.categoryIds, ['cat1']);
      expect(template.shareUrl, 'https://iconfess.app/t/tok-1');
      expect(template.deeplink, 'iconfess://t/tok-1');

      final sent = jsonDecode(api.lastBody!) as Map<String, dynamic>;
      expect(sent['name'], 'Morning on fear');
      expect(sent['category_ids'], ['cat1']);
      expect(sent.containsKey('voice_id'), isTrue);
    });

    test('a missing name is a 400 the UI can show inline', () async {
      api.respond('/templates', 400, {
        'error': 'name and at least one category are required',
      });

      final result = await ContentRepository(client, cache)
          .createTemplate(name: '', categoryIds: ['cat1']);

      expect(result is WriteFailure<SessionTemplate>, isTrue);
    });
  });

  group('downloads', () {
    test('reports licences expiring soon so they can be renewed', () async {
      final soon = DateTime.now().add(const Duration(hours: 12));
      final later = DateTime.now().add(const Duration(days: 30));

      api.respond('/me/downloads', 200, {
        'limit': 500,
        'used': 2,
        'offline_hours_allowed': 168,
        'downloads': [
          {'id': 'd1', 'audio_asset_id': 'a1', 'expires_at': soon.toIso8601String()},
          {'id': 'd2', 'audio_asset_id': 'a2', 'expires_at': later.toIso8601String()},
        ],
      });

      final result = await libraryRepo().downloads();
      final lib = (result as LoadLoaded<DownloadLibrary>).value;

      final expiring = lib.expiringWithin(const Duration(days: 1));
      expect(expiring.map((d) => d.id), equals(['d1']),
          reason: 'renewing before a flight is the difference between '
              'working offline content and none');
    });

    test('an already-expired licence is not reported as expiring', () async {
      final past = DateTime.now().subtract(const Duration(days: 1));
      api.respond('/me/downloads', 200, {
        'downloads': [
          {'id': 'd1', 'audio_asset_id': 'a1', 'expired': true, 'expires_at': past.toIso8601String()},
        ],
      });

      final lib = ((await libraryRepo().downloads()) as LoadLoaded<DownloadLibrary>).value;

      expect(lib.expiringWithin(const Duration(days: 7)), isEmpty,
          reason: 'expired is a different state from expiring');
    });

    test('surfaces the plan limit', () async {
      api.respond('/me/downloads', 200, {'limit': 2, 'used': 2, 'downloads': []});

      final lib = ((await libraryRepo().downloads()) as LoadLoaded<DownloadLibrary>).value;

      expect(lib.atLimit, isTrue);
    });
  });

  group('writes', () {
    test('a partial profile update sends only the changed fields', () async {
      api.respond('/me/profile', 200, {'display_name': 'Grace'});

      await profileRepo().updateProfile(timezone: 'Africa/Lagos');

      final sent = jsonDecode(api.lastBody!) as Map<String, dynamic>;
      expect(sent.keys, equals({'timezone'}),
          reason: 'sending unmentioned fields would blank them');
    });

    test('an explicitly empty value is still sent', () async {
      api.respond('/me/profile', 200, {});

      await profileRepo().updateProfile(bio: '');

      final sent = jsonDecode(api.lastBody!) as Map<String, dynamic>;
      expect(sent.containsKey('bio'), isTrue,
          reason: 'clearing a bio must be distinguishable from not touching it');
    });

    test('writes are never cached optimistically', () async {
      api.respond('/me/profile', 500, {'error': 'boom'});

      final result = await profileRepo().updateProfile(displayName: 'Nope');

      expect(result.succeeded, isFalse);
      expect(await raw.read(CacheKeys.profile), isNull,
          reason: 'claiming success before the server confirms is how a user '
              'believes a change saved when it did not');
    });
  });

  group('models', () {
    test('tolerate missing and wrongly-typed fields', () {
      // An older app must survive a newer server, and vice versa.
      final profile = Profile.fromJson({'display_name': 42, 'bio': null});
      expect(profile.displayName, isEmpty);
      expect(profile.timezone, 'UTC');

      final session = ListeningSession.fromJson({'items': 'not a list'});
      expect(session.items, isEmpty);

      final ents = Entitlements.fromJson(const {});
      expect(ents.isPremium, isFalse,
          reason: 'an unparseable plan must never default to premium');
    });

    test('keep explicit and inferred interests apart', () {
      final interests = Interests.fromJson({
        'explicit': [
          {'category_id': 'healing'}
        ],
        'inferred': [
          {'category_id': 'finance'}
        ],
      });

      expect(interests.explicit, equals(['healing']));
      expect(interests.inferred, equals(['finance']));
      // Merging them would let the UI present a guess as something the user
      // said, which the product rules forbid.
      expect(interests.explicit, isNot(contains('finance')));
    });

    test('SessionItem copyWith preserves existing values unless overridden', () {
      const item = SessionItem(
        id: 'i1',
        confessionId: 'c1',
        title: 'Title',
        status: 'QUEUED',
      );
      final updated = item.copyWith(status: 'PLAYING', position: 2);
      expect(updated.id, 'i1');
      expect(updated.confessionId, 'c1');
      expect(updated.title, 'Title');
      expect(updated.status, 'PLAYING');
      expect(updated.position, 2);
    });
  });

  group('session playback', () {
    test('sessionQueue parses items, counts and progress', () async {
      api.respond('/sessions/s-1/queue', 200, {
        'session_id': 's-1',
        'status': 'ACTIVE',
        'items': [
          {
            'id': 'qi-1',
            'confession_id': 'c-1',
            'title': 'Peace',
            'audio_url': '/media/p.mp3?sig=test',
            'duration_seconds': 60,
            'status': 'PLAYING',
            'position': 0,
          },
          {
            'id': 'qi-2',
            'confession_id': 'c-2',
            'title': 'Joy',
            'audio_url': '/media/j.mp3?sig=test',
            'duration_seconds': 90,
            'status': 'QUEUED',
            'position': 1,
          },
        ],
        'counts': {'PLAYING': 1, 'QUEUED': 1, 'COMPLETED': 0},
        'items_total': 2,
        'items_completed': 0,
        'progress': {
          'session_id': 's-1',
          'queue_item_id': 'qi-1',
          'position_ms': 5000,
          'completed_items': 0,
          'last_updated_at': '2026-09-20T10:00:00Z',
        },
      });

      final repo = ContentRepository(client, cache);
      final loadable = await repo.sessionQueue('s-1');

      final queue = (loadable as LoadLoaded<SessionQueueResponse>).value;
      expect(queue.sessionId, 's-1');
      expect(queue.status, 'ACTIVE');
      expect(queue.items, hasLength(2));
      expect(queue.items[0].isPlayable, isTrue);
      expect(queue.counts['PLAYING'], 1);
      expect(queue.itemsTotal, 2);
      expect(queue.progress, isNotNull);
      expect(queue.progress!.positionMs, 5000);
    });

    test('lifecycle calls start, pause, resume and interrupt', () async {
      api.respond('/sessions/s-1/start', 200, {'id': 's-1', 'status': 'ACTIVE'});
      api.respond('/sessions/s-1/pause', 200, {'id': 's-1', 'status': 'PAUSED'});
      api.respond('/sessions/s-1/resume', 200, {'id': 's-1', 'status': 'ACTIVE'});
      api.respond('/sessions/s-1/interrupt', 200, {'id': 's-1', 'status': 'INTERRUPTED'});

      final repo = ContentRepository(client, cache);
      final start = await repo.startSession('s-1');
      expect((start as WriteSuccess<ListeningSession>).value.status, 'ACTIVE');

      final pause = await repo.pauseSession('s-1');
      expect((pause as WriteSuccess<ListeningSession>).value.status, 'PAUSED');

      final resume = await repo.resumeSession('s-1');
      expect((resume as WriteSuccess<ListeningSession>).value.status, 'ACTIVE');

      final interrupt = await repo.interruptSession('s-1');
      expect((interrupt as WriteSuccess<ListeningSession>).value.status, 'INTERRUPTED');
    });

    test('syncProgress posts progress payload and decodes response', () async {
      api.respond('/sessions/s-1/progress', 200, {
        'applied': true,
        'progress': {
          'session_id': 's-1',
          'queue_item_id': 'qi-1',
          'position_ms': 12000,
          'last_updated_at': '2026-09-20T10:05:00Z',
        },
      });

      final repo = ContentRepository(client, cache);
      final result = await repo.syncProgress(
        's-1',
        positionMs: 12000,
        queueItemId: 'qi-1',
        itemStatus: 'PLAYING',
        deviceId: 'dev-1',
        lastUpdatedAt: '2026-09-20T10:05:00Z',
      );

      final res = (result as WriteSuccess<SyncProgressResponse>).value;
      expect(res.applied, isTrue);
      expect(res.progress.positionMs, 12000);

      final sent = jsonDecode(api.lastBody!) as Map<String, dynamic>;
      expect(sent['position_ms'], 12000);
      expect(sent['queue_item_id'], 'qi-1');
      expect(sent['item_status'], 'PLAYING');
      expect(sent['device_id'], 'dev-1');
      expect(sent['last_updated_at'], '2026-09-20T10:05:00Z');
    });

    test('skip and complete post to their respective endpoints', () async {
      api.respond('/sessions/s-1/skip', 200, {'skipped': 'qi-1', 'advanced': true});
      api.respond('/sessions/s-1/complete', 200, {'status': 'COMPLETED'});

      final repo = ContentRepository(client, cache);
      final skipRes = await repo.skipSessionItem('s-1', 'qi-1');
      expect((skipRes as WriteSuccess<Map<String, dynamic>>).value['skipped'], 'qi-1');

      final compRes = await repo.completeSession('s-1');
      expect((compRes as WriteSuccess<Map<String, dynamic>>).value['status'], 'COMPLETED');
    });
  });

  // -------------------------------------------------------------------------
  // Library (§35-§37, PHASE 27)
  // -------------------------------------------------------------------------

  group('library collections', () {
    test('decodes collections with counts, cover and visibility', () async {
      api.respond('/me/collections', 200, {
        'data': [
          {
            'id': 'col-1',
            'name': 'Morning mercies',
            'description': 'Before the day starts',
            'cover_url': 'https://cdn.example/c.jpg',
            'visibility': 'private',
            'item_count': 3,
          },
          {'id': 'col-2', 'name': 'Unlisted set', 'visibility': 'unlisted', 'item_count': 0},
        ],
      });

      final result = await libraryRepo().collections();
      final collections = (result as LoadLoaded<List<UserCollection>>).value;

      expect(collections, hasLength(2));
      expect(collections.first.name, 'Morning mercies');
      expect(collections.first.itemCount, 3);
      expect(collections.first.coverUrl, 'https://cdn.example/c.jpg');
      expect(collections.first.isPrivate, isTrue);
      expect(collections[1].isPrivate, isFalse);
      expect(collections[1].isEmpty, isTrue);
    });

    test('the listener\'s collections do not share a cache key with the '
        'editorial ones', () async {
      api.respond('/me/collections', 200, {
        'data': [
          {'id': 'mine', 'name': 'Mine', 'item_count': 1},
        ],
      });
      api.respond('/collections', 200, {
        'data': [
          {'id': 'editorial', 'name': 'Featured', 'premium': false},
        ],
      });

      await libraryRepo().collections();
      await ContentRepository(client, cache).collections();

      // Reading the library again must not return the editorial payload. One
      // key for both would hand each surface the other's data.
      final again = await libraryRepo().collections();
      final mine = (again as LoadLoaded<List<UserCollection>>).value;
      expect(mine.single.name, 'Mine');
    });

    test('collection detail carries its items in order', () async {
      api.respond('/me/collections/col-1', 200, {
        'id': 'col-1',
        'name': 'Morning mercies',
        'items': [
          {'id': 'i1', 'confession_id': 'c1', 'title': 'I am held', 'position': 0},
          {'id': 'i2', 'confession_id': 'c2', 'title': '', 'position': 1},
        ],
      });

      final result = await libraryRepo().collection('col-1');
      final collection = (result as LoadLoaded<UserCollection>).value;

      expect(collection.items, hasLength(2));
      expect(collection.items.first.title, 'I am held');
      expect(collection.items.first.resolved, isTrue);
      // An item whose confession no longer resolves comes back with an empty
      // title; the screen renders that as "No longer available" rather than a
      // blank row.
      expect(collection.items[1].resolved, isFalse);
      // item_count was absent, so the honest count is the number of items.
      expect(collection.itemCount, 2);
    });

    test('creating a collection drops the cached list', () async {
      api.respond('/me/collections', 200, {
        'data': [
          {'id': 'col-1', 'name': 'Only one', 'item_count': 0},
        ],
      });

      await libraryRepo().collections();
      expect(await raw.read(CacheKeys.collections), isNotNull);

      await libraryRepo().createCollection('Second');

      // Without this the user creates a collection and the list they are
      // looking at keeps serving the stale copy for the rest of its TTL.
      expect(await raw.read(CacheKeys.collections), isNull);
    });

    test('a failed create leaves the cache intact', () async {
      api.respond('/me/collections', 200, {
        'data': [
          {'id': 'col-1', 'name': 'Only one', 'item_count': 0},
        ],
      });
      await libraryRepo().collections();

      // 400 from the server: nothing changed, so the good cache must survive.
      api.respond('/me/collections', 400, {'code': 'PROFILE_INVALID', 'message': 'no'});
      final result = await libraryRepo().createCollection('');

      expect(result.succeeded, isFalse);
      expect(await raw.read(CacheKeys.collections), isNotNull);
    });

    test('create sends only the fields that were given', () async {
      api.respond('/me/collections', 201, {'id': 'new', 'name': 'Evening'});

      await libraryRepo().createCollection('Evening');
      final sent = jsonDecode(api.lastBody!) as Map<String, dynamic>;

      expect(sent['name'], 'Evening');
      // Visibility is omitted rather than sent empty: the server defaults to
      // private, and sending '' would ask it to validate a value we do not
      // mean.
      expect(sent.containsKey('visibility'), isFalse);
      expect(sent.containsKey('description'), isFalse);
    });
  });

  group('library favourites', () {
    test('decodes resolved titles and flags missing targets', () async {
      api.respond('/me/favorites', 200, {
        'data': [
          {
            'id': 'f1',
            'entity_type': 'confession',
            'entity_id': 'c1',
            'title': 'I am held by grace',
            'subtitle': 'Peace',
          },
          {'id': 'f2', 'entity_type': 'confession', 'entity_id': 'gone', 'missing': true},
        ],
      });

      final result = await libraryRepo().favorites();
      final favorites = (result as LoadLoaded<List<Favorite>>).value;

      expect(favorites.first.displayTitle, 'I am held by grace');
      expect(favorites.first.subtitle, 'Peace');
      expect(favorites.first.missing, isFalse);

      // A favourite whose target is gone must still say something a human can
      // read, never the bare id.
      expect(favorites[1].missing, isTrue);
      expect(favorites[1].displayTitle, 'No longer available');
    });

    test('the type filter is actually sent', () async {
      api.respond('/me/favorites', 200, {'data': []});

      await libraryRepo().favorites(type: 'confession');

      // A filter dropped in transit looks exactly like one that was never
      // requested: the call succeeds and returns rows, just the wrong ones.
      expect(api.queryOf('/me/favorites'), {'type': 'confession'});
    });

    test('filtered favourites are cached separately from the full list', () async {
      api.respond('/me/favorites', 200, {'data': []});

      await libraryRepo().favorites();
      await libraryRepo().favorites(type: 'voice');

      expect(await raw.read(CacheKeys.favorites), isNotNull);
      expect(await raw.read('${CacheKeys.favorites}:voice'), isNotNull);
    });

    test('unfavouriting passes the entity type through', () async {
      api.respond('/me/favorites', 200, {'ok': true});

      await libraryRepo().removeFavorite(entityType: 'category', entityId: 'cat-1');
      final sent = jsonDecode(api.lastBody!) as Map<String, dynamic>;

      // Hard-coding 'confession' here would make a favourited category
      // impossible to remove from the only screen that lists it.
      expect(sent['entity_type'], 'category');
      expect(sent['entity_id'], 'cat-1');
      expect(api.methodOf('/me/favorites'), 'DELETE');
    });

    test('unfavouriting drops both the full and the filtered cache', () async {
      api.respond('/me/favorites', 200, {'data': []});
      await libraryRepo().favorites();
      await libraryRepo().favorites(type: 'confession');

      await libraryRepo().removeFavorite(entityType: 'confession', entityId: 'c1');

      expect(await raw.read(CacheKeys.favorites), isNull);
      expect(await raw.read('${CacheKeys.favorites}:confession'), isNull);
    });

    test('isFavorite matches on the entity id, never the favourite row id',
        () async {
      // The row's own id is a UUID from the same generator as a confession id.
      // Comparing the two, as this did before PHASE 27, lights the heart on
      // the wrong confession.
      api.respond('/me/favorites', 200, {
        'data': [
          {'id': 'conf-42', 'entity_type': 'confession', 'entity_id': 'something-else'},
        ],
      });

      final result = await ContentRepository(client, cache).isFavorite('conf-42');
      expect((result as LoadLoaded<bool>).value, isFalse,
          reason: 'the favourite row id must not be mistaken for the entity id');
    });

    test('isFavorite finds a genuine match and narrows the request', () async {
      api.respond('/me/favorites', 200, {
        'data': [
          {'id': 'f1', 'entity_type': 'confession', 'entity_id': 'conf-42'},
        ],
      });

      final result = await ContentRepository(client, cache).isFavorite('conf-42');
      expect((result as LoadLoaded<bool>).value, isTrue);
      expect(api.queryOf('/me/favorites'), {'type': 'confession'});
    });

    test('favouriting a confession invalidates the library tab cache', () async {
      api.respond('/me/favorites', 200, {'data': []});
      await libraryRepo().favorites();
      expect(await raw.read(CacheKeys.favorites), isNotNull);

      await ContentRepository(client, cache).addFavoriteConfession('c1');

      // The heart is on the confession screen and the list it changes is a
      // tab in the library; without this the user saves something and cannot
      // find it.
      expect(await raw.read(CacheKeys.favorites), isNull);
    });
  });

  group('my confessions', () {
    test('decodes the author\'s own writing, not editorial content', () async {
      api.respond('/me/confessions', 200, {
        'data': [
          {
            'id': 'uc-1',
            'title': 'My own words',
            'text': 'I am kept.',
            'status': 'draft',
            'visibility': 'private',
          },
        ],
      });

      final result = await libraryRepo().myConfessions();
      final mine = (result as LoadLoaded<List<UserConfession>>).value;

      // Decoding this as the editorial Confession model reads short_text and
      // description, neither of which exists here, so every row rendered
      // blank. That is the defect this model exists to close.
      expect(mine.single.text, 'I am kept.');
      expect(mine.single.lead, 'My own words');
      expect(mine.single.isDraft, isTrue);
    });

    test('a titleless draft leads with its opening words', () async {
      api.respond('/me/confessions', 200, {
        'data': [
          {'id': 'uc-2', 'title': '', 'text': 'Short note.', 'status': 'draft'},
        ],
      });

      final mine = ((await libraryRepo().myConfessions())
              as LoadLoaded<List<UserConfession>>)
          .value;
      expect(mine.single.lead, 'Short note.');
    });

    test('a long titleless draft is truncated rather than rendered whole',
        () async {
      final long = 'x' * 200;
      api.respond('/me/confessions', 200, {
        'data': [
          {'id': 'uc-3', 'title': '', 'text': long, 'status': 'draft'},
        ],
      });

      final mine = ((await libraryRepo().myConfessions())
              as LoadLoaded<List<UserConfession>>)
          .value;
      expect(mine.single.lead.length, lessThan(long.length));
      expect(mine.single.lead, endsWith('…'));
    });

    test('only a non-private draft may be offered for review', () async {
      const draftPrivate = UserConfession(id: 'a', status: 'draft', visibility: 'private');
      const draftShared = UserConfession(id: 'b', status: 'draft', visibility: 'shared');
      const submitted = UserConfession(id: 'c', status: 'submitted', visibility: 'public');

      // A private note has nothing to moderate, and a submitted one is already
      // with a reviewer; offering either would be a button that can only fail.
      expect(draftPrivate.canSubmit, isFalse);
      expect(draftShared.canSubmit, isTrue);
      expect(submitted.canSubmit, isFalse);
      expect(submitted.isPending, isTrue);
    });

    test('submitting posts to the submit route and clears the cache', () async {
      api.respond('/me/confessions', 200, {'data': []});
      await libraryRepo().myConfessions();

      api.respond('/me/confessions/uc-1/submit', 200, {
        'id': 'uc-1',
        'status': 'submitted',
        'visibility': 'public',
      });

      final result = await libraryRepo().submitConfession('uc-1');
      final updated = (result as WriteSuccess<UserConfession>).value;

      // "submitted", never "published": the moderator decides, and the client
      // must not imply otherwise.
      expect(updated.status, 'submitted');
      expect(updated.isPublished, isFalse);
      expect(api.callCount('/me/confessions/uc-1/submit'), 1);
      expect(await raw.read(CacheKeys.myConfessions), isNull);
    });

    test('an unparseable status degrades instead of throwing', () async {
      api.respond('/me/confessions', 200, {
        'data': [
          {'id': 'uc-4', 'title': 'T', 'text': 'x', 'status': 42},
        ],
      });

      final mine = ((await libraryRepo().myConfessions())
              as LoadLoaded<List<UserConfession>>)
          .value;
      // An older app talking to a newer server must degrade, not crash.
      expect(mine.single.status, 'draft');
    });
  });

  test('community block action targets the post without sending or exposing an author ID', () async {
    api.respond('/community/posts/post-1/block-author', 201, {
      'blocked': true,
      'already_blocked': false,
    });

    final result = await CommunityRepository(client, cache).blockPostAuthor('post-1');

    expect(result, isA<WriteSuccess<Map<String, dynamic>>>());
    expect(api.callCount('/community/posts/post-1/block-author'), 1);
    expect(api.lastBody, isEmpty);
  });

  test('person reports serialize the typed entity kind', () async {
    api.respond('/reports', 201, {
      'report': {'id': 'r-person', 'entity_type': 'user', 'entity_id': 'target-1'},
      'already_reported': false,
    });

    final result = await ModerationRepository(client, cache).report(
      entityType: ReportableEntityType.user,
      entityId: 'target-1',
      reason: 'repeated harassment',
      detail: 'The same person targeted several posts.',
    );

    expect(result, isA<WriteSuccess<Map<String, dynamic>>>());
    final sent = jsonDecode(api.lastBody!) as Map<String, dynamic>;
    expect(sent, {
      'entity_type': 'user',
      'entity_id': 'target-1',
      'reason': 'repeated harassment',
      'detail': 'The same person targeted several posts.',
    });
  });
}

class _Api {
  _Api._(this._server);

  final HttpServer _server;
  final Map<String, _Reply> _replies = {};
  final Map<String, int> _counts = {};
  String? lastBody;

  /// The query parameters of the most recent request to a path.
  ///
  /// Kept separately from [_counts] because a filter that is silently dropped
  /// on the way out looks identical to one that was never asked for: the call
  /// still succeeds and still returns rows, just the wrong ones.
  final Map<String, Map<String, String>> _lastQuery = {};

  /// The method of the most recent request to a path, so a test can tell a
  /// DELETE that was actually sent from one that was not.
  final Map<String, String> _lastMethod = {};

  int callCount(String path) => _counts[path] ?? 0;

  Map<String, String> queryOf(String path) => _lastQuery[path] ?? const {};

  String? methodOf(String path) => _lastMethod[path];

  String get baseUrl => 'http://127.0.0.1:${_server.port}';

  static Future<_Api> start() async {
    final server = await HttpServer.bind(InternetAddress.loopbackIPv4, 0);
    final api = _Api._(server);
    api._listen();
    return api;
  }

  void respond(String path, int status, Object body) =>
      _replies[path] = _Reply(status, body);

  void _listen() {
    _server.listen((request) async {
      lastBody = await utf8.decoder.bind(request).join();
      _counts[request.uri.path] = (_counts[request.uri.path] ?? 0) + 1;
      _lastQuery[request.uri.path] = request.uri.queryParameters;
      _lastMethod[request.uri.path] = request.method;
      final reply = _replies[request.uri.path] ?? _Reply(404, {'error': 'not found'});

      request.response.statusCode = reply.status;
      request.response.headers.contentType = ContentType.json;
      request.response.write(jsonEncode(reply.body));
      await request.response.close();
    });
  }

  Future<void> stop() => _server.close(force: true);
}

class _Reply {
  _Reply(this.status, this.body);
  final int status;
  final Object body;
}
