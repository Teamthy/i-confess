import 'package:flutter/material.dart';
import 'package:iconfess_api/iconfess_api.dart';

/// Translations under one language heading, in the server's picker order.
class TranslationGroup {
  const TranslationGroup(this.languageName, this.translations);
  final String languageName;
  final List<BibleTranslation> translations;
}

/// Groups [translations] by language, keeping the order the API returns them
/// in (the registry puts English first, then Yorùbá, Igbo and Hausa) both for
/// the groups and within each group. [query] matches name, abbreviation or
/// language, ignoring case and tone marks so "yoruba" finds "Yorùbá".
List<TranslationGroup> groupTranslations(List<BibleTranslation> translations, [String query = '']) {
  final needle = foldForSearch(query.trim());
  final groups = <String, List<BibleTranslation>>{};
  for (final t in translations) {
    final language = t.languageName.isNotEmpty ? t.languageName : (t.languageCode.isNotEmpty ? t.languageCode : 'Other');
    if (needle.isNotEmpty &&
        !foldForSearch('${t.name} ${t.abbreviation} $language ${t.languageCode}').contains(needle)) {
      continue;
    }
    groups.putIfAbsent(language, () => []).add(t);
  }
  return [for (final e in groups.entries) TranslationGroup(e.key, List.unmodifiable(e.value))];
}

/// Lower-cases and strips the combining marks and precomposed accents common
/// in the shipped languages (Yorùbá tone marks and under-dots, Igbo, Hausa
/// hooked letters, French, Hungarian, Polish) so a search typed without them
/// still matches.
String foldForSearch(String input) {
  const map = {
    'à': 'a', 'á': 'a', 'â': 'a', 'ã': 'a', 'ä': 'a', 'å': 'a', 'ą': 'a',
    'è': 'e', 'é': 'e', 'ê': 'e', 'ë': 'e', 'ę': 'e', 'ẹ': 'e',
    'ì': 'i', 'í': 'i', 'î': 'i', 'ï': 'i', 'ị': 'i',
    'ò': 'o', 'ó': 'o', 'ô': 'o', 'õ': 'o', 'ö': 'o', 'ő': 'o', 'ọ': 'o',
    'ù': 'u', 'ú': 'u', 'û': 'u', 'ü': 'u', 'ű': 'u', 'ụ': 'u',
    'ç': 'c', 'ć': 'c', 'ł': 'l', 'ń': 'n', 'ñ': 'n', 'ṅ': 'n', 'ś': 's', 'ṣ': 's',
    'ź': 'z', 'ż': 'z', 'ɓ': 'b', 'ɗ': 'd', 'ƙ': 'k', 'ƴ': 'y',
  };
  final out = StringBuffer();
  for (final rune in input.toLowerCase().runes) {
    // Combining diacritical marks (U+0300–U+036F) carry Yorùbá tones when the
    // text is decomposed.
    if (rune >= 0x0300 && rune <= 0x036F) continue;
    final ch = String.fromCharCode(rune);
    out.write(map[ch] ?? ch);
  }
  return out.toString();
}

/// Bottom sheet listing every reviewed translation under language headings,
/// with a search field. Returns the chosen translation, or null.
Future<BibleTranslation?> showTranslationPicker(
  BuildContext context, {
  required List<BibleTranslation> translations,
  required String title,
  String? selectedID,
  Set<String> exclude = const {},
}) {
  return showModalBottomSheet<BibleTranslation>(
    context: context,
    isScrollControlled: true,
    showDragHandle: true,
    builder: (sheetContext) => SafeArea(
      child: SizedBox(
        height: MediaQuery.sizeOf(sheetContext).height * .8,
        child: _TranslationPicker(
          translations: translations.where((t) => !exclude.contains(t.id)).toList(growable: false),
          title: title,
          selectedID: selectedID,
        ),
      ),
    ),
  );
}

class _TranslationPicker extends StatefulWidget {
  const _TranslationPicker({required this.translations, required this.title, this.selectedID});
  final List<BibleTranslation> translations;
  final String title;
  final String? selectedID;

  @override
  State<_TranslationPicker> createState() => _TranslationPickerState();
}

class _TranslationPickerState extends State<_TranslationPicker> {
  String _query = '';

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final groups = groupTranslations(widget.translations, _query);
    final count = widget.translations.length;
    return Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
      Padding(
        padding: const EdgeInsets.fromLTRB(16, 0, 16, 4),
        child: Text(widget.title, style: theme.textTheme.titleLarge),
      ),
      Padding(
        padding: const EdgeInsets.fromLTRB(16, 0, 16, 8),
        child: Text('$count translations · ${groupTranslations(widget.translations).length} languages',
            style: theme.textTheme.bodySmall),
      ),
      Padding(
        padding: const EdgeInsets.fromLTRB(16, 0, 16, 8),
        child: TextField(
          key: const Key('translation-search'),
          decoration: const InputDecoration(
            prefixIcon: Icon(Icons.search),
            hintText: 'Search by name or language',
          ),
          onChanged: (value) => setState(() => _query = value),
        ),
      ),
      Expanded(
        child: groups.isEmpty
            ? const Center(child: Text('No translation matches that search.'))
            : ListView(children: [
                for (final group in groups) ...[
                  Padding(
                    padding: const EdgeInsets.fromLTRB(16, 12, 16, 4),
                    child: Text(group.languageName.toUpperCase(),
                        style: theme.textTheme.labelSmall?.copyWith(letterSpacing: .8, fontWeight: FontWeight.w600)),
                  ),
                  for (final t in group.translations)
                    ListTile(
                      key: Key('translation-${t.id}'),
                      title: Text(t.name, maxLines: 2, overflow: TextOverflow.ellipsis),
                      subtitle: Text(t.attributionRequired ? '${t.abbreviation} · Open licence' : '${t.abbreviation} · Public domain'),
                      trailing: t.id == widget.selectedID ? Icon(Icons.check, color: theme.colorScheme.primary) : null,
                      selected: t.id == widget.selectedID,
                      onTap: () => Navigator.pop(context, t),
                    ),
                  const Divider(height: 1),
                ],
              ]),
      ),
    ]);
  }
}
