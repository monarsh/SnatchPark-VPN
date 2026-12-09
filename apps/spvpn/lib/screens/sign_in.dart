// Sign-in screen: the web .login-card with server, auth key and device name.
import 'package:material_ui/material_ui.dart';

import '../theme/sp_colors.dart';
import '../tunnel/tunnel_controller.dart';
import '../widgets/sp_widgets.dart';

class SignInScreen extends StatefulWidget {
  const SignInScreen({super.key, required this.controller});

  final TunnelController controller;

  @override
  State<SignInScreen> createState() => _SignInScreenState();
}

class _SignInScreenState extends State<SignInScreen> {
  final _server = TextEditingController();
  final _key = TextEditingController();
  final _host = TextEditingController();
  String _error = '';

  @override
  void initState() {
    super.initState();
    _server.text = widget.controller.server;
  }

  @override
  void dispose() {
    _server.dispose();
    _key.dispose();
    _host.dispose();
    super.dispose();
  }

  Future<void> _submit() async {
    setState(() => _error = '');
    if (_server.text.trim().isEmpty || _key.text.trim().isEmpty) {
      setState(() => _error = 'Enter the server and the auth key.');
      return;
    }
    try {
      final msg = await widget.controller.login(_server.text, _key.text, hostname: _host.text);
      if (mounted && msg.isNotEmpty) showSpToast(context, msg, tone: SpTone.ok);
    } catch (e) {
      if (mounted) setState(() => _error = '$e');
    }
  }

  @override
  Widget build(BuildContext context) {
    final busy = widget.controller.busy;
    return Scaffold(
      body: SafeArea(
        child: Center(
          child: SingleChildScrollView(
            padding: const EdgeInsets.all(20),
            child: ConstrainedBox(
              constraints: const BoxConstraints(maxWidth: SpSizes.loginMaxWidth),
              child: Container(
                padding: const EdgeInsets.all(28),
                decoration: BoxDecoration(
                  color: SpColors.bg2,
                  border: Border.all(color: SpColors.border),
                  borderRadius: BorderRadius.circular(SpSizes.radiusModal),
                  boxShadow: SpSizes.shadow,
                ),
                child: AutofillGroup(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.stretch,
                    mainAxisSize: MainAxisSize.min,
                    children: [
                      const Center(child: SpBrand(sub: 'Connect this device', logoHeight: 40)),
                      const SizedBox(height: 24),
                      TextField(
                        key: const Key('signin-server'),
                        controller: _server,
                        keyboardType: TextInputType.url,
                        autofillHints: const [AutofillHints.url],
                        decoration: const InputDecoration(labelText: 'Server', hintText: 'https://vpn.example.com'),
                      ),
                      const SizedBox(height: 14),
                      TextField(
                        key: const Key('signin-key'),
                        controller: _key,
                        obscureText: true,
                        decoration: const InputDecoration(labelText: 'Auth key', hintText: 'spk_...'),
                      ),
                      const SizedBox(height: 14),
                      TextField(
                        key: const Key('signin-host'),
                        controller: _host,
                        decoration: const InputDecoration(labelText: 'Device name (optional)'),
                        onSubmitted: (_) => _submit(),
                      ),
                      if (_error.isNotEmpty) ...[
                        const SizedBox(height: 14),
                        Text(_error, key: const Key('signin-error'), style: const TextStyle(color: SpColors.errText, fontSize: 13)),
                      ],
                      const SizedBox(height: 20),
                      FilledButton(
                        key: const Key('signin-submit'),
                        onPressed: busy ? null : _submit,
                        child: Text(busy ? 'Signing in...' : 'Sign in'),
                      ),
                      const SizedBox(height: 14),
                      const Text(
                        'An admin makes the auth key in the web UI: Auth keys page.',
                        textAlign: TextAlign.center,
                        style: TextStyle(fontSize: 12, color: SpColors.textDim),
                      ),
                    ],
                  ),
                ),
              ),
            ),
          ),
        ),
      ),
    );
  }
}
