import 'package:flutter/painting.dart';

import 'tokens.dart';

/// The two brand gradients the app uses, and nowhere else.
///
/// Both stay inside the navy ramp, run corner to corner, and are used only on
/// surfaces that should feel premium or invite an action: the home banner, the
/// paywall header and the annual plan. No glows, no rainbow stops, no
/// gradients on text or icons.
abstract final class AppGradients {
  /// Deep navy to brand navy. Home banner and paywall header.
  static const LinearGradient brand = LinearGradient(
    begin: Alignment.topLeft,
    end: Alignment.bottomRight,
    colors: [
      IConfess.colorBrand900,
      IConfess.colorBrand700,
      IConfess.colorBrand500,
    ],
    stops: [0, 0.55, 1],
  );

  /// A quieter navy for cards that sit beside the brand gradient.
  static const LinearGradient premium = LinearGradient(
    begin: Alignment.topLeft,
    end: Alignment.bottomRight,
    colors: [IConfess.colorBrand800, IConfess.colorBrand600],
  );
}
