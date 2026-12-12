import 'package:flutter/material.dart';

import '../brand/brand_mark.dart';
import '../theme/theme.dart';
import '../theme/tokens.dart';
import 'category_icon.dart';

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

/// A tall photo tile with its label at the bottom left, as on the wireframe's
/// category grid.
class WfTile extends StatelessWidget {
  const WfTile({required this.label, required this.onTap, this.photo, this.icon, super.key});

  final String label;
  final String? photo;

  /// A category icon shown in a small white chip, top left. Defaults to the
  /// category's own icon when [label] names one.
  final IconData? icon;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final surfaces = AppSurfaces.of(context);
    final onPhoto = photo != null;
    return Semantics(
      button: true,
      label: label,
      excludeSemantics: true,
      child: ClipRRect(
        borderRadius: BorderRadius.circular(wfRadius),
        child: Stack(
          fit: StackFit.expand,
          children: [
            WfPhoto(asset: photo),
            if (onPhoto)
              DecoratedBox(
                decoration: BoxDecoration(
                  gradient: LinearGradient(
                    begin: Alignment.center,
                    end: Alignment.bottomCenter,
                    colors: [
                      IConfess.colorBrand900.withValues(alpha: 0),
                      IConfess.colorBrand900.withValues(alpha: 0.78),
                    ],
                  ),
                ),
              ),
            Positioned(
              left: 10,
              top: 10,
              child: Container(
                width: 32,
                height: 32,
                decoration: BoxDecoration(
                  color: IConfess.colorNeutral0.withValues(alpha: 0.94),
                  borderRadius: BorderRadius.circular(IConfess.radiusSm),
                ),
                child: Icon(icon ?? categoryIcon(label), size: 18, color: IConfess.colorBrand800),
              ),
            ),
            Positioned(
              left: 12,
              right: 12,
              bottom: 12,
              child: Text(
                label,
                maxLines: 2,
                overflow: TextOverflow.ellipsis,
                style: IConfess.bodySm.copyWith(
                  color: onPhoto ? IConfess.colorNeutral0 : surfaces.textPrimary,
                  fontWeight: FontWeight.w700,
                ),
              ),
            ),
            Material(
              color: Colors.transparent,
              child: InkWell(onTap: onTap),
            ),
          ],
        ),
      ),
    );
  }
}

/// A list row: thumbnail on the left, a title, two lines, and a small action.
class WfRow extends StatelessWidget {
  const WfRow({
    required this.title,
    required this.onTap,
    this.subtitle,
    this.photo,
    this.action = 'Read details',
    this.trailing,
    super.key,
  });

  final String title;
  final String? subtitle;
  final String? photo;
  final String action;
  final Widget? trailing;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final surfaces = AppSurfaces.of(context);
    return Material(
      color: surfaces.surfaceRaised,
      shape: RoundedRectangleBorder(
        borderRadius: BorderRadius.circular(wfRadius),
        side: BorderSide(color: surfaces.border),
      ),
      clipBehavior: Clip.antiAlias,
      child: InkWell(
        onTap: onTap,
        child: IntrinsicHeight(
          child: Row(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              SizedBox(width: 92, child: WfPhoto(asset: photo)),
              Expanded(
                child: Padding(
                  padding: const EdgeInsets.fromLTRB(12, 10, 12, 10),
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(
                        title,
                        maxLines: 2,
                        overflow: TextOverflow.ellipsis,
                        style: IConfess.bodySm.copyWith(
                          color: surfaces.textPrimary,
                          fontWeight: FontWeight.w700,
                        ),
                      ),
                      if (subtitle != null && subtitle!.isNotEmpty) ...[
                        const SizedBox(height: 3),
                        Text(
                          subtitle!,
                          maxLines: 2,
                          overflow: TextOverflow.ellipsis,
                          style: IConfess.caption
                              .copyWith(color: surfaces.textSecondary),
                        ),
                      ],
                      const SizedBox(height: 8),
                      Row(
                        children: [
                          Container(
                            padding: const EdgeInsets.symmetric(
                                horizontal: 10, vertical: 5),
                            decoration: BoxDecoration(
                              color: IConfess.colorBrand800,
                              borderRadius: BorderRadius.circular(6),
                            ),
                            child: Text(
                              action,
                              style: IConfess.label.copyWith(
                                color: IConfess.colorNeutral0,
                                fontWeight: FontWeight.w600,
                              ),
                            ),
                          ),
                          const Spacer(),
                          ?trailing,
                        ],
                      ),
                    ],
                  ),
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }
}
