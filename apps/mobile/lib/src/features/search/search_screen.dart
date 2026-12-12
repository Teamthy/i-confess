import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';

import '../../core/routing/routes.dart';
import '../../core/theme/theme.dart';
import '../../core/theme/tokens.dart';
import '../../core/widgets/screen.dart';
import '../../core/widgets/states.dart';
import 'search_providers.dart';

/// Search screen: full-text search across confessions, categories, collections, voices.
///
/// Uses server search endpoint (LIKE-based MVP, future full-text).
class SearchScreen extends ConsumerStatefulWidget {
  const SearchScreen({super.key});

  @override
  ConsumerState<SearchScreen> createState() => _SearchScreenState();
}

class _SearchScreenState extends ConsumerState<SearchScreen> {
  final _controller = TextEditingController();

  @override
  void dispose() {
    _controller.dispose();
    super.dispose();
  }

  static const _try = ['peace', 'healing', 'provision', 'sleep', 'fear', 'marriage'];
  static const _labels = {
    'confession': 'Confessions',
    'category': 'Areas',
    'collection': 'Collections',
    'voice': 'Voices',
  };

  void _set(String v) {
    _controller.text = v;
    _controller.selection = TextSelection.collapsed(offset: v.length);
    ref.read(searchQueryProvider.notifier).state = v;
    setState(() {});
  }

  @override
  Widget build(BuildContext context) {
    final resultsAsync = ref.watch(searchResultsProvider);
    final surfaces = AppSurfaces.of(context);
    final border = OutlineInputBorder(
      borderRadius: BorderRadius.circular(IConfess.radiusMd),
      borderSide: BorderSide(color: surfaces.border),
    );

    return AppScaffold(
      title: 'Search',
      body: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          TextField(
            controller: _controller,
            autofocus: true,
            textInputAction: TextInputAction.search,
            decoration: InputDecoration(
              hintText: 'Confessions, areas, voices',
              prefixIcon: const Icon(Icons.search_rounded),
              suffixIcon: _controller.text.isNotEmpty
                  ? IconButton(
                      tooltip: 'Clear',
                      icon: const Icon(Icons.close_rounded),
                      onPressed: () => _set(''),
                    )
                  : null,
              filled: true,
              fillColor: surfaces.surface,
              contentPadding: const EdgeInsets.symmetric(vertical: 14),
              border: border,
              enabledBorder: border,
              focusedBorder: border.copyWith(
                borderSide: const BorderSide(color: IConfess.colorSecondaryCobalt, width: 1.5),
              ),
            ),
            onChanged: (v) {
              ref.read(searchQueryProvider.notifier).state = v;
              setState(() {});
            },
          ),
          const SizedBox(height: IConfess.space3),
          SingleChildScrollView(
            scrollDirection: Axis.horizontal,
            child: Row(
              children: [
                for (final type in _labels.keys)
                  Padding(
                    padding: const EdgeInsets.only(right: IConfess.space2),
                    child: FilterChip(
                      label: Text(_labels[type]!),
                      selected: ref.watch(searchTypesProvider).contains(type),
                      showCheckmark: false,
                      onSelected: (selected) {
                        final current = ref.read(searchTypesProvider);
                        ref.read(searchTypesProvider.notifier).state = selected
                            ? [...current, type]
                            : current.where((t) => t != type).toList();
                      },
                    ),
                  ),
              ],
            ),
          ),
          const SizedBox(height: IConfess.space4),
          Expanded(
            child: _controller.text.isEmpty
                ? ListView(
                    children: [
                      Text('TRY',
                          style: IConfess.caption.copyWith(
                              color: surfaces.textSecondary,
                              fontWeight: FontWeight.w600,
                              letterSpacing: 1.2)),
                      const SizedBox(height: IConfess.space2),
                      Wrap(
                        spacing: IConfess.space2,
                        runSpacing: IConfess.space2,
                        children: [
                          for (final t in _try)
                            ActionChip(
                              avatar: Icon(Icons.search_rounded, size: 16, color: surfaces.textSecondary),
                              label: Text(t),
                              onPressed: () => _set(t),
                            ),
                        ],
                      ),
                      const SizedBox(height: IConfess.space6),
                      _Hint(
                        icon: Icons.menu_book_outlined,
                        title: 'Search by what you need',
                        body: 'Type an area of life like \u201cpeace\u201d or a word from a confession. Results update as you type.',
                      ),
                    ],
                  )
                : resultsAsync.when(
                    loading: () => const Center(child: CircularProgressIndicator()),
                    error: (e, _) => EmptyState(
                      icon: Icons.wifi_off_rounded,
                      title: 'Search is unavailable',
                      message: 'Check your connection and try again.',
                      actionLabel: 'Try again',
                      onAction: () => ref.invalidate(searchResultsProvider),
                    ),
                    data: (loadable) {
                      final results = loadable.valueOrNull ?? [];
                      if (results.isEmpty) {
                        return EmptyState(
                          icon: Icons.search_off_rounded,
                          title: 'Nothing matches \u201c${_controller.text}\u201d',
                          message: 'Check the spelling, or try a broader word like \u201chope\u201d or \u201cfamily\u201d.',
                          actionLabel: 'Clear search',
                          onAction: () => _set(''),
                        );
                      }
                      return ListView.separated(
                        itemCount: results.length + 1,
                        separatorBuilder: (_, i) => SizedBox(height: i == 0 ? IConfess.space3 : IConfess.space2),
                        itemBuilder: (context, i) {
                          if (i == 0) {
                            return Text('${results.length} result${results.length == 1 ? '' : 's'}',
                                style: IConfess.caption.copyWith(color: surfaces.textSecondary));
                          }
                          final r = results[i - 1];
                          final open = r.type == 'confession'
                              ? () => context.go(AppRoutes.confessionDetail(r.id))
                              : r.type == 'category'
                                  ? () => context.go(AppRoutes.categoryDetail(r.id))
                                  : null;
                          return Material(
                            color: surfaces.surface,
                            shape: RoundedRectangleBorder(
                              borderRadius: BorderRadius.circular(IConfess.radiusMd),
                              side: BorderSide(color: surfaces.border),
                            ),
                            clipBehavior: Clip.antiAlias,
                            child: InkWell(
                              onTap: open,
                              child: Padding(
                                padding: const EdgeInsets.all(IConfess.space3),
                                child: Row(
                                  children: [
                                    Container(
                                      width: 44,
                                      height: 44,
                                      decoration: BoxDecoration(
                                        color: IConfess.colorBrand100,
                                        borderRadius: BorderRadius.circular(IConfess.radiusMd),
                                      ),
                                      child: IconTheme(
                                        data: const IconThemeData(color: IConfess.colorBrand800, size: 22),
                                        child: _iconForType(r.type),
                                      ),
                                    ),
                                    const SizedBox(width: IConfess.space3),
                                    Expanded(
                                      child: Column(
                                        crossAxisAlignment: CrossAxisAlignment.start,
                                        children: [
                                          Text(r.title,
                                              maxLines: 1,
                                              overflow: TextOverflow.ellipsis,
                                              style: IConfess.label.copyWith(color: surfaces.textPrimary)),
                                          if (r.description.isNotEmpty)
                                            Text(r.description,
                                                maxLines: 1,
                                                overflow: TextOverflow.ellipsis,
                                                style: IConfess.caption.copyWith(color: surfaces.textSecondary)),
                                        ],
                                      ),
                                    ),
                                    const SizedBox(width: IConfess.space2),
                                    Text(_labels[r.type]?.replaceAll(RegExp(r's$'), '') ?? r.type,
                                        style: IConfess.caption.copyWith(color: surfaces.textSecondary)),
                                    if (open != null)
                                      Icon(Icons.chevron_right_rounded, color: surfaces.textSecondary),
                                  ],
                                ),
                              ),
                            ),
                          );
                        },
                      );
                    },
                  ),
          ),
        ],
      ),
    );
  }

  Widget _iconForType(String type) {
    switch (type) {
      case 'confession':
        return const Icon(Icons.menu_book_rounded);
      case 'category':
        return const Icon(Icons.category_rounded);
      case 'collection':
        return const Icon(Icons.collections_rounded);
      case 'voice':
        return const Icon(Icons.record_voice_over_rounded);
      default:
        return const Icon(Icons.search_rounded);
    }
  }
}

class _Hint extends StatelessWidget {
  const _Hint({required this.icon, required this.title, required this.body});
  final IconData icon;
  final String title;
  final String body;

  @override
  Widget build(BuildContext context) {
    final surfaces = AppSurfaces.of(context);
    return Container(
      padding: const EdgeInsets.all(IConfess.space4),
      decoration: BoxDecoration(
        color: surfaces.surface,
        borderRadius: BorderRadius.circular(IConfess.radiusMd),
        border: Border.all(color: surfaces.border),
      ),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Icon(icon, color: IConfess.colorSecondaryCobalt),
          const SizedBox(width: IConfess.space3),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(title, style: IConfess.label.copyWith(color: surfaces.textPrimary)),
                const SizedBox(height: IConfess.space1),
                Text(body, style: IConfess.bodySm.copyWith(color: surfaces.textSecondary, height: 1.5)),
              ],
            ),
          ),
        ],
      ),
    );
  }
}
