import 'dart:convert';
import 'dart:math';

import 'package:flutter_secure_storage/flutter_secure_storage.dart';
import 'package:shared_preferences/shared_preferences.dart';

import '../models/device.dart';

/// JSON device list in SharedPreferences; secrets in flutter_secure_storage.
class DeviceStore {
  DeviceStore({
    this._prefs,
    FlutterSecureStorage? secure,
  }) : _secure = secure ?? const FlutterSecureStorage();

  static const _devicesKey = 'devices_v1';
  static const _seededKey = 'devices_seeded_v1';

  SharedPreferences? _prefs;
  final FlutterSecureStorage _secure;

  Future<SharedPreferences> get _p async =>
      _prefs ??= await SharedPreferences.getInstance();

  static String rustdeskPasswordKey(String id) => 'secret:rustdesk:$id';
  static String agentTokenKey(String id) => 'secret:agent:$id';
  static String agentHmacKey(String id) => 'secret:agent_hmac:$id';
  static String sshPasswordKey(String id) => 'secret:ssh:$id';

  /// Optionally prefill devices when the store is empty, once.
  /// Public builds return an empty list so a fresh install has no devices.
  Future<List<Device>> load({bool seedIfEmpty = true}) async {
    final prefs = await _p;
    final raw = prefs.getString(_devicesKey);
    if (raw != null && raw.isNotEmpty) {
      final list = (jsonDecode(raw) as List<dynamic>)
          .map((item) => Device.fromJson(item as Map<String, dynamic>))
          .toList();
      return list;
    }
    final alreadySeeded = prefs.getBool(_seededKey) ?? false;
    if (seedIfEmpty && !alreadySeeded) {
      final seeded = defaultSeedDevices();
      await saveAll(seeded);
      await prefs.setBool(_seededKey, true);
      return seeded;
    }
    return [];
  }

  Future<void> saveAll(List<Device> devices) async {
    final prefs = await _p;
    await prefs.setString(
      _devicesKey,
      jsonEncode(devices.map((d) => d.toJson()).toList()),
    );
  }

  Future<void> upsert(Device device) async {
    final list = await load(seedIfEmpty: false);
    final index = list.indexWhere((item) => item.id == device.id);
    if (index >= 0) {
      list[index] = device;
    } else {
      list.add(device);
    }
    await saveAll(list);
  }

  Future<void> delete(String id) async {
    final list = await load(seedIfEmpty: false);
    list.removeWhere((item) => item.id == id);
    await saveAll(list);
    await _secure.delete(key: rustdeskPasswordKey(id));
    await _secure.delete(key: agentTokenKey(id));
    await _secure.delete(key: agentHmacKey(id));
    await _secure.delete(key: sshPasswordKey(id));
  }

  Future<void> writeSecret(String key, String? value) async {
    if (value == null || value.isEmpty) {
      await _secure.delete(key: key);
    } else {
      await _secure.write(key: key, value: value);
    }
  }

  Future<String?> readSecret(String key) => _secure.read(key: key);

  static String newId() {
    final rand = Random.secure();
    final bytes = List<int>.generate(8, (_) => rand.nextInt(256));
    return bytes.map((b) => b.toRadixString(16).padLeft(2, '0')).join();
  }

  static List<Device> defaultSeedDevices() {
    // Intentionally empty: a fresh install must not ship preloaded devices
    // (MACs, IPs, agent URLs, or account names). Add PCs in the app, or
    // return your own list here for a private build.
    return const <Device>[];
  }
}
