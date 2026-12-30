import 'dart:async';
import 'dart:convert';
import 'dart:math';
import 'dart:typed_data';

import 'package:app/book.dart';
import 'package:app/device_session.dart';
import 'package:app/main.dart';
import 'package:flutter/foundation.dart' show listEquals;
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_secure_storage/flutter_secure_storage.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';
import 'package:image/image.dart' as img;
import 'package:shared_preferences/shared_preferences.dart';

const owner = 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa';
const thread = 'bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb';
const messageId = 'cccccccc-cccc-4ccc-8ccc-cccccccccccc';
final dot = base64Decode('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII=');

class NoDevice extends DeviceSession {
  @override
  bool get supported => false;
}

class TestBook extends Book {
  TestBook(http.Client client) : super(web: false, apiUrl: 'https://api.example.test', deviceSession: NoDevice(), client: client);
  @override
  bool get supportsPhotoScan => true;
  @override
  bool get supportsChatPhotos => true;
}

class App extends Steward {
  const App(this.book, {super.key});
  final Book book;
  @override
  State<Steward> createState() => AppHome();
}

class AppHome extends Home {
  @override
  Book get b => (widget as App).book;
  @override
  Future<String?> aiSharing({bool settings = false}) => Future.value('Test AI');
}

http.Response reply(Object body, [int status = 200]) =>
    http.Response.bytes(utf8.encode(jsonEncode(body)), status, headers: {'content-type': 'application/json; charset=utf-8'});

Map<String, dynamic> answer(String text) => {
  'conversationId': thread,
  'messageId': messageId,
  'proposal': {'message': text, 'title': '', 'dueAt': '', 'timeZone': ''},
};

void main() {
  final messenger = TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger;
  final saved = <Map>[];
  setUp(() {
    saved.clear();
    messenger.setMockMethodCallHandler(const MethodChannel('cloud.financialsteward.app/chat_photos'), (call) async {
      if (call.method == 'save') saved.add(call.arguments as Map);
      if (call.method == 'read') {
        return [for (final s in saved) if (s['message'] == call.arguments['message']) ...(s['images'] as List).cast<Uint8List>()];
      }
      return null;
    });
  });

  Future<AppHome> open(WidgetTester t, http.Client client) async {
    final book = TestBook(client);
    await t.pumpWidget(App(book));
    await t.pumpAndSettle();
    final home = t.state<AppHome>(find.byType(App));
    home.update(() { home.active = true; home.tab = 2; book.token = 'test'; book.userId = owner; });
    home.checkChatDay();
    await t.pumpAndSettle();
    return home;
  }

  testWidgets('Đang chờ Cú trả lời vẫn gửi thêm được chữ và ảnh, đúng thứ tự', (t) async {
    final waiting = [Completer<http.Response>(), Completer<http.Response>(), Completer<http.Response>()];
    final sent = <Map>[];
    final paths = <Uri>[];
    final home = await open(t, MockClient((r) {
      if (!r.url.path.endsWith('/ai/chat')) return Future.value(reply({}));
      paths.add(r.url);
      sent.add(jsonDecode(utf8.decode(r.bodyBytes)));
      return waiting[sent.length - 1].future;
    }));
    home.submitText('Câu một');
    await t.pump();
    home.selectFiles([(name: 'a.png', text: '[Ảnh đính kèm]', image: dot), (name: 'b.png', text: '[Ảnh đính kèm]', image: dot)]);
    await t.pump();
    // The send button works while Cú is answering, even without a caption.
    await t.tap(find.byTooltip('Ghi sổ từ ảnh'));
    await t.pump();
    expect(home.chatFiles, isEmpty);
    expect(find.text('2 ảnh'), findsOneWidget);
    home.submitText('Câu ba');
    await t.pump();
    expect(home.queuedMessages, hasLength(2));
    expect(sent, hasLength(1));
    waiting[0].complete(reply(answer('Trả lời một')));
    await t.pump(const Duration(milliseconds: 50));
    await t.pump(const Duration(milliseconds: 50));
    expect(sent, hasLength(2));
    expect(sent[1]['images'], hasLength(2));
    expect(sent[1]['messages'].last['content'], startsWith('[Ảnh] '));
    // A draft started meanwhile stays in the composer.
    home.message.text = 'Đang gõ dở';
    waiting[1].complete(reply(answer('Trả lời hai')));
    await t.pump(const Duration(milliseconds: 50));
    await t.pump(const Duration(milliseconds: 50));
    expect(sent, hasLength(3));
    expect(sent[2]['images'], isNull);
    expect(sent[2]['document'], isNull);
    expect(sent[2]['messages'].last['content'], 'Câu ba');
    waiting[2].complete(reply(answer('Trả lời ba')));
    await t.pumpAndSettle();
    expect(home.message.text, 'Đang gõ dở');
    expect(home.queuedMessages, isEmpty);
    expect(home.chat.where((c) => c.startsWith('Trả lời')), ['Trả lời một', 'Trả lời hai', 'Trả lời ba']);
    final photoBubble = home.chat.indexWhere((c) => c.startsWith('Bạn · [Ảnh]'));
    expect(home.sentPhotos[photoBubble], hasLength(2));
    expect(saved.single['images'], hasLength(2));
    expect(paths.first.queryParameters['turn'], 'long');
  });

  testWidgets('Ảnh chờ gửi bị lỗi vẫn giữ nguyên ảnh để gửi lại', (t) async {
    final first = Completer<http.Response>();
    var calls = 0;
    final bodies = <Map>[];
    final home = await open(t, MockClient((r) async {
      if (!r.url.path.endsWith('/ai/chat')) return reply({});
      bodies.add(jsonDecode(utf8.decode(r.bodyBytes)));
      return switch (++calls) { 1 => first.future, 2 => reply({'error': 'x'}, 503), _ => reply(answer('Đã đọc ảnh')) };
    }));
    home.submitText('Câu một');
    await t.pump();
    home.selectFiles([(name: 'a.png', text: '[Ảnh đính kèm]', image: dot)]);
    home.submitText('');
    first.complete(reply(answer('Một')));
    await t.pumpAndSettle();
    expect(home.queuedMessages, hasLength(1));
    expect(home.chatFiles, isEmpty);
    home.sendNextText();
    await t.pumpAndSettle();
    expect(bodies.last['images'], hasLength(1));
    expect(home.queuedMessages, isEmpty);
    expect(home.chat.where((c) => c.startsWith('Bạn · [Ảnh]')), hasLength(1));
  });

  test('Ảnh lớn thành JPEG đủ nét trong phần dung lượng của từng ảnh', () {
    final random = Random(1);
    final noisy = img.Image(width: 740, height: 1600, numChannels: 4);
    for (final p in noisy) {
      final text = p.y % 40 < 14 && random.nextInt(3) == 0 ? 30 : 245;
      p.setRgba(text, text, text, 255);
    }
    final data = encodeChatJpeg((noisy.getBytes(), 740, 1600, 2500 * 1024 ~/ 8))!;
    final decoded = img.decodeJpg(data)!;
    expect((decoded.width, decoded.height), (740, 1600));
    expect(data.length, lessThanOrEqualTo(2500 * 1024 ~/ 8));
    expect(encodeChatJpeg((noisy.getBytes(), 740, 1600, 100)), isNull);
    final clear = encodeChatJpeg((Uint8List(4 * 16 * 16), 16, 16, 100000))!;
    expect(img.decodeJpg(clear)!.getPixel(8, 8).r, greaterThan(245));
  });

  testWidgets('Quét giữ nguyên ảnh gốc trong chat, chỉ thu nhỏ bản gửi AI và giữ đúng STT', (t) async {
    FlutterSecureStorage.setMockInitialValues({});
    SharedPreferences.setMockInitialValues({'owlSounds':false,'cu.aiSharing.v1.https://api.example.test.$owner':'Test AI'});
    final sent = <Map>[];
    final home = await open(t, MockClient((r) async {
      if (!r.url.path.endsWith('/ai/chat')) return reply({});
      sent.add(jsonDecode(utf8.decode(r.bodyBytes)));
      if (sent.last['readReceipts'] == true) {
        return reply({'readings': [
          for (final amount in [35000,85000])
            {'status':'success','direction':'out','amount':amount,'date':'2025-12-29'},
        ]});
      }
      return reply(answer('Hai khoản này dùng cho việc gì?'));
    }));
    // Uncompressed PNG exceeds the entire upload budget on its own.
    final originals = [
      img.encodePng(img.Image(width: 1170, height: 2532, numChannels: 1), level: 0),
      img.encodePng(img.Image(width: 390, height: 844)),
    ];
    const limit = 2500 * 1024;
    expect(originals.first.length, greaterThan(limit));
    messenger.setMockMethodCallHandler(const MethodChannel('cloud.financialsteward.app/receipts'), (call) async {
      if (call.method == 'thumbnail') return dot;
      if (call.method == 'receiptImage') return originals[int.parse(call.arguments as String)];
      return null;
    });
    home.receipts = {
      'cursor': 1.0, 'visionProvider': 'Test AI',
      'pending': <Map<String, dynamic>>[
        for (final i in [0, 1])
          {'id': 'photo-$i', 'asset': '$i', 'date': iso(home.b.today)},
      ],
    };
    unawaited(home.startScanChat(retry:true));
    await t.pump();
    // Engine image codecs finish outside the test clock.
    for (var i = 0; i < 200 && (home.scanning || home.aiBusy); i++) {
      await t.runAsync(() => Future<void>.delayed(const Duration(milliseconds: 25)));
      await t.pump();
    }
    await t.pumpAndSettle();
    expect(sent, hasLength(2));
    final body = sent.last;
    expect(body['images'], isNull);
    expect((body['scanItems'] as List).map((item) => item['amount']), [35000, 85000]);
    expect(body['scanItems'][0]['date'], '2025-12-29');
    final uploads = (sent.first['images'] as List).cast<String>().map(base64Decode).toList();
    expect(uploads.fold<int>(0, (n, bytes) => n + bytes.length), lessThanOrEqualTo(limit));
    expect(uploads.map((bytes) => img.decodeImage(bytes)!.height), [1600, 844]);
    final shown = home.sentPhotos[home.chat.indexOf('Bạn · $scanPrompt')]!;
    final feed = find.byKey(const ValueKey('assistant-conversation'));
    final album = find.descendant(of: feed, matching: find.byType(Image));
    expect(album, findsNWidgets(2));
    expect(find.byKey(const ValueKey('pending-photo-group')), findsNothing);
    home.update(() => home.hide = true);
    await t.pumpAndSettle();
    expect(album, findsNothing);
    expect(find.text('Ảnh đã ẩn'), findsOneWidget);
    home.update(() => home.hide = false);
    await t.pumpAndSettle();
    final cached = await home.b.chatPhotos.read(owner, thread, messageId);
    for (final copies in [shown, cached]) {
      expect(copies, hasLength(originals.length));
      for (final (i, original) in originals.indexed) {
        expect(listEquals(copies[i], original), isTrue, reason: 'Ảnh ${i + 1} bị thay đổi');
      }
    }
    await home.dismissPhoto(home.scanGroup.first);
    home.message.text = 'Ảnh còn lại là tiền ăn';
    home.ask(home.message.text);
    for (var i = 0; i < 200 && home.aiBusy; i++) {
      await t.runAsync(() => Future<void>.delayed(const Duration(milliseconds: 25)));
      await t.pump();
    }
    await t.pumpAndSettle();
    expect(sent.last['images'], isNull);
    expect(sent.last['scanItems'].single['amount'], 85000);
    expect(sent.last['scanItems'].single['number'], 2);
    expect(sent.last['scanQuestion'], isNot(contains('1=2')));
    expect(home.sentPhotos, hasLength(1));
    expect(saved, hasLength(1));
    expect(find.byKey(const ValueKey('pending-photo-group')), findsNothing);
    expect(album, findsNWidgets(2));
    expect(t.getTopLeft(album.first).dy, lessThan(t.getTopLeft(find.text('Ảnh còn lại là tiền ăn')).dy));
    await t.tap(find.text('Xem ảnh 2'));
    await t.pumpAndSettle();
    expect(find.text('Ảnh 2'), findsOneWidget);
    await t.tap(find.byTooltip('Đóng'));
    await t.pumpAndSettle();
    await t.tap(find.text('Để sau'));
    await t.pumpAndSettle();
    expect(home.scanPaused, isTrue);
    expect(album, findsNWidgets(2));
    home.newChat();
    await t.pumpAndSettle();
    expect(find.text('Tiếp tục với 1 ảnh chuyển khoản'), findsOneWidget);
    expect(album, findsNothing);
    expect(find.byKey(const ValueKey('pending-photo-group')), findsNothing);
  });

  testWidgets('Ảnh chỉ ghi trên máy không tự gửi cho AI khi hỏi tiếp', (t) async {
    final sent = <Map>[];
    final home = await open(t, MockClient((r) async {
      if (!r.url.path.endsWith('/ai/chat')) return reply({});
      sent.add(jsonDecode(utf8.decode(r.bodyBytes)));
      return reply(answer('Đã ghi một khoản.'));
    }));
    home.aiGeneration = home.b.sessionGeneration;
    home.sentPhotos[home.chat.length] = [dot];
    home.chat.addAll([transferBubble, 'Đã ghi 20.000 ₫']);
    home.ask('Khoản vừa ghi là gì?');
    await t.pumpAndSettle();
    expect(sent.single['images'], isNull);
    expect(sent.single['contextImages'], isNull);
  });

  testWidgets('Ảnh chuyển khoản tự ghi hiện trong thread và được lưu trên máy', (t) async {
    late AppHome home;
    home = await open(t, MockClient((r) async {
      if (r.method != 'PUT') return reply({});
      final row = (jsonDecode(utf8.decode(r.bodyBytes))['photoExpenses'] as List).single;
      return reply({
        'revision': home.b.revision + 1, 'conversationId': thread,
        'transactions': [{...row, 'type': 'expense'}],
        'messages': [
          {'role': 'user', 'deviceEvent': true, 'messageId': messageId, 'content': 'Ảnh thanh toán'},
          {'role': 'assistant', 'content': 'Đã ghi 20.000 ₫', 'transactionIds': [row['id']]},
        ],
      });
    }));
    final now = DateTime.now().millisecondsSinceEpoch / 1000;
    final day = home.b.today;
    FlutterSecureStorage.setMockInitialValues({home.receiptKey(owner): '{"cursor":1.0,"enabledAt":1.0}'});
    var thumbnails = 0;
    messenger.setMockMethodCallHandler(const MethodChannel('cloud.financialsteward.app/receipts'), (call) async {
      if (call.method == 'classify') return 'food';
      if (call.method == 'receiptImage') throw MissingPluginException();
      if (call.method == 'thumbnail') { thumbnails++; return dot; }
      if (call.method != 'scan') return null;
      return {'more': false, 'cursor': now, 'texts': [
        {'asset': 'shot-1', 'clear': true, 'created': now, 'text': 'Chuyển khoản thành công\nSố tiền: 20.000 VND\n${day.day}/${day.month}/${day.year}\nMã GD: ABC123XYZ'},
      ]};
    });
    unawaited(home.scanPhotos());
    await t.pumpAndSettle();
    // Saving keeps original; user can delete later from chat.
    expect(find.text('Giữ ảnh'), findsNothing);
    expect(home.chat.last, contains('Ảnh gốc vẫn ở trong thư viện'));
    final bubble = home.chat.indexOf(transferBubble);
    expect(bubble, greaterThanOrEqualTo(0));
    expect(home.sentPhotos[bubble], [dot]);
    expect(saved.single['message'], messageId);
    expect(saved.single['thread'], thread);
    expect(thumbnails, 1);
    expect(find.byType(LinearProgressIndicator), findsNothing);
  });

  testWidgets('Tin Cú chủ động nhắn hiện khi quay lại app, không lặp, có dấu chưa đọc', (t) async {
    final noon = DateTime.utc(2026, 12, 21, 12);
    var gets = 0;
    final home = await open(t, MockClient((r) async {
      if (!r.url.path.endsWith('/ai/chats/latest')) return reply({});
      gets++;
      return reply({'conversationId': thread, 'messages': [
        {'role': 'user', 'deviceEvent': true, 'content': 'Cú nhắn bạn'},
        {'role': 'assistant', 'proactive': 'p1', 'content': 'Ngày mai cần trả **3.000.000 ₫**'},
      ]});
    }));
    home.go(0);
    await t.pumpAndSettle();
    await home.syncProactive(at: DateTime.utc(2026, 12, 21, 23));
    expect(gets, 0);
    home.conversationId = 'different';
    await home.syncProactive(at: noon);
    expect(home.chat.where((c) => c.contains('3.000.000')), isEmpty);
    home.conversationId = thread;
    await home.syncProactive(at: noon);
    await home.syncProactive(at: noon);
    await t.pump();
    expect(gets, 3);
    expect(home.chat.where((c) => c.contains('3.000.000')), hasLength(1));
    expect(home.unreadCu, isTrue);
    expect(find.text('Cú vừa nhắn cho bạn.'), findsOneWidget);
    home.go(2);
    await t.pumpAndSettle();
    expect(home.unreadCu, isFalse);
    home.update(() => home.hide = true);
    await t.pumpAndSettle();
    expect(find.textContaining('3.000.000'), findsNothing);
  });

  testWidgets('Cú tự soát sổ chỉ bật khi được cho phép, không hỏi lại, tắt được', (t) async {
    const provider = 'Nhà cung cấp thử';
    var allowed = '';
    final sent = <Object?>[];
    final home = await open(t, MockClient((r) async {
      if (r.url.path.endsWith('/ai/provider')) return reply({'provider': provider});
      if (!r.url.path.endsWith('/proactive')) return reply({});
      if (r.method == 'PUT') { allowed = jsonDecode(r.body)['ai']; sent.add(allowed); }
      return reply({'enabled': true, 'ai': allowed});
    }));
    final prefs = await SharedPreferences.getInstance();
    await home.offerSteward();
    await t.pumpAndSettle();
    expect(find.text('Cho Cú tự soát sổ?'), findsNothing);
    await prefs.setString('cu.aiSharing.v1.${home.b.apiUrl}.${home.b.userId}', provider);
    var done = home.offerSteward();
    await t.pumpAndSettle();
    expect(find.textContaining('gửi đến $provider'), findsOneWidget);
    await t.tap(find.text('Để sau'));
    await t.pumpAndSettle();
    await done;
    expect(sent, isEmpty);
    await home.offerSteward();
    await t.pumpAndSettle();
    expect(find.text('Cho Cú tự soát sổ?'), findsNothing);
    done = home.offerSteward(settings: true);
    await t.pumpAndSettle();
    await t.tap(find.text('Cho phép'));
    await t.pumpAndSettle();
    await done;
    done = home.offerSteward(settings: true);
    await t.pumpAndSettle();
    await t.tap(find.text('Tắt'));
    await t.pumpAndSettle();
    await done;
    expect(sent, [provider, '']);
  });

  testWidgets('Tổng quan: nợ màu đỏ, ba số lãi tách riêng, thiếu hụt không phải số dư âm', (t) async {
    for (final size in const [Size(320, 640), Size(393, 852)]) {
      t.view.devicePixelRatio = 1;
      t.view.physicalSize = size;
      addTearDown(t.view.resetPhysicalSize);
      addTearDown(t.view.resetDevicePixelRatio);
      final home = await open(t, MockClient((_) async => reply({})));
      final today = home.b.today;
      home.b.data = {
        'cashOpening': {'date': iso(today), 'amount': 1000000},
        'debts': [
          {'id': 'loan', 'name': 'Vay A', 'kind': 'bank', 'original': 10000000, 'balance': 9000000, 'createdAt': '2020-01-01', 'dueDay': 28,
            'minimum': 1100000, 'fixedPlan': {'months': 10, 'fees': 0, 'lastPayment': 1100000, 'firstDueDate': '${today.year + 1}-01-28'}},
          {'id': 'other', 'name': 'Vay B', 'kind': 'personal', 'original': 5000000, 'balance': 5000000, 'createdAt': '2020-01-01', 'dueDay': 0},
        ],
        'payments': [{'id': 'p', 'debtId': 'loan', 'date': '2020-01-28', 'principal': 1000000, 'interest': 100000, 'fee': 0}],
        'cashPlans': [{'id': 'c', 'title': 'Tiền nhà', 'direction': 'out', 'status': 'planned', 'amount': 3000000,
          'dueDate': iso(DateTime(today.year, today.month + 1, 0))}],
      };
      final interest = home.interestSummary();
      expect((interest.paid, interest.left, interest.unknown), (100000, 900000, 1));
      home.go(0);
      await t.pumpAndSettle();
      expect(t.takeException(), isNull);
      expect(find.text('Tiền còn'), findsOneWidget);
      expect(find.text('Còn phải trả'), findsOneWidget);
      expect(find.text('Dư nợ hiện tại'), findsNothing);
      await t.tap(find.byTooltip('Xem thêm số liệu'));
      await t.pumpAndSettle();
      expect(t.takeException(), isNull);
      final debt = t.widget<Text>(find.text('14.000.000 ₫'));
      expect(debt.style!.color, home.red);
      expect(find.textContaining('Thiếu hụt đến cuối tháng'), findsOneWidget);
      expect(find.textContaining('-'), findsNothing);
      expect(find.byTooltip('Kỳ sau'), findsOneWidget);
      if (size.height > 700) {
        expect(find.text('Lãi phải trả'), findsOneWidget);
        expect(find.text('Lãi đã trả'), findsOneWidget);
        expect(find.text('Lãi đã thu'), findsOneWidget);
        await t.tap(find.text('Lãi đã trả'));
        await t.pumpAndSettle();
        expect(find.text('Chưa có khoản nào trong kỳ này.'), findsOneWidget);
        expect(find.text('100.000 ₫'), findsNothing);
      }
      await t.pumpWidget(const SizedBox());
    }
  });

  testWidgets('Gợi ý theo người nhận chỉ dựa vào sổ đã xác nhận', (t) async {
    final home = await open(t, MockClient((r) async => reply({})));
    final key = recipientKey('STK người nhận: 1234567890','owner');
    expect(key, isNotNull);
    expect(key, isNot(contains('1234567890')));
    expect(recipientKey('STK người nhận: 9999567890','owner'), isNot(key));
    expect(recipientKey('STK người nhận: 1234567890','other'), isNot(key));
    expect(recipientKey('STK nguồn: 1234567890','owner'), isNull);
    expect(recipientKey('STK người nhận: ****7890','owner'), isNull);
    final item = <String,dynamic>{'id':'photo-1-1','recipient':key,'outgoing':true,'date':'2026-12-20','amount':85000};
    home.receipts = {'pending':[item]};
    final rows = <Map<String,dynamic>>[];
    home.b.data['transactions'] = rows;
    expect(home.photoHint(item), isEmpty);
    for (var n = 1; n <= 2; n++) {
      final row = <String,dynamic>{'id':'t$n','category':'Tiền nhà','type':'expense','amount':85000,'date':'2026-12-19'};
      rows.add(row);
      await home.dismissPhoto(item, result:{'record':row});
      expect(home.photoHint(item)['examples'],n);
    }
    expect(home.photoHint(item)['confidence'],0.9);
    rows.last['category']='Ăn uống';
    expect(home.photoHint(item),isEmpty);
    rows.removeAt(0);
    expect(home.photoHint(item)['suggestedCategory'],'Ăn uống');
    rows.clear();
    expect(home.photoHint(item),isEmpty);
  });
}
