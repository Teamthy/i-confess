import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:iconfess/src/core/di/providers.dart';
import 'package:iconfess/src/core/theme/theme.dart';
import 'package:iconfess/src/features/settings/two_factor_screen.dart';
import 'package:iconfess_api/iconfess_api.dart';

import '../../support/fake_api_client.dart';

/// The two-factor settings screen, driven against the real repository with a
/// scripted transport, so what is asserted is what the app actually sends.
void main() {
  late InMemoryTokenStore tokens;
  late FakeApiClient api;
  late List<Uri> opened;

  setUp(() {
    tokens = InMemoryTokenStore();
    api = FakeApiClient(tokens: tokens);
    opened = [];
  });

  Future<void> pump(WidgetTester tester) async {
    tester.view.physicalSize = const Size(1170, 2532);
    tester.view.devicePixelRatio = 3;
    addTearDown(tester.view.reset);
    await tester.pumpWidget(
      ProviderScope(
        overrides: [
          apiClientProvider.overrideWithValue(api),
          otpauthLauncherProvider.overrideWithValue((uri) async {
            opened.add(uri);
            return true;
          }),
        ],
        child: MaterialApp(
          theme: AppTheme.discovery(Brightness.light),
          home: const TwoFactorScreen(),
        ),
      ),
    );
    await tester.pumpAndSettle();
  }

  Future<void> tapKey(WidgetTester tester, String key) async {
    final finder = find.byKey(ValueKey(key));
    await tester.ensureVisible(finder);
    await tester.pumpAndSettle();
    await tester.tap(finder);
    await tester.pumpAndSettle();
  }

  const svg = '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 29 29">'
      '<rect width="29" height="29" fill="#fff"/><path fill="#000" d="M4 4h1v1h-1zM5 5h1v1h-1z"/></svg>';

  testWidgets('setup: QR, key, authenticator link, then code + password shows recovery codes once',
      (tester) async {
    await tokens.save('plain-session');
    api.respond('/auth/mfa', {'enabled': false, 'pending': false});
    api.respond('/auth/mfa/begin', {
      'secret': 'JBSWY3DPEHPK3PXP',
      'provisioning_uri': 'otpauth://totp/I%20CONFESS:grace?secret=JBSWY3DPEHPK3PXP',
      'qr_svg': svg,
      'digits': 6,
      'period_seconds': 30,
    });
    await pump(tester);

    await tapKey(tester, 'two-factor-begin');
    expect(find.byKey(const ValueKey('two-factor-qr')), findsOneWidget);
    expect(find.text('JBSW Y3DP EHPK 3PXP'), findsOneWidget);

    await tapKey(tester, 'two-factor-open-app');
    expect(opened.single.scheme, 'otpauth');

    api.respond('/auth/mfa/confirm', {
      'enabled': true,
      'recovery_codes': ['AAAA-BBBB-CCCC', 'DDDD-EEEE-FFFF'],
      'token': 'mfa-session',
      'mfa_verified': true,
    });
    await tester.enterText(find.byKey(const ValueKey('two-factor-code')), '123456');
    await tester.enterText(find.byKey(const ValueKey('two-factor-password')), 'correct horse');
    await tapKey(tester, 'two-factor-confirm');

    expect(api.bodyOf('/auth/mfa/confirm'), {'code': '123456', 'password': 'correct horse'});
    expect(await tokens.read(), 'mfa-session', reason: 'the upgraded session replaces the old one');
    expect(find.text('AAAA-BBBB-CCCC'), findsOneWidget);
    expect(find.text('DDDD-EEEE-FFFF'), findsOneWidget);

    api.respond('/auth/mfa', {
      'enabled': true,
      'recovery_codes_remaining': 2,
      'trusted_devices': 0,
    });
    await tapKey(tester, 'two-factor-codes-saved');
    expect(find.text('AAAA-BBBB-CCCC'), findsNothing, reason: 'codes are shown once');
    expect(find.byKey(const ValueKey('two-factor-on')), findsOneWidget);
  });

  testWidgets('a wrong first code keeps the setup open with a clear message', (tester) async {
    api.respond('/auth/mfa', {'enabled': false});
    api.respond('/auth/mfa/begin', {'secret': 'JBSWY3DP', 'provisioning_uri': 'otpauth://x', 'qr_svg': ''});
    await pump(tester);
    await tapKey(tester, 'two-factor-begin');
    expect(find.byKey(const ValueKey('two-factor-qr')), findsNothing,
        reason: 'no QR from the server means no QR drawn, but the key still shows');

    api.respondWith('/auth/mfa/confirm',
        const ApiError(status: 401, code: ErrorCodes.mfaCodeInvalid, message: 'that code is not valid'));
    await tester.enterText(find.byKey(const ValueKey('two-factor-code')), '000000');
    await tapKey(tester, 'two-factor-confirm');

    expect(find.textContaining('That code isn’t valid'), findsOneWidget);
    expect(find.byKey(const ValueKey('two-factor-code')), findsOneWidget);
  });

  testWidgets('on: low codes warning, regenerate with a code, forget devices, turn off', (tester) async {
    api.respond('/auth/mfa', {'enabled': true, 'recovery_codes_remaining': 2, 'trusted_devices': 2});
    await pump(tester);

    expect(find.textContaining('running low'), findsOneWidget);
    expect(find.text('2 devices skip the code for now.'), findsOneWidget);

    api.respond('/auth/mfa/recovery-codes', {'recovery_codes': ['NEW1-NEW1', 'NEW2-NEW2']});
    await tapKey(tester, 'two-factor-regenerate');
    await tester.enterText(find.byKey(const ValueKey('proof-code')), '654321');
    await tapKey(tester, 'proof-submit');
    expect(api.bodyOf('/auth/mfa/recovery-codes'), {'code': '654321'});
    expect(find.text('NEW1-NEW1'), findsOneWidget);
    expect(find.text('Your new recovery codes'), findsOneWidget);
    await tapKey(tester, 'two-factor-codes-saved');

    api.respond('/auth/mfa/trusted-devices', {'message': 'ok'});
    await tapKey(tester, 'two-factor-forget-devices');
    api.respond('/auth/mfa', {'enabled': true, 'recovery_codes_remaining': 10, 'trusted_devices': 0});
    await tapKey(tester, 'confirm-forget-devices');
    expect(api.calls.any((c) => c.method == 'DELETE' && c.path == '/auth/mfa/trusted-devices'), isTrue);
    expect(find.byKey(const ValueKey('two-factor-forget-devices')), findsNothing);

    api.respond('/auth/mfa/disable', {'message': 'two-factor authentication disabled'});
    await tapKey(tester, 'two-factor-disable');
    await tester.enterText(find.byKey(const ValueKey('proof-password')), 'correct horse');
    await tester.enterText(find.byKey(const ValueKey('proof-code')), '111222');
    api.respond('/auth/mfa', {'enabled': false});
    await tapKey(tester, 'proof-submit');
    expect(api.bodyOf('/auth/mfa/disable'), {'password': 'correct horse', 'code': '111222'});
    expect(find.byKey(const ValueKey('two-factor-begin')), findsOneWidget);
  });
}
