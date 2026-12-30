import 'package:app/main.dart' show Receipts;
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_secure_storage/flutter_secure_storage.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:image/image.dart' as img;

import 'chat_ui_test.dart' show AIChatApp, AIChatHome, PhotoBook;

void main() {
  testWidgets('Ảnh xem trước 75 × 162: chạm một lần mở đúng ảnh gốc và giữ số tiền', (t) async {
    final book = PhotoBook();
    await t.pumpWidget(AIChatApp(book));
    await t.pumpAndSettle();
    final home = t.state<AIChatHome>(find.byType(AIChatApp));
    final tiny = img.encodeJpg(img.Image(width: 75, height: 162));
    final clear = img.encodeJpg(img.Image(width: 332, height: 720));
    final full = img.encodePng(img.Image(width: 1170, height: 2532));
    final reads = <Object?>[];
    const channel = MethodChannel('cloud.financialsteward.app/receipts');
    t.binding.defaultBinaryMessenger.setMockMethodCallHandler(channel, (call) async {
      if (call.method == 'receiptImage') {
        reads.add(call.arguments);
        return call.arguments == 'small-copy' ? full : clear;
      }
      expect(call.method, 'thumbnail');
      return call.arguments == 'small-copy' ? tiny : clear;
    });
    home.update(() {
      book.token = 'test';
      book.userId = 'sample';
      home.active = true;
      home.tab = 2;
      home.receipts = {'pending': [
        <String, dynamic>{'id':'a','asset':'small-copy','amount':35000,'date':'2026-12-29'},
        <String, dynamic>{'id':'b','asset':'clear-copy','amount':80000,'date':'2026-12-29'},
      ]};
    });
    await t.pumpAndSettle();
    expect(find.text('35.000 ₫'), findsOneWidget);
    expect(find.text('Chọn ảnh gốc'), findsNothing);
    expect(find.byTooltip('Xem ảnh 2'), findsOneWidget);
    await t.tap(find.byTooltip('Xem ảnh 1'));
    await t.pumpAndSettle();
    expect(reads, contains('small-copy'));
    expect(find.text('Đối chiếu trong thư viện'), findsNothing);
    final viewer = find.descendant(of: find.byType(InteractiveViewer), matching: find.byType(Image));
    expect((t.widget<Image>(viewer).image as MemoryImage).bytes, full);
    await t.tap(find.byTooltip('Đóng'));
    await t.pumpAndSettle();
    expect(find.text('35.000 ₫'), findsOneWidget);
  }, variant: TargetPlatformVariant.only(TargetPlatform.iOS));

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
