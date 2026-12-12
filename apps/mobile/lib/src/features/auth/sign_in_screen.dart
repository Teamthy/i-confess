import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:iconfess_api/iconfess_api.dart';

import '../../core/routing/routes.dart';
import 'auth_controller.dart';
import 'validators.dart';
import 'widgets/auth_form.dart';
import 'widgets/auth_form_state.dart';

/// Sign in, including the second factor.
///
/// The MFA step lives in this screen rather than on a route of its own, because
/// that is what the API does: `/auth/login` takes the code in the same call, and
/// the server issues no intermediate credential. A separate screen would have to
/// carry the password across a navigation boundary to resend it, which is a
/// secret in a route argument — exactly the thing not to do.
///
/// One detail worth stating, because it is a common bug: the password field here
/// is *not* validated against [PasswordPolicy]. That policy governs passwords
/// being set. Someone whose account predates it may have a six-character
/// password that the server will happily accept, and refusing it here would lock
/// them out of an account they are entitled to.
class SignInScreen extends ConsumerStatefulWidget {
  const SignInScreen({super.key});

  @override
  ConsumerState<SignInScreen> createState() => _SignInScreenState();
}

class _SignInScreenState extends ConsumerState<SignInScreen> with AuthFormState {
  final _email = TextEditingController();
  final _password = TextEditingController();
  final _code = TextEditingController();

  final _emailFocus = FocusNode();
  final _passwordFocus = FocusNode();
  final _codeFocus = FocusNode();

  String? _emailError;
  String? _passwordError;
  String? _codeError;

  /// Set when the server asks for the second factor. Credentials were correct;
  /// the sign-in is simply incomplete, and the wording has to reflect that.
  bool _awaitingCode = false;

  /// The code step takes either an authenticator code or a recovery code. They
  /// get different keyboards: digits for the first, letters for the second, so
  /// the person who has lost their authenticator is not handed a number pad.
  bool _useRecoveryCode = false;

  /// "Trust this device": the next sign-ins on this phone skip the code until
  /// the trust runs out (7 days by default, set on the server).
  bool _trustDevice = false;

  @override
  void dispose() {
    _email.dispose();
    _password.dispose();
    _code.dispose();
    _emailFocus.dispose();
    _passwordFocus.dispose();
    _codeFocus.dispose();
    super.dispose();
  }

  Future<void> _submit() async {
    final emailError = _awaitingCode ? null : AuthValidators.email(_email.text);
    final passwordError = _awaitingCode
        ? null
        : (_password.text.isEmpty ? 'Enter your password.' : null);
    final codeError =
        _awaitingCode ? AuthValidators.secondFactor(_code.text) : null;

    setState(() {
      _emailError = emailError;
      _passwordError = passwordError;
      _codeError = codeError;
    });

    if (emailError != null || passwordError != null || codeError != null) {
      markSubmitted();
      failureFeedback();
      return;
    }

    final outcome = await runGuarded(
      () => ref.read(authControllerProvider.notifier).signIn(
            email: _email.text.trim(),
            password: _password.text,
            code: _awaitingCode ? _code.text.trim() : null,
            trustDevice: _awaitingCode && _trustDevice,
          ),
    );
    if (outcome == null || !mounted) return;

    switch (outcome) {
      case SignedIn():
        context.go(AppRoutes.home);
      case MfaRequired():
        setState(() {
          _awaitingCode = true;
          _codeError = null;
        });
        _codeFocus.requestFocus();
      case SignInFailed(:final error):
        // A wrong code is a field error, not a page-level failure: the email and
        // password were right, and a banner that reads like a failed sign-in
        // sends someone back to change a password that was never wrong.
        if (_awaitingCode && error is ApiError && error.needsSecondFactor) {
          setState(() => _codeError = _useRecoveryCode
              ? 'That recovery code isn’t valid or was already used.'
              : 'That code isn’t valid. Enter the next one.');
          _code.clear();
          _codeFocus.requestFocus();
          failureFeedback();
        } else {
          reportFailure(error);
        }
    }
  }

  @override
  Widget build(BuildContext context) {
    return AutofillGroup(
      child: AuthScaffold(
        title: 'Sign in',
        onBack: () => context.go(AppRoutes.welcome),
        heading: _awaitingCode ? 'One more step' : 'Welcome back',
        subheading: _awaitingCode
            ? (_useRecoveryCode
                ? 'Enter one of the recovery codes you saved when you set up two-factor sign-in. Each works once.'
                : 'Enter the six-digit code from your authenticator app.')
            : 'Sign in to pick up your sessions, your saved confessions and your history.',
        body: [
          if (error != null)
            ErrorBanner(title: error!.title, message: error!.message),

          if (!_awaitingCode) ...[
            AuthTextField(
              label: 'Email',
              controller: _email,
              focusNode: _emailFocus,
              nextFocus: _passwordFocus,
              keyboardType: TextInputType.emailAddress,
              autofillHints: const [AutofillHints.email],
              errorText: submitted ? _emailError : null,
              enabled: !busy,
              onChanged: (_) => _clearFieldError(() => _emailError = null),
            ),
            AuthPasswordField(
              label: 'Password',
              controller: _password,
              focusNode: _passwordFocus,
              // The password is the last field before the button, so "done" on
              // the keyboard submits — no trip to the bottom of the screen.
              onSubmitted: _submit,
              errorText: submitted ? _passwordError : null,
              autofillHints: const [AutofillHints.password],
              enabled: !busy,
            ),
            Row(
              mainAxisAlignment: MainAxisAlignment.spaceBetween,
              children: [
                TextButton(
                  onPressed: busy ? null : _showHelp,
                  child: const Text('Trouble signing in?'),
                ),
                TextButton(
                onPressed: busy
                    ? null
                    : () => context.go(
                          '${AppRoutes.forgotPassword}?email=${Uri.encodeComponent(_email.text.trim())}',
                        ),
                  child: const Text('Forgot your password?'),
                ),
              ],
            ),
          ] else ...[
            AuthTextField(
              // The label is part of the field's key, so switching modes builds
              // a fresh field with the right keyboard.
              label: _useRecoveryCode ? 'Recovery code' : 'Authentication code',
              controller: _code,
              focusNode: _codeFocus,
              onSubmitted: _submit,
              autofillHints: _useRecoveryCode ? null : const [AutofillHints.oneTimeCode],
              keyboardType: _useRecoveryCode ? TextInputType.text : TextInputType.number,
              textCapitalization:
                  _useRecoveryCode ? TextCapitalization.characters : TextCapitalization.none,
              errorText: submitted ? _codeError : null,
              enabled: !busy,
              onChanged: (_) => _clearFieldError(() => _codeError = null),
            ),
            // Its own Material: the auth scaffold paints a background, which
            // would hide the tile's ink.
            Material(
              type: MaterialType.transparency,
              child: CheckboxListTile(
                key: const ValueKey('trust-device'),
                contentPadding: EdgeInsets.zero,
                controlAffinity: ListTileControlAffinity.leading,
                value: _trustDevice,
                onChanged: busy ? null : (v) => setState(() => _trustDevice = v ?? false),
                title: const Text('Trust this device for 7 days'),
                subtitle: const Text('Skip the code on this phone. Leave it off on a shared phone.'),
              ),
            ),
            TextButton(
              key: const ValueKey('toggle-recovery'),
              onPressed: busy
                  ? null
                  : () {
                      setState(() {
                        _useRecoveryCode = !_useRecoveryCode;
                        _code.clear();
                        _codeError = null;
                      });
                      _codeFocus.requestFocus();
                    },
              child: Text(_useRecoveryCode
                  ? 'Use my authenticator app instead'
                  : 'Lost your authenticator? Use a recovery code'),
            ),
            TextButton(
              onPressed: busy
                  ? null
                  : () => setState(() {
                        _awaitingCode = false;
                        _useRecoveryCode = false;
                        _trustDevice = false;
                        _code.clear();
                        _codeError = null;
                      }),
              child: const Text('Use a different account'),
            ),
          ],
        ],
        bottom: PrimaryActionButton(
          label: _awaitingCode ? 'Verify' : 'Sign in',
          busyLabel: _awaitingCode ? 'Verifying' : 'Signing in',
          busy: busy,
          onPressed: _submit,
        ),
      ),
    );
  }

  /// The help sheet: the three reasons people get stuck here, each with the
  /// way out, so nobody has to guess which screen fixes their problem.
  Future<void> _showHelp() async {
    final email = _email.text.trim();
    await showAuthSheet<void>(
      context,
      icon: Icons.support_agent_rounded,
      title: 'Trouble signing in?',
      children: const [
        SheetPoint(
          lead: 'Forgotten password.',
          text: 'We email a link to set a new one. It works once and expires.',
        ),
        SheetPoint(
          lead: 'Lost your authenticator.',
          text: 'After your password, choose "Use a recovery code" and enter one you saved.',
        ),
        SheetPoint(
          lead: 'New here.',
          text: 'Create an account to start your daily sessions.',
        ),
      ],
      actions: [
        Builder(
          builder: (sheet) => PrimaryActionButton(
            label: 'Reset my password',
            onPressed: () {
              Navigator.of(sheet).pop();
              context.go(
                '${AppRoutes.forgotPassword}?email=${Uri.encodeComponent(email)}',
              );
            },
          ),
        ),
        Builder(
          builder: (sheet) => OutlinedButton(
            onPressed: () {
              Navigator.of(sheet).pop();
              context.go(AppRoutes.signUp);
            },
            child: const Text('Create an account'),
          ),
        ),
      ],
    );
  }

  /// Clears one field's error as the listener types, once they have been told
  /// about it.
  ///
  /// Only after a submission attempt: clearing an error that was never shown
  /// costs a rebuild per keystroke for nothing.
  void _clearFieldError(void Function() clear) {
    if (!submitted) return;
    setState(clear);
  }
}
