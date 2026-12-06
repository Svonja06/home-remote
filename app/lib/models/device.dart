enum RemoteBackend {
  rustdesk,
  meshcentral,
  none;

  static RemoteBackend fromName(String? value) {
    return RemoteBackend.values.firstWhere(
      (item) => item.name == value,
      orElse: () => RemoteBackend.rustdesk,
    );
  }
}

class Device {
  Device({
    required this.id,
    required this.name,
    this.mac,
    this.ip,
    this.broadcast,
    this.backend = RemoteBackend.rustdesk,
    this.rustdeskId,
    this.meshNodeId,
    this.meshServerUrl,
    this.agentUrl,
    this.sshHost,
    this.sshUser,
    this.sshPort = 22,
    this.sshWindowsCommands = false,
  });

  final String id;
  final String name;
  final String? mac;
  final String? ip;
  final String? broadcast;
  final RemoteBackend backend;
  final String? rustdeskId;
  final String? meshNodeId;
  final String? meshServerUrl;
  final String? agentUrl;
  final String? sshHost;
  final String? sshUser;
  final int sshPort;
  final bool sshWindowsCommands;

  static final RegExp macPattern = RegExp(
    r'^([0-9A-Fa-f]{2}([-:])){5}[0-9A-Fa-f]{2}$',
  );

  static bool isValidMac(String? value) {
    if (value == null) return false;
    final trimmed = value.trim();
    return trimmed.isNotEmpty && macPattern.hasMatch(trimmed);
  }

  String? get normalizedMac {
    if (!isValidMac(mac)) return null;
    return mac!.trim().toUpperCase().replaceAll('-', ':');
  }

  String get effectiveBroadcast {
    if (broadcast != null && broadcast!.trim().isNotEmpty) {
      return broadcast!.trim();
    }
    final address = ip?.trim();
    if (address == null || address.isEmpty) return '255.255.255.255';
    final parts = address.split('.');
    if (parts.length != 4) return '255.255.255.255';
    return '${parts[0]}.${parts[1]}.${parts[2]}.255';
  }

  String get sshTarget => (sshHost?.trim().isNotEmpty ?? false)
      ? sshHost!.trim()
      : (ip?.trim() ?? '');

  Device copyWith({
    String? id,
    String? name,
    String? mac,
    String? ip,
    String? broadcast,
    RemoteBackend? backend,
    String? rustdeskId,
    String? meshNodeId,
    String? meshServerUrl,
    String? agentUrl,
    String? sshHost,
    String? sshUser,
    int? sshPort,
    bool? sshWindowsCommands,
  }) {
    return Device(
      id: id ?? this.id,
      name: name ?? this.name,
      mac: mac ?? this.mac,
      ip: ip ?? this.ip,
      broadcast: broadcast ?? this.broadcast,
      backend: backend ?? this.backend,
      rustdeskId: rustdeskId ?? this.rustdeskId,
      meshNodeId: meshNodeId ?? this.meshNodeId,
      meshServerUrl: meshServerUrl ?? this.meshServerUrl,
      agentUrl: agentUrl ?? this.agentUrl,
      sshHost: sshHost ?? this.sshHost,
      sshUser: sshUser ?? this.sshUser,
      sshPort: sshPort ?? this.sshPort,
      sshWindowsCommands: sshWindowsCommands ?? this.sshWindowsCommands,
    );
  }

  Map<String, dynamic> toJson() => {
        'id': id,
        'name': name,
        'mac': mac,
        'ip': ip,
        'broadcast': broadcast,
        'backend': backend.name,
        'rustdeskId': rustdeskId,
        'meshNodeId': meshNodeId,
        'meshServerUrl': meshServerUrl,
        'agentUrl': agentUrl,
        'sshHost': sshHost,
        'sshUser': sshUser,
        'sshPort': sshPort,
        'sshWindowsCommands': sshWindowsCommands,
      };

  factory Device.fromJson(Map<String, dynamic> json) {
    return Device(
      id: json['id'] as String? ?? '',
      name: json['name'] as String? ?? '',
      mac: json['mac'] as String?,
      ip: json['ip'] as String?,
      broadcast: json['broadcast'] as String?,
      backend: RemoteBackend.fromName(json['backend'] as String?),
      rustdeskId: json['rustdeskId'] as String?,
      meshNodeId: json['meshNodeId'] as String?,
      meshServerUrl: json['meshServerUrl'] as String?,
      agentUrl: json['agentUrl'] as String?,
      sshHost: json['sshHost'] as String?,
      sshUser: json['sshUser'] as String?,
      sshPort: (json['sshPort'] as num?)?.toInt() ?? 22,
      sshWindowsCommands: json['sshWindowsCommands'] as bool? ?? false,
    );
  }
}
