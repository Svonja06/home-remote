import 'package:material_ui/material_ui.dart';

import '../models/device.dart';
import '../services/device_store.dart';

Future<bool?> showDeviceEditDialog(
  BuildContext context, {
  required DeviceStore store,
  Device? existing,
}) {
  return showDialog<bool>(
    context: context,
    barrierDismissible: false,
    builder: (context) => DeviceEditDialog(store: store, existing: existing),
  );
}

class DeviceEditDialog extends StatefulWidget {
  const DeviceEditDialog({super.key, required this.store, this.existing});

  final DeviceStore store;
  final Device? existing;

  @override
  State<DeviceEditDialog> createState() => _DeviceEditDialogState();
}

class _DeviceEditDialogState extends State<DeviceEditDialog> {
  final _formKey = GlobalKey<FormState>();
  late final TextEditingController _name;
  late final TextEditingController _mac;
  late final TextEditingController _ip;
  late final TextEditingController _broadcast;
  late final TextEditingController _rustdeskId;
  late final TextEditingController _rustdeskPassword;
  late final TextEditingController _meshNodeId;
  late final TextEditingController _meshServerUrl;
  late final TextEditingController _agentUrl;
  late final TextEditingController _agentToken;
  late final TextEditingController _agentHmac;
  late final TextEditingController _sshHost;
  late final TextEditingController _sshUser;
  late final TextEditingController _sshPort;
  late final TextEditingController _sshPassword;
  late RemoteBackend _backend;
  bool _sshWindows = false;
  bool _loadingSecrets = true;

  @override
  void initState() {
    super.initState();
    final d = widget.existing;
    _name = TextEditingController(text: d?.name ?? '');
    _mac = TextEditingController(text: d?.mac ?? '');
    _ip = TextEditingController(text: d?.ip ?? '');
    _broadcast = TextEditingController(text: d?.broadcast ?? '');
    _rustdeskId = TextEditingController(text: d?.rustdeskId ?? '');
    _rustdeskPassword = TextEditingController();
    _meshNodeId = TextEditingController(text: d?.meshNodeId ?? '');
    _meshServerUrl = TextEditingController(text: d?.meshServerUrl ?? '');
    _agentUrl = TextEditingController(text: d?.agentUrl ?? '');
    _agentToken = TextEditingController();
    _agentHmac = TextEditingController();
    _sshHost = TextEditingController(text: d?.sshHost ?? '');
    _sshUser = TextEditingController(text: d?.sshUser ?? '');
    _sshPort = TextEditingController(text: '${d?.sshPort ?? 22}');
    _sshPassword = TextEditingController();
    _backend = d?.backend ?? RemoteBackend.rustdesk;
    _sshWindows = d?.sshWindowsCommands ?? false;
    _loadSecrets();
  }

  Future<void> _loadSecrets() async {
    final d = widget.existing;
    if (d != null) {
      _rustdeskPassword.text =
          await widget.store.readSecret(DeviceStore.rustdeskPasswordKey(d.id)) ?? '';
      _agentToken.text = await widget.store.readSecret(DeviceStore.agentTokenKey(d.id)) ?? '';
      _agentHmac.text = await widget.store.readSecret(DeviceStore.agentHmacKey(d.id)) ?? '';
      _sshPassword.text = await widget.store.readSecret(DeviceStore.sshPasswordKey(d.id)) ?? '';
    }
    if (mounted) setState(() => _loadingSecrets = false);
  }

  @override
  void dispose() {
    for (final c in [
      _name, _mac, _ip, _broadcast, _rustdeskId, _rustdeskPassword, _meshNodeId,
      _meshServerUrl, _agentUrl, _agentToken, _agentHmac, _sshHost, _sshUser,
      _sshPort, _sshPassword,
    ]) {
      c.dispose();
    }
    super.dispose();
  }

  Future<void> _save() async {
    if (!_formKey.currentState!.validate()) return;
    final existing = widget.existing;
    final id = existing?.id ?? DeviceStore.newId();
    final device = Device(
      id: id,
      name: _name.text.trim(),
      mac: _emptyToNull(_mac.text),
      ip: _emptyToNull(_ip.text),
      broadcast: _emptyToNull(_broadcast.text),
      backend: _backend,
      rustdeskId: _emptyToNull(_rustdeskId.text),
      meshNodeId: _emptyToNull(_meshNodeId.text),
      meshServerUrl: _emptyToNull(_meshServerUrl.text),
      agentUrl: _emptyToNull(_agentUrl.text),
      sshHost: _emptyToNull(_sshHost.text),
      sshUser: _emptyToNull(_sshUser.text),
      sshPort: int.tryParse(_sshPort.text.trim()) ?? 22,
      sshWindowsCommands: _sshWindows,
    );
    await widget.store.upsert(device);
    await widget.store.writeSecret(DeviceStore.rustdeskPasswordKey(id), _rustdeskPassword.text);
    await widget.store.writeSecret(DeviceStore.agentTokenKey(id), _agentToken.text);
    await widget.store.writeSecret(DeviceStore.agentHmacKey(id), _agentHmac.text);
    await widget.store.writeSecret(DeviceStore.sshPasswordKey(id), _sshPassword.text);
    if (mounted) Navigator.of(context).pop(true);
  }

  String? _emptyToNull(String value) {
    final t = value.trim();
    return t.isEmpty ? null : t;
  }

  @override
  Widget build(BuildContext context) {
    return AlertDialog(
      title: Text(widget.existing == null ? 'Add device' : 'Edit ${widget.existing!.name}'),
      content: SizedBox(
        width: 420,
        child: _loadingSecrets
            ? const Padding(
                padding: EdgeInsets.all(24),
                child: Center(child: CircularProgressIndicator()),
              )
            : Form(
                key: _formKey,
                child: SingleChildScrollView(
                  child: Column(
                    mainAxisSize: MainAxisSize.min,
                    children: [
                      TextFormField(
                        controller: _name,
                        decoration: const InputDecoration(labelText: 'Name'),
                        validator: (v) => (v == null || v.trim().isEmpty) ? 'Required' : null,
                      ),
                      TextFormField(
                        controller: _mac,
                        decoration: const InputDecoration(
                          labelText: 'MAC',
                          hintText: 'AA:BB:CC:DD:EE:FF',
                        ),
                        validator: (v) {
                          if (v == null || v.trim().isEmpty) return null;
                          return Device.isValidMac(v) ? null : 'Use AA:BB:CC:DD:EE:FF or dashes';
                        },
                      ),
                      TextFormField(
                        controller: _ip,
                        decoration: const InputDecoration(labelText: 'IP', hintText: '192.168.1.50'),
                      ),
                      TextFormField(
                        controller: _broadcast,
                        decoration: const InputDecoration(
                          labelText: 'Broadcast',
                          hintText: '192.168.1.255',
                        ),
                      ),
                      const SizedBox(height: 12),
                      DropdownButtonFormField<RemoteBackend>(
                        // ignore: deprecated_member_use
                        value: _backend,
                        decoration: const InputDecoration(labelText: 'Backend'),
                        items: const [
                          DropdownMenuItem(value: RemoteBackend.rustdesk, child: Text('RustDesk (default)')),
                          DropdownMenuItem(value: RemoteBackend.meshcentral, child: Text('MeshCentral')),
                          DropdownMenuItem(value: RemoteBackend.none, child: Text('None (Wake only)')),
                        ],
                        onChanged: (v) => setState(() => _backend = v ?? RemoteBackend.rustdesk),
                      ),
                      if (_backend == RemoteBackend.rustdesk) ...[
                        TextFormField(
                          controller: _rustdeskId,
                          decoration: const InputDecoration(labelText: 'RustDesk ID'),
                        ),
                        TextFormField(
                          controller: _rustdeskPassword,
                          decoration: const InputDecoration(labelText: 'RustDesk password'),
                          obscureText: true,
                        ),
                      ],
                      if (_backend == RemoteBackend.meshcentral) ...[
                        TextFormField(
                          controller: _meshServerUrl,
                          decoration: const InputDecoration(
                            labelText: 'MeshCentral server URL',
                            hintText: 'https://host:8443',
                          ),
                        ),
                        TextFormField(
                          controller: _meshNodeId,
                          decoration: const InputDecoration(labelText: 'MeshCentral node id'),
                        ),
                      ],
                      const SizedBox(height: 8),
                      TextFormField(
                        controller: _agentUrl,
                        decoration: const InputDecoration(
                          labelText: 'Agent URL',
                          hintText: 'http://host:9843',
                        ),
                      ),
                      TextFormField(
                        controller: _agentToken,
                        decoration: const InputDecoration(labelText: 'Agent token'),
                        obscureText: true,
                      ),
                      TextFormField(
                        controller: _agentHmac,
                        decoration: const InputDecoration(labelText: 'Agent HMAC secret (optional)'),
                        obscureText: true,
                      ),
                      TextFormField(
                        controller: _sshHost,
                        decoration: const InputDecoration(labelText: 'SSH host (optional)'),
                      ),
                      TextFormField(
                        controller: _sshUser,
                        decoration: const InputDecoration(labelText: 'SSH user'),
                      ),
                      TextFormField(
                        controller: _sshPort,
                        decoration: const InputDecoration(labelText: 'SSH port'),
                        keyboardType: TextInputType.number,
                      ),
                      TextFormField(
                        controller: _sshPassword,
                        decoration: const InputDecoration(labelText: 'SSH password'),
                        obscureText: true,
                      ),
                      SwitchListTile(
                        contentPadding: EdgeInsets.zero,
                        title: const Text('SSH uses Windows commands'),
                        value: _sshWindows,
                        onChanged: (v) => setState(() => _sshWindows = v),
                      ),
                    ],
                  ),
                ),
              ),
      ),
      actions: [
        TextButton(onPressed: () => Navigator.pop(context, false), child: const Text('Cancel')),
        FilledButton(onPressed: _loadingSecrets ? null : _save, child: const Text('Save')),
      ],
    );
  }
}
