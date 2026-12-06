import 'dart:async';
import 'dart:io';

import '../models/device.dart';
import 'agent_service.dart';

enum DeviceOnlineState { online, offline, unknown }

class DeviceStatus {
  const DeviceStatus({
    required this.state,
    this.detail,
    this.fromAgent = false,
  });

  final DeviceOnlineState state;
  final String? detail;
  final bool fromAgent;
}

/// Online check. Prefer the custom agent's GET /status (also used as wake
/// confirmation). Fall back to a short TCP connect on common ports.
///
/// A RustDesk *client* does not reliably listen on 21118, and Desktop PC's
/// Public firewall currently drops inbound TCP until a rule or Private
/// profile is applied — so "offline" may mean "filtered".
class StatusService {
  StatusService({
    AgentService? agent,
    this.timeout = const Duration(milliseconds: 900),
  }) : agent = agent ?? AgentService();

  final AgentService agent;
  final Duration timeout;

  static const List<int> fallbackPorts = [9843, 22, 3389, 21118];

  Future<DeviceStatus> check(
    Device device, {
    String? agentToken,
    String? agentHmacSecret,
  }) async {
    if (device.agentUrl != null && device.agentUrl!.trim().isNotEmpty) {
      try {
        final result = await agent.status(
          device.agentUrl!.trim(),
          token: agentToken,
          hmacSecret: agentHmacSecret,
          timeout: timeout + const Duration(milliseconds: 400),
        );
        if (result.ok) {
          return DeviceStatus(
            state: DeviceOnlineState.online,
            detail: result.hostname ?? 'agent',
            fromAgent: true,
          );
        }
      } on Exception catch (e) {
        // Fall through to TCP ports; the agent may not be installed yet.
        return _tcpCheck(device, failedAgent: e.toString());
      }
    }
    return _tcpCheck(device);
  }

  Future<DeviceStatus> _tcpCheck(Device device, {String? failedAgent}) async {
    final host = device.ip?.trim();
    if (host == null || host.isEmpty) {
      return DeviceStatus(
        state: DeviceOnlineState.unknown,
        detail: failedAgent ?? 'no IP',
      );
    }
    for (final port in fallbackPorts) {
      if (await _canConnect(host, port)) {
        return DeviceStatus(
          state: DeviceOnlineState.online,
          detail: 'tcp/$port',
        );
      }
    }
    return DeviceStatus(
      state: DeviceOnlineState.offline,
      detail: failedAgent ?? 'no open ports',
    );
  }

  Future<bool> _canConnect(String host, int port) async {
    try {
      final socket = await Socket.connect(host, port, timeout: timeout);
      await socket.close();
      return true;
    } on SocketException {
      return false;
    } on TimeoutException {
      return false;
    } on OSError {
      return false;
    }
  }
}
