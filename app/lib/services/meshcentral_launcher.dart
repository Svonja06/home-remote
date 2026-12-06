import 'package:url_launcher/url_launcher.dart';

import '../models/device.dart';

/// Open a MeshCentral device in the web client.
/// Preferred URL: `https://<server>/?gotonode=<nodeid>&viewmode=11`
class MeshcentralLauncher {
  Uri desktopUrl(Device device) {
    final server = (device.meshServerUrl ?? '').trim().replaceAll(RegExp(r'/$'), '');
    final node = (device.meshNodeId ?? '').trim();
    if (server.isEmpty || node.isEmpty) {
      throw const FormatException('MeshCentral server URL and node id are required');
    }
    final base = Uri.parse(server.contains('://') ? server : 'https://$server');
    return base.replace(
      queryParameters: {
        ...base.queryParameters,
        'gotonode': node,
        'viewmode': '11',
      },
    );
  }

  Future<bool> open(Device device) async {
    final uri = desktopUrl(device);
    return launchUrl(uri, mode: LaunchMode.externalApplication);
  }
}
