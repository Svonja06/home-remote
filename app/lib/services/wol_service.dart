import 'dart:io';
import 'dart:typed_data';

import '../models/device.dart';

/// Wake-on-LAN magic packet: 6×0xFF + MAC repeated 16 times.
/// Sent to the limited broadcast and the subnet broadcast, UDP ports 9 and 7
/// — the same method as ~/.local/bin/wake-desktop on Laptop.
class WolService {
  static const List<int> ports = [9, 7];

  Uint8List magicPacket(String mac) {
    final bytes = _macBytes(mac);
    final packet = Uint8List(6 + (16 * 6));
    packet.fillRange(0, 6, 0xFF);
    for (var i = 0; i < 16; i++) {
      packet.setRange(6 + i * 6, 12 + i * 6, bytes);
    }
    return packet;
  }

  Future<void> wake(Device device) async {
    final mac = device.normalizedMac;
    if (mac == null) {
      throw const FormatException('Device has no valid MAC address');
    }
    final destinations = <String>{
      '255.255.255.255',
      device.effectiveBroadcast,
    };
    final packet = magicPacket(mac);
    final socket = await RawDatagramSocket.bind(InternetAddress.anyIPv4, 0);
    try {
      socket.broadcastEnabled = true;
      for (final host in destinations) {
        final address = InternetAddress(host);
        for (final port in ports) {
          socket.send(packet, address, port);
        }
      }
    } finally {
      socket.close();
    }
  }

  List<int> _macBytes(String mac) {
    final parts = mac.split(RegExp(r'[:-]'));
    if (parts.length != 6) {
      throw FormatException('Invalid MAC address', mac);
    }
    return parts.map((part) => int.parse(part, radix: 16)).toList();
  }
}
