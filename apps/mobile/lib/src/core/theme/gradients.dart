import 'package:flutter/painting.dart';

import 'tokens.dart';

/// The two brand gradients the app uses, and nowhere else.
///
/// Both use only the owner's brand palette (navy ramp plus the secondary
/// ink, cobalt and ultramarine), run corner to corner, and are used only on
/// surfaces that should feel premium or invite an action: the home banner, the
/// paywall header and the annual plan. No glows, no rainbow stops, no
/// gradients on text or icons.
abstract final class AppGradients {
  /// Ink through royal navy to cobalt. Home banner and paywall header. The dark
  /// end sits behind the text so white copy keeps its contrast.
  static const LinearGradient brand = LinearGradient(
    begin: Alignment.topLeft,
    end: Alignment.bottomRight,
    colors: [
      IConfess.colorSecondaryInk,
      IConfess.colorBrand700,
      IConfess.colorSecondaryCobalt,
    ],
    stops: [0, 0.55, 1],
  );

  /// Deep navy to ultramarine, for the annual plan card beside the brand gradient.
  static const LinearGradient premium = LinearGradient(
    begin: Alignment.topLeft,
    end: Alignment.bottomRight,
    colors: [IConfess.colorBrand800, IConfess.colorSecondaryUltramarine],
  );
}
