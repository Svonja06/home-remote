import 'package:android_intent_plus/android_intent.dart';
import 'package:android_intent_plus/flag.dart';
import 'package:flutter/foundation.dart';
import 'package:flutter/services.dart';
import 'package:url_launcher/url_launcher.dart';

/// Launch the official RustDesk Android app (com.carriez.flutter_hbb)
/// with a robust set of fallbacks.
class RustdeskLauncher {
  static const packageId = 'com.carriez.flutter_hbb';
  static const playStoreWeb =
      'https://play.google.com/store/apps/details?id=$packageId';
  static const playStoreMarket = 'market://details?id=$packageId';

  /// Try, in order: `rustdesk://<id>`, `rustdesk://connection/new/<id>`,
  /// an explicit Android intent to the official package, then copy the
  /// ID to the clipboard and open the Play Store listing.
  Future<RustdeskLaunchResult> connect(String rustdeskId, {String? password}) async {
    final id = rustdeskId.trim();
    if (id.isEmpty) {
      return RustdeskLaunchResult.failed('No RustDesk ID set for this device');
    }

    final uris = <Uri>[
      Uri.parse('rustdesk://$id'),
      Uri.parse('rustdesk://connection/new/$id'),
    ];
    for (final uri in uris) {
      try {
        if (await launchUrl(uri, mode: LaunchMode.externalApplication)) {
          return RustdeskLaunchResult.ok(uri.toString());
        }
      } on PlatformException {
        // try next strategy
      } catch (_) {}
    }

    if (!kIsWeb && defaultTargetPlatform == TargetPlatform.android) {
      try {
        final intent = AndroidIntent(
          action: 'action_view',
          data: 'rustdesk://$id',
          package: packageId,
          flags: [Flag.FLAG_ACTIVITY_NEW_TASK],
        );
        await intent.launch();
        return RustdeskLaunchResult.ok('intent:$packageId');
      } catch (_) {
        try {
          final explicit = AndroidIntent(
            action: 'action_main',
            package: packageId,
            flags: [Flag.FLAG_ACTIVITY_NEW_TASK],
          );
          await explicit.launch();
          await Clipboard.setData(ClipboardData(text: id));
          return RustdeskLaunchResult.openedAppCopiedId();
        } catch (_) {}
      }
    }

    await Clipboard.setData(ClipboardData(text: id));
    final openedStore = await _openPlayStore();
    return RustdeskLaunchResult.needInstall(openedStore: openedStore);
  }

  Future<bool> _openPlayStore() async {
    for (final raw in [playStoreMarket, playStoreWeb]) {
      final uri = Uri.parse(raw);
      try {
        if (await launchUrl(uri, mode: LaunchMode.externalApplication)) {
          return true;
        }
      } catch (_) {}
    }
    return false;
  }
}

enum RustdeskLaunchKind { launched, openedAppCopiedId, needInstall, failed }

class RustdeskLaunchResult {
  const RustdeskLaunchResult._(this.kind, this.message);

  final RustdeskLaunchKind kind;
  final String message;

  factory RustdeskLaunchResult.ok(String how) =>
      RustdeskLaunchResult._(RustdeskLaunchKind.launched, 'Opened RustDesk ($how)');

  factory RustdeskLaunchResult.openedAppCopiedId() =>
      const RustdeskLaunchResult._(
        RustdeskLaunchKind.openedAppCopiedId,
        'Opened RustDesk and copied the ID to the clipboard',
      );

  factory RustdeskLaunchResult.needInstall({required bool openedStore}) =>
      RustdeskLaunchResult._(
        RustdeskLaunchKind.needInstall,
        openedStore
            ? 'RustDesk is not installed. The ID is on the clipboard; install it from Play Store, then connect.'
            : 'RustDesk is not installed. The ID was copied to the clipboard. Install com.carriez.flutter_hbb and paste it.',
      );

  factory RustdeskLaunchResult.failed(String message) =>
      RustdeskLaunchResult._(RustdeskLaunchKind.failed, message);
}
