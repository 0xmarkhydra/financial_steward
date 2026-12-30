import 'dart:convert';
import 'dart:io';

import 'package:app/main.dart' show Receipts, transferDraft;
import 'package:flutter_secure_storage/flutter_secure_storage.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:shared_preferences/shared_preferences.dart';

import 'chat_ui_test.dart' show AIChatApp, AIChatHome, PhotoBook;

void main() {
  testWidgets('Ghi một phần và bỏ ảnh giữ đúng STT, tin gốc và phạm vi chat', (t) async {
    FlutterSecureStorage.setMockInitialValues({});
    SharedPreferences.setMockInitialValues({});
    final book = PhotoBook();
    await t.pumpWidget(AIChatApp(book));
    await t.pumpAndSettle();
    final home = t.state<AIChatHome>(find.byType(AIChatApp));
    book.token = 'test';
    book.userId = 'user';
    home.conversationId = 'thread';
    home.receipts = {
      'pending': [for (final id in ['new', 'a', 'b', 'c']) <String, dynamic>{'id': id, 'asset': id}],
      'scanIds': ['c', 'a', 'b'], 'scanThread': 'thread', 'scanMessage': 'message',
      'scanQuestion': 'Ảnh 3 cà phê?\nSTT còn lại (mới=gốc): 1=1, 2=2, 3=3.',
    };
    const rows = [{'date': '2026-12-30', 'amount': 35000, 'type': 'expense'}];
    await home.finishScan(home.scanGroup, [2], rows, {'transactionIds':['one']});
    expect(home.scanGroup.map((e) => e['id']), ['c', 'b']);
    expect(home.savedPhotos.single['position'], 1);
    home.conversationId = 'other';
    expect(home.scanPaused, isTrue);
    home.conversationId = 'thread';
    await home.dismissPhoto(home.scanGroup.first);
    expect(home.scanGroup.single['id'], 'b');
    expect(home.receipts['scanQuestion'], 'Ảnh 3 cà phê?');
    expect(home.scanNumbers, [3]);
    await home.finishScan(home.scanGroup, [1], rows, {'transactionIds':['two']});
    final last = home.savedPhotos.last;
    expect([last['asset'],last['thread'],last['message'],last['position'],last['count']],
      ['b', 'thread', 'message', 2, 3]);
    expect(home.receipts['scanIds'], isNull);
    expect(home.receipts['scanQuestion'], isNull);
    expect(home.scanGroup.single['id'], 'new');
  });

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
