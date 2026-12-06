import 'package:flutter_test/flutter_test.dart';
import 'package:homeremote/models/device.dart';
import 'package:homeremote/services/wol_service.dart';

void main() {
  test('MAC validation accepts colon and dash forms', () {
    expect(Device.isValidMac('AA:BB:CC:DD:EE:FF'), isTrue);
    expect(Device.isValidMac('aa-bb-cc-dd-ee-ff'), isTrue);
    expect(Device.isValidMac('AA:BB:CC:DD:EE'), isFalse);
    expect(Device.isValidMac(''), isFalse);
    expect(Device.isValidMac(null), isFalse);
  });

  test('effective broadcast is derived from IPv4 when unset', () {
    final device = Device(id: '1', name: 'Desktop PC', ip: '192.168.1.50');
    expect(device.effectiveBroadcast, '192.168.1.255');
  });

  test('magic packet is 6×FF plus MAC 16 times', () {
    final packet = WolService().magicPacket('AA:BB:CC:DD:EE:FF');
    expect(packet.length, 102);
    expect(packet.sublist(0, 6).every((b) => b == 0xFF), isTrue);
    final mac = [0xAA, 0xBB, 0xCC, 0xDD, 0xEE, 0xFF];
    for (var i = 0; i < 16; i++) {
      expect(packet.sublist(6 + i * 6, 12 + i * 6), mac);
    }
  });

  test('backend enum parses unknown as rustdesk default', () {
    expect(RemoteBackend.fromName('meshcentral'), RemoteBackend.meshcentral);
    expect(RemoteBackend.fromName('nope'), RemoteBackend.rustdesk);
  });
}
