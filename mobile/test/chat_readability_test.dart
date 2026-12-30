import 'dart:convert';

import 'package:app/book.dart';
import 'package:flutter/material.dart';
import 'package:flutter_markdown_plus/flutter_markdown_plus.dart';
import 'package:flutter_test/flutter_test.dart';

import 'chat_ui_test.dart' show AIChatApp, AIChatHome, NoDevice;

void main() {
  Future<AIChatHome> open(WidgetTester t) async {
    final book = Book(
      web: false,
      apiUrl: 'https://api.example.test',
      deviceSession: NoDevice(),
    );
    await t.pumpWidget(AIChatApp(book));
    await t.pumpAndSettle();
    final home = t.state<AIChatHome>(find.byType(AIChatApp));
    home.update(() {
      home.active = true;
      home.tab = 2;
      book.token = 'session';
      book.userId = 'owner';
    });
    return home;
  }

  testWidgets('Giữ dòng, khoảng cách, số thứ tự và câu hỏi khi Cú viết xong', (
    t,
  ) async {
    final h = await open(t);
    const reply =
        'Đã rõ hai khoản.\nNgày 29/12.\n\n'
        '1. **Shinhan** · 2.350.000 ₫\n'
        '2. **Chị Vân** · 10.000.000 ₫\n\n'
        'Cú lưu cả hai nhé?';
    final partial = ValueNotifier('[det');
    addTearDown(partial.dispose);
    h.update(() => h.streaming = partial);
    await t.pump();
    expect(find.textContaining('[det', findRichText: true), findsNothing);
    partial.value = '[detail] $reply';
    await t.pump();
    expect(t.widget<MarkdownBody>(find.byType(MarkdownBody)).data, reply);
    h.update(() => h.hide = true);
    await t.pump();
    expect(find.byType(MarkdownBody), findsNothing);
    h.update(() {
      h.hide = false;
      h.streaming = null;
      h.markdownReplies.add(h.chat.length);
      h.chat.add('[detail] $reply');
    });
    await t.pumpAndSettle();
    expect(find.text('Đã rõ hai khoản.\nNgày 29/12.'), findsOneWidget);
    expect(find.text('1.'), findsOneWidget);
    expect(find.text('2.'), findsOneWidget);
    expect(find.text('Cú lưu cả hai nhé?'), findsOneWidget);
    expect(find.text('Xem thêm'), findsNothing);
  });

  testWidgets('Ẩn số dư che cả ảnh đã gửi, bật lại vẫn xem được', (t) async {
    final h = await open(t);
    h.update(() {
      h.sentPhotos[h.chat.length] = [
        base64Decode(
          'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII=',
        ),
      ];
      h.chat.add('Bạn · [Ảnh] Xem giao dịch');
      h.hide = true;
    });
    await t.pumpAndSettle();
    expect(find.text('Ảnh đã ẩn'), findsOneWidget);
    expect(find.bySemanticsLabel('Xem ảnh 1'), findsNothing);
    h.update(() => h.hide = false);
    await t.pumpAndSettle();
    expect(find.bySemanticsLabel('Xem ảnh 1'), findsOneWidget);
  });

  testWidgets('Báo cáo dài gập theo đoạn, không giấu câu hỏi', (t) async {
    final h = await open(t);
    const intro = 'Tổng chi: **755.000 ₫**.\nCòn hai khoản.';
    final report = '$intro\n\n${'Thông tin chi tiết. ' * 60}';
    h.update(() {
      h.markdownReplies.add(h.chat.length);
      h.chat.add(report);
    });
    await t.pumpAndSettle();
    String visible() => t.widget<MarkdownBody>(find.byType(MarkdownBody)).data;
    expect(visible(), intro);
    await t.tap(find.text('Xem thêm'));
    await t.pumpAndSettle();
    expect(visible(), report);
    h.update(() {
      h.expandedReply = null;
      h.chat.last = '$report\n\nGhi cả hai khoản?';
    });
    await t.pumpAndSettle();
    expect(visible(), h.chat.last);
    expect(find.text('Ghi cả hai khoản?'), findsOneWidget);
  });
}
