import 'dart:async';
import 'dart:convert';

import 'package:app/book.dart';
import 'package:app/main.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';
import 'package:shared_preferences/shared_preferences.dart';

import 'chat_ui_test.dart' show AIChatApp, AIChatHome, NoDevice;

class ClockBook extends Book {
  ClockBook(http.Client client) : super(web: false, apiUrl: 'https://api.example.test', deviceSession: NoDevice(), client: client);
  DateTime date = DateTime(2026, 12, 20);
  int? forcedGeneration;
  @override
  DateTime get today => date;
  @override
  int get sessionGeneration => forcedGeneration ?? super.sessionGeneration;
  @override
  bool isReminderSession(int generation, String owner) => forcedGeneration == null
      ? super.isReminderSession(generation, owner)
      : generation == forcedGeneration && userId == owner && !demo;
}

void main() {
  for (final withFile in [false, true]) {
    testWidgets('lỗi lấy quyền AI giữ nháp ${withFile ? "có tệp" : "văn bản"} không tạo tin chờ', (t) async {
      SharedPreferences.setMockInitialValues({});
      var chatCalls = 0;
      var providerCalls = 0;
      final book = ClockBook(MockClient((req) async {
        if (req.method == 'POST' && req.url.path.endsWith('/ai/chats')) return http.Response('{}', 200);
        if (req.url.path.endsWith('/ai/provider')) { providerCalls++; throw TimeoutException('provider'); }
        if (req.url.path.endsWith('/ai/chat')) chatCalls++;
        return http.Response('{}', 200);
      }));
      await t.pumpWidget(AIChatApp(book));
      await t.pumpAndSettle();
      final home = t.state<AIChatHome>(find.byType(AIChatApp));
      home.update(() { home.active = true; home.tab = 2; home.useSharingDialog = true; book.token = 'session'; book.userId = 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa'; });
      home.checkChatDay();
      if (withFile) home.selectFiles([(name: 'a.pdf', text: 'Nội dung', image: null)]);
      home.message.text = 'Nháp chưa gửi';
      home.submitText(home.message.text);
      await t.pumpAndSettle();
      expect(providerCalls, 1);
      expect(chatCalls, 0);
      expect(home.message.text, 'Nháp chưa gửi');
      expect(home.queuedMessages, isEmpty);
      expect(home.uncertainDraft, isFalse);
      if (withFile) expect(home.chatFiles.single.name, 'a.pdf');
    });
  }
  testWidgets('thử lại tin hàng chờ giữ đúng bong bóng, kể cả hai tin giống nhau', (t) async {
    final first = Completer<http.Response>();
    var calls = 0;
    const ok = '{"proposal":{"message":"OK","title":"","dueAt":"","timeZone":""}}';
    final book = Book(web: false, apiUrl: 'https://api.example.test', deviceSession: NoDevice(), client: MockClient((request) async {
        if (request.method == 'POST' && request.url.path.endsWith('/ai/chats')) return http.Response('{}', 200);
      calls++;
      if (calls == 1) return first.future;
      if (calls == 2) return http.Response('{}', 409);
      return http.Response(ok, 200);
    }));
    await t.pumpWidget(AIChatApp(book));
    await t.pumpAndSettle();
    final home = t.state<AIChatHome>(find.byType(AIChatApp));
    home.update(() { home.active = true; book.token = 'session'; book.userId = 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa'; });
    home.submitText('Tin đầu tiên');
    await t.pump();
    home.submitText('Tin giống nhau');
    home.submitText('Tin giống nhau');
    home.message.text = 'Nháp đang viết';
    first.complete(http.Response(ok, 200));
    await t.pumpAndSettle();
    expect(home.queuedMessages, ['Tin giống nhau', 'Tin giống nhau']);
    expect(home.chat.where((line) => line == 'Bạn · Tin giống nhau').length, 1);
    home.sendNextText();
    await t.pumpAndSettle();
    expect(home.queuedMessages, isEmpty);
    expect(home.chat.where((line) => line == 'Bạn · Tin giống nhau').length, 2);
    expect(home.message.text, 'Nháp đang viết');
    expect(calls, 4);
  });

  testWidgets('xóa tin lỗi không gộp tin giống nó ở hàng chờ', (t) async {
    final first = Completer<http.Response>();
    var calls = 0;
    const ok = '{"proposal":{"message":"OK","title":"","dueAt":"","timeZone":""}}';
    final book = Book(web: false, apiUrl: 'https://api.example.test', deviceSession: NoDevice(), client: MockClient((request) async {
        if (request.method == 'POST' && request.url.path.endsWith('/ai/chats')) return http.Response('{}', 200);
      calls++;
      if (calls == 1) return first.future;
      if (calls == 2) return http.Response('{}', 409);
      return http.Response(ok, 200);
    }));
    await t.pumpWidget(AIChatApp(book));
    await t.pumpAndSettle();
    final home = t.state<AIChatHome>(find.byType(AIChatApp));
    home.update(() { home.active = true; book.token = 'session'; book.userId = 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa'; });
    home.submitText('Tin đầu tiên');
    await t.pump();
    home.submitText('Tin giống nhau');
    home.submitText('Tin giống nhau');
    first.complete(http.Response(ok, 200));
    await t.pumpAndSettle();
    home.queuedMessages.removeAt(0);
    home.sendNextText();
    await t.pumpAndSettle();
    expect(home.chat.where((line) => line == 'Bạn · Tin giống nhau').length, 2);
    expect(calls, 3);
  });

  testWidgets('đổi phiên không đưa tin lỗi trở lại hàng chờ tài khoản mới', (t) async {
    final first = Completer<http.Response>();
    final second = Completer<http.Response>();
    var calls = 0;
    const ok = '{"proposal":{"message":"OK","title":"","dueAt":"","timeZone":""}}';
    final book = Book(web: false, apiUrl: 'https://api.example.test', deviceSession: NoDevice(), client: MockClient((request) {
      if (request.url.path.endsWith('/ai/chats')) return Future.value(http.Response('{}', 200));
      calls++;
      return calls == 1 ? first.future : second.future;
    }));
    await t.pumpWidget(AIChatApp(book));
    await t.pumpAndSettle();
    final home = t.state<AIChatHome>(find.byType(AIChatApp));
    home.update(() { home.active = true; book.token = 'session'; book.userId = 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa'; });
    home.submitText('Tin đầu tiên');
    await t.pump();
    home.submitText('Tin chờ của tài khoản cũ');
    first.complete(http.Response(ok, 200));
    await t.pump();
    await t.pump(const Duration(milliseconds: 50));
    expect(calls, 2);
    home.resetAiConversation();
    book.userId = 'bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb';
    second.complete(http.Response('{}', 409));
    await t.pumpAndSettle();
    expect(home.queuedMessages, isEmpty);
    expect(calls, 2);
  });

  testWidgets('giới hạn lượt giữ bong bóng tin đang chờ để chủ động thử lại', (t) async {
    final first = Completer<http.Response>();
    var calls = 0;
    const ok = '{"proposal":{"message":"OK","title":"","dueAt":"","timeZone":""}}';
    final book = Book(web: false, apiUrl: 'https://api.example.test', deviceSession: NoDevice(), client: MockClient((request) async {
        if (request.method == 'POST' && request.url.path.endsWith('/ai/chats')) return http.Response('{}', 200);
      calls++;
      if (calls == 1) return first.future;
      if (calls == 2) return http.Response('{}', 429);
      return http.Response(ok, 200);
    }));
    await t.pumpWidget(AIChatApp(book));
    await t.pumpAndSettle();
    final home = t.state<AIChatHome>(find.byType(AIChatApp));
    home.update(() { home.active = true; book.token = 'session'; book.userId = 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa'; });
    home.submitText('Tin đầu tiên');
    await t.pump();
    home.submitText('Tin chờ');
    first.complete(http.Response(ok, 200));
    await t.pumpAndSettle();
    expect(home.queuedMessages, ['Tin chờ']);
    expect(home.chat.where((line) => line == 'Bạn · Tin chờ').length, 1);
    home.sendNextText();
    await t.pumpAndSettle();
    expect(home.chat.where((line) => line == 'Bạn · Tin chờ').length, 1);
  });

  testWidgets('đổi cuộc trò chuyện không gộp nhầm bubble trùng nội dung', (t) async {
    final first = Completer<http.Response>();
    var calls = 0;
    String ok(String thread) => '{"conversationId":"$thread","proposal":{"message":"OK","title":"","dueAt":"","timeZone":""}}';
    const oldThread = 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa';
    const newThread = 'bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb';
    final book = Book(web: false, apiUrl: 'https://api.example.test', deviceSession: NoDevice(), client: MockClient((request) async {
        if (request.method == 'POST' && request.url.path.endsWith('/ai/chats')) return http.Response('{}', 200);
      calls++;
      if (calls == 1) return first.future;
      if (calls == 2) return http.Response('{}', 409);
      return http.Response(ok(newThread), 200);
    }));
    await t.pumpWidget(AIChatApp(book));
    await t.pumpAndSettle();
    final home = t.state<AIChatHome>(find.byType(AIChatApp));
    home.update(() { home.active = true; book.token = 'session'; book.userId = 'cccccccc-cccc-4ccc-8ccc-cccccccccccc'; });
    home.submitText('Tin đầu tiên');
    await t.pump();
    home.submitText('Tin giống nhau');
    first.complete(http.Response(ok(oldThread), 200));
    await t.pumpAndSettle();
    expect(home.queuedMessages, ['Tin giống nhau']);
    home.ask('Tin đổi cuộc trò chuyện');
    await t.pumpAndSettle();
    home.ask('Tin giống nhau');
    await t.pumpAndSettle();
    expect(home.chat.where((line) => line == 'Bạn · Tin giống nhau').length, 1);
    home.sendNextText();
    await t.pumpAndSettle();
    expect(home.chat.where((line) => line == 'Bạn · Tin giống nhau').length, 2);
  });

  testWidgets('qua ngày giữ hàng chờ tạm dừng, không tự gửi lại', (t) async {
    final first = Completer<http.Response>();
    var calls = 0;
    const ok = '{"proposal":{"message":"OK","title":"","dueAt":"","timeZone":""}}';
    final book = ClockBook(MockClient((request) async {
        if (request.method == 'POST' && request.url.path.endsWith('/ai/chats')) return http.Response('{}', 200);
      calls++;
      if (calls == 1) return first.future;
      if (calls == 2) return http.Response('{}', 409);
      return http.Response(ok, 200);
    }));
    await t.pumpWidget(AIChatApp(book));
    await t.pumpAndSettle();
    final home = t.state<AIChatHome>(find.byType(AIChatApp));
    home.update(() { home.active = true; book.token = 'session'; book.userId = 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa'; });
    home.checkChatDay();
    home.submitText('Tin đầu tiên');
    await t.pump();
    home.submitText('Tin chờ');
    first.complete(http.Response(ok, 200));
    await t.pumpAndSettle();
    expect(home.queuedMessages, ['Tin chờ']);
    book.date = DateTime(2026, 12, 21);
    home.checkChatDay();
    await t.pumpAndSettle();
    expect(home.queuedMessages, ['Tin chờ']);
    expect(home.queuePaused, isTrue);
    expect(calls, 2);
    home.message.text = 'Nháp mới';
    home.sendNextText();
    await t.pump();
    expect(home.queuedMessages, ['Tin chờ']);
    expect(home.message.text, 'Nháp mới');
    home.message.clear();
    home.sendNextText();
    await t.pumpAndSettle();
    expect(calls, 2);
    expect(home.queuedMessages, isEmpty);
    expect(home.message.text, 'Tin chờ');
    expect(home.chat.any((line) => line.contains('ngữ cảnh')), isTrue);
  });

  testWidgets('qua ngày khi yêu cầu đang chạy vẫn giữ hàng chờ nếu thất bại', (t) async {
    final first = Completer<http.Response>();
    final second = Completer<http.Response>();
    var calls = 0;
    const ok = '{"proposal":{"message":"OK","title":"","dueAt":"","timeZone":""}}';
    final book = ClockBook(MockClient((request) {
      if (request.url.path.endsWith('/ai/chats')) return Future.value(http.Response('{}', 200));
      calls++;
      return calls == 1 ? first.future : second.future;
    }));
    await t.pumpWidget(AIChatApp(book));
    await t.pumpAndSettle();
    final home = t.state<AIChatHome>(find.byType(AIChatApp));
    home.update(() { home.active = true; book.token = 'session'; book.userId = 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa'; });
    home.checkChatDay();
    home.submitText('Tin đầu tiên');
    await t.pump();
    home.submitText('Tin chờ');
    first.complete(http.Response(ok, 200));
    await t.pump();
    await t.pump(const Duration(milliseconds: 50));
    expect(calls, 2);
    book.date = DateTime(2026, 12, 21);
    second.complete(http.Response('{}', 409));
    await t.pumpAndSettle();
    expect(home.queuedMessages, ['Tin chờ']);
    expect(home.queuePaused, isTrue);
    expect(calls, 2);
  });

  testWidgets('tin mới sau qua ngày không xóa hay tự gửi tin chờ cũ', (t) async {
    final first = Completer<http.Response>();
    var calls = 0;
    const ok = '{"proposal":{"message":"OK","title":"","dueAt":"","timeZone":""}}';
    final book = ClockBook(MockClient((request) async {
        if (request.method == 'POST' && request.url.path.endsWith('/ai/chats')) return http.Response('{}', 200);
      calls++;
      if (calls == 1) return first.future;
      if (calls == 2) return http.Response('{}', 409);
      return http.Response(ok, 200);
    }));
    await t.pumpWidget(AIChatApp(book));
    await t.pumpAndSettle();
    final home = t.state<AIChatHome>(find.byType(AIChatApp));
    home.update(() { home.active = true; book.token = 'session'; book.userId = 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa'; });
    home.checkChatDay();
    home.submitText('Tin đầu tiên');
    await t.pump();
    home.submitText('Tin chờ cũ');
    first.complete(http.Response(ok, 200));
    await t.pumpAndSettle();
    book.date = DateTime(2026, 12, 21);
    home.checkChatDay();
    home.submitText('Tin ngày mới');
    await t.pumpAndSettle();
    expect(calls, 3);
    expect(home.queuedMessages, ['Tin chờ cũ']);
    expect(home.queuePaused, isTrue);
  });

  testWidgets('qua ngày giữ tệp PDF và nội dung đang nhập, không tự gửi', (t) async {
    var calls = 0;
    final book = ClockBook(MockClient((request) async {
        if (request.method == 'POST' && request.url.path.endsWith('/ai/chats')) return http.Response('{}', 200); calls++; return http.Response('{}', 500); }));
    await t.pumpWidget(AIChatApp(book));
    await t.pumpAndSettle();
    final home = t.state<AIChatHome>(find.byType(AIChatApp));
    home.update(() { home.active = true; book.token = 'session'; book.userId = 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa'; });
    home.checkChatDay();
    home.selectFiles([(name: 'chi-tieu.pdf', text: 'nội dung PDF', image: null)]);
    home.message.text = 'Phân tích giúp tôi';
    book.date = DateTime(2026, 12, 21);
    home.checkChatDay();
    await t.pumpAndSettle();
    expect(home.chatFiles.map((f) => f.name), ['chi-tieu.pdf']);
    expect(home.message.text, 'Phân tích giúp tôi');
    expect(calls, 0);
  });

  testWidgets('qua ngày giữ cảnh báo kết quả chưa rõ của tin chờ', (t) async {
    final first = Completer<http.Response>();
    var calls = 0;
    const ok = '{"proposal":{"message":"OK","title":"","dueAt":"","timeZone":""}}';
    final book = ClockBook(MockClient((request) async {
        if (request.method == 'POST' && request.url.path.endsWith('/ai/chats')) return http.Response('{}', 200);
      calls++;
      if (calls == 1) return first.future;
      throw TimeoutException('timeout');
    }));
    await t.pumpWidget(AIChatApp(book));
    await t.pumpAndSettle();
    final home = t.state<AIChatHome>(find.byType(AIChatApp));
    home.update(() { home.active = true; book.token = 'session'; book.userId = 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa'; });
    home.checkChatDay();
    home.submitText('Tin đầu tiên');
    await t.pump();
    home.submitText('Ghi chi tiêu');
    first.complete(http.Response(ok, 200));
    await t.pumpAndSettle();
    book.date = DateTime(2026, 12, 21);
    home.checkChatDay();
    await t.pumpAndSettle();
    expect(home.chat.any((line) => line.contains('kiểm tra') && line.contains('sổ')), isTrue);
    home.sendNextText();
    await t.pumpAndSettle();
    expect(home.message.text, 'Ghi chi tiêu');
    expect(home.chat.any((line) => line.contains('kiểm tra') && line.contains('sổ')), isTrue);
    expect(calls, 2);
  });

  testWidgets('timeout rồi 429 vẫn cảnh báo kết quả cũ chưa rõ qua ngày', (t) async {
    final first = Completer<http.Response>();
    var calls = 0;
    const ok = '{"proposal":{"message":"OK","title":"","dueAt":"","timeZone":""}}';
    final book = ClockBook(MockClient((request) async {
        if (request.method == 'POST' && request.url.path.endsWith('/ai/chats')) return http.Response('{}', 200);
      calls++;
      if (calls == 1) return first.future;
      if (calls == 2) throw TimeoutException('timeout');
      return http.Response('{}', 429);
    }));
    await t.pumpWidget(AIChatApp(book));
    await t.pumpAndSettle();
    final home = t.state<AIChatHome>(find.byType(AIChatApp));
    home.update(() { home.active = true; book.token = 'session'; book.userId = 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa'; });
    home.checkChatDay();
    home.submitText('Tin đầu tiên');
    await t.pump();
    home.submitText('Ghi chi tiêu');
    first.complete(http.Response(ok, 200));
    await t.pumpAndSettle();
    expect(calls, 2);
    home.sendNextText();
    await t.pumpAndSettle();
    expect(calls, 3);
    book.date = DateTime(2026, 12, 21);
    home.checkChatDay();
    await t.pumpAndSettle();
    expect(home.queuedMessages, ['Ghi chi tiêu']);
    expect(home.chat.any((line) => line.contains('kiểm tra') && line.contains('sổ')), isTrue);
    home.sendNextText();
    await t.pumpAndSettle();
    expect(home.message.text, 'Ghi chi tiêu');
    expect(home.chat.any((line) => line.contains('kiểm tra') && line.contains('sổ')), isTrue);
    expect(calls, 3);
  });

  testWidgets('qua ngày giữ ngày và ý định của bản nháp cùng phiên', (t) async {
    final book = ClockBook(MockClient((_) async => http.Response('{}', 500)));
    await t.pumpWidget(AIChatApp(book));
    await t.pumpAndSettle();
    final home = t.state<AIChatHome>(find.byType(AIChatApp));
    home.update(() { home.active = true; book.token = 'session'; book.userId = 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa'; });
    home.checkChatDay();
    final selectedDay = DateTime(2026, 12, 19);
    home.startEntry(selectedDay);
    home.message.text = 'Mua sữa';
    book.date = DateTime(2026, 12, 21);
    home.checkChatDay();
    expect(home.entryDay, selectedDay);
    expect(home.message.text, 'Mua sữa');
    home.startTool('record_debt_payment', {'id': 'debt-1', 'name': 'Khoản nợ'});
    book.date = DateTime(2026, 12, 22);
    home.checkChatDay();
    expect(home.entryScope?.id, 'debt-1');
    expect(home.entryScope?.tool, 'record_debt_payment');
  });

  testWidgets('qua ngày giữ ảnh chưa gửi cùng phiên nhưng không giữ khi đổi tài khoản', (t) async {
    var calls = 0;
    final book = ClockBook(MockClient((request) async {
        if (request.method == 'POST' && request.url.path.endsWith('/ai/chats')) return http.Response('{}', 200); calls++; return http.Response('{}', 500); }));
    await t.pumpWidget(AIChatApp(book));
    await t.pumpAndSettle();
    final home = t.state<AIChatHome>(find.byType(AIChatApp));
    home.update(() { home.active = true; book.token = 'session'; book.userId = 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa'; });
    home.checkChatDay();
    final image = base64Decode('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII=');
    home.selectFiles([(name: 'anh.png', text: '', image: image)]);
    home.message.text = 'Phân tích ảnh';
    book.date = DateTime(2026, 12, 21);
    home.checkChatDay();
    await t.pumpAndSettle();
    expect(home.chatFiles.single.name, 'anh.png');
    expect(home.chatFiles.single.image, image);
    expect(home.message.text, 'Phân tích ảnh');
    expect(calls, 0);
    book.forcedGeneration = book.sessionGeneration + 1;
    book.token = 'new-session';
    book.userId = 'bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb';
    book.date = DateTime(2026, 12, 22);
    home.checkChatDay();
    await t.pumpAndSettle();
    expect(home.chatFiles, isEmpty);
    expect(calls, 0);
  });

  testWidgets('tin thường timeout giữ cảnh báo kiểm tra sổ sau qua ngày', (t) async {
    var calls = 0;
    final book = ClockBook(MockClient((request) async {
        if (request.method == 'POST' && request.url.path.endsWith('/ai/chats')) return http.Response('{}', 200); calls++; throw TimeoutException('timeout'); }));
    await t.pumpWidget(AIChatApp(book));
    await t.pumpAndSettle();
    final home = t.state<AIChatHome>(find.byType(AIChatApp));
    home.update(() { home.active = true; book.token = 'session'; book.userId = 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa'; });
    home.checkChatDay();
    home.message.text = 'Ghi chi tiêu';
    home.submitText(home.message.text);
    await t.pumpAndSettle();
    expect(home.message.text, 'Ghi chi tiêu');
    book.date = DateTime(2026, 12, 21);
    home.checkChatDay();
    await t.pumpAndSettle();
    expect(home.message.text, 'Ghi chi tiêu');
    expect(home.chat.any((line) => line.contains('kiểm tra') && line.contains('sổ')), isTrue);
    expect(calls, 1);
  });

  testWidgets('đang nhập tin mới khi tin cũ timeout vẫn giữ tin cũ qua ngày', (t) async {
    final response = Completer<http.Response>();
    final book = ClockBook(MockClient((_) => response.future));
    await t.pumpWidget(AIChatApp(book));
    await t.pumpAndSettle();
    final home = t.state<AIChatHome>(find.byType(AIChatApp));
    home.update(() { home.active = true; book.token = 'session'; book.userId = 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa'; });
    home.checkChatDay();
    home.message.text = 'Ghi chi tiêu cũ';
    home.submitText(home.message.text);
    await t.pump();
    home.message.text = 'Tin mới đang soạn';
    response.completeError(TimeoutException('timeout'));
    await t.pumpAndSettle();
    book.date = DateTime(2026, 12, 21);
    home.checkChatDay();
    await t.pumpAndSettle();
    expect(home.message.text, 'Tin mới đang soạn');
    expect(home.queuedMessages, ['Ghi chi tiêu cũ']);
    expect(home.chat.any((line) => line.contains('kiểm tra') && line.contains('sổ')), isTrue);
  });

  testWidgets('mở lịch sử giữ cảnh báo của nháp chưa rõ kết quả', (t) async {
    final book = ClockBook(MockClient((req) async {
        if (req.method == 'POST' && req.url.path.endsWith('/ai/chats')) return http.Response('{}', 200);
      if (req.url.path.endsWith('/ai/chat')) throw TimeoutException('timeout');
      return http.Response('{"conversationId":"aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa","messages":[{"role":"assistant","content":"History"}]}', 200);
    }));
    await t.pumpWidget(AIChatApp(book));
    await t.pumpAndSettle();
    final home = t.state<AIChatHome>(find.byType(AIChatApp));
    home.update(() { home.active = true; book.token = 'session'; book.userId = 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa'; });
    home.checkChatDay();
    home.message.text = 'Ghi chi tiêu';
    home.submitText(home.message.text);
    await t.pumpAndSettle();
    final opening = home.openChat('latest');
    await t.pumpAndSettle();
    await opening;
    expect(home.message.text, 'Ghi chi tiêu');
    expect(home.chat.any((line) => line.contains('kiểm tra') && line.contains('sổ')), isTrue);
  });

  testWidgets('đổi phiên không giữ hàng chờ của tài khoản cũ khi mở lịch sử', (t) async {
    final response = Completer<http.Response>();
    final book = ClockBook(MockClient((req) {
      if (req.url.path.endsWith('/ai/chat')) return response.future;
      return Future.value(http.Response('{"conversationId":"new","messages":[]}', 200));
    }));
    await t.pumpWidget(AIChatApp(book));
    await t.pumpAndSettle();
    final home = t.state<AIChatHome>(find.byType(AIChatApp));
    home.update(() { home.active = true; book.token = 'session'; book.userId = 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa'; });
    home.checkChatDay();
    home.message.text = 'Nội dung riêng A';
    home.submitText(home.message.text);
    await t.pump();
    home.message.text = 'Nháp riêng A';
    response.completeError(TimeoutException('timeout'));
    await t.pumpAndSettle();
    book.forcedGeneration = book.sessionGeneration + 1;
    book.token = 'session-b';
    book.userId = 'bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb';
    final opening = home.openChat('latest');
    await t.pumpAndSettle();
    await opening;
    expect(home.queuedMessages, isEmpty);
    expect(home.message.text, isEmpty);
    expect(home.chatFiles, isEmpty);
  });

  testWidgets('ảnh lỗi không bị ghép vào nháp mới và khôi phục đúng khi xem lại', (t) async {
    final response = Completer<http.Response>();
    final book = ClockBook(MockClient((_) => response.future));
    await t.pumpWidget(AIChatApp(book));
    await t.pumpAndSettle();
    final home = t.state<AIChatHome>(find.byType(AIChatApp));
    home.update(() { home.active = true; book.token = 'session'; book.userId = 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa'; });
    home.checkChatDay();
    final image = base64Decode('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII=');
    home.selectFiles([(name: 'anh.png', text: '', image: image)]);
    home.message.text = 'Đọc ảnh A';
    home.submitText(home.message.text);
    await t.pump();
    home.message.text = 'Nháp B';
    response.completeError(TimeoutException('timeout'));
    await t.pumpAndSettle();
    expect(home.message.text, 'Nháp B');
    expect(home.chatFiles, isEmpty);
    expect(home.queuedMessages, ['Đọc ảnh A']);
    home.sendNextText();
    await t.pump();
    expect(home.message.text, 'Nháp B');
    home.message.clear();
    home.sendNextText();
    await t.pumpAndSettle();
    expect(home.message.text, 'Đọc ảnh A');
    expect(home.chatFiles.single.image, image);
  });

  testWidgets('ảnh mới không chữ không bị ghép với ảnh lỗi', (t) async {
    final response = Completer<http.Response>();
    final book = ClockBook(MockClient((_) => response.future));
    await t.pumpWidget(AIChatApp(book));
    await t.pumpAndSettle();
    final home = t.state<AIChatHome>(find.byType(AIChatApp));
    home.update(() { home.active = true; book.token = 'session'; book.userId = 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa'; });
    home.checkChatDay();
    final image = base64Decode('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII=');
    home.selectFiles([(name: 'a.png', text: '', image: image)]);
    home.message.text = 'Ảnh A';
    home.submitText(home.message.text);
    await t.pump();
    home.selectFiles([(name: 'b.png', text: '', image: image)]);
    response.completeError(TimeoutException('timeout'));
    await t.pumpAndSettle();
    expect(home.message.text, isEmpty);
    expect(home.chatFiles.single.name, 'b.png');
    expect(home.queuedMessages, ['Ảnh A']);
    home.sendNextText();
    await t.pumpAndSettle();
    expect(home.chatFiles.single.name, 'b.png');
    expect(home.queuedMessages, ['Ảnh A']);
    expect(find.textContaining('tệp hoặc ngữ cảnh đang soạn'), findsOneWidget);
  });

  testWidgets('ngày và khoản nợ của lượt lỗi không bị gắn vào nháp mới', (t) async {
    final response = Completer<http.Response>();
    final book = ClockBook(MockClient((_) => response.future));
    await t.pumpWidget(AIChatApp(book));
    await t.pumpAndSettle();
    final home = t.state<AIChatHome>(find.byType(AIChatApp));
    home.update(() { home.active = true; book.token = 'session'; book.userId = 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa'; });
    home.checkChatDay();
    home.startTool('record_debt_payment', {'id': 'debt-1', 'name': 'Khoản nợ'});
    home.message.text = 'Trả nợ A';
    home.submitText(home.message.text);
    await t.pump();
    home.message.text = 'Nháp B';
    response.completeError(TimeoutException('timeout'));
    await t.pumpAndSettle();
    expect(home.entryScope, isNull);
    expect(home.queuedMessages, ['Trả nợ A']);
    home.message.clear();
    home.sendNextText();
    await t.pumpAndSettle();
    expect(home.message.text, 'Trả nợ A');
    expect(home.entryScope?.id, 'debt-1');
    expect(home.entryScope?.tool, 'record_debt_payment');
  });

  testWidgets('không gửi lại thao tác nợ nếu dữ liệu đã thay đổi', (t) async {
    final response = Completer<http.Response>();
    var calls = 0;
    final book = ClockBook(MockClient((request) {
      if (request.url.path.endsWith('/ai/chats')) return Future.value(http.Response('{}', 200));
      calls++; return response.future; }));
    await t.pumpWidget(AIChatApp(book));
    await t.pumpAndSettle();
    final home = t.state<AIChatHome>(find.byType(AIChatApp));
    home.update(() { home.active = true; book.token = 'session'; book.userId = 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa'; });
    home.checkChatDay();
    book.revision = 10;
    home.startTool('record_debt_payment', {'id': 'debt-1', 'name': 'Khoản nợ'});
    home.message.text = 'Trả 100 nghìn';
    home.submitText(home.message.text);
    await t.pump();
    home.message.text = 'Nháp khác';
    response.completeError(TimeoutException('timeout'));
    await t.pumpAndSettle();
    home.message.clear();
    home.sendNextText();
    await t.pumpAndSettle();
    book.revision = 11;
    home.submitText(home.message.text);
    await t.pump();
    expect(calls, 1);
    expect(home.message.text, 'Trả 100 nghìn');
    expect(home.entryScope?.paymentRevision, 10);
    expect(find.textContaining('kiểm tra'), findsWidgets);
  });

  testWidgets('cùng chữ nhưng nháp mới không nhận nhầm ảnh của tin lỗi', (t) async {
    final response = Completer<http.Response>();
    final book = ClockBook(MockClient((_) => response.future));
    await t.pumpWidget(AIChatApp(book));
    await t.pumpAndSettle();
    final home = t.state<AIChatHome>(find.byType(AIChatApp));
    home.update(() { home.active = true; book.token = 'session'; book.userId = 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa'; });
    home.checkChatDay();
    final image = base64Decode('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII=');
    home.selectFiles([(name: 'anh.png', text: '', image: image)]);
    home.message.text = 'Đọc ảnh';
    home.submitText(home.message.text);
    await t.pump();
    home.message.text = 'Đọc ảnh';
    response.completeError(TimeoutException('timeout'));
    await t.pumpAndSettle();
    expect(home.message.text, 'Đọc ảnh');
    expect(home.chatFiles, isEmpty);
    expect(home.queuedMessages, ['Đọc ảnh']);
  });

  testWidgets('không gửi thêm tệp khi còn tệp lỗi đang chờ xem lại', (t) async {
    final response = Completer<http.Response>();
    var calls = 0;
    final book = ClockBook(MockClient((request) {
      if (request.url.path.endsWith('/ai/chats')) return Future.value(http.Response('{}', 200));
      calls++; return response.future; }));
    await t.pumpWidget(AIChatApp(book));
    await t.pumpAndSettle();
    final home = t.state<AIChatHome>(find.byType(AIChatApp));
    home.update(() { home.active = true; book.token = 'session'; book.userId = 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa'; });
    home.checkChatDay();
    final image = base64Decode('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII=');
    home.selectFiles([(name: 'a.png', text: '', image: image)]);
    home.message.text = 'Ảnh A';
    home.submitText(home.message.text);
    await t.pump();
    home.message.text = 'Nháp B';
    response.completeError(TimeoutException('timeout'));
    await t.pumpAndSettle();
    home.selectFiles([(name: 'b.png', text: '', image: image)]);
    home.submitText(home.message.text);
    await t.pumpAndSettle();
    expect(calls, 1);
    expect(home.message.text, 'Nháp B');
    expect(home.chatFiles.single.name, 'b.png');
    expect(home.queuedMessages, ['Ảnh A']);
  });

  testWidgets('khôi phục đúng ngữ cảnh tệp của tin lỗi', (t) async {
    final response = Completer<http.Response>();
    final book = ClockBook(MockClient((_) => response.future));
    await t.pumpWidget(AIChatApp(book));
    await t.pumpAndSettle();
    final home = t.state<AIChatHome>(find.byType(AIChatApp));
    home.update(() { home.active = true; book.token = 'session'; book.userId = 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa'; });
    home.checkChatDay();
    home.selectFiles([(name: 'a.pdf', text: 'Nội dung A', image: null)]);
    home.fileMessages.addAll([{'role':'user','content':'Câu A'}, {'role':'assistant','content':'Trả lời A'}]);
    home.message.text = 'Hỏi tiếp A';
    home.submitText(home.message.text);
    await t.pump();
    home.message.text = 'Nháp B';
    response.completeError(TimeoutException('timeout'));
    await t.pumpAndSettle();
    home.selectFiles([(name: 'b.pdf', text: 'Nội dung B', image: null)]);
    home.selectFiles([]);
    home.message.clear();
    home.sendNextText();
    await t.pumpAndSettle();
    expect(home.chatFiles.single.name, 'a.pdf');
    expect(home.fileMessages, [{'role':'user','content':'Câu A'}, {'role':'assistant','content':'Trả lời A'}]);
  });

  testWidgets('đổi phiên xóa snapshot tệp lỗi của tài khoản cũ', (t) async {
    final response = Completer<http.Response>();
    final book = ClockBook(MockClient((_) => response.future));
    await t.pumpWidget(AIChatApp(book));
    await t.pumpAndSettle();
    final home = t.state<AIChatHome>(find.byType(AIChatApp));
    home.update(() { home.active = true; book.token = 'session'; book.userId = 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa'; });
    home.checkChatDay();
    home.selectFiles([(name: 'a.pdf', text: 'Nội dung A', image: null)]);
    home.message.text = 'Hỏi A';
    home.submitText(home.message.text);
    await t.pump();
    home.message.text = 'Nháp B';
    response.completeError(TimeoutException('timeout'));
    await t.pumpAndSettle();
    expect(home.queuedMessages, ['Hỏi A']);
    home.resetAiConversation();
    book.forcedGeneration = book.sessionGeneration + 1;
    book.userId = 'bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb';
    home.message.clear();
    home.sendNextText();
    await t.pumpAndSettle();
    expect(home.queuedMessages, isEmpty);
    expect(home.chatFiles, isEmpty);
    expect(home.fileMessages, isEmpty);
  });
}
