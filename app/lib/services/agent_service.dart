import 'dart:convert';

import 'package:crypto/crypto.dart';
import 'package:http/http.dart' as http;

class AgentStatusResult {
  const AgentStatusResult({required this.ok, this.hostname, this.os, this.raw});

  final bool ok;
  final String? hostname;
  final String? os;
  final Map<String, dynamic>? raw;
}

/// HTTP client for home-remote-agent: GET /status, POST /shutdown|/reboot|/sleep.
class AgentService {
  AgentService({http.Client? client}) : _client = client ?? http.Client();

  final http.Client _client;

  Future<AgentStatusResult> status(
    String agentUrl, {
    String? token,
    String? hmacSecret,
    Duration timeout = const Duration(seconds: 2),
  }) async {
    final response = await _send(
      method: 'GET',
      uri: _uri(agentUrl, '/status'),
      token: token,
      hmacSecret: hmacSecret,
      timeout: timeout,
    );
    if (response.statusCode != 200) {
      throw AgentException('status HTTP ${response.statusCode}');
    }
    final json = jsonDecode(response.body) as Map<String, dynamic>;
    return AgentStatusResult(
      ok: json['ok'] == true,
      hostname: json['hostname'] as String?,
      os: json['os'] as String?,
      raw: json,
    );
  }

  Future<void> shutdown(String agentUrl, {String? token, String? hmacSecret}) =>
      _action(agentUrl, '/shutdown', token: token, hmacSecret: hmacSecret);

  Future<void> reboot(String agentUrl, {String? token, String? hmacSecret}) =>
      _action(agentUrl, '/reboot', token: token, hmacSecret: hmacSecret);

  Future<void> sleep(String agentUrl, {String? token, String? hmacSecret}) =>
      _action(agentUrl, '/sleep', token: token, hmacSecret: hmacSecret);

  Future<void> _action(
    String agentUrl,
    String path, {
    String? token,
    String? hmacSecret,
  }) async {
    final response = await _send(
      method: 'POST',
      uri: _uri(agentUrl, path),
      token: token,
      hmacSecret: hmacSecret,
      timeout: const Duration(seconds: 5),
    );
    if (response.statusCode != 200 && response.statusCode != 202) {
      throw AgentException('$path HTTP ${response.statusCode}: ${response.body}');
    }
  }

  Future<http.Response> _send({
    required String method,
    required Uri uri,
    String? token,
    String? hmacSecret,
    required Duration timeout,
    String body = '',
  }) async {
    final headers = <String, String>{
      'Accept': 'application/json',
    };
    if (token != null && token.isNotEmpty) {
      headers['Authorization'] = 'Bearer $token';
    }
    if (hmacSecret != null && hmacSecret.isNotEmpty) {
      final ts = (DateTime.now().toUtc().millisecondsSinceEpoch ~/ 1000).toString();
      final payload = '$method\n${uri.path}\n$ts\n$body';
      final sig = Hmac(sha256, utf8.encode(hmacSecret))
          .convert(utf8.encode(payload))
          .toString();
      headers['X-Timestamp'] = ts;
      headers['X-Signature'] = sig;
    }
    final request = http.Request(method, uri)
      ..headers.addAll(headers)
      ..body = body;
    final streamed = await _client.send(request).timeout(timeout);
    return http.Response.fromStream(streamed);
  }

  Uri _uri(String agentUrl, String path) {
    final base = agentUrl.trim().replaceAll(RegExp(r'/$'), '');
    return Uri.parse('$base$path');
  }
}

class AgentException implements Exception {
  AgentException(this.message);
  final String message;
  @override
  String toString() => message;
}
