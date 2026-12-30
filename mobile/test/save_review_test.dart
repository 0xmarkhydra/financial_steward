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
  late List<String> sent;
  late J action;

  Future<ReviewHome> open(WidgetTester t, List<String> chat, List<J> rows) async {
    FlutterSecureStorage.setMockInitialValues({});
    t.view.devicePixelRatio = 1;
    t.view.physicalSize = const Size(393, 852);
    addTearDown(t.view.resetPhysicalSize);
    addTearDown(t.view.resetDevicePixelRatio);
    saved = [];
    sent = [];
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
      sent.add(jsonDecode(utf8.decode(request.bodyBytes))['messages'].last['content']);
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

  Future<void> savedAtOnce(WidgetTester t, ReviewHome home, List<J> rows) async {
    expect(find.text('Xác nhận lưu'), findsNothing);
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
    testWidgets('phản hồi 366bac1e: "$text" lưu luôn', (t) async {
      final rows = [expense('Ăn uống', 175000, '2026-12-19')];
      final home = await open(t, ['Bạn · [Ảnh] ăn uống', grouped, 'Bạn · À ăn uống ấy ghi vào', refusal], rows);
      await say(t, text);
      await savedAtOnce(t, home, rows);
    });
  }

  testWidgets('phản hồi 3af898bc: ghi đi sau khi Cú bảo tự ghi', (t) async {
    final rows = [expense('Ăn uống', 243000, '2026-12-20')];
    final home = await open(t, [
      'Bạn · [Ảnh] Kệ đi tao ghi ghi đi',
      'Không thể ghi sổ. Thông tin để bạn tự ghi: **20/12/2026 — Ăn uống — 243.000 VND**.',
    ], rows);
    await say(t, 'Kệ đi tao ghi ghi đi');
    await savedAtOnce(t, home, rows);
  });

  const question = 'Chưa ghi sổ. Bạn chi 384.480đ cho Dining Việt Nam vào việc gì, và có thể gửi phần dưới ảnh để Cú xem khoản còn lại 10.000đ trong tổng 394.480đ không?';
  testWidgets('phản hồi 7fb2405f: trả lời mục đích không bị hỏi lại số tiền', (t) async {
    final rows = [expense('Ăn uống > Ăn tối', 384480, '2026-12-21')];
    final home = await open(t, ['Bạn · [Ảnh] Ghi sổ giao dịch trong ảnh.', question], rows);
    await say(t, 'tiền ăn tối');
    await savedAtOnce(t, home, rows);
  });

  testWidgets('số tiền khác câu Cú vừa hỏi thì không lưu', (t) async {
    final home = await open(t, ['Bạn · [Ảnh] Ghi sổ giao dịch trong ảnh.', question],
        [expense('Ăn uống > Ăn tối', 384000, '2026-12-21')]);
    await say(t, 'tiền ăn tối');
    expect(find.text('Xác nhận lưu'), findsNothing);
    expect(home.chat.last, contains('hết bao nhiêu tiền'));
    expect(saved, isEmpty);
  });

  const coffee = ['Bạn · 35k chắc tiền caffe', 'Khoản **35.000 ₫** hôm 29/12 là tiền cà phê đúng không?'];
  testWidgets('trả lời tự nhiên giữ 35k trong đề xuất, chỉ ghi khi xác nhận', (t) async {
    final rows = [expense('Ăn uống > Cafe', 35000, '2026-12-29')];
    final home = await open(t, coffee, rows);
    await say(t, 'Ừ, tiền cafe');
    expect(saved, isEmpty);
    expect(home.decisionQuestion, contains('35.000 ₫'));
    expect(home.decisionQuestion, contains('Ăn uống > Cafe'));
    expect(home.decisionQuestion, contains('29/12/2026'));
    await say(t, 'Ừ');
    expect(saved, rows);
    expect(sent, ['Ừ, tiền cafe']);
    home.update(() => home.chat.addAll(coffee));
    await say(t, 'Đúng rồi');
    expect(home.decision, isNull);
    expect(home.chat.last, contains('tránh trùng'));
    expect(saved, rows);
  });

  testWidgets('không duyệt khoản khác ngày hoặc số tiền, không coi phủ định là đồng ý', (t) async {
    final row = expense('Ăn uống > Cafe', 35000, '2026-12-29');
    final home = await open(t, coffee, [row]);
    for (final change in [{'amount':350000}, {'date':'2026-12-28'}, {'category':'Đi lại'}, {}]) {
      action['arguments'] = {...row, ...change};
      home.update(() => home.chat..clear()..addAll(coffee));
      await say(t, change.isEmpty ? 'Ko phải cà phê' : 'Đúng rồi');
      expect(home.decision, isNull);
      expect(saved, isEmpty);
    }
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
  testWidgets('phản hồi 76325d48: lưu hết lại đi lưu đủ các khoản, nhắc lại không ghi trùng', (t) async {
    final home = await open(t, unsaved, today);
    await say(t, 'lưu hết lại đi');
    await savedAtOnce(t, home, today);
    await say(t, 'lưu hết lại đi');
    expect(find.text('Xác nhận lưu'), findsNothing);
    expect(home.chat.last, contains('tránh trùng'));
    expect(saved, hasLength(3));
  });

  testWidgets('có khoản thu thì Cú hỏi trong chat với hai tổng; nhắn thôi thì không ghi', (t) async {
    await open(t, unsaved, [...today, {...expense('Lương', 5000000, '2026-12-27'), 'type': 'income', 'wallet': 'Tiền mặt'}]);
    await say(t, 'lưu hết lại đi');
    expect(find.textContaining('27/12/2026 · Chi Ăn chè: 79.000 ₫\n'
        '27/12/2026 · Chi Bánh ngọt: 75.000 ₫\n'
        '27/12/2026 · Chi Nước lọc: 15.000 ₫\n'
        '27/12/2026 · Tiền mặt · Thu Lương: 5.000.000 ₫\n'
        'Tổng chi: 169.000 ₫\nTổng thu: 5.000.000 ₫'), findsOneWidget);
    await say(t, 'thôi');
    await t.pumpAndSettle();
    expect(saved, isEmpty);
  });

  final income = [...today, {...expense('Lương', 5000000, '2026-12-27'), 'type': 'income'}];
  for (final text in ['Xác nhận lưu', 'ừ', 'Ok lưu đi', 'đúng rồi, ghi đi nhé', 'Xác nhận']) {
    testWidgets('xác nhận đề xuất bằng "$text"', (t) async {
      final home = await open(t, unsaved, income);
      await say(t, 'lưu hết lại đi');
      expect(saved, isEmpty);
      final confirm = find.widgetWithText(FilledButton, 'Xác nhận lưu');
      expect(confirm, findsOneWidget);
      if (text == 'Xác nhận lưu') {
        await t.ensureVisible(confirm);
        await t.tap(confirm);
        await t.pumpAndSettle();
        expect(confirm, findsNothing);
      } else {
        await say(t, text);
      }
      expect(saved, income);
      expect(home.chat, contains('Bạn · $text'));
      expect(home.chat.last, contains('Đã ghi sổ'));
    });
  }

  testWidgets('nhắn chỗ cần sửa thì bỏ đề xuất cũ và gửi tiếp cho Cú', (t) async {
    final home = await open(t, unsaved, income);
    await say(t, 'lưu hết lại đi');
    await say(t, 'lương là 6 triệu');
    expect(saved, isEmpty);
    expect(sent.last, 'lương là 6 triệu');
    expect(home.decision, isNotNull, reason: 'Cú hỏi lại với đề xuất mới');
    expect(home.queuedMessages.isEmpty, isTrue);
  });

  testWidgets('đang ẩn số tiền thì câu hỏi cũng che', (t) async {
    final home = await open(t, unsaved, income);
    home.update(() => home.hide = true);
    await say(t, 'lưu hết lại đi');
    expect(find.textContaining('Chi Ăn chè: ••••'), findsOneWidget);
    expect(find.textContaining('5.000.000'), findsNothing);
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
