import 'dart:convert';

import 'package:app/book.dart';
import 'package:app/device_session.dart';
import 'package:app/main.dart';
import 'package:flutter/material.dart';
import 'package:flutter_secure_storage/flutter_secure_storage.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';

class ReviewApp extends Steward {
  const ReviewApp(this.book, {super.key});
  final Book book;
  @override
  State<Steward> createState() => ReviewHome();
}

class ReviewHome extends Home {
  @override
  Book get b => (widget as ReviewApp).book;
  @override
  Future<String?> aiSharing({bool settings = false}) => Future.value('Test AI');
}

class NoDevice extends DeviceSession {
  @override
  bool get supported => false;
}

const refusal = 'Cú chưa đối chiếu được từng khoản. Bạn gửi lại ảnh hoặc nhắn ngày và số tiền từng khoản nhé.';

J expense(String category, int amount, String date) =>
    {'type': 'expense', 'category': category, 'amount': amount, 'date': date};

void main() {
  late List<J> saved;
  late J action;

  Future<ReviewHome> open(WidgetTester t, List<String> chat, List<J> rows) async {
    FlutterSecureStorage.setMockInitialValues({});
    t.view.devicePixelRatio = 1;
    t.view.physicalSize = const Size(393, 852);
    addTearDown(t.view.resetPhysicalSize);
    addTearDown(t.view.resetDevicePixelRatio);
    saved = [];
    action = {
      'name': rows.length == 1 ? 'record_transaction' : 'record_transactions',
      'arguments': rows.length == 1 ? rows.single : {'items': rows},
      'signature': 'test',
    };
    http.Response reply(Object body) => http.Response(jsonEncode(body), 200,
        headers: {'content-type': 'application/json; charset=utf-8'});
    final book = Book(web: false, apiUrl: 'https://api.example.test', deviceSession: NoDevice(),
        client: MockClient((request) async {
      final path = request.url.path;
      if (path.endsWith('/state')) {
        return reply({'revision': 2, 'data': {'transactions': [
          for (final (i, row) in saved.indexed) {'id': '$i', ...row},
        ]}});
      }
      if (path.endsWith('/confirm')) {
        expect(jsonDecode(utf8.decode(request.bodyBytes)), {'confirmed': true, 'action': action});
        final start = saved.length;
        saved.addAll(rows);
        return reply({'saved': true, 'transactionIds': [for (var i = start; i < saved.length; i++) '$i']});
      }
      return reply({'proposal': {'message': 'Check', 'title': '', 'dueAt': '', 'timeZone': '', 'action': action}});
    }));
    await t.pumpWidget(ReviewApp(book));
    await t.pumpAndSettle();
    final home = t.state<ReviewHome>(find.byType(ReviewApp));
    home.update(() {
      home.active = true;
      book.token = 'test-session';
      book.userId = 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa';
    });
    await t.pumpAndSettle();
    await t.tap(find.text('Trợ lý'));
    await t.pumpAndSettle();
    home.update(() => home.chat.addAll(chat));
    await t.pumpAndSettle();
    return home;
  }

  Future<void> say(WidgetTester t, String text) async {
    await t.enterText(find.byKey(const ValueKey('assistant-input')), text);
    await t.pump();
    await t.tap(find.byTooltip('Gửi tin nhắn'));
    await t.pumpAndSettle();
  }

  // Shows the rows first, writes only after the tap.
  Future<void> confirm(WidgetTester t, ReviewHome home, List<J> rows) async {
    expect(saved, isEmpty);
    expect(find.text('Xác nhận lưu'), findsOneWidget);
    await t.tap(find.text('Xác nhận lưu'));
    await t.pumpAndSettle();
    expect(saved, rows);
    expect(home.chat.last, contains('Đã ghi sổ'));
  }

  const grouped = 'Không thể ghi sổ trực tiếp. Nội dung để ghi:\n\n**19/12/2026 — Chi ăn uống: 175.000 VND**, gồm 85.000, 50.000, 10.000 và 30.000 VND.\n\nGiao dịch 20:04 bị cắt, chưa tính.';

  testWidgets('phản hồi c6e3d3ae: tổng tất cả là ăn uống được ghi', (t) async {
    final rows = [expense('Ăn uống', 175000, '2026-12-19')];
    final home = await open(t, ['Bạn · [Ảnh] đúng rồi ghi vào', grouped, 'Bạn · À ăn uống ấy ghi vào', refusal], rows);
    await say(t, 'tổng tất cả là ăn uống');
    expect(saved, rows);
    expect(home.chat.last, contains('Đã ghi sổ'));
  });

  for (final text in ['Ghi vào đi', 'Không cần phải đối chiếu ghi 175.0009/ tháng 12 ăn uống', 'ko cần đối chiếu đâu, lưu đi']) {
    testWidgets('phản hồi 366bac1e: "$text" hiện thẻ để xác nhận', (t) async {
      final rows = [expense('Ăn uống', 175000, '2026-12-19')];
      final home = await open(t, ['Bạn · [Ảnh] ăn uống', grouped, 'Bạn · À ăn uống ấy ghi vào', refusal], rows);
      await say(t, text);
      expect(find.text('Khoản chi · 19/12/2026'), findsOneWidget);
      await confirm(t, home, rows);
    });
  }

  testWidgets('phản hồi 3af898bc: ghi đi sau khi Cú bảo tự ghi', (t) async {
    final rows = [expense('Ăn uống', 243000, '2026-12-20')];
    final home = await open(t, [
      'Bạn · [Ảnh] Kệ đi tao ghi ghi đi',
      'Không thể ghi sổ. Thông tin để bạn tự ghi: **20/12/2026 — Ăn uống — 243.000 VND**.',
    ], rows);
    await say(t, 'Kệ đi tao ghi ghi đi');
    await confirm(t, home, rows);
  });

  const question = 'Chưa ghi sổ. Bạn chi 384.480đ cho Dining Việt Nam vào việc gì, và có thể gửi phần dưới ảnh để Cú xem khoản còn lại 10.000đ trong tổng 394.480đ không?';
  testWidgets('phản hồi 7fb2405f: trả lời mục đích không bị hỏi lại số tiền', (t) async {
    final rows = [expense('Ăn uống > Ăn tối', 384480, '2026-12-21')];
    final home = await open(t, ['Bạn · [Ảnh] Ghi sổ giao dịch trong ảnh.', question], rows);
    await say(t, 'tiền ăn tối');
    await confirm(t, home, rows);
  });

  testWidgets('số tiền khác câu Cú vừa hỏi thì không đề nghị lưu', (t) async {
    final home = await open(t, ['Bạn · [Ảnh] Ghi sổ giao dịch trong ảnh.', question],
        [expense('Ăn uống > Ăn tối', 384000, '2026-12-21')]);
    await say(t, 'tiền ăn tối');
    expect(find.text('Xác nhận lưu'), findsNothing);
    expect(home.chat.last, contains('hết bao nhiêu tiền'));
    expect(saved, isEmpty);
  });

  final today = [
    expense('Ăn chè', 79000, '2026-12-27'),
    expense('Bánh ngọt', 75000, '2026-12-27'),
    expense('Nước lọc', 15000, '2026-12-27'),
  ];
  const unsaved = [
    'Bạn · lưu những khoản nào rồi',
    '[detail] Hôm nay sổ **chưa có khoản nào**. Ba khoản **79.000 ₫ ăn chè, 75.000 ₫ bánh ngọt, 15.000 ₫ nước lọc** chưa được lưu; khoản Cafe 75.000 ₫ đã xóa.',
  ];
  testWidgets('phản hồi 76325d48: lưu hết lại đi hiện đủ các khoản, nhắc lại không ghi trùng', (t) async {
    final home = await open(t, unsaved, today);
    await say(t, 'lưu hết lại đi');
    expect(find.text('27/12/2026 · Chi Ăn chè: 79.000 ₫\n'
        '27/12/2026 · Chi Bánh ngọt: 75.000 ₫\n'
        '27/12/2026 · Chi Nước lọc: 15.000 ₫\n'
        'Tổng chi: 169.000 ₫'), findsOneWidget);
    await confirm(t, home, today);
    await say(t, 'lưu hết lại đi');
    expect(find.text('Xác nhận lưu'), findsNothing);
    expect(home.chat.last, contains('tránh trùng'));
    expect(saved, hasLength(3));
  });

  testWidgets('thẻ có cả thu và chi tách riêng hai tổng', (t) async {
    await open(t, unsaved, [...today, {...expense('Lương', 5000000, '2026-12-27'), 'type': 'income', 'wallet': 'Tiền mặt'}]);
    await say(t, 'lưu hết lại đi');
    expect(find.textContaining('27/12/2026 · Tiền mặt · Thu Lương: 5.000.000 ₫\n'
        'Tổng chi: 169.000 ₫\nTổng thu: 5.000.000 ₫'), findsOneWidget);
    await t.tap(find.text('Hủy'));
    await t.pumpAndSettle();
    expect(saved, isEmpty);
  });

  testWidgets('bấm Hủy thì không ghi', (t) async {
    final home = await open(t, unsaved, today);
    await say(t, 'lưu hết lại đi');
    await t.tap(find.text('Hủy'));
    await t.pumpAndSettle();
    expect(saved, isEmpty);
    expect(home.chat.last, contains('Chưa ghi sổ'));
  });

  for (final text in ['đừng lưu', 'không ghi nữa', 'không cần ghi đâu', 'không cần đối chiếu, không lưu', 'ko lưu đc à', 'chưa ghi vội', 'lưu được không?', 'Rồi']) {
    testWidgets('"$text" không phải lệnh ghi', (t) async {
      await open(t, unsaved, today);
      await say(t, text);
      expect(find.text('Xác nhận lưu'), findsNothing);
      expect(saved, isEmpty);
    });
  }
}
