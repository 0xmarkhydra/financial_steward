import 'dart:convert';
import 'dart:io';

import 'package:app/main.dart' show transferDraft;
import 'package:flutter_test/flutter_test.dart';

void main() {
  test(
    'Apple Vision: chọn tiền giao dịch, bỏ phí, số dư và ảnh chưa hoàn tất',
    () async {
      final result = await Process.run('swift', ['test/receipt_vision.swift']);
      expect(result.exitCode, 0, reason: result.stderr);
      final texts = (jsonDecode(result.stdout) as List).cast<String>();
      final drafts = [
        for (final text in texts) transferDraft(text, DateTime(2025, 9, 4)),
      ];
      expect(drafts.map((d) => d?['amount']), [
        250000,
        86400,
        null,
        null,
        null,
        125000,
        250000,
        null,
        250000,
        250000,
        for (var i = 1; i <= 10; i++) 100000 + i * 1000,
      ], reason: texts.join('\n---\n'));
      for (final draft in drafts.whereType<Map>()) {
        expect(draft['date'], '2025-09-03');
      }
      for (final i in [1, 5, 6, 9]) {
        expect(drafts[i]?['outgoing'], isNot(true), reason: texts[i]);
      }
      expect(drafts[0]?['key'], isNot(drafts[8]?['key']));
      expect(
        transferDraft(texts.first, DateTime(2025, 9, 4))?['key'],
        drafts[0]?['key'],
      );
      final batch = drafts.skip(10);
      expect(batch.map((d) => d?['key']).toSet(), hasLength(10));
      expect(batch.every((d) => d?['outgoing'] == true), isTrue);
    },
    skip: !Platform.isMacOS,
  );
}
