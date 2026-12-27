import 'dart:convert';
import 'dart:typed_data';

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
  final shared = <(String, String)>[];
  bool closed = false;
  Uint8List? picked;
  @override
  Future<Uint8List?> pickJson() async => picked;
  @override
  Future<bool> shareJson(String name, String text) async {
    shared.add((name, text));
    return !closed;
  }

  @override
  Future<String?> aiSharing({bool settings = false}) => Future.value('Test AI');
}

class NoDevice extends DeviceSession {
  @override
  bool get supported => false;
}

void main() {
  J book(int amount) => {
    'version': 1,
    'transactions': [{'id': 'a', 'type': 'expense', 'category': 'Ăn uống', 'amount': amount, 'date': '2026-12-27'}],
    'debts': [], 'payments': [], 'budgets': [], 'preferences': {},
  };
  final backup = {
    'format': 'financial-steward-finance', 'version': 3, 'finance': book(85000),
    'reminders': [{'id': 'r', 'title': 'Đóng tiền nhà', 'dueAt': '2027-01-05T02:00:00Z', 'timeZone': 'Asia/Ho_Chi_Minh'}],
    'chats': [{'id': 'c', 'updatedAt': '2026-12-01T03:00:00Z', 'messages': [{'role': 'user', 'content': 'ăn trưa 85k'}]}],
  };
  var aiCalls = 0, revision = 2, reject = 0, drop = false;
  var stored = book(10000);
  final writes = <J>[];

  Future<ReviewHome> open(WidgetTester t) async {
    aiCalls = 0;
    revision = 2;
    reject = 0;
    drop = false;
    stored = book(10000);
    writes.clear();
    FlutterSecureStorage.setMockInitialValues({});
    final ledger = Book(web: false, apiUrl: 'https://api.example.test', deviceSession: NoDevice(),
        client: MockClient((request) async {
      http.Response reply(Object body, [int status = 200]) =>
          http.Response(jsonEncode(body), status, headers: {'content-type': 'application/json; charset=utf-8'});
      final path = request.url.path;
      if (path.endsWith('/ai/chat') || path.endsWith('/ai/reminder-proposal')) aiCalls++;
      if (!path.endsWith('/backup')) return reply({'revision': revision, 'data': stored});
      if (request.method == 'GET') return reply(backup);
      if (reject > 0) return reply({'error': 'Dữ liệu đã thay đổi ở thiết bị khác.'}, reject);
      final body = jsonDecode(utf8.decode(request.bodyBytes)) as J;
      writes.add(body);
      stored = body['backup']['finance'];
      revision++;
      if (drop) throw http.ClientException('lost');
      return reply({'revision': revision, 'reminders': 1, 'chats': 1});
    }));
    await t.pumpWidget(ReviewApp(ledger));
    await t.pumpAndSettle();
    final home = t.state<ReviewHome>(find.byType(ReviewApp));
    home.update(() {
      home.active = true;
      home.tab = 2;
      ledger.token = 'secret-session';
      ledger.userId = 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa';
    });
    home.picked = utf8.encode(jsonEncode(backup));
    await t.pumpAndSettle();
    return home;
  }

  Future<void> say(WidgetTester t, ReviewHome home, String text) async {
    home.sendFromComposer(text);
    await t.pumpAndSettle();
  }

  for (final text in ['tải dữ liệu json', 'Cú ơi, xuất toàn bộ dữ liệu ra file', 'cho mình download data']) {
    testWidgets('nhắn "$text" thì xuất đủ sổ, lời nhắc và chat', (t) async {
      final home = await open(t);
      await say(t, home, text);
      final (name, content) = home.shared.single;
      expect(name, matches(r'^cu-quan-gia-\d{4}-\d\d-\d\d\.json$'));
      expect(jsonDecode(content), backup);
      expect(content, isNot(contains('secret-session')));
      expect(home.chat.last, contains('sổ, lời nhắc và trò chuyện'));
      expect(aiCalls, 0);
    });
  }

  testWidgets('đóng bảng chia sẻ thì không báo đã tải', (t) async {
    final home = await open(t);
    home.closed = true;
    await say(t, home, 'tải dữ liệu json');
    expect(home.chat.last, startsWith('Chưa tải dữ liệu'));
  });

  testWidgets('nhập tệp: nói rõ sẽ thay gì, "ừ" mới ghi, xong thì sổ mới hiện ra', (t) async {
    final home = await open(t);
    await say(t, home, 'nhập dữ liệu từ file json');
    expect(home.decisionQuestion, contains('Tệp có 1 giao dịch, 1 lời nhắc, 1 cuộc trò chuyện.'));
    expect(home.decisionQuestion, contains('Sổ hiện tại (1 giao dịch) sẽ được thay'));
    expect(find.text('Đang viết…'), findsNothing);
    expect(writes, isEmpty);
    await say(t, home, 'ừ');
    expect(writes.single['revision'], 2);
    expect(writes.single['owner'], 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa');
    expect(writes.single['backup'], backup);
    expect(home.b.items('transactions').single['amount'], 85000);
    expect(home.chat.last, startsWith('Đã nhập xong: 1 giao dịch, thêm 1 lời nhắc'));
    expect(home.aiBusy, isFalse);
    expect(aiCalls, 0);
  });

  testWidgets('từ chối thì sổ giữ nguyên', (t) async {
    final home = await open(t);
    await say(t, home, 'nhập dữ liệu json');
    await say(t, home, 'thôi');
    expect(writes, isEmpty);
    expect(home.chat.last, 'Chưa nhập tệp. Sổ vẫn như cũ.');
    expect(home.aiBusy, isFalse);
  });

  testWidgets('tệp lạ hoặc hỏng bị từ chối trước khi hỏi', (t) async {
    final home = await open(t);
    for (final text in ['không phải json', '[]', '{"format":"khác","finance":{}}']) {
      home.picked = utf8.encode(text);
      await say(t, home, 'nhập dữ liệu json');
      expect(home.decision, isNull, reason: text);
      expect(home.chat.last, startsWith('Tệp này không phải'));
      expect(home.loadingFile, isFalse);
    }
    expect(writes, isEmpty);
  });

  testWidgets('hủy chọn tệp: hỏi trong chat thì Cú báo, mở từ cài đặt thì thôi', (t) async {
    final home = await open(t);
    home.picked = null;
    await say(t, home, 'nhập dữ liệu json');
    expect(home.chat.last, startsWith('Bạn chưa chọn tệp nên Cú chưa nhập gì.'));
    expect(home.decision, isNull);
    expect(home.loadingFile, isFalse);
    final lines = home.chat.length;
    await home.importJson();
    await t.pumpAndSettle();
    expect(home.chat, hasLength(lines));
    expect(writes, isEmpty);
    home.picked = utf8.encode(jsonEncode(backup));
    await say(t, home, 'nhập dữ liệu json');
    expect(home.decisionQuestion, contains('Tệp có 1 giao dịch'));
  });

  testWidgets('máy chủ từ chối hoặc mất mạng thì không báo nhập xong', (t) async {
    final home = await open(t);
    reject = 409;
    await say(t, home, 'nhập dữ liệu json');
    await say(t, home, 'ừ');
    expect(home.chat.last, 'Chưa nhập được tệp. Sổ vẫn như cũ.');
    expect(home.aiBusy, isFalse);
    reject = 502;
    await say(t, home, 'nhập dữ liệu json');
    await say(t, home, 'ừ');
    expect(home.chat.last, startsWith('Mất kết nối khi đang nhập'));
    reject = 0;
    drop = true;
    await say(t, home, 'nhập dữ liệu json');
    await say(t, home, 'ừ');
    expect(home.chat.last, startsWith('Mất kết nối khi đang nhập'));
    expect(home.b.items('transactions').single['amount'], 85000);
    expect(home.aiBusy, isFalse);
  });

  testWidgets('câu hỏi hay câu chi tiêu không kích hoạt xuất nhập', (t) async {
    final home = await open(t);
    for (final text in ['cách tải dữ liệu json?', 'đừng xuất dữ liệu', 'tải xe 200k', 'nhập hàng 2 triệu', 'mua gói data 50k', 'import data được không?']) {
      expect(home.wantsExport(text) || home.wantsImport(text), isFalse, reason: text);
    }
  });
}
