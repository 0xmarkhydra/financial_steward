import 'dart:convert';
import 'package:app/book.dart';
import 'package:flutter_secure_storage/flutter_secure_storage.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';
import 'package:shared_preferences/shared_preferences.dart';
import 'chat_ui_test.dart' show AIChatApp, AIChatHome, NoDevice;

const thread = 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa';

J debts() => {'debts': [
  for (final day in [20, 21])
    {'id': 'd$day', 'name': 'Bank $day', 'balance': 9000000, 'minimum': 1500000,
      'createdAt': '2026-12-10', 'dueDay': day, 'repaymentType': 'installment'},
]};

Future<(AIChatHome, Book)> open(WidgetTester t, MockClient client) async {
  SharedPreferences.setMockInitialValues({});
  FlutterSecureStorage.setMockInitialValues({});
  final book = Book(web: false, apiUrl: 'https://api.example.test', deviceSession: NoDevice(), client: client);
  await t.pumpWidget(AIChatApp(book));
  await t.pumpAndSettle();
  final h = t.state<AIChatHome>(find.byType(AIChatApp));
  h.update(() {
    h.active = true;
    h.tab = 2;
    book.token = 'test';
    book.userId = 'user';
    book.data = debts();
  });
  await t.pumpAndSettle();
  return (h, book);
}

void main() {
  testWidgets('Cú hỏi lần lượt từng khoản; "Chưa trả" được nhớ, không gọi AI', (t) async {
    final paths = <String>[];
    final (h, book) = await open(t, MockClient((r) async {
      paths.add(r.url.path);
      return http.Response('{"conversationId":"$thread"}', 200);
    }));
    final now = DateTime.utc(2026, 12, 20, 9);
    await h.offerCheckIn(at: now);
    await t.pumpAndSettle();
    expect(h.checkInPrompt, contains('Bank 20'));
    await t.ensureVisible(find.text('Chưa trả'));
    await t.tap(find.text('Chưa trả'));
    await t.pumpAndSettle();
    expect(h.chat[1], 'Bạn · Chưa trả');
    expect(h.chat[2], contains('hỏi lại ngày mai'));
    expect(h.checkInPrompt, contains('Bank 21'));
    await t.ensureVisible(find.text('Chưa trả'));
    await t.tap(find.text('Chưa trả'));
    await t.pumpAndSettle();
    expect(h.checkInPrompt, isNull);
    final length = h.chat.length;
    await h.offerCheckIn(at: now, next: true);
    expect(h.chat, hasLength(length));
    expect(paths.toSet(), {'/api/v1/ai/chats'});
    expect(book.items('payments'), isEmpty);
    // Both were put off to the next day, so both are asked about again then.
    await h.offerCheckIn(at: now.add(const Duration(days: 1)));
    await t.pumpAndSettle();
    expect(h.checkInPrompt, contains('Bank 21'));
    expect(find.textContaining('Bank 20'), findsWidgets);
  });

  testWidgets('mất mạng thì lưu lại sau, đúng thứ tự và cùng mã', (t) async {
    var offline = true;
    final posts = <J>[];
    final (h, _) = await open(t, MockClient((r) async {
      if (!r.url.path.endsWith('/ai/chats')) return http.Response('{}', 404);
      posts.add(jsonDecode(utf8.decode(r.bodyBytes)));
      if (offline) throw http.ClientException('offline');
      return http.Response('{"conversationId":"$thread"}', 200);
    }));
    h.update(() => h.tell('Một'));
    await t.pumpAndSettle();
    expect(posts, hasLength(1));
    offline = false;
    h.update(() => h.tellAll(['Bạn · Hai', 'Ba']));
    await t.pumpAndSettle();
    expect(posts, hasLength(2));
    expect(posts.last['key'], posts.first['key']);
    expect(posts.last['lines'], [
      {'role': 'assistant', 'content': 'Một'}, {'role': 'user', 'content': 'Hai'}, {'role': 'assistant', 'content': 'Ba'},
    ]);
    expect(h.conversationId, thread);
    await h.saveNotes();
    expect(posts, hasLength(2));
  });

  testWidgets('mở lại hội thoại: còn đủ câu hỏi và nút trả lời, không gửi ngược cho AI', (t) async {
    late String question;
    final (h, book) = await open(t, MockClient((r) async => http.Response.bytes(utf8.encode(jsonEncode({
      'conversationId': thread,
      'messages': [
        {'role': 'user', 'content': 'Chào Cú'}, {'role': 'assistant', 'content': 'Chào bạn'},
        {'role': 'user', 'content': 'Chưa trả', 'note': true}, {'role': 'assistant', 'content': '…', 'note': true},
        {'role': 'user', 'deviceEvent': true, 'content': 'Cú nhắn trong ứng dụng', 'note': true},
        {'role': 'assistant', 'content': question, 'note': true},
      ],
    })), 200)));
    final now = DateTime.now().toUtc().add(const Duration(hours: 7));
    book.data = {'debts': [{...(debts()['debts'] as List).first as J, 'dueDay': now.day,
      'createdAt': iso(now.subtract(const Duration(days: 3)))}]};
    question = book.debtPrompt(book.dueWindow(now).firstWhere((e) => e.day == iso(now)), now);
    await h.openChat('latest');
    await t.pumpAndSettle();
    expect(h.chat, ['Bạn · Chào Cú', 'Chào bạn', 'Bạn · Chưa trả', question]);
    expect(h.checkInPrompt, question);
    expect(find.text('Chưa trả'), findsNWidgets(2));
    expect(h.aiMessages.map((m) => m['content']), ['Chào Cú', 'Chào bạn']);
  });

  test('thông báo đọc như tin nhắn, có tên khoản nhưng không lộ số tiền', () async {
    SharedPreferences.setMockInitialValues({});
    final b = Book()..userId = 'user';
    addTearDown(b.dispose);
    b.data = debts();
    final day = DateTime.utc(2026, 12, 20), dues = b.dueWindow(day);
    final prefs = await SharedPreferences.getInstance();
    expect(b.dueNotice(day, prefs, dues), 'Hôm nay đến hạn Bank 20. Bạn trả chưa? Còn 1 khoản nữa cần xem.');
    expect(b.dueNotice(day, prefs, dues, evening: true), startsWith('Bạn đã trả Bank 20 chưa?'));
    expect(b.dueNotice(DateTime.utc(2026, 12, 19), prefs, dues), 'Ngày mai đến hạn Bank 20. Bạn chuẩn bị tiền chưa?');
    expect(b.dueNotice(day, prefs, dues), isNot(contains('₫')));
    await b.askDueLater(dues.first, '2026-12-21');
    expect(b.dueNotice(day, prefs, dues), 'Ngày mai đến hạn Bank 21. Bạn chuẩn bị tiền chưa?');
  });

  test('chạm thông báo thì hỏi lại đúng khoản đó, dù đã hỏi trong ngày', () async {
    SharedPreferences.setMockInitialValues({});
    final b = Book()..userId = 'user';
    addTearDown(b.dispose);
    b.data = debts();
    final now = DateTime.utc(2026, 12, 20, 9), dues = b.dueWindow(now);
    final prefs = await SharedPreferences.getInstance();
    await b.markDueAsked(dues.first, now, prefs);
    expect(b.dueNotice(now, prefs, dues), contains('Bank 20'));
    expect(b.nextDue(dues, now, prefs)!.name, contains('Bank 21'));
    expect(b.nextDue(dues, now, prefs, again: true)!.name, contains('Bank 20'));
    await b.askDueLater(dues.first, '2026-12-21');
    expect(b.nextDue(dues, now, prefs, again: true)!.name, contains('Bank 21'));
  });

  testWidgets('gợi ý mở đầu chỉ điền vào ô nhập', (t) async {
    final paths = <String>[];
    final (h, _) = await open(t, MockClient((r) async {
      paths.add(r.url.path);
      return http.Response('{}', 200);
    }));
    h.draftPrompt('Ghi chi 50k ăn trưa');
    await t.pumpAndSettle();
    expect(h.message.text, 'Ghi chi 50k ăn trưa');
    expect(h.chat, isEmpty);
    expect(paths, isEmpty);
  });
}
