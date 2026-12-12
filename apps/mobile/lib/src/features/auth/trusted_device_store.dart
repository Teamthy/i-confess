import 'dart:convert';

import 'package:crypto/crypto.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:iconfess_api/iconfess_api.dart';

import '../../core/di/providers.dart';

/// "Trust this device": the per-account device tokens that skip the code.
///
/// Same rule as the web (web/lib/trusted-device.ts): one token per account,
/// sent only when signing in as that account. Kept in the keystore, never in
/// shared preferences, because a device token is half of a sign-in. The key is
/// a hash of the address so the keystore's key list does not spell out who
/// has signed in on this phone.
class TrustedDeviceStore {
  TrustedDeviceStore(this._storage, {DateTime Function()? now}) : _now = now ?? DateTime.now;

  final SecureStorage _storage;
  final DateTime Function() _now;

  static String keyFor(String email) =>
      'mfa.device.${sha256.convert(utf8.encode(email.trim().toLowerCase())).toString().substring(0, 32)}';

  /// The stored token for [email], or null if there is none or it has expired.
  Future<String?> read(String email) async {
    try {
      final raw = await _storage.read(keyFor(email));
      if (raw == null || raw.isEmpty) return null;
      final json = jsonDecode(raw) as Map<String, dynamic>;
      final until = DateTime.tryParse(json['until'] as String? ?? '');
      if (until != null && until.isBefore(_now())) {
        await forget(email);
        return null;
      }
      final token = json['token'] as String?;
      return token == null || token.isEmpty ? null : token;
    } on Object {
      // A keystore that is locked or a value that does not parse means "ask
      // for the code", never a failed sign-in.
      return null;
    }
  }

  Future<void> save(String email, String token, DateTime? until) async {
    try {
      await _storage.write(
        keyFor(email),
        jsonEncode({'token': token, if (until != null) 'until': until.toUtc().toIso8601String()}),
      );
    } on Object {
      // Not trusting the device is the safe failure.
    }
  }

  Future<void> forget(String email) async {
    try {
      await _storage.delete(keyFor(email));
    } on Object {
      // Nothing to do: the server will ask for a code if the token is stale.
    }
  }
}

final trustedDeviceStoreProvider =
    Provider<TrustedDeviceStore>((ref) => TrustedDeviceStore(ref.watch(secureStorageProvider)));
