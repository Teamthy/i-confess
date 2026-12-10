import 'package:flutter/material.dart';

import '../brand/brand_mark.dart';
import '../theme/theme.dart';
import '../theme/tokens.dart';

/// Layout pieces that follow the owner's reference wireframes: flat white
/// pages, light tinted blocks, 12pt corners, two-column photo cards, and
/// chevron lines. Colours come from the brand tokens.

const double wfRadius = 12;

const _categoryPhotos = <String>{
  'breakthrough',
  'business',
  'career',
  'children',
  'confidence',
  'creativity',
  'destiny',
  'direction',
  'discipline',
  'emotional-strength',
  'faith',
  'family',
  'favor',
  'finance',
  'forgiveness',
  'freedom',
  'gratitude',
  'healing',
  'health',
  'hope',
  'identity',
  'joy',
  'leadership',
  'love',
  'marriage',
  'overcoming-fear',
  'parenting',
  'peace',
  'prayer',
  'productivity',
  'protection',
  'provision',
  'purpose',
  'relationships',
  'rest',
  'spiritual-growth',
  'success',
  'wealth',
  'wisdom',
};

/// The bundled photo for a category name, or null when there is none.
String? categoryPhoto(String name) {
  final slug = name
      .toLowerCase()
      .replaceAll(RegExp(r'[^a-z0-9]+'), '-')
      .replaceAll(RegExp(r'^-+|-+$'), '');
  return _categoryPhotos.contains(slug) ? 'assets/images/cat/$slug.jpg' : null;
}

/// A photo, or a tinted block with the mark when there is no photo.
class WfPhoto extends StatelessWidget {
  const WfPhoto({this.asset, super.key});

  final String? asset;

  @override
  Widget build(BuildContext context) {
    final surfaces = AppSurfaces.of(context);
    if (asset != null) {
      return Image.asset(asset!, fit: BoxFit.cover, excludeFromSemantics: true);
    }
    return ColoredBox(
      color: surfaces.border,
      child: Center(
        child: BrandMarkGlyph(
          color: surfaces.primary.withValues(alpha: 0.35),
          size: 34,
        ),
      ),
    );
  }
}

/// The product-style card of the wireframes: photo on top, a title, a meta
/// line on the left and a square action on the right.
class WfCard extends StatelessWidget {
  const WfCard({
    required this.title,
    required this.meta,
    required this.onTap,
    this.photo,
    this.actionIcon = Icons.arrow_forward_rounded,
    super.key,
  });

  final String title;
  final String meta;
  final String? photo;
  final IconData actionIcon;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final surfaces = AppSurfaces.of(context);
    return Semantics(
      button: true,
      label: '$title, $meta',
      excludeSemantics: true,
      child: Material(
        color: surfaces.surfaceRaised,
        shape: RoundedRectangleBorder(
          borderRadius: BorderRadius.circular(wfRadius),
          side: BorderSide(color: surfaces.border),
        ),
        clipBehavior: Clip.antiAlias,
        child: InkWell(
          onTap: onTap,
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              Expanded(child: WfPhoto(asset: photo)),
              Padding(
                padding: const EdgeInsets.fromLTRB(12, 10, 10, 10),
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(
                      title,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: IConfess.bodySm.copyWith(
                        color: surfaces.textPrimary,
                        fontWeight: FontWeight.w600,
                      ),
                    ),
                    const SizedBox(height: 6),
                    Row(
                      children: [
                        Expanded(
                          child: Text(
                            meta,
                            maxLines: 1,
                            overflow: TextOverflow.ellipsis,
                            style: IConfess.caption
                                .copyWith(color: surfaces.textSecondary),
                          ),
                        ),
                        Container(
                          width: 30,
                          height: 30,
                          decoration: BoxDecoration(
                            color: IConfess.colorBrand800,
                            borderRadius: BorderRadius.circular(8),
                          ),
                          child: Icon(
                            actionIcon,
                            size: 16,
                            color: IConfess.colorNeutral0,
                          ),
                        ),
                      ],
                    ),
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

/// A bordered line with a label and a chevron, as on the wireframe profile
/// and settings screens.
class WfLine extends StatelessWidget {
  const WfLine({
    required this.icon,
    required this.label,
    required this.onTap,
    this.detail,
    super.key,
  });

  final IconData icon;
  final String label;
  final String? detail;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final surfaces = AppSurfaces.of(context);
    return InkWell(
      onTap: onTap,
      child: Container(
        constraints: const BoxConstraints(minHeight: 54),
        decoration: BoxDecoration(
          border: Border(bottom: BorderSide(color: surfaces.border)),
        ),
        padding: const EdgeInsets.symmetric(horizontal: 4, vertical: 8),
        child: Row(
          children: [
            Icon(icon, size: 20, color: surfaces.textSecondary),
            const SizedBox(width: IConfess.space3),
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                mainAxisSize: MainAxisSize.min,
                children: [
                  Text(
                    label,
                    style: IConfess.bodySm.copyWith(
                      color: surfaces.textPrimary,
                      fontWeight: FontWeight.w600,
                    ),
                  ),
                  if (detail != null)
                    Text(
                      detail!,
                      style: IConfess.caption
                          .copyWith(color: surfaces.textSecondary),
                    ),
                ],
              ),
            ),
            Icon(Icons.chevron_right_rounded, color: surfaces.textSecondary),
          ],
        ),
      ),
    );
  }
}
