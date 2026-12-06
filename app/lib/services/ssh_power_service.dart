import 'package:dartssh2/dartssh2.dart';

import '../models/device.dart';

/// Optional SSH fallback for shutdown/reboot/sleep when the custom agent
/// is not installed. Uses dartssh2 and a password from secure storage.
class SshPowerService {
  Future<void> shutdown(Device device, String password) =>
      _run(device, password, windows: 'shutdown /s /t 0 /f', linux: 'systemctl poweroff');

  Future<void> reboot(Device device, String password) =>
      _run(device, password, windows: 'shutdown /r /t 0 /f', linux: 'systemctl reboot');

  Future<void> sleep(Device device, String password) =>
      _run(device, password,
          windows: r'rundll32.exe powrprof.dll,SetSuspendState 0,1,0',
          linux: 'systemctl suspend');

  Future<void> _run(
    Device device,
    String password, {
    required String windows,
    required String linux,
  }) async {
    final host = device.sshTarget;
    final user = device.sshUser?.trim() ?? '';
    if (host.isEmpty || user.isEmpty) {
      throw const FormatException('SSH host and user are required');
    }
    if (password.isEmpty) {
      throw const FormatException('SSH password is not stored');
    }
    final command = device.sshWindowsCommands ? windows : linux;
    final socket = await SSHSocket.connect(
      host,
      device.sshPort,
      timeout: const Duration(seconds: 6),
    );
    final client = SSHClient(
      socket,
      username: user,
      onPasswordRequest: () => password,
    );
    try {
      final session = await client.execute(command);
      await session.done;
    } finally {
      client.close();
    }
  }
}
