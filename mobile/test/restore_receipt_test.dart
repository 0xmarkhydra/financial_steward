import 'package:app/main.dart' show Receipts;
import 'package:flutter/services.dart';
import 'package:flutter_secure_storage/flutter_secure_storage.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:image/image.dart' as img;

import 'chat_ui_test.dart' show AIChatApp, AIChatHome, PhotoBook;

void main() {
  testWidgets('Bỏ ảnh 1, đổi chat: chỉ khôi phục ảnh 2 ở tin gốc khi còn quyền', (t) async {
    FlutterSecureStorage.setMockInitialValues({});
    final book = PhotoBook();
    await t.pumpWidget(AIChatApp(book));
    await t.pumpAndSettle();
    final home = t.state<AIChatHome>(find.byType(AIChatApp));
    book.token = 'test';
    book.userId = 'user';
    home.active = true;
    home.conversationId = 'A';
    home.receipts = {
      'cursor': 1.0,
      'pending': [
        for (final id in ['one', 'two']) <String, dynamic>{'id': id, 'asset': 'shot-$id'},
      ],
      'scanThread': 'A', 'scanMessage': 'album', 'scanIds': ['one', 'two'],
    };
    await home.dismissPhoto(home.scanGroup.first);
    home.receipts['scanThread'] = 'B';

    final thumb = img.encodePng(img.Image(width: 8, height: 16));
    final full = img.encodePng(img.Image(width: 32, height: 64));
    final cached = [thumb, thumb];
    final reads = <Object?>[];
    var allowed = true;
    const channel = MethodChannel('cloud.financialsteward.app/receipts');
    t.binding.defaultBinaryMessenger.setMockMethodCallHandler(channel, (call) async {
      reads.add(call.arguments);
      if (!allowed) throw PlatformException(code: 'denied');
      return full;
    });

    expect(await home.restoreReceiptImages('user', 'B', 'album', cached), cached);
    expect(await home.restoreReceiptImages('user', 'A', 'other', cached), cached);
    expect(reads, isEmpty);
    expect(await home.restoreReceiptImages('user', 'A', 'album', cached), [thumb, full]);
    expect(reads, ['shot-two']);
    expect(cached, [thumb, thumb]);

    await home.finishScan(home.scanGroup, [1], [
      {'date': '2026-12-29', 'amount': 35000, 'type': 'expense'},
    ], {'transactionIds': ['payment']});
    expect(await home.restoreReceiptImages('user', 'A', 'album', cached), [thumb, full]);
    allowed = false;
    expect(await home.restoreReceiptImages('user', 'A', 'album', cached), [thumb, thumb]);
    expect(reads, ['shot-two', 'shot-two', 'shot-two']);
  });
}
