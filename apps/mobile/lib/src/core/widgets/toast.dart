import 'package:flutter/material.dart';

import '../theme/tokens.dart';

/// What a toast is telling the listener: it worked, it did not, or here is a
/// fact. The tone picks the leading icon and its colour; everything else about
/// a toast (shape, position, type, timing) comes from the theme so every
/// screen's feedback looks and behaves the same.
enum ToastTone { success, error, info }

/// The one toast the app shows. Use it through [ToastMessenger.toast] or pass
/// it to `showSnackBar` directly.
SnackBar appToast(
  String message, {
  ToastTone tone = ToastTone.info,
  SnackBarAction? action,
  Duration? duration,
}) {
  final icon = switch (tone) {
    ToastTone.success => Icons.check_circle_rounded,
    ToastTone.error => Icons.error_rounded,
    ToastTone.info => Icons.info_rounded,
  };
  return SnackBar(
    // Errors stay up a little longer: they usually ask the listener to act.
    duration:
        duration ??
        (tone == ToastTone.error
            ? const Duration(seconds: 6)
            : const Duration(seconds: 4)),
    action: action,
    content: Semantics(
      liveRegion: true,
      child: Row(
        children: [
          // The toast is an inverse surface (dark in light mode, light in
          // dark mode), so the icon takes the variant that reads on it.
          Builder(
            builder: (context) {
              final onDark = Theme.of(context).brightness == Brightness.light;
              final color = switch (tone) {
                ToastTone.success =>
                  onDark
                      ? IConfess.colorSemanticSuccessDark
                      : IConfess.colorSemanticSuccessLight,
                ToastTone.error =>
                  onDark
                      ? IConfess.colorSemanticDangerDark
                      : IConfess.colorSemanticDangerLight,
                ToastTone.info =>
                  onDark ? IConfess.colorBrand200 : IConfess.colorBrand500,
              };
              return Icon(icon, size: 20, color: color);
            },
          ),
          const SizedBox(width: IConfess.space3),
          Expanded(child: Text(message)),
        ],
      ),
    ),
  );
}

/// `messenger.toast('Saved', tone: ToastTone.success)`.
extension ToastMessenger on ScaffoldMessengerState {
  void toast(
    String message, {
    ToastTone tone = ToastTone.info,
    SnackBarAction? action,
  }) {
    hideCurrentSnackBar();
    showSnackBar(appToast(message, tone: tone, action: action));
  }
}
