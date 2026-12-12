import 'package:flutter/material.dart';

/// One best-fit Material icon per category. The web uses the matching Lucide
/// glyphs in web/lib/category-icons.ts; keep the two lists in step.
const Map<String, IconData> _categoryIcons = {
  'breakthrough': Icons.door_front_door_outlined,
  'business': Icons.business_center_outlined,
  'career': Icons.trending_up_rounded,
  'children': Icons.toys_outlined,
  'confidence': Icons.verified_outlined,
  'creativity': Icons.palette_outlined,
  'destiny': Icons.route_outlined,
  'direction': Icons.signpost_outlined,
  'discipline': Icons.fitness_center_rounded,
  'emotional-strength': Icons.anchor_rounded,
  'faith': Icons.church_outlined,
  'family': Icons.family_restroom_rounded,
  'favor': Icons.card_giftcard_rounded,
  'finance': Icons.savings_outlined,
  'forgiveness': Icons.handshake_outlined,
  'freedom': Icons.lock_open_rounded,
  'gratitude': Icons.volunteer_activism_outlined,
  'healing': Icons.healing_outlined,
  'health': Icons.monitor_heart_outlined,
  'hope': Icons.wb_twilight_rounded,
  'identity': Icons.fingerprint_rounded,
  'joy': Icons.sentiment_satisfied_alt_rounded,
  'leadership': Icons.flag_outlined,
  'love': Icons.favorite_border_rounded,
  'marriage': Icons.diamond_outlined,
  'overcoming-fear': Icons.landscape_outlined,
  'parenting': Icons.child_care_rounded,
  'peace': Icons.self_improvement_rounded,
  'prayer': Icons.record_voice_over_outlined,
  'productivity': Icons.checklist_rounded,
  'protection': Icons.shield_outlined,
  'provision': Icons.agriculture_outlined,
  'purpose': Icons.explore_outlined,
  'relationships': Icons.people_outline_rounded,
  'rest': Icons.bedtime_outlined,
  'spiritual-growth': Icons.eco_outlined,
  'success': Icons.emoji_events_outlined,
  'wealth': Icons.paid_outlined,
  'wisdom': Icons.lightbulb_outline_rounded,
};

String _slug(String name) => name
    .toLowerCase()
    .replaceAll(RegExp(r'[^a-z0-9]+'), '-')
    .replaceAll(RegExp(r'^-+|-+$'), '');

/// The icon for a category name or slug; a book when the category is unknown.
IconData categoryIcon(String nameOrSlug) =>
    _categoryIcons[_slug(nameOrSlug)] ?? Icons.menu_book_outlined;
