import 'package:home_widget/home_widget.dart';

import '../models/device.dart';

/// Keeps the optional home-screen quick-wake widget in sync with a device.
class WidgetService {
  static const androidName = 'WakeWidgetProvider';
  static const uniqueId = 'wake_widget';

  Future<void> pin(Device device) async {
    await HomeWidget.saveWidgetData<String>('deviceId', device.id);
    await HomeWidget.saveWidgetData<String>('deviceName', device.name);
    await HomeWidget.saveWidgetData<String>('mac', device.normalizedMac ?? device.mac ?? '');
    await HomeWidget.saveWidgetData<String>('broadcast', device.effectiveBroadcast);
    await HomeWidget.saveWidgetData<String>('ip', device.ip ?? '');
    await HomeWidget.updateWidget(
      name: androidName,
      androidName: androidName,
      qualifiedAndroidName: 'com.dusan.homeremote.WakeWidgetProvider',
    );
  }

  Future<void> clear() async {
    await HomeWidget.saveWidgetData<String>('deviceId', '');
    await HomeWidget.saveWidgetData<String>('deviceName', '');
    await HomeWidget.saveWidgetData<String>('mac', '');
    await HomeWidget.updateWidget(
      name: androidName,
      androidName: androidName,
      qualifiedAndroidName: 'com.dusan.homeremote.WakeWidgetProvider',
    );
  }
}
