import 'api_client.dart';
import 'api_error.dart';
import 'endpoints.dart';
import 'result.dart';

/// Where an account's two-factor sign-in stands (`GET /auth/mfa`).
final class TwoFactorStatus {
  const TwoFactorStatus({
    required this.enabled,
    required this.pending,
    required this.recoveryCodesRemaining,
    required this.trustedDevices,
  });

  factory TwoFactorStatus.fromJson(Map<String, dynamic> json) => TwoFactorStatus(
        enabled: json['enabled'] == true,
        pending: json['pending'] == true,
        recoveryCodesRemaining: (json['recovery_codes_remaining'] as num?)?.toInt() ?? 0,
        trustedDevices: (json['trusted_devices'] as num?)?.toInt() ?? 0,
      );

  final bool enabled;

  /// A setup was started and never confirmed. Starting again issues a new key.
  final bool pending;
  final int recoveryCodesRemaining;

  /// Devices that currently skip the code at sign-in.
  final int trustedDevices;

  /// The web console warns at three or fewer; so does the app.
  bool get recoveryCodesLow => enabled && recoveryCodesRemaining <= 3;
}

/// A started setup (`POST /auth/mfa/begin`): what goes into the authenticator.
final class TwoFactorSetup {
  const TwoFactorSetup({
    required this.secret,
    required this.provisioningUri,
    required this.qrSvg,
    required this.digits,
    required this.periodSeconds,
  });

  factory TwoFactorSetup.fromJson(Map<String, dynamic> json) => TwoFactorSetup(
        secret: json['secret'] as String? ?? '',
        provisioningUri: json['provisioning_uri'] as String? ?? '',
        qrSvg: json['qr_svg'] as String? ?? '',
        digits: (json['digits'] as num?)?.toInt() ?? 6,
        periodSeconds: (json['period_seconds'] as num?)?.toInt() ?? 30,
      );

  /// The base32 key, for typing into an authenticator by hand.
  final String secret;

  /// The `otpauth://` link. Opening it on the phone hands the key straight to
  /// an installed authenticator app, which matters on mobile: you cannot scan
  /// a QR code that is on the screen of the phone doing the scanning.
  final String provisioningUri;

  /// The server-drawn QR code. Empty if the server could not draw it, in which
  /// case the key and the link still work.
  final String qrSvg;
  final int digits;
  final int periodSeconds;

  /// The key in groups of four, the way authenticator apps show it.
  String get groupedSecret {
    final out = StringBuffer();
    for (var i = 0; i < secret.length; i += 4) {
      if (i > 0) out.write(' ');
      out.write(secret.substring(i, i + 4 > secret.length ? secret.length : i + 4));
    }
    return out.toString();
  }

  /// The QR code's dark modules, read from [qrSvg].
  QrModules? get qr => QrModules.parse(qrSvg);
}

/// The dark squares of a server-drawn QR code.
///
/// The server draws the code (internal/mfa/qr.go) so that no client needs a QR
/// library and the key never goes to an online generator. Its SVG is one path
/// of unit squares, `M{x} {y}h1v1h-1z`, inside a `viewBox="0 0 n n"` that
/// already includes the quiet zone. Reading that back is a few lines, which is
/// cheaper and safer than adding an SVG renderer for one image.
final class QrModules {
  const QrModules(this.size, this.dark);

  /// Width and height in modules, quiet zone included.
  final int size;

  /// Dark module coordinates as (x, y).
  final List<(int, int)> dark;

  static final _viewBox = RegExp(r'viewBox="0 0 (\d+) (\d+)"');
  static final _module = RegExp(r'M(\d+) (\d+)h1v1h-1z');

  /// Null when [svg] is empty or not in the server's format.
  static QrModules? parse(String svg) {
    final box = _viewBox.firstMatch(svg);
    if (box == null) return null;
    final size = int.parse(box.group(1)!);
    if (size <= 0 || size != int.parse(box.group(2)!)) return null;
    final dark = <(int, int)>[
      for (final m in _module.allMatches(svg))
        (int.parse(m.group(1)!), int.parse(m.group(2)!)),
    ];
    if (dark.isEmpty || dark.any((p) => p.$1 >= size || p.$2 >= size)) return null;
    return QrModules(size, dark);
  }
}

/// The result of confirming a setup (`POST /auth/mfa/confirm`).
final class TwoFactorConfirmed {
  const TwoFactorConfirmed({required this.recoveryCodes, required this.sessionUpgraded});

  /// Shown once. The server keeps only hashes and cannot show them again.
  final List<String> recoveryCodes;

  /// Whether this sign-in became a two-factor session (password was given and
  /// correct). When false the old session still works, but the next sign-in
  /// asks for a code.
  final bool sessionUpgraded;
}

/// Two-factor sign-in: setup, recovery codes, trusted devices, turning it off.
///
/// Mirrors the web settings (security-settings.tsx). Every call that could let
/// a stolen session take over the account needs something the session alone
/// does not have: confirm upgrades only with the password, new recovery codes
/// need a current code, turning it off needs both.
final class TwoFactorRepository {
  TwoFactorRepository(this.api);

  final ApiClient api;

  Future<WriteResult<T>> _write<T>(
    Future<Map<String, dynamic>> Function() call,
    T Function(Map<String, dynamic>) decode,
  ) async {
    try {
      return WriteResult.success(decode(await call()));
    } on ApiException catch (e) {
      return WriteResult.failure(e);
    }
  }

  Future<WriteResult<TwoFactorStatus>> status() =>
      _write(api.getAuthMfa, TwoFactorStatus.fromJson);

  Future<WriteResult<TwoFactorSetup>> begin() =>
      _write(() => api.postAuthMfaBegin(const {}), TwoFactorSetup.fromJson);

  /// Turns two-factor on with the first code from the authenticator.
  ///
  /// With [password] the server swaps this session for a two-factor one and
  /// returns its token, which is stored here before this returns, so the app
  /// stays signed in without asking for a code straight away.
  Future<WriteResult<TwoFactorConfirmed>> confirm({
    required String code,
    String? password,
  }) async {
    try {
      final json = await api.postAuthMfaConfirm({
        'code': code.trim(),
        if (password != null && password.isNotEmpty) 'password': password,
      });
      final token = json['token'] as String?;
      final upgraded = json['mfa_verified'] == true && token != null && token.isNotEmpty;
      if (upgraded) await api.attachSession(token);
      return WriteResult.success(TwoFactorConfirmed(
        recoveryCodes: _codes(json),
        sessionUpgraded: upgraded,
      ));
    } on ApiException catch (e) {
      return WriteResult.failure(e);
    }
  }

  /// Replaces every recovery code. Needs a current authenticator code (or an
  /// unused recovery code). The old codes stop working at once.
  Future<WriteResult<List<String>>> regenerateRecoveryCodes(String code) =>
      _write(() => api.postAuthMfaRecoveryCodes({'code': code.trim()}), _codes);

  /// Makes every trusted device ask for a code at its next sign-in.
  Future<WriteResult<void>> forgetTrustedDevices() =>
      _write(api.deleteAuthMfaTrustedDevices, (_) {});

  Future<WriteResult<void>> disable({required String password, required String code}) =>
      _write(() => api.postAuthMfaDisable({'password': password, 'code': code.trim()}), (_) {});

  static List<String> _codes(Map<String, dynamic> json) => [
        for (final c in (json['recovery_codes'] as List? ?? const [])) c.toString(),
      ];
}
