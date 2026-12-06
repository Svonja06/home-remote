import 'package:material_ui/material_ui.dart';

import '../models/device.dart';
import '../services/agent_service.dart';
import '../services/device_store.dart';
import '../services/meshcentral_launcher.dart';
import '../services/rustdesk_launcher.dart';
import '../services/ssh_power_service.dart';
import '../services/status_service.dart';
import '../services/widget_service.dart';
import '../services/wol_service.dart';
import 'device_edit_dialog.dart';

class DeviceListScreen extends StatefulWidget {
  const DeviceListScreen({super.key});

  @override
  State<DeviceListScreen> createState() => _DeviceListScreenState();
}

class _DeviceListScreenState extends State<DeviceListScreen> {
  final _store = DeviceStore();
  final _wol = WolService();
  final _status = StatusService();
  final _agent = AgentService();
  final _ssh = SshPowerService();
  final _rustdesk = RustdeskLauncher();
  final _mesh = MeshcentralLauncher();
  final _widget = WidgetService();

  List<Device> _devices = [];
  final Map<String, DeviceStatus> _statuses = {};
  bool _loading = true;

  @override
  void initState() {
    super.initState();
    _reload();
  }

  Future<void> _reload() async {
    final devices = await _store.load();
    if (!mounted) return;
    setState(() {
      _devices = devices;
      _loading = false;
    });
    await _refreshStatuses();
  }

  Future<void> _refreshStatuses() async {
    for (final device in List<Device>.from(_devices)) {
      final token = await _store.readSecret(DeviceStore.agentTokenKey(device.id));
      final hmac = await _store.readSecret(DeviceStore.agentHmacKey(device.id));
      final status = await _status.check(device, agentToken: token, agentHmacSecret: hmac);
      if (!mounted) return;
      setState(() => _statuses[device.id] = status);
    }
  }

  Future<void> _edit({Device? existing}) async {
    final saved = await showDeviceEditDialog(context, store: _store, existing: existing);
    if (saved == true) await _reload();
  }

  Future<void> _wake(Device device) async {
    try {
      await _wol.wake(device);
      _snack('Magic packet sent to ${device.name}');
      // Give the PC a moment, then use /status as wake confirmation when possible.
      await Future<void>.delayed(const Duration(seconds: 2));
      final token = await _store.readSecret(DeviceStore.agentTokenKey(device.id));
      final hmac = await _store.readSecret(DeviceStore.agentHmacKey(device.id));
      final status = await _status.check(device, agentToken: token, agentHmacSecret: hmac);
      if (!mounted) return;
      setState(() => _statuses[device.id] = status);
    } catch (e) {
      _snack('Wake failed: $e');
    }
  }

  Future<void> _connect(Device device) async {
    switch (device.backend) {
      case RemoteBackend.rustdesk:
        if ((device.rustdeskId ?? '').trim().isEmpty) {
          _snack('Set a RustDesk ID on this device first');
          return;
        }
        final password = await _store.readSecret(DeviceStore.rustdeskPasswordKey(device.id));
        final result = await _rustdesk.connect(device.rustdeskId!, password: password);
        _snack(result.message);
      case RemoteBackend.meshcentral:
        try {
          final ok = await _mesh.open(device);
          if (!ok) _snack('Could not open the MeshCentral URL');
        } catch (e) {
          _snack('MeshCentral: $e');
        }
      case RemoteBackend.none:
        _snack('This device has no remote backend. Use Wake only, or set RustDesk / MeshCentral.');
    }
  }

  Future<void> _power(Device device, String action) async {
    final token = await _store.readSecret(DeviceStore.agentTokenKey(device.id));
    final hmac = await _store.readSecret(DeviceStore.agentHmacKey(device.id));
    final sshPassword = await _store.readSecret(DeviceStore.sshPasswordKey(device.id));
    try {
      if (device.agentUrl != null && device.agentUrl!.trim().isNotEmpty) {
        final url = device.agentUrl!.trim();
        switch (action) {
          case 'shutdown':
            await _agent.shutdown(url, token: token, hmacSecret: hmac);
          case 'reboot':
            await _agent.reboot(url, token: token, hmacSecret: hmac);
          case 'sleep':
            await _agent.sleep(url, token: token, hmacSecret: hmac);
        }
        _snack('${device.name}: $action requested via agent');
        return;
      }
      if (device.sshTarget.isNotEmpty && (device.sshUser ?? '').isNotEmpty) {
        switch (action) {
          case 'shutdown':
            await _ssh.shutdown(device, sshPassword ?? '');
          case 'reboot':
            await _ssh.reboot(device, sshPassword ?? '');
          case 'sleep':
            await _ssh.sleep(device, sshPassword ?? '');
        }
        _snack('${device.name}: $action requested via SSH');
        return;
      }
      _snack('Set an agent URL (preferred) or SSH host/user first');
    } catch (e) {
      _snack('$action failed: $e');
    }
  }

  void _snack(String message) {
    if (!mounted) return;
    ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text(message)));
  }

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      appBar: AppBar(
        title: const Text('Home Remote'),
        actions: [
          IconButton(
            tooltip: 'Refresh status',
            onPressed: _devices.isEmpty ? null : _refreshStatuses,
            icon: const Icon(Icons.refresh),
          ),
        ],
      ),
      floatingActionButton: FloatingActionButton.extended(
        onPressed: () => _edit(),
        icon: const Icon(Icons.add),
        label: const Text('Add device'),
      ),
      body: _loading
          ? const Center(child: CircularProgressIndicator())
          : _devices.isEmpty
              ? const Center(child: Text('No devices yet'))
              : RefreshIndicator(
                  onRefresh: _refreshStatuses,
                  child: ListView.separated(
                    padding: const EdgeInsets.fromLTRB(16, 12, 16, 88),
                    itemCount: _devices.length,
                    separatorBuilder: (_, _) => const SizedBox(height: 10),
                    itemBuilder: (context, index) => _DeviceCard(
                      device: _devices[index],
                      status: _statuses[_devices[index].id],
                      onWake: () => _wake(_devices[index]),
                      onConnect: () => _connect(_devices[index]),
                      onEdit: () => _edit(existing: _devices[index]),
                      onDelete: () async {
                        await _store.delete(_devices[index].id);
                        await _reload();
                      },
                      onPinWidget: () async {
                        await _widget.pin(_devices[index]);
                        _snack('Wake widget updated for ${_devices[index].name}. Add the Home Remote widget from the home screen.');
                      },
                      onPower: (action) => _power(_devices[index], action),
                    ),
                  ),
                ),
    );
  }
}

class _DeviceCard extends StatelessWidget {
  const _DeviceCard({
    required this.device,
    required this.status,
    required this.onWake,
    required this.onConnect,
    required this.onEdit,
    required this.onDelete,
    required this.onPinWidget,
    required this.onPower,
  });

  final Device device;
  final DeviceStatus? status;
  final VoidCallback onWake;
  final VoidCallback onConnect;
  final VoidCallback onEdit;
  final VoidCallback onDelete;
  final VoidCallback onPinWidget;
  final Future<void> Function(String action) onPower;

  Color _dotColor(BuildContext context) {
    switch (status?.state) {
      case DeviceOnlineState.online:
        return const Color(0xFF3DDB8A);
      case DeviceOnlineState.offline:
        return const Color(0xFFFF6B6B);
      case DeviceOnlineState.unknown:
      case null:
        return Theme.of(context).colorScheme.outline;
    }
  }

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    final backendLabel = switch (device.backend) {
      RemoteBackend.rustdesk => 'RustDesk',
      RemoteBackend.meshcentral => 'MeshCentral',
      RemoteBackend.none => 'Wake only',
    };
    return Card(
      child: Padding(
        padding: const EdgeInsets.fromLTRB(16, 14, 8, 12),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(
              children: [
                Container(
                  width: 12,
                  height: 12,
                  decoration: BoxDecoration(
                    color: _dotColor(context),
                    shape: BoxShape.circle,
                  ),
                ),
                const SizedBox(width: 10),
                Expanded(
                  child: Text(device.name, style: Theme.of(context).textTheme.titleMedium),
                ),
                PopupMenuButton<String>(
                  onSelected: (value) {
                    switch (value) {
                      case 'edit':
                        onEdit();
                      case 'widget':
                        onPinWidget();
                      case 'shutdown':
                        onPower('shutdown');
                      case 'reboot':
                        onPower('reboot');
                      case 'sleep':
                        onPower('sleep');
                      case 'delete':
                        onDelete();
                    }
                  },
                  itemBuilder: (context) => const [
                    PopupMenuItem(value: 'edit', child: Text('Edit')),
                    PopupMenuItem(value: 'widget', child: Text('Use on wake widget')),
                    PopupMenuDivider(),
                    PopupMenuItem(value: 'shutdown', child: Text('Shutdown')),
                    PopupMenuItem(value: 'reboot', child: Text('Reboot')),
                    PopupMenuItem(value: 'sleep', child: Text('Sleep')),
                    PopupMenuDivider(),
                    PopupMenuItem(value: 'delete', child: Text('Delete')),
                  ],
                ),
              ],
            ),
            const SizedBox(height: 4),
            Text(
              [
                backendLabel,
                if (device.ip != null && device.ip!.isNotEmpty) device.ip,
                if (device.mac != null && device.mac!.isNotEmpty) device.mac,
                if (status?.detail != null) status!.detail,
              ].join(' · '),
              style: Theme.of(context).textTheme.bodySmall?.copyWith(color: scheme.onSurfaceVariant),
            ),
            const SizedBox(height: 12),
            Row(
              children: [
                FilledButton.tonalIcon(
                  onPressed: Device.isValidMac(device.mac) ? onWake : null,
                  icon: const Icon(Icons.power_settings_new, size: 18),
                  label: const Text('Wake'),
                ),
                const SizedBox(width: 8),
                FilledButton.icon(
                  onPressed: onConnect,
                  icon: const Icon(Icons.cast, size: 18),
                  label: const Text('Connect'),
                ),
              ],
            ),
          ],
        ),
      ),
    );
  }
}
