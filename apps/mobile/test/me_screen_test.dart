import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:iconfess/src/core/di/providers.dart';
import 'package:iconfess/src/core/theme/theme.dart';
import 'package:iconfess/src/features/me/me_screen.dart';
import 'package:iconfess_api/iconfess_api.dart';
import 'package:shared_preferences/shared_preferences.dart';

import 'support/fake_api_client.dart';

/// The Me tab once the profile has loaded.
///
/// The loaded state had no test, and it was the one that broke: the body is a
/// ListView, and inside AppScaffold's default scroll view it got unbounded
/// height and failed layout, so every signed-in listener saw a grey page.
void main() {
  testWidgets('Me lays out and shows the account once the profile loads', (tester) async {
    tester.view.physicalSize = const Size(1170, 2532);
    tester.view.devicePixelRatio = 3.0;
    addTearDown(tester.view.reset);

    SharedPreferences.setMockInitialValues({});
    final prefs = await SharedPreferences.getInstance();
    final tokens = InMemoryTokenStore();
    final api = FakeApiClient(tokens: tokens);
    api.respond('/me/bootstrap', {
      'user': {'id': 'u1', 'email': 'ada@example.com', 'display_name': 'Ada Obi'},
      'profile': {'display_name': 'Ada Obi'},
      'preferences': <String, dynamic>{},
      'entitlements': {'plan': 'free', 'max_session_seconds': 900},
      'interests': ['healing'],
    });

    await tester.pumpWidget(
      ProviderScope(
        overrides: [
          sharedPreferencesProvider.overrideWithValue(prefs),
          tokenStoreProvider.overrideWithValue(tokens),
          apiClientProvider.overrideWithValue(api),
        ],
        child: MaterialApp(
          theme: AppTheme.discovery(Brightness.light),
          home: const MeScreen(),
        ),
      ),
    );
    await tester.pumpAndSettle();

    expect(tester.takeException(), isNull);
    expect(find.text('Ada Obi'), findsOneWidget);
    expect(find.text('Free'), findsOneWidget);
    expect(find.text('15 min'), findsOneWidget);
  });
}
