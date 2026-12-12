import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:iconfess_api/iconfess_api.dart';
import 'package:url_launcher/url_launcher.dart';

import '../../core/di/providers.dart';
import '../../core/theme/theme.dart';
import '../../core/theme/tokens.dart';
import '../../core/widgets/screen.dart';
import '../../core/widgets/toast.dart';

final twoFactorRepositoryProvider =
    Provider<TwoFactorRepository>((ref) => TwoFactorRepository(ref.watch(apiClientProvider)));

/// Opens an `otpauth://` link in the installed authenticator app. A provider so
/// tests can see the link without a platform plugin. Returns false when no app
/// on the phone takes the link.
final otpauthLauncherProvider = Provider<Future<bool> Function(Uri)>((ref) {
  return (uri) async {
    try {
      return await launchUrl(uri, mode: LaunchMode.externalApplication);
    } on Object {
      return false;
    }
  };
});

/// Two-factor sign-in: the mobile twin of the web security settings
/// (web/components/security-settings.tsx, TwoFactorManager).
///
/// Off: explain, then set up. Setting up: the server-drawn QR code (for an
/// authenticator on another device), an "open in authenticator app" link (for
/// one on this phone, which cannot scan its own screen), and the key to type
/// by hand; then the first code plus the password. On: recovery codes left,
/// making a new set, trusted devices, turning it off.
class TwoFactorScreen extends ConsumerStatefulWidget {
  const TwoFactorScreen({super.key});

  @override
  ConsumerState<TwoFactorScreen> createState() => _TwoFactorScreenState();
}

class _TwoFactorScreenState extends ConsumerState<TwoFactorScreen> {
  TwoFactorStatus? _status;
  String? _loadError;
  TwoFactorSetup? _setup;

  /// Recovery codes being shown right now. Only ever held in memory, and
  /// dropped as soon as the person says they have saved them.
  List<String>? _codes;
  bool _codesAreNewSet = false;

  bool _busy = false;
  String? _error;

  final _code = TextEditingController();
  final _password = TextEditingController();

  TwoFactorRepository get _repo => ref.read(twoFactorRepositoryProvider);

  @override
  void initState() {
    super.initState();
    _load();
  }

  @override
  void dispose() {
    _code.dispose();
    _password.dispose();
    super.dispose();
  }

  Future<void> _load() async {
    setState(() {
      _loadError = null;
      _error = null;
    });
    final result = await _repo.status();
    if (!mounted) return;
    setState(() {
      switch (result) {
        case WriteSuccess(:final value):
          _status = value;
        case WriteFailure(:final error):
          _loadError = _describe(error);
      }
    });
  }

  Future<void> _begin() async {
    setState(() {
      _busy = true;
      _error = null;
    });
    final result = await _repo.begin();
    if (!mounted) return;
    setState(() {
      _busy = false;
      switch (result) {
        case WriteSuccess(:final value):
          _setup = value;
          _code.clear();
          _password.clear();
        case WriteFailure(:final error):
          _error = _describe(error);
      }
    });
  }

  Future<void> _confirm() async {
    final code = _code.text.trim();
    if (code.isEmpty) {
      setState(() => _error = 'Enter the six-digit code your authenticator app shows.');
      return;
    }
    setState(() {
      _busy = true;
      _error = null;
    });
    final result = await _repo.confirm(code: code, password: _password.text);
    if (!mounted) return;
    setState(() {
      _busy = false;
      switch (result) {
        case WriteSuccess(:final value):
          _setup = null;
          _codes = value.recoveryCodes;
          _codesAreNewSet = false;
          _code.clear();
          _password.clear();
        case WriteFailure(:final error):
          _error = _describe(error);
      }
    });
  }

  Future<void> _openInAuthenticator(TwoFactorSetup setup) async {
    final opened = await ref.read(otpauthLauncherProvider)(Uri.parse(setup.provisioningUri));
    if (!opened && mounted) {
      ScaffoldMessenger.of(context).toast(
        'No authenticator app on this phone took the link. Install one, or copy the key.',
        tone: ToastTone.info,
      );
    }
  }

  Future<void> _copy(String text, String what) async {
    await Clipboard.setData(ClipboardData(text: text));
    if (mounted) ScaffoldMessenger.of(context).toast('$what copied', tone: ToastTone.success);
  }

  Future<void> _regenerate() async {
    final answer = await _askForProof(
      title: 'Make new recovery codes',
      message: 'Your old codes stop working straight away. Enter a code from your '
          'authenticator app to confirm.',
      action: 'Make new codes',
    );
    if (answer == null || !mounted) return;
    setState(() => _busy = true);
    final result = await _repo.regenerateRecoveryCodes(answer.code);
    if (!mounted) return;
    setState(() {
      _busy = false;
      switch (result) {
        case WriteSuccess(:final value):
          _codes = value;
          _codesAreNewSet = true;
        case WriteFailure(:final error):
          _error = _describe(error);
      }
    });
  }

  Future<void> _forgetDevices() async {
    final sure = await showDialog<bool>(
      context: context,
      builder: (dialog) => AlertDialog(
        title: const Text('Forget trusted devices?'),
        content: const Text(
            'Every phone and browser you trusted will ask for a code at its next sign-in, this one included.'),
        actions: [
          TextButton(onPressed: () => Navigator.of(dialog).pop(false), child: const Text('Cancel')),
          FilledButton(
            key: const ValueKey('confirm-forget-devices'),
            onPressed: () => Navigator.of(dialog).pop(true),
            child: const Text('Forget them'),
          ),
        ],
      ),
    );
    if (sure != true || !mounted) return;
    setState(() => _busy = true);
    final result = await _repo.forgetTrustedDevices();
    if (!mounted) return;
    setState(() => _busy = false);
    switch (result) {
      case WriteSuccess():
        ScaffoldMessenger.of(context)
            .toast('Every device will ask for a code next time', tone: ToastTone.success);
        await _load();
      case WriteFailure(:final error):
        setState(() => _error = _describe(error));
    }
  }

  Future<void> _disable() async {
    final answer = await _askForProof(
      title: 'Turn off two-factor sign-in',
      message: 'Signing in will only need your password. Enter your password and a code '
          'from your authenticator app (or a recovery code).',
      action: 'Turn off',
      withPassword: true,
      destructive: true,
    );
    if (answer == null || !mounted) return;
    setState(() => _busy = true);
    final result = await _repo.disable(password: answer.password, code: answer.code);
    if (!mounted) return;
    setState(() => _busy = false);
    switch (result) {
      case WriteSuccess():
        ScaffoldMessenger.of(context).toast('Two-factor sign-in is off', tone: ToastTone.info);
        await _load();
      case WriteFailure(:final error):
        setState(() => _error = _describe(error));
    }
  }

  /// Asks for a code (and the password when [withPassword]) in a dialog.
  Future<({String code, String password})?> _askForProof({
    required String title,
    required String message,
    required String action,
    bool withPassword = false,
    bool destructive = false,
  }) =>
      showDialog<({String code, String password})>(
        context: context,
        builder: (_) => _ProofDialog(
          title: title,
          message: message,
          action: action,
          withPassword: withPassword,
          destructive: destructive,
        ),
      );

  static String _describe(ApiException error) => switch (error) {
        NetworkException() => 'You’re offline. Nothing was changed; try again when you’re connected.',
        ApiError(:final code) when code == ErrorCodes.mfaCodeInvalid =>
          'That code isn’t valid. Codes change every 30 seconds; enter the current one.',
        ApiError(:final code) when code == ErrorCodes.invalidCredentials => 'That password isn’t right.',
        ApiError(:final code) when code == ErrorCodes.mfaNotStarted =>
          'That setup expired. Start again to get a new key.',
        ApiError(:final code) when code == ErrorCodes.mfaAlreadyEnabled =>
          'Two-factor sign-in is already on.',
        ApiError(:final isRateLimited) when isRateLimited =>
          'Too many tries. Wait a few minutes, then try again.',
        ApiError(:final message) => message.isEmpty ? 'Something went wrong. Try again.' : message,
      };

  @override
  Widget build(BuildContext context) {
    return AppScaffold(
      title: 'Two-factor sign-in',
      body: Padding(
        padding: const EdgeInsets.symmetric(vertical: IConfess.space4),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            if (_error != null) ...[
              _Notice(key: const ValueKey('two-factor-error'), text: _error!, danger: true),
              const SizedBox(height: IConfess.space4),
            ],
            ..._content(context),
          ],
        ),
      ),
    );
  }

  List<Widget> _content(BuildContext context) {
    if (_codes case final codes?) {
      return [
        _RecoveryCodes(
          codes: codes,
          newSet: _codesAreNewSet,
          onCopy: () => _copy(codes.join('\n'), 'Recovery codes'),
          onDone: () {
            setState(() => _codes = null);
            _load();
          },
        ),
      ];
    }
    if (_setup case final setup?) return _setupSteps(context, setup);
    if (_loadError != null) {
      return [
        _Notice(text: _loadError!, danger: true),
        const SizedBox(height: IConfess.space4),
        OutlinedButton(onPressed: _load, child: const Text('Try again')),
      ];
    }
    final status = _status;
    if (status == null) {
      return const [
        Padding(
          padding: EdgeInsets.all(IConfess.space9),
          child: Center(child: CircularProgressIndicator()),
        ),
      ];
    }
    return status.enabled ? _onView(context, status) : _offView(context, status);
  }

  List<Widget> _offView(BuildContext context, TwoFactorStatus status) => [
        Text('Add a second step to signing in', style: IConfess.subheading),
        const SizedBox(height: IConfess.space2),
        Text(
          'After your password, you’ll enter a six-digit code from an authenticator app '
          '(Google Authenticator, Microsoft Authenticator, 1Password, Authy). Someone who '
          'learns your password still can’t get in.',
          style: IConfess.bodySm.copyWith(color: AppSurfaces.of(context).textSecondary),
        ),
        if (status.pending) ...[
          const SizedBox(height: IConfess.space4),
          const _Notice(text: 'You started setting this up earlier. Starting again gives you a new key.'),
        ],
        const SizedBox(height: IConfess.space6),
        FilledButton.icon(
          key: const ValueKey('two-factor-begin'),
          onPressed: _busy ? null : _begin,
          icon: const Icon(Icons.qr_code_2_rounded),
          label: Text(_busy ? 'Starting…' : 'Set up two-factor sign-in'),
        ),
      ];

  List<Widget> _setupSteps(BuildContext context, TwoFactorSetup setup) {
    final surfaces = AppSurfaces.of(context);
    final qr = setup.qr;
    return [
      Text('1. Add I CONFESS to your authenticator', style: IConfess.subheading),
      const SizedBox(height: IConfess.space2),
      Text(
        'If the app is on this phone, open it with the button. If it is on another device, scan the code.',
        style: IConfess.bodySm.copyWith(color: surfaces.textSecondary),
      ),
      const SizedBox(height: IConfess.space4),
      FilledButton.tonalIcon(
        key: const ValueKey('two-factor-open-app'),
        onPressed: setup.provisioningUri.isEmpty ? null : () => _openInAuthenticator(setup),
        icon: const Icon(Icons.open_in_new_rounded),
        label: const Text('Open in authenticator app'),
      ),
      if (qr != null) ...[
        const SizedBox(height: IConfess.space4),
        Center(child: QrCodeView(modules: qr, size: 200)),
      ],
      const SizedBox(height: IConfess.space4),
      Text('Or type this key', style: IConfess.label.copyWith(color: surfaces.textSecondary)),
      const SizedBox(height: IConfess.space2),
      Row(
        children: [
          Expanded(
            child: SelectableText(
              setup.groupedSecret,
              key: const ValueKey('two-factor-key'),
              style: const TextStyle(fontFamily: 'monospace', fontSize: 16, letterSpacing: 1),
            ),
          ),
          IconButton(
            tooltip: 'Copy key',
            onPressed: () => _copy(setup.secret, 'Key'),
            icon: const Icon(Icons.copy_rounded),
          ),
        ],
      ),
      const SizedBox(height: IConfess.space6),
      Text('2. Enter the code it shows', style: IConfess.subheading),
      const SizedBox(height: IConfess.space4),
      TextField(
        key: const ValueKey('two-factor-code'),
        controller: _code,
        keyboardType: TextInputType.number,
        autofillHints: const [AutofillHints.oneTimeCode],
        maxLength: setup.digits,
        enabled: !_busy,
        decoration: const InputDecoration(labelText: 'Six-digit code', counterText: ''),
      ),
      const SizedBox(height: IConfess.space2),
      TextField(
        key: const ValueKey('two-factor-password'),
        controller: _password,
        obscureText: true,
        autofillHints: const [AutofillHints.password],
        enabled: !_busy,
        onSubmitted: (_) => _confirm(),
        decoration: const InputDecoration(
          labelText: 'Your password',
          helperText: 'Keeps this phone signed in. Leave blank if you sign in with Apple or Google.',
          helperMaxLines: 2,
        ),
      ),
      const SizedBox(height: IConfess.space6),
      FilledButton(
        key: const ValueKey('two-factor-confirm'),
        onPressed: _busy ? null : _confirm,
        child: Text(_busy ? 'Turning on…' : 'Turn on two-factor sign-in'),
      ),
      TextButton(
        onPressed: _busy ? null : () => setState(() => _setup = null),
        child: const Text('Cancel'),
      ),
    ];
  }

  List<Widget> _onView(BuildContext context, TwoFactorStatus status) {
    final surfaces = AppSurfaces.of(context);
    return [
      const _Notice(
        key: ValueKey('two-factor-on'),
        text: 'Two-factor sign-in is on. Signing in needs your password and a code.',
        icon: Icons.verified_user_rounded,
      ),
      const SizedBox(height: IConfess.space6),
      Text('Recovery codes', style: IConfess.subheading),
      const SizedBox(height: IConfess.space2),
      Text(
        '${status.recoveryCodesRemaining} left. Each one gets you in once if you lose your authenticator.',
        key: const ValueKey('two-factor-remaining'),
        style: IConfess.bodySm.copyWith(color: surfaces.textSecondary),
      ),
      if (status.recoveryCodesLow) ...[
        const SizedBox(height: IConfess.space2),
        const _Notice(text: 'You’re running low. Make a new set and save it somewhere safe.', warning: true),
      ],
      const SizedBox(height: IConfess.space4),
      OutlinedButton.icon(
        key: const ValueKey('two-factor-regenerate'),
        onPressed: _busy ? null : _regenerate,
        icon: const Icon(Icons.refresh_rounded),
        label: const Text('Make new recovery codes'),
      ),
      const SizedBox(height: IConfess.space6),
      Text('Trusted devices', style: IConfess.subheading),
      const SizedBox(height: IConfess.space2),
      Text(
        status.trustedDevices == 0
            ? 'No device skips the code. Tick "Trust this device" when you sign in to skip it for 7 days.'
            : '${status.trustedDevices} ${status.trustedDevices == 1 ? 'device skips' : 'devices skip'} the code for now.',
        key: const ValueKey('two-factor-devices'),
        style: IConfess.bodySm.copyWith(color: surfaces.textSecondary),
      ),
      if (status.trustedDevices > 0) ...[
        const SizedBox(height: IConfess.space4),
        OutlinedButton.icon(
          key: const ValueKey('two-factor-forget-devices'),
          onPressed: _busy ? null : _forgetDevices,
          icon: const Icon(Icons.phonelink_erase_rounded),
          label: const Text('Forget trusted devices'),
        ),
      ],
      const SizedBox(height: IConfess.space9),
      TextButton(
        key: const ValueKey('two-factor-disable'),
        style: TextButton.styleFrom(foregroundColor: IConfess.colorSemanticDangerLight),
        onPressed: _busy ? null : _disable,
        child: const Text('Turn off two-factor sign-in'),
      ),
    ];
  }
}

/// A code (and maybe the password) in a dialog. Stateful so its text
/// controllers live exactly as long as the dialog, closing animation included.
class _ProofDialog extends StatefulWidget {
  const _ProofDialog({
    required this.title,
    required this.message,
    required this.action,
    required this.withPassword,
    required this.destructive,
  });

  final String title;
  final String message;
  final String action;
  final bool withPassword;
  final bool destructive;

  @override
  State<_ProofDialog> createState() => _ProofDialogState();
}

class _ProofDialogState extends State<_ProofDialog> {
  final _code = TextEditingController();
  final _password = TextEditingController();

  @override
  void dispose() {
    _code.dispose();
    _password.dispose();
    super.dispose();
  }

  void _submit() {
    if (_code.text.trim().isEmpty) return;
    if (widget.withPassword && _password.text.isEmpty) return;
    Navigator.of(context).pop((code: _code.text.trim(), password: _password.text));
  }

  @override
  Widget build(BuildContext context) => AlertDialog(
        title: Text(widget.title),
        content: SingleChildScrollView(
          child: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              Text(widget.message),
              if (widget.withPassword) ...[
                const SizedBox(height: IConfess.space4),
                TextField(
                  key: const ValueKey('proof-password'),
                  controller: _password,
                  obscureText: true,
                  autofillHints: const [AutofillHints.password],
                  decoration: const InputDecoration(labelText: 'Password'),
                ),
              ],
              const SizedBox(height: IConfess.space4),
              TextField(
                key: const ValueKey('proof-code'),
                controller: _code,
                textCapitalization: TextCapitalization.characters,
                autofillHints: const [AutofillHints.oneTimeCode],
                onSubmitted: (_) => _submit(),
                decoration: const InputDecoration(labelText: 'Code'),
              ),
            ],
          ),
        ),
        actions: [
          TextButton(onPressed: () => Navigator.of(context).pop(), child: const Text('Cancel')),
          FilledButton(
            key: const ValueKey('proof-submit'),
            style: widget.destructive
                ? FilledButton.styleFrom(backgroundColor: IConfess.colorSemanticDangerLight)
                : null,
            onPressed: _submit,
            child: Text(widget.action),
          ),
        ],
      );
}

class _RecoveryCodes extends StatelessWidget {
  const _RecoveryCodes({
    required this.codes,
    required this.newSet,
    required this.onCopy,
    required this.onDone,
  });

  final List<String> codes;
  final bool newSet;
  final VoidCallback onCopy;
  final VoidCallback onDone;

  @override
  Widget build(BuildContext context) {
    final surfaces = AppSurfaces.of(context);
    return Column(
      key: const ValueKey('two-factor-codes'),
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Text(newSet ? 'Your new recovery codes' : 'Two-factor sign-in is on', style: IConfess.subheading),
        const SizedBox(height: IConfess.space2),
        _Notice(
          warning: true,
          text: newSet
              ? 'Your old codes no longer work. Save these now: they are shown once.'
              : 'Save these recovery codes now. They are shown once and can’t be shown again. '
                  'Each one gets you in once if you lose your authenticator.',
        ),
        const SizedBox(height: IConfess.space4),
        Container(
          padding: const EdgeInsets.all(IConfess.space4),
          decoration: BoxDecoration(
            border: Border.all(color: surfaces.textSecondary.withValues(alpha: 0.3)),
            borderRadius: BorderRadius.circular(12),
          ),
          child: Wrap(
            spacing: IConfess.space6,
            runSpacing: IConfess.space2,
            children: [
              for (final code in codes)
                SelectableText(
                  code,
                  style: const TextStyle(fontFamily: 'monospace', fontSize: 15, letterSpacing: 1),
                ),
            ],
          ),
        ),
        const SizedBox(height: IConfess.space4),
        OutlinedButton.icon(
          key: const ValueKey('two-factor-copy-codes'),
          onPressed: onCopy,
          icon: const Icon(Icons.copy_rounded),
          label: const Text('Copy all codes'),
        ),
        const SizedBox(height: IConfess.space2),
        FilledButton(
          key: const ValueKey('two-factor-codes-saved'),
          onPressed: onDone,
          child: const Text('I’ve saved them'),
        ),
      ],
    );
  }
}

class _Notice extends StatelessWidget {
  const _Notice({
    required this.text,
    this.danger = false,
    this.warning = false,
    this.icon,
    super.key,
  });

  final String text;
  final bool danger;
  final bool warning;
  final IconData? icon;

  @override
  Widget build(BuildContext context) {
    final color = danger
        ? IConfess.colorSemanticDangerLight
        : warning
            ? IConfess.colorSemanticWarningLight
            : Theme.of(context).colorScheme.primary;
    return Container(
      padding: const EdgeInsets.all(IConfess.space4),
      decoration: BoxDecoration(
        color: color.withValues(alpha: 0.08),
        borderRadius: BorderRadius.circular(12),
        border: Border.all(color: color.withValues(alpha: 0.3)),
      ),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Icon(
            icon ?? (danger || warning ? Icons.info_outline_rounded : Icons.shield_outlined),
            color: color,
            size: 20,
          ),
          const SizedBox(width: IConfess.space2),
          Expanded(child: Text(text, style: IConfess.bodySm)),
        ],
      ),
    );
  }
}

/// Paints the server-drawn QR code: black squares on white, whatever the
/// theme, because that is what authenticator cameras read most reliably.
class QrCodeView extends StatelessWidget {
  const QrCodeView({required this.modules, this.size = 200, super.key});

  final QrModules modules;
  final double size;

  @override
  Widget build(BuildContext context) {
    return Semantics(
      label: 'QR code for your authenticator app',
      image: true,
      child: Container(
        key: const ValueKey('two-factor-qr'),
        width: size,
        height: size,
        color: IConfess.colorNeutral0,
        child: CustomPaint(painter: _QrPainter(modules)),
      ),
    );
  }
}

class _QrPainter extends CustomPainter {
  _QrPainter(this.modules);

  final QrModules modules;

  @override
  void paint(Canvas canvas, Size size) {
    final cell = size.width / modules.size;
    final paint = Paint()
      ..color = IConfess.colorNeutral950
      ..isAntiAlias = false;
    final path = Path();
    for (final (x, y) in modules.dark) {
      // A hair over one cell, so adjacent squares leave no seams at
      // fractional scales.
      path.addRect(Rect.fromLTWH(x * cell, y * cell, cell + 0.5, cell + 0.5));
    }
    canvas.drawPath(path, paint);
  }

  @override
  bool shouldRepaint(_QrPainter old) => old.modules != modules;
}
