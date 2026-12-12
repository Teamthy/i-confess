import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:iconfess_api/iconfess_api.dart';
import 'package:iconfess/src/features/bible/translation_picker.dart';

BibleTranslation t(String id, String abbr, String name, String code, String language, {bool attribution = false}) =>
    BibleTranslation(
      id: id,
      name: name,
      abbreviation: abbr,
      languageCode: code,
      languageName: language,
      direction: 'ltr',
      copyAllowed: true,
      attributionRequired: attribution,
      attributionText: attribution ? 'Copyright © Biblica, Inc.' : '',
    );

final catalog = [
  t('kjv', 'KJV', 'King James Version', 'en', 'English'),
  t('web', 'WEB', 'World English Bible', 'en', 'English'),
  t('yoruba', 'OYCB', 'Bíbélì Mímọ́ ní Èdè Yorùbá Òde-Òní', 'yo', 'Yorùbá', attribution: true),
  t('igbo', 'BIUO', 'Baịbụlụ Nsọ nʼIgbo Ndị Ugbu a', 'ig', 'Igbo', attribution: true),
  t('hausa', 'BSRK', 'Littafi Mai Tsarki', 'ha', 'Hausa', attribution: true),
  t('lsg', 'LSG', 'Louis Segond 1910', 'fr', 'French'),
];

void main() {
  test('groups keep the API order and put each version under its language', () {
    final groups = groupTranslations(catalog);
    expect(groups.map((g) => g.languageName), ['English', 'Yorùbá', 'Igbo', 'Hausa', 'French']);
    expect(groups.first.translations.map((x) => x.id), ['kjv', 'web']);
  });

  test('search ignores case and tone marks', () {
    expect(groupTranslations(catalog, 'yoruba').single.translations.single.id, 'yoruba');
    expect(groupTranslations(catalog, 'BIBELI').single.translations.single.id, 'yoruba');
    expect(groupTranslations(catalog, 'segond').single.translations.single.id, 'lsg');
    expect(groupTranslations(catalog, 'nothing like this'), isEmpty);
  });

  testWidgets('picker lists every language and returns the tapped translation', (tester) async {
    BibleTranslation? picked;
    await tester.pumpWidget(MaterialApp(home: Builder(builder: (context) => Scaffold(
      body: TextButton(
        onPressed: () async => picked = await showTranslationPicker(context, translations: catalog, title: 'Translation', selectedID: 'kjv'),
        child: const Text('open'),
      ),
    ))));
    await tester.tap(find.text('open'));
    await tester.pumpAndSettle();
    expect(find.text('6 translations · 5 languages'), findsOneWidget);
    expect(find.text('YORÙBÁ'), findsOneWidget);
    await tester.enterText(find.byKey(const Key('translation-search')), 'hausa');
    await tester.pumpAndSettle();
    expect(find.byKey(const Key('translation-kjv')), findsNothing);
    await tester.tap(find.byKey(const Key('translation-hausa')));
    await tester.pumpAndSettle();
    expect(picked?.id, 'hausa');
  });
}
