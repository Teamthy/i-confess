import 'dart:async';
import 'dart:io';

import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';

/// Loads the app's real fonts (and Roboto) before any test runs.
///
/// Golden tests are only worth their maintenance cost if the pixels mean
/// something, and without a font every glyph renders as a box: the comparison
/// still passes and fails, but a reviewer looking at the image learns nothing
/// and a spacing regression is indistinguishable from a font regression.
///
/// The files are committed rather than read from the SDK's `material_fonts`
/// cache on purpose. That cache is not part of any Flutter contract, and a
/// golden that depends on it is a golden that breaks on a machine that has a
/// slightly different SDK.
Future<void> testExecutable(FutureOr<void> Function() testMain) async {
  await _loadFonts();
  return testMain();
}

Future<void> _loadFonts() async {
  TestWidgetsFlutterBinding.ensureInitialized();

  // Inter and Source Serif 4 ship with the app (assets/fonts), so goldens use
  // the real files. Roboto stays registered for anything that asks for the
  // platform default.
  Future<void> load(String family, List<String> files) async {
    final loader = FontLoader(family);
    for (final f in files) {
      final bytes = File(f).readAsBytesSync();
      loader.addFont(Future.value(ByteData.view(bytes.buffer)));
    }
    await loader.load();
  }

  await load('Roboto', [
    for (final w in const ['Regular', 'Medium', 'Bold']) 'test/fonts/Roboto-$w.ttf',
  ]);
  await load('Inter', [
    for (final w in const ['Regular', 'Medium', 'SemiBold', 'Bold'])
      'assets/fonts/Inter-$w.ttf',
  ]);
  await load('Source Serif 4', [
    for (final w in const ['Regular', 'It', 'Semibold'])
      'assets/fonts/SourceSerif4-$w.ttf',
  ]);
  await load('Montserrat', ['assets/fonts/Montserrat-SemiBold.ttf']);
}
