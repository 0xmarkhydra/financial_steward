import 'package:app/main.dart';
import 'package:lucide_icons_flutter/lucide_icons.dart';
import 'package:app/book.dart';
import 'package:shared_preferences/shared_preferences.dart';
import 'package:app/device_session.dart';
import 'dart:convert';
import 'dart:async';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_markdown_plus/flutter_markdown_plus.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:flutter_secure_storage/flutter_secure_storage.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';

class AIChatApp extends Steward {
  const AIChatApp(this.book, {super.key});
  final Book book;
  @override
  State<Steward> createState() => AIChatHome();
}

class AIChatHome extends Home {
  @override
  Book get b => (widget as AIChatApp).book;

  bool useSharingDialog = false;
  @override
  Future<String?> aiSharing({bool settings = false}) =>
      useSharingDialog ? super.aiSharing(settings: settings) : Future.value('Test AI');
}

class NoDevice extends DeviceSession {
  @override
  bool get supported => false;
}

class PhotoBook extends Book {
  PhotoBook(): super(web:false, apiUrl:'https://api.example.test',deviceSession:NoDevice());
  @override
  bool get supportsPhotoScan => true;
}

class ChatPhotoBook extends Book {
  ChatPhotoBook(http.Client client): super(web:false, apiUrl:'https://api.example.test', deviceSession:NoDevice(), client:client);
  @override
  bool get supportsChatPhotos => true;
}
class NoChatPhotoBook extends Book {
  NoChatPhotoBook(http.Client client): super(web:false, apiUrl:'https://api.example.test', deviceSession:NoDevice(), client:client);
  @override
  bool get supportsChatPhotos => false;
}

class ChatDevice extends DeviceSession {
  String? pending;
  @override
  bool get supported => true;
  @override
  Future<String?> read(String url) async => null;
  @override
  Future<String?> readReminder(String url, String userId) async => pending;
  @override
  Future<void> writeReminder(String url, String userId, String value) async { pending = value; }
  @override
  Future<void> clearReminder(String url, String userId) async { pending = null; }
}

void main() {
  testWidgets('ảnh vẫn lưu theo tin khi đổi chat trước phản hồi', (t) async {
    const owner = 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa';
    const thread = 'bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb';
    const messageId = 'cccccccc-cccc-4ccc-8ccc-cccccccccccc';
    const channel = MethodChannel('cloud.financialsteward.app/chat_photos');
    final response = Completer<http.Response>();
    final calls = <MethodCall>[];
    TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger.setMockMethodCallHandler(channel, (call) async { calls.add(call); return null; });
    addTearDown(() => TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger.setMockMethodCallHandler(channel, null));
    final book = ChatPhotoBook(MockClient((_) => response.future));
    await t.pumpWidget(AIChatApp(book));
    await t.pumpAndSettle();
    final h = t.state<AIChatHome>(find.byType(AIChatApp));
    h.update(() { h.active=true; h.tab=2; book.token='session'; book.userId=owner; });
    h.selectFiles([(name:'anh.png',text:'',image:base64Decode('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII=') )]);
    h.ask('Xem ảnh');
    await t.pump();
    h.newChat();
    response.complete(http.Response(jsonEncode({'conversationId':thread,'messageId':messageId,'proposal':{'title':'','message':'OK','dueAt':'','timeZone':''}}),200));
    await t.pumpAndSettle();
    final save = calls.where((c) => c.method == 'save').single;
    expect(save.arguments['owner'], owner);
    expect(save.arguments['thread'], thread);
    expect(save.arguments['message'], messageId);
  });
  testWidgets('cảnh báo khi máy chủ cũ không cấp mã tin ảnh', (t) async {
    const channel = MethodChannel('cloud.financialsteward.app/chat_photos');
    TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger.setMockMethodCallHandler(channel, (_) async => null);
    addTearDown(() => TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger.setMockMethodCallHandler(channel, null));
    final book = ChatPhotoBook(MockClient((_) async => http.Response(jsonEncode({'conversationId':'bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb','proposal':{'title':'','message':'OK','dueAt':'','timeZone':''}}),200)));
    await t.pumpWidget(AIChatApp(book));
    await t.pumpAndSettle();
    final h = t.state<AIChatHome>(find.byType(AIChatApp));
    h.update(() { h.active=true; h.tab=2; book.token='session'; book.userId='aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa'; });
    h.selectFiles([(name:'anh.png',text:'',image:base64Decode('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII=') )]);
    h.ask('Xem ảnh');
    await t.pumpAndSettle();
    expect(h.error, contains('chưa lưu được trên thiết bị'));
  });
  testWidgets('cảnh báo khi thiết bị không hỗ trợ lưu ảnh chat', (t) async {
    final book=NoChatPhotoBook(MockClient((_) async => http.Response(jsonEncode({'conversationId':'bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb','messageId':'cccccccc-cccc-4ccc-8ccc-cccccccccccc','proposal':{'title':'','message':'OK','dueAt':'','timeZone':''}}),200)));
    await t.pumpWidget(AIChatApp(book)); await t.pumpAndSettle();
    final h=t.state<AIChatHome>(find.byType(AIChatApp));
    h.update(() { h.active=true; h.tab=2; book.token='session'; book.userId='aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa'; });
    h.selectFiles([(name:'anh.png',text:'',image:base64Decode('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII=') )]);
    h.ask('Xem ảnh'); await t.pumpAndSettle();
    expect(h.error,contains('chưa lưu được trên thiết bị'));
  });
  testWidgets('Ảnh chat không còn trong bộ nhớ được báo rõ', (t) async {
    FlutterSecureStorage.setMockInitialValues({});
    final book = Book(web: false, apiUrl: 'https://api.example.test', deviceSession: NoDevice());
    await t.pumpWidget(AIChatApp(book));
    await t.pumpAndSettle();
    final home = t.state<AIChatHome>(find.byType(AIChatApp));
    home.update(() {
      home.active = true;
      home.tab = 2;
      home.chat.add('Bạn · [Ảnh] Xem giúp tôi');
    });
    await t.pumpAndSettle();
    expect(find.text('Ảnh không khả dụng trong cuộc trò chuyện này'), findsOneWidget);
    expect(find.text('Xem giúp tôi'), findsOneWidget);

    home.update(() {
      home.sentPhotos[home.chat.length - 1] = [base64Decode('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII=')];
    });
    await t.pumpAndSettle();
    expect(find.text('Ảnh không khả dụng trong cuộc trò chuyện này'), findsNothing);
    expect(find.byType(Image), findsWidgets);
  });

  test('Category icons prefer the leaf, then the parent', () {
    expect(categorySymbol('Công việc > Công cụ AI'), LucideIcons.bot);
    expect(categorySymbol('Người yêu > Học Phí'), LucideIcons.graduationCap);
    expect(categorySymbol('Đầu tư > Crypto'), LucideIcons.bitcoin);
    expect(categorySymbol('Ăn uống > Mục riêng'), categorySymbol('Ăn uống'));
    expect(categorySymbol('Ăn uống > Cafe'), isNot(categorySymbol('Ăn uống')));
  });

  test('Report roots preserve defaults and personal categories, not arbitrary labels', () {
    final roots = expenseRoots([
      {'name':'Nhà cửa','kind':'expense','items':['Thuê nhà']},
      {'name':'Con cái','kind':'expense','items':['Học phí']},
      {'name':'Lương','kind':'income'},
    ], {'categories':[{'name':'Dự án > Công cụ AI','kind':'expense'}]});
    expect(roots[spendingPath('Thuê nhà').first], 'Nhà cửa');
    expect(roots['học phí'], 'Con cái');
    expect(roots['dự án'], 'Dự án');
    expect(roots['mua crypto'], isNull);
    expect(roots['lương'], isNull);
  });

  testWidgets('Gợi ý AI theo lượt: gửi ngay khi ô trống, không ghi đè nháp', (t) async {
    FlutterSecureStorage.setMockInitialValues({});
    var requests = 0;
    final book = Book(web: false, apiUrl: 'https://api.example.test', deviceSession: NoDevice(),
      client: MockClient((r) async {
        requests++;
        expect(jsonDecode(r.body)['recommendations'], true);
        return http.Response.bytes(utf8.encode(jsonEncode({'proposal': {
          'message': 'Thử chia nhỏ theo tuần.', 'title': '', 'dueAt': '', 'timeZone': '',
          'suggestionTones': {'Đổi sang kỳ lương hai tuần': 'plan', 'Nếu nghỉ việc?': 'caution'},
          'suggestions': ['Nếu nghỉ việc?', 'Đổi sang kỳ lương hai tuần', 'Nếu nghỉ việc?'],
        }})), 200);
      }));
    await t.pumpWidget(AIChatApp(book));
    await t.pumpAndSettle();
    final home = t.state<AIChatHome>(find.byType(AIChatApp));
    home.update(() { home.active = true; home.tab = 2; book.token = 'test'; book.userId = 'test-user'; });
    home.message.text = 'Nên chia thế nào?';
    await t.pumpAndSettle();
    await t.tap(find.byTooltip('Gửi tin nhắn'));
    await t.pumpAndSettle();
    expect(find.widgetWithIcon(OutlinedButton, LucideIcons.triangleAlert), findsOneWidget);
    expect(find.widgetWithIcon(OutlinedButton, LucideIcons.calculator), findsOneWidget);
    expect(find.text('Nếu nghỉ việc?'), findsOneWidget);
    expect(find.text('Khác'), findsOneWidget);
    await t.tap(find.text('Nếu nghỉ việc?'));
    await t.pumpAndSettle();
    expect(home.message.text, isEmpty);
    expect(requests, 2);
    home.message.text = 'Đang soạn';
    await t.pumpAndSettle();
    await t.tap(find.text('Đổi sang kỳ lương hai tuần'));
    await t.pumpAndSettle();
    expect(home.message.text, 'Đang soạn');
    expect(requests, 2);
  });
  testWidgets('Ngân sách tháng: tách nhóm, giữ cảnh báo và ẩn tiền ở màn hình hẹp', (t) async {
    FlutterSecureStorage.setMockInitialValues({});
    t.view.devicePixelRatio = 1;
    t.view.physicalSize = const Size(340, 740);
    addTearDown(t.view.resetPhysicalSize);
    addTearDown(t.view.resetDevicePixelRatio);
    final book = Book(web: false, apiUrl: 'https://api.example.test', deviceSession: NoDevice(),
      client: MockClient((r) async => http.Response.bytes(utf8.encode(jsonEncode({'proposal': {
        'message': 'Check', 'title': '', 'dueAt': '', 'timeZone': '',
        'action': {'name': 'set_budget',
          'preview': ['Ăn uống · 4.000.000 ₫','Đi lại · 900.000 ₫','Vượt dự kiến 500.000 ₫'],
          'arguments': {'budgets': [
            {'category':'Ăn uống','amount':4000000},
            {'category':'Đi lại','amount':900000},
          ]},
        },
      }})), 200)));
    await t.pumpWidget(AIChatApp(book));
    await t.pumpAndSettle();
    final home = t.state<AIChatHome>(find.byType(AIChatApp));
    home.update(() { home.active = true; book.token = 'test'; book.userId = 'test-user'; });
    home.message.text = 'Lưu kế hoạch này';
    home.startTool('set_budget');
    await t.pumpAndSettle();
    await t.tap(find.byTooltip('Gửi tin nhắn'));
    await t.pumpAndSettle();
    expect(find.textContaining('Vượt dự kiến 500.000 ₫'), findsOneWidget);
    expect(find.textContaining('4.000.000'), findsOneWidget);
    expect(find.textContaining('Ăn uống: 4.000.000 ₫\nĐi lại: 900.000 ₫'), findsOneWidget);
    home.update(() => home.hide = true);
    await t.pumpAndSettle();
    expect(find.textContaining('000 ₫'), findsNothing);
    expect(find.textContaining('Đi lại: ••••'), findsOneWidget);
    home.sendFromComposer('không');
    await t.pumpAndSettle();
    expect(home.chat.last, contains('Chưa ghi sổ'));
  });

  testWidgets('Bấm nhóm chi chỉ xem đúng kỳ, gồm nhánh con và tiền hoàn', (t) async {
    final book = Book(web:false,apiUrl:'https://api.example.test',deviceSession:NoDevice());
    await t.pumpWidget(AIChatApp(book));
    await t.pumpAndSettle();
    final h=t.state<AIChatHome>(find.byType(AIChatApp));
    h.update((){h.active=true;book.token='test';book.userId='user';});
    await t.pumpAndSettle();
    Event entry(String date,String label,int amount) => Event(date,label,-amount,true,'transactions',
      {'category':label,'type':amount<0?'income':'expense','amount':amount.abs(),if(amount<0)'refundOf':'a'});
    h.events=[
      entry('2026-01-03','Taxi tiếp khách',250000),
      entry('2026-01-04','Đi lại > Taxi/thuê xe > Công tác',130000),
      entry('2026-01-04','Taxi',-10000),
      entry('2026-01-04','Trà sữa',60000),
      entry('2025-12-31','Taxi cũ',50000),
    ];
    h.openSpending({'from':'2026-01-01','date':'2026-01-04'},'Đi lại');
    await t.pumpAndSettle();
    expect(find.text('3 khoản · 2 ngày'),findsOneWidget);
    expect(find.text('370.000 ₫'),findsOneWidget);
    expect(find.text('120.000 ₫'),findsOneWidget);
    expect(find.text('Taxi cũ'),findsNothing);
    expect(find.text('Trà sữa'),findsNothing);
    expect(t.getTopLeft(find.text('4/1/2026')).dy,lessThan(t.getTopLeft(find.text('3/1/2026')).dy));
  });

  testWidgets('Hạng mục chuẩn: mở mục con rồi tạo nhánh với Cú', (t) async {
    t.view.devicePixelRatio = 1;
    t.view.physicalSize = const Size(350, 730);
    addTearDown(t.view.resetPhysicalSize);
    addTearDown(t.view.resetDevicePixelRatio);
    final book = Book(web:false,apiUrl:'https://api.example.test',deviceSession:NoDevice(),
      client:MockClient((req) async =>http.Response(jsonEncode({'defaults':[
        {'kind':'expense','name':'Đi lại','items':['Taxi/thuê xe']},
        {'kind':'debt','name':'Đi vay'},
      ],'personal':[{'kind':'expense','name':'Đi lại > Taxi/thuê xe > Đi làm','path':['Đi lại','Taxi/thuê xe','Đi làm']}]}),200,headers:{'content-type':'application/json; charset=utf-8'})));
    await t.pumpWidget(AIChatApp(book));
    await t.pumpAndSettle();
    final h=t.state<AIChatHome>(find.byType(AIChatApp));
    h.update((){h.active=true;book.token='test';book.userId='user';});
    await t.pumpAndSettle();
    h.categories();
    await t.pumpAndSettle();
    expect(find.text('Đi làm'),findsOneWidget);
    await t.tap(find.text('Vay nợ'));
    await t.pumpAndSettle();
    expect(find.text('Đi vay'),findsOneWidget);
    await t.tap(find.text('Chi tiêu'));
    await t.pumpAndSettle();
    await t.tap(find.widgetWithText(ActionChip,'Taxi/thuê xe'));
    await t.pumpAndSettle();
    await t.tap(find.text('Thêm nhóm con'));
    await t.pumpAndSettle();
    expect(h.message.text,'Tạo danh mục chi Đi lại > Taxi/thuê xe > ');
  });

  testWidgets('Link agent chỉ chứa bản đã xem lại đến lượt được chọn', (t) async {
    t.view.devicePixelRatio = 1;
    t.view.physicalSize = const Size(350, 730);
    addTearDown(t.view.resetPhysicalSize);
    addTearDown(t.view.resetDevicePixelRatio);
    final calls = <http.Request>[];
    final key = 'x' * 43;
    final book = Book(web:false,apiUrl:'https://api.example.test',deviceSession:NoDevice(),
      client:MockClient((req) async {
        calls.add(req);
        return http.Response(jsonEncode({'token':key}),201);
      }));
    await t.pumpWidget(AIChatApp(book));
    await t.pumpAndSettle();
    final h = t.state<AIChatHome>(find.byType(AIChatApp));
    h.update(() {
      h.active=true;book.token='test';book.userId='user';
      h.chat.addAll(['Bạn · abc@example.org','Đã ghi','Bạn · tin sau']);
      h.usedTools[1]='Ghi thu chi';
    });
    await t.pumpAndSettle();
    h.shareConversation(1);
    await t.pumpAndSettle();
    final fields = find.byType(TextFormField);
    final preview = t.widget<EditableText>(find.descendant(of:fields.last, matching:find.byType(EditableText))).controller.text;
    expect(preview,contains('Ghi thu chi'));
    expect(preview, isNot(contains('example.org')));
    expect(preview, isNot(contains('tin sau')));
    expect(fields, findsOneWidget);
    await t.enterText(fields.last,'Bản đã sửa');
    expect(calls,isEmpty);
    await t.ensureVisible(find.text('Tạo liên kết'));
    await t.pumpAndSettle();
    await t.tap(find.text('Tạo liên kết'));
    await t.pumpAndSettle();
    expect(calls.single.url.path,'/api/v1/ai/shares');
    final body = jsonDecode(utf8.decode(calls.single.bodyBytes));
    expect(body.containsKey('feedback'), isFalse);
    expect(body.containsKey('sendFeedback'), isFalse);
    expect(body['transcript'],'Bản đã sửa');
    expect(h.chat.first,contains('abc@example.org'));
    expect(find.text('https://api.example.test/api/v1/shared/$key'),findsOneWidget);
  });

  testWidgets('Góp ý có một ô, gửi riêng tối đa 6 tin đã che', (t) async {
    final calls = <http.Request>[];
    final book = Book(web:false, apiUrl:'https://api.example.test', deviceSession:NoDevice(),
      client:MockClient((req) async {
        calls.add(req);
        return http.Response('{"sent":true}',201);
      }));
    await t.pumpWidget(AIChatApp(book));
    await t.pumpAndSettle();
    final h = t.state<AIChatHome>(find.byType(AIChatApp));
    h.update(() {
      h.active = true; book.token='test'; book.userId='user';
      h.chat.addAll([
        'Tin quá cũ',
        'Tin 1', 'Tin 2', 'Tin 3', 'Tin 4',
        'Bạn · abc@example.org, số 123456789; mã xác thực của tôi là 841237; ma xac thuc: 293746; CVC: 471; mã đăng nhập là 72 83 64; OTP: AB7CD; mat khau: secret987; mật khẩu của bạn là hidden987; API key: mysecretkey123; cu-0123456789abcdef0123456789abcdef; mã xác thực không gửi được; bình thường: cà phê 45k',
        'Cú · Đây là câu trả lời đang góp ý',
        'Tin sau không liên quan',
      ]);
    });
    await t.pumpAndSettle();
    h.sendProductFeedback(through: 6);
    await t.pumpAndSettle();
    expect(find.byType(TextFormField), findsOneWidget);
    expect(find.byType(CheckboxListTile), findsNothing);
    final button = find.widgetWithText(FilledButton, 'Gửi');
    expect(t.widget<FilledButton>(button).onPressed, isNull);
    await t.enterText(find.byType(TextFormField), ' Cú hỏi quá nhiều ');
    await t.pumpAndSettle();
    await t.ensureVisible(button);
    await t.tap(button);
    await t.pumpAndSettle();
    final json = jsonDecode(utf8.decode(calls.single.bodyBytes));
    expect(calls.single.url.path, '/api/v1/ai/shares');
    expect(json['feedback'], 'Cú hỏi quá nhiều');
    expect(json['feedbackOnly'], true);
    expect(json.containsKey('diagnostics'), isFalse);
    expect(json['sendFeedback'], true);
    final context = json['transcript'] as String;
    expect(context.split('\n\n'), hasLength(6));
    expect(context, contains('Đây là câu trả lời đang góp ý'));
    expect(context, contains('bình thường: cà phê 45k'));
    expect(context, contains('mã xác thực không gửi được'));
    expect(context, contains('[đã ẩn]'));
    for (final text in ['example.org', '123456789', '841237', '293746', '471', '72 83 64', 'AB7CD', 'secret987', 'hidden987', 'mysecretkey123', '0123456789abcdef0123456789abcdef', 'Tin quá cũ', 'Tin sau không liên quan']) {
      expect(context, isNot(contains(text)));
    }
    expect(find.textContaining('Đây là câu trả lời đang góp ý').hitTestable(), findsNothing);
    expect(json.containsKey('conversationId'), false);
    expect(find.text('Đã gửi góp ý. Cảm ơn bạn!'), findsOneWidget);
    expect(find.text('Sao chép liên kết'), findsNothing);
  });

  testWidgets('Kết nối ChatGPT: kiểm tra địa chỉ, đổi tài khoản, hủy và thu hồi quyền', (t) async {
    FlutterSecureStorage.setMockInitialValues({});
    const api = 'https://api.example.test';
    var revoked = false, valid = false;
    final book = Book(web: false, apiUrl: api, deviceSession: NoDevice(),
      client: MockClient((r) async {
        if (r.url.path == '/api/v1/mcp/revoke') {
          expect(r.method, 'POST');
          revoked = true;
          return http.Response('{"revoked":true}', 200);
        }
        expect(r.url.path, '/api/v1/mcp/status');
        return http.Response(jsonEncode({
          'configured': true, 'oauthIssuer': api,
          'catalog': {
            'finance:read': ['Tính lãi trả góp'],
            'finance:write': ['Ghi hoàn tiền'],
            'reminders:manage': ['Tạo lời nhắc'],
          },
          'endpoint': valid ? '$api/mcp' : '$api/mcp?token=secret',
          'reminderConnections': revoked ? 0 : 2, 'authorizedConnections': revoked ? 0 : 3, 'writeConnections': revoked ? 0 : 1,
        }), 200, headers: {'content-type': 'application/json; charset=utf-8'});
      }));
    await t.pumpWidget(AIChatApp(book));
    await t.pumpAndSettle();
    final home = t.state<AIChatHome>(find.byType(AIChatApp));
    home.update(() { home.active = true; book.token = 'test'; book.userId = 'one'; });
    await t.pumpAndSettle();
    Future<void> tap(String label) async {
      await t.ensureVisible(find.text(label));
      await t.pumpAndSettle();
      await t.tap(find.text(label));
      await t.pumpAndSettle();
    }
    home.settings();
    await t.pumpAndSettle();
    await tap('Kết nối ChatGPT');
    expect(find.text('Sổ thu chi: 2 chỉ đọc · 1 được đọc và ghi'), findsOneWidget);
    expect(find.text('2 phiên được quản lý lời nhắc'), findsOneWidget);
    expect(find.text('Sao chép địa chỉ'), findsNothing);
    expect(find.textContaining('secret'), findsNothing);
    valid = true;
    await tap('Cập nhật trạng thái');
    expect(find.text('$api/mcp'), findsOneWidget);
    await tap('Xem 3 tính năng Cú hỗ trợ');
    expect(find.text('Chỉ cần quyền đọc · 1'), findsOneWidget);
    expect(find.text('Tính lãi trả góp'), findsOneWidget);
    expect(find.text('Ghi hoàn tiền'), findsOneWidget);
    await tap('Thu gọn danh sách');
    expect(find.text('Ghi hoàn tiền'), findsNothing);
    await tap('Ngắt tất cả kết nối');
    await tap('Hủy');
    expect(revoked, isFalse);
    await tap('Ngắt tất cả kết nối');
    book.userId = 'two';
    await tap('Thu hồi quyền');
    expect(revoked, isFalse);
    await tap('Cập nhật trạng thái');
    await tap('Ngắt tất cả kết nối');
    await tap('Thu hồi quyền');
    expect(revoked, isTrue);
    expect(find.text('Chưa có phiên kết nối'), findsOneWidget);
    expect(find.text('Ngắt tất cả kết nối'), findsNothing);
  });

  testWidgets('Cây danh mục: lọc không dấu, thêm nhóm con qua chat, tách Thu và Chi', (t) async {
    t.view.devicePixelRatio = 1;
    t.view.physicalSize = const Size(350, 730);
    addTearDown(t.view.resetPhysicalSize);
    addTearDown(t.view.resetDevicePixelRatio);
    late http.Request request;
    final b = Book(web: false, apiUrl: 'https://api.example.test', deviceSession: NoDevice(),
        client: MockClient((r) async {
      request = r;
      return http.Response(jsonEncode({'revision':0,'categories':[
        {'name':'Trà sữa','kind':'expense','path':['Ăn uống','Đồ uống','Trà sữa']},
        {'name':'Gia đình > Học đàn','kind':'expense','path':['Gia đình','Học đàn']},
        {'name':'Lương','kind':'income','path':['Lương']},
      ]}), 200, headers: {'content-type':'application/json; charset=utf-8'});
    }));
    await t.pumpWidget(AIChatApp(b));
    await t.pumpAndSettle();
    final h = t.state<AIChatHome>(find.byType(AIChatApp));
    h.update(() {h.active=true;b.token='test';b.userId='user';});
    await t.pumpAndSettle();
    h.categories();
    await t.pumpAndSettle();
    expect(request.method, 'GET');
    expect(request.url.queryParameters, {'view':'categories','owner':'user'});
    expect(h.error, isEmpty);
    expect(find.text('Danh mục thu chi'), findsOneWidget);
    expect(find.text('Trà sữa'), findsNothing);
    await t.tap(find.text('Ăn uống'));
    await t.pumpAndSettle();
    expect(find.text('Đồ uống'), findsOneWidget);
    await t.tap(find.text('Thu · 1'));
    await t.pumpAndSettle();
    expect(find.text('Lương'), findsOneWidget);
    expect(find.text('Ăn uống'), findsNothing);
    await t.tap(find.text('Chi · 2'));
    await t.pumpAndSettle();
    await t.enterText(find.byType(TextField).last, 'hoc dan');
    await t.pumpAndSettle();
    expect(find.text('Ăn uống'),findsNothing);
    await t.tap(find.text('Học đàn'));
    await t.pumpAndSettle();
    await t.tap(find.text('Thêm nhóm con'));
    await t.pumpAndSettle();
    expect(h.message.text,'Tạo danh mục chi Gia đình > Học đàn > ');
    expect(h.chat,isEmpty);
  });
  testWidgets('Chạm số dư mở chat, không tự gửi hay ghi đè nháp', (t) async {
    final b = Book(web: false, apiUrl: 'https://api.example.test', deviceSession: NoDevice(),
        client: MockClient((r) async => http.Response('{}', 200)));
    await t.pumpWidget(AIChatApp(b));
    await t.pumpAndSettle();
    final h = t.state<AIChatHome>(find.byType(AIChatApp));
    h.update(() {
      h.active = true;
      b.token = 'test';
      b.userId = 'user';
      b.data['cashOpening'] = {'date': iso(b.today), 'amount': 8500000};
    });
    h.go(0);
    await t.pumpAndSettle();
    await t.tap(find.text('Tiền còn'));
    await t.pumpAndSettle();
    expect(find.text('Số dư ban đầu'), findsOneWidget);
    await t.tap(find.text('Cập nhật số dư'));
    await t.pumpAndSettle();
    expect(h.tab, 2);
    expect(h.message.text, 'Số dư hiện tại là ');
    expect(h.chat, isEmpty);
    t.platformDispatcher.accessibilityFeaturesTestValue =
        const FakeAccessibilityFeatures(disableAnimations: true);
    addTearDown(t.platformDispatcher.clearAccessibilityFeaturesTestValue);
    h.update(() {
      h.chat.add('Bạn · Số dư hiện tại là 8,5 triệu');
      h.streaming = ValueNotifier('');
    });
    await t.pumpAndSettle();
    expect(find.text('Đang kiểm tra số dư…'), findsOneWidget);
    expect(t.binding.hasScheduledFrame, isFalse);
    h.update(() => h.streaming = null);
    h.message.text = 'Bản nháp';
    b.data['walletOpenings'] = [
      {'name':'Liobank','date':iso(b.today),'amount':885027},
      {'name':'Bank','date':iso(b.today),'amount':700000},
    ];
    h.go(0);
    await t.pumpAndSettle();
    expect(find.text(h.cash(1585027)), findsOneWidget);
    await t.tap(find.text('Tiền còn'));
    await t.pumpAndSettle();
    expect(find.text('Liobank'), findsOneWidget);
    await t.binding.handlePopRoute();
    await t.pumpAndSettle();
    await t.tap(find.textContaining('Theo sổ:'));
    await t.pumpAndSettle();
    expect(find.text('Số dư ban đầu'), findsOneWidget);
    await t.tap(find.text('Cập nhật số dư'));
    await t.pumpAndSettle();
    expect(h.message.text, 'Bản nháp');
  });

  testWidgets('Xóa cả hóa đơn trả thẻ: tìm theo tổng, hủy giữ sổ, xác nhận bỏ đúng khoản phải thu', (t) async {
    var writes = 0;
    final b = Book(web:false, apiUrl:'https://api.example.test', deviceSession:NoDevice(),
      client:MockClient((r) async {
        expect(r.method,'PUT');
        final data=jsonDecode(r.body)['data'];
        expect(data['transactions'],isEmpty);
        expect(data['receivables'].single['id'],'other');
        expect(data['debts'].single['balance'],100000);
        writes++;
        return http.Response('{"revision":2}',200);
      }));
    await t.pumpWidget(AIChatApp(b));
    await t.pumpAndSettle();
    final h=t.state<AIChatHome>(find.byType(AIChatApp));
    h.update(() {
      h.active=true;
      b.token='test';
      b.userId='user';
      b.data['debts']=[{'id':'c','kind':'card','balance':700000,'name':'VCB','dueDay':20,'createdAt':iso(b.today)}];
      b.data['transactions']=[{'id':'a','cardId':'c','type':'expense','category':'Ăn tối','amount':200000,'date':iso(b.today)}];
      b.data['receivables']=[
        for(final id in ['Lan','Bình','other']) {'id':id,if(id!='other') 'billId':'a','borrower':id,'amount':200000,'date':iso(b.today),'receipts':[]}
      ];
    });
    for(final answer in ['Hủy','Xóa']){
      h.chooseDeletion('xóa hóa đơn 600k');
      await t.pumpAndSettle();
      expect(find.textContaining('Xóa cả hóa đơn 600.000'),findsOneWidget);
      expect(find.textContaining('Bỏ khoản phải thu từ Lan'),findsOneWidget);
      expect(writes,0);
      await t.ensureVisible(find.text(answer));
      await t.tap(find.text(answer));
      await t.pumpAndSettle();
    }
    expect(writes,1);
  });

  testWidgets('Cho phép xóa chỉ ghi sổ sau khi xác nhận đúng khoản', (t) async {
    var writes = 0;
    final b=Book(web:false,apiUrl:'https://api.example.test',deviceSession:NoDevice(),
      client:MockClient((r) async {
        expect(r.method,'PUT');
        expect(r.url.path,'/api/v1/state');
        expect(jsonDecode(r.body)['data']['transactions'].single['id'],'b');
        writes++;
        return http.Response('{"revision":2}',200);
      }));
    await t.pumpWidget(AIChatApp(b));
    await t.pumpAndSettle();
    final h=t.state<AIChatHome>(find.byType(AIChatApp));
    h.update(() {
      h.active=true;
      b.token='test';
      b.userId='user';
      b.data['transactions']=[
        for(final id in ['a','b']) {'id':id,'type':'expense','category':id=='a'?'Bim bim':'Trà','amount':20000,'date':iso(b.today)}
      ];
    });
    h.chooseDeletion('xoá khoản 20k');
    await t.pumpAndSettle();
    expect(find.text('Chọn giao dịch cần xóa'),findsOneWidget);
    h.close();
    await t.pumpAndSettle();
    b.data['transactions'][1]['amount']=30000;
    h.chat.add('Mình chưa thể xoá trực tiếp khoản **20.000 ₫**.');
    h.chooseDeletion('tôi cho phép xóa');
    await t.pumpAndSettle();
    expect(find.text('Xác nhận xóa'),findsOneWidget);
    expect(writes,0);
    await t.tap(find.text('Xóa'));
    await t.pumpAndSettle();
    expect(writes,1);
    expect(b.items('transactions').single['id'],'b');
  });

  testWidgets('Gửi giọng nói bị giới hạn giữ lại nội dung, xóa cần xác nhận riêng', (t) async {
    var calls = 0;
    final book = Book(web:false,apiUrl:'https://api.example.test',deviceSession:NoDevice(),
      client:MockClient((r) async {
        calls++;
        return http.Response('{}',429,headers:{'retry-after':'90'});
      }));
    await t.pumpWidget(AIChatApp(book));
    await t.pumpAndSettle();
    final h=t.state<AIChatHome>(find.byType(AIChatApp));
    h.update(() {
      h.active=true;
      book.token='test';
      book.userId='user';
      book.data['transactions']=[{'id':'a','type':'expense','category':'Bim bim','amount':10000,'date':iso(book.today)}];
    });
    h.message.text='Xin chào';
    h.ask(h.message.text,voice:true);
    await t.pumpAndSettle();
    expect(h.message.text,'Xin chào');
    expect(h.chat,isEmpty);
    expect(find.textContaining('giờ Việt Nam'), findsOneWidget);
    h.message.text='Bản nháp';
    await t.tap(find.text('Xem sổ'));
    await t.pumpAndSettle();
    expect(h.tab,1);
    expect(h.message.text,'Bản nháp');
    expect(calls,1);
    h.message.clear();
    h.chooseDeletion('tôi đồng ý xóa');
    await t.pumpAndSettle();
    await t.tap(find.text('Bim bim').last);
    await t.pumpAndSettle();
    expect(find.text('Xác nhận xóa'),findsOneWidget);
    await t.tap(find.text('Hủy'));
    await t.pumpAndSettle();
    expect(book.items('transactions'),hasLength(1));
    expect(calls,1);
  });

  testWidgets('Gửi giọng nói lỗi không ghi đè bản nháp mới', (t) async {
    final response = Completer<http.Response>();
    final book = Book(web:false, apiUrl:'https://api.example.test', deviceSession:NoDevice(),
      client:MockClient((_) => response.future));
    await t.pumpWidget(AIChatApp(book));
    await t.pumpAndSettle();
    final h = t.state<AIChatHome>(find.byType(AIChatApp));
    h.update(() { h.active=true; book.token='test'; book.userId='user'; });
    h.message.text='Lời nói';
    h.ask(h.message.text, voice:true);
    await t.pump();
    expect(h.message.text, isEmpty);
    h.message.text='Bản nháp mới';
    response.complete(http.Response('{}',503));
    await t.pumpAndSettle();
    expect(h.message.text,'Bản nháp mới');
  });

  testWidgets('Gửi giọng nói bị giới hạn khi có nháp mới vẫn giữ lời nói trong chat', (t) async {
    final response = Completer<http.Response>();
    final book = Book(web:false, apiUrl:'https://api.example.test', deviceSession:NoDevice(),
      client:MockClient((_) => response.future));
    await t.pumpWidget(AIChatApp(book));
    await t.pumpAndSettle();
    final h = t.state<AIChatHome>(find.byType(AIChatApp));
    h.update(() { h.active=true; book.token='test'; book.userId='user'; });
    h.message.text='Lời nói';
    h.ask(h.message.text, voice:true);
    await t.pump();
    h.message.text='Bản nháp mới';
    response.complete(http.Response('{}',429));
    await t.pumpAndSettle();
    expect(h.message.text,'Bản nháp mới');
    expect(h.chat, contains('Bạn · Lời nói'));
    expect(h.chat.last, contains('chưa được gửi'));
  });

  testWidgets('Android: quét đúng thư mục đã cấp và dừng khi mất quyền', (t) async {
    const channel = MethodChannel('cloud.financialsteward.app/receipts');
    const tree = 'content://com.android.externalstorage.documents/tree/primary%3APictures%2FScreenshots';
    final messenger = t.binding.defaultBinaryMessenger;
    var granted = true;
    var scans = 0;
    messenger.setMockMethodCallHandler(channel, (call) async {
      if (call.method == 'supported') return true;
      expect(call.arguments['tree'], tree);
      if (call.method == 'thumbnail') return null;
      expect(call.method, 'scan');
      scans++;
      if (!granted) return null;
      return {'more':false,'cursor':2.0,'scanned':1,'unavailable':[], 'texts':[
        {'asset':'a','created':1.5,'text':'Payment successful 250,000 VND','clear':false},
      ]};
    });
    addTearDown(() async {
      messenger.setMockMethodCallHandler(channel, (_) async => false);
      await Book.detectPhotos();
      messenger.setMockMethodCallHandler(channel,null);
    });
    await Book.detectPhotos();
    final book = Book(web:false, apiUrl:'https://api.example.test',deviceSession:ChatDevice());
    expect(book.androidPhotos, isTrue);
    await t.pumpWidget(AIChatApp(book));
    await t.pumpAndSettle();
    final home = t.state<AIChatHome>(find.byType(AIChatApp));
    home.update(() {home.active=true;book.userId='owner';book.token='token';});
    FlutterSecureStorage.setMockInitialValues({home.receiptKey(book.userId):jsonEncode({'tree':tree,'cursor':1.0})});
    await home.scanPhotos();
    expect(home.pendingPhotos.single['amount'],250000);
    expect(home.pendingPhotos.single.containsKey('text'),isFalse);
    granted=false;
    await home.scanPhotos();
    await home.scanPhotos();
    expect(scans,2);
    expect(home.receipts['cursor'],isNull);
    expect(home.receipts['tree'],isNull);
    expect(home.pendingPhotos,hasLength(1));
  });

  testWidgets('một lần mở quét 50 ảnh qua ba đợt và giữ ngày chụp', (t) async {
    final book = PhotoBook();
    await t.pumpWidget(AIChatApp(book));
    await t.pumpAndSettle();
    final home = t.state<AIChatHome>(find.byType(AIChatApp));
    home.update(() { home.active=true; book.token='test'; book.userId='user'; });
    FlutterSecureStorage.setMockInitialValues({home.receiptKey(book.userId):'{"cursor":1.0}'});
    const channel = MethodChannel('cloud.financialsteward.app/receipts');
    final messenger = TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger;
    final cursors = <double>[];
    messenger.setMockMethodCallHandler(channel, (call) async {
      expect(call.method,'scan');
      cursors.add(call.arguments);
      final n = cursors.length;
      return {'more':n<3,'cursor':n+1.0,'texts':List.generate(n==3?10:20,(i)=>{
        'asset':'$n-$i','clear':false,'created':DateTime.utc(2026,12,15,19).millisecondsSinceEpoch/1000,
        'text':'Chuyển khoản thành công 20.000 VND Mã GD ABC123$n-$i',
      })};
    });
    addTearDown(()=>messenger.setMockMethodCallHandler(channel,null));
    await home.scanPhotos();
    expect(cursors,[1.0,2.0,3.0]);
    expect(home.pendingPhotos,hasLength(50));
    expect(home.pendingPhotos.last['date'],'2026-12-16');
  });
  testWidgets('chat không chiếm chỗ khi tắt nhận diện, báo quyền ảnh giới hạn khi chủ động quét', (t) async {
    final book = PhotoBook();
    await t.pumpWidget(AIChatApp(book));
    await t.pumpAndSettle();
    final home = t.state<AIChatHome>(find.byType(AIChatApp));
    home.update(() { home.active=true; home.tab=2; book.token='test'; book.userId='user'; });
    await t.pumpAndSettle();
    expect(find.text('Thiết lập'), findsNothing);
    expect(find.byIcon(LucideIcons.brushCleaning), findsOneWidget);
    FlutterSecureStorage.setMockInitialValues({home.receiptKey(book.userId):'{"cursor":100.0}'});
    const channel = MethodChannel('cloud.financialsteward.app/receipts');
    final messenger = TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger;
    messenger.setMockMethodCallHandler(channel, (call) async =>
      {'limited':true, 'more':false,'cursor':110.0,'texts':[]});
    addTearDown(()=>messenger.setMockMethodCallHandler(channel,null));
    await home.scanPhotos(todayOnly:true);
    await t.pumpAndSettle();
    expect(home.chat.last, contains('Cú chỉ được xem một số ảnh'));
    expect(home.photoStatus, isNull);
  });
  testWidgets('Mở rộng quyền Ảnh: nhận ảnh cũ một lần, không dọn ảnh chưa đọc', (t) async {
    final book = PhotoBook();
    await t.pumpWidget(AIChatApp(book));
    await t.pumpAndSettle();
    final home = t.state<AIChatHome>(find.byType(AIChatApp));
    home.update(() { home.active = true; book.token = 'test'; book.userId = 'user'; });
    FlutterSecureStorage.setMockInitialValues({home.receiptKey(book.userId):
        '{"cursor":100000.0,"enabledAt":1000.0,"limited":true}'});
    const channel = MethodChannel('cloud.financialsteward.app/receipts');
    final messenger = TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger;
    final cursors = <double>[];
    messenger.setMockMethodCallHandler(channel, (call) async {
      if (call.method == 'thumbnail') return null;
      if (call.method == 'cleanup') {
        return [for (final id in ['transfer','unread','blank','other']) {'id':id,'name':id,'date':96000.0}];
      }
      expectSync(call.method, 'scan');
      cursors.add(call.arguments);
      return {'cursor':100100.0,'limited':cursors.length == 1,'texts':[
        if (call.arguments < 96000) ...[
          {'asset':'transfer','created':96000.0,'text':'Đã thanh toán 80.000 đồng'},
          {'asset':'other','created':96000.0,'text':'ảnh khác'},
          {'asset':'blank','created':96000.0,'text':' '},
        ],
      ]};
    });
    addTearDown(() => messenger.setMockMethodCallHandler(channel,null));
    await home.scanPhotos();
    await home.scanPhotos();
    await home.scanPhotos();
    home.photoRetry?.cancel();
    expect(cursors,[13600.0,13700.0,100040.0]);
    expect(home.pendingPhotos.single['asset'],'transfer');
    home.update(() => home.tab = 2);
    await t.pumpAndSettle();
    home.cleanPhotos();
    await t.pumpAndSettle();
    expect(find.textContaining('Chưa có ảnh giao dịch'), findsOneWidget);
    expect(find.text('Xóa ảnh'), findsNothing);
    expect(await home.confirmPhotoDeletion(['other']), isFalse);
    expect(jsonEncode(home.receipts), isNot(contains('other')));
  });
  testWidgets('ảnh chưa có dữ liệu trên máy được thử lại mà không lùi mốc quét', (t) async {
    final book = PhotoBook();
    await t.pumpWidget(AIChatApp(book));
    await t.pumpAndSettle();
    final home = t.state<AIChatHome>(find.byType(AIChatApp));
    home.update(() { home.active = true; book.token = 'test'; book.userId = 'user'; });
    FlutterSecureStorage.setMockInitialValues({home.receiptKey(book.userId):'{"cursor":100.0}'});
    const channel = MethodChannel('cloud.financialsteward.app/receipts');
    final messenger = TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger;
    var scans = 0;
    messenger.setMockMethodCallHandler(channel, (call) async {
      if (call.method == 'retryScan') {
        if (scans == 3) {
          expectSync(call.arguments, ['offline']);
          return {'cursor':106.0,'texts':[
            {'asset':'offline','created':106.0,'text':'Đã thanh toán 70.000 đồng'},
          ]};
        }
        expectSync(call.arguments, ['old', 'offline']);
        return {'cursor':105.0,'scanned':1,'limited':true,'unavailable':[],'texts':[
          {'asset':'old','created':105.0,'text':'Đã thanh toán 80.000 đồng'},
        ]};
      }
      expectSync(call.method, 'scan');
      if (++scans == 1) return {'cursor':200.0,'scanned':2,'unavailable':['old','offline'],'texts':[]};
      return {'cursor':300.0,'texts':[
        {'asset':'new','created':250.0,'text':'Đã thanh toán 90.000 đồng'},
      ]};
    });
    addTearDown(() => messenger.setMockMethodCallHandler(channel,null));
    await home.scanPhotos();
    expect(home.receipts['unavailable'], ['old','offline']);
    expect(await home.confirmPhotoDeletion(['old']), isFalse);
    await home.scanPhotos();
    expect(home.receipts['cursor'],300.0);
    expect(home.receipts['unavailable'],['offline']);
    expect(home.pendingPhotos.map((e) => e['asset']),['old','new']);
    await home.scanPhotos();
    expect(home.receipts['unavailable'],isEmpty);
    expect(home.pendingPhotos.map((e) => e['asset']),unorderedEquals(['old','offline','new']));
    home.photoRetry?.cancel();
  });
  testWidgets('thử đủ 45 ảnh cũ, không lặp ảnh lỗi hoặc bỏ ảnh sau đợt 20', (t) async {
    final book = PhotoBook();
    await t.pumpWidget(AIChatApp(book));
    await t.pumpAndSettle();
    final home = t.state<AIChatHome>(find.byType(AIChatApp));
    home.update(() { home.active=true; book.token='test'; book.userId='user'; });
    final ids = List.generate(45, (i) => 'old-$i');
    FlutterSecureStorage.setMockInitialValues({home.receiptKey(book.userId):
        jsonEncode({'cursor':100.0, 'unavailable':ids})});
    const channel = MethodChannel('cloud.financialsteward.app/receipts');
    final messenger = TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger;
    final batches = <int>[];
    messenger.setMockMethodCallHandler(channel, (call) async {
      if (call.method == 'scan') return {'cursor':200.0,'unavailable':[],'texts':[]};
      expectSync(call.method, 'retryScan');
      final page = List<String>.from(call.arguments);
      batches.add(page.length);
      return {'cursor':20.0, 'scanned':page.length, 'unavailable':page.where((v)=>v==ids.first).toList(),
        'texts':[for(final asset in page.skipWhile((v)=>v==ids.first))
          {'asset':asset,'created':50.0,'text':'Đã thanh toán 70.000 đồng'}]};
    });
    addTearDown(()=>messenger.setMockMethodCallHandler(channel,null));
    await home.scanPhotos();
    home.photoRetry?.cancel();
    expect(batches,[20,20,5]);
    expect(home.receipts['cursor'],200.0);
    expect(home.receipts['unavailable'],[ids.first]);
    expect(home.pendingPhotos.map((e)=>e['asset']),unorderedEquals(ids.skip(1)));
  });
  testWidgets('bản 34 đọc bù ảnh bị thiếu ở lần mở sau, không ghi trùng', (t) async {
    final book = PhotoBook();
    await t.pumpWidget(AIChatApp(book));
    await t.pumpAndSettle();
    final home = t.state<AIChatHome>(find.byType(AIChatApp));
    home.update(() { home.active=true; book.token='test'; book.userId='user'; });
    FlutterSecureStorage.setMockInitialValues({home.receiptKey(book.userId):'{"cursor":100.0}'});
    const channel = MethodChannel('cloud.financialsteward.app/receipts');
    final messenger = TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger;
    final cursors = <double>[];
    messenger.setMockMethodCallHandler(channel, (call) async {
      expectSync(call.method,'scan');
      cursors.add(call.arguments);
      return {'cursor':500.0,'scanned':2,'texts':[
        {'asset':'first','created':120.0,'text':'Đã thanh toán 80.000 đồng'},
        if (cursors.length>1 && call.arguments < 150)
          {'asset':'late','created':150.0,'text':'Đã thanh toán 90.000 đồng'},
      ]};
    });
    addTearDown(()=>messenger.setMockMethodCallHandler(channel,null));
    await home.scanPhotos();
    expect(home.receipts['retryFrom'],100.0);
    await home.scanPhotos();
    home.photoRetry?.cancel();
    expect(cursors,[100.0,100.0]);
    expect(home.receipts['retryFrom'],isNull);
    expect(home.pendingPhotos.map((e)=>e['amount']),[80000,90000]);
  });
  testWidgets('ảnh lưu chậm vẫn được nhận sau khi vào app', (t) async {
    final book = PhotoBook();
    await t.pumpWidget(AIChatApp(book));
    await t.pumpAndSettle();
    final home = t.state<AIChatHome>(find.byType(AIChatApp));
    home.update(() { home.active=true; book.token='test'; book.userId='user'; });
    FlutterSecureStorage.setMockInitialValues({home.receiptKey(book.userId):'{"cursor":100.0}'});
    const channel = MethodChannel('cloud.financialsteward.app/receipts');
    final messenger = TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger;
    var scans = 0;
    messenger.setMockMethodCallHandler(channel, (call) async {
      if (call.method != 'scan') return null;
      scans++;
      expectSync(call.arguments, 100.0);
      return {'more':false,'cursor':110.0,'texts':[
        if (scans == 2) {'asset':'late','created':105.0,'text':'Đã thanh toán 80.000 đồng'},
      ]};
    });
    addTearDown(()=>messenger.setMockMethodCallHandler(channel,null));
    await home.scanPhotos();
    await t.pump(const Duration(seconds:3));
    await t.pumpAndSettle();
    expect(home.pendingPhotos.single['amount'], 80000);
    // The next foreground scan sees the previous receipt before PhotoKit indexes a new one.
    home.receipts = {};
    messenger.setMockMethodCallHandler(channel, (call) async {
      if (call.method != 'scan') return null;
      scans++;
      return {'more':false,'cursor':120.0,'texts':[
        {'asset':'late','created':105.0,'text':'Đã thanh toán 80.000 đồng'},
        if (scans == 4) {'asset':'later','created':110.0,'text':'Đã thanh toán 90.000 đồng'},
      ]};
    });
    await home.scanPhotos();
    expect(home.pendingPhotos,hasLength(1));
    await t.pump(const Duration(seconds:3));
    await t.pumpAndSettle();
    expect(home.pendingPhotos.map((e)=>e['amount']),[80000,90000]);
  });
  testWidgets('10 ảnh cùng số tiền vẫn chọn đúng ảnh, quét lại không nhân đôi', (t) async {
    final book = PhotoBook();
    await t.pumpWidget(AIChatApp(book));
    await t.pumpAndSettle();
    final home = t.state<AIChatHome>(find.byType(AIChatApp));
    home.update(() {
      home.active = true;
      home.tab = 2;
      book.token = 'test';
      book.userId = 'user';
    });
    FlutterSecureStorage.setMockInitialValues({home.receiptKey(book.userId):'{"cursor":1.0}'});
    const channel = MethodChannel('cloud.financialsteward.app/receipts');
    final messenger = TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger;
    messenger.setMockMethodCallHandler(channel, (call) async {
      if (call.method == 'thumbnail') return null;
      expectSync(call.method, 'scan');
      return {'more': false, 'cursor': 2.0, 'scanned': 12, 'texts': [
        for (var i=0; i<10; i++) {
          'asset':'image-$i', 'clear':false,
          'created':DateTime.utc(2026,12,15,9,i).millisecondsSinceEpoch/1000,
          'text':'Chuyển khoản thành công 20.000 VND${i < 5 ? "" : "\nMã GD ABC123/$i"}',
        },
        {'asset':'other','created':1.0,'text':'ảnh khác'},
      ]};
    });
    addTearDown(()=>messenger.setMockMethodCallHandler(channel,null));
    await home.scanPhotos();
    await home.scanPhotos(todayOnly:true);
    await t.pumpAndSettle();
    expect(home.pendingPhotos, hasLength(10));
    expect(home.receipts['cursor'],2.0);
    expect(home.receipts['report'],contains('10 đã thấy'));
    expect(home.receipts['report'],contains('1 không đọc được'));
    expect(home.receipts['report'],contains('0 giao dịch mới'));
    expect(home.receipts['report'],contains('1 chưa nhận ra'));
    final group = find.byKey(const ValueKey('pending-photo-group'));
    expect(group, findsOneWidget);
    expect(find.text('8 ảnh đầu · Còn 2 ảnh sau'), findsOneWidget);
    expect(find.byTooltip('Xem ảnh 8'), findsOneWidget);
    expect(find.byTooltip('Xem ảnh 9'), findsNothing);
    expect(home.scanGroup.last['asset'], 'image-7');
    home.update(() => home.hide = true);
    await t.pumpAndSettle();
    expect(group, findsNothing);
    expect(find.textContaining('20.000'), findsNothing);
    home.update(() { home.hide = false; home.viewingHistory = true; });
    await t.pumpAndSettle();
    expect(group, findsNothing);
    home.update(() => home.viewingHistory = false);
    await t.pumpAndSettle();
    await t.tap(find.text('Để sau'));
    await t.pumpAndSettle();
    expect(group, findsNothing);
    expect(home.scanPaused, isTrue);
    expect(home.pendingPhotos, hasLength(10));
    await t.tap(find.text('Tiếp tục với 10 ảnh chuyển khoản'));
    await t.pumpAndSettle();
    expect(group, findsOneWidget);
    expect(home.scanPaused, isFalse);
    home.update(() {
      home.conversationId = 'chat-a';
      home.receipts = {...home.receipts, 'scanThread':'chat-a', 'scanMessage':'message-a',
        'scanIds':[home.pendingPhotos[8]['id'],home.pendingPhotos.first['id']]};
    });
    home.newChat();
    home.update(() => home.conversationId = 'chat-b');
    await t.pumpAndSettle();
    expect(group, findsNothing);
    await t.tap(find.text('Tiếp tục với 10 ảnh chuyển khoản'));
    await t.pumpAndSettle();
    expect(home.scanGroup.first['asset'], 'image-8');
    expect(find.textContaining('16:08'), findsOneWidget);
    expect(home.pendingPhotos, hasLength(10));
    expect(home.receipts['scanThread'], 'chat-b');
    await home.finishScan(home.scanGroup, [2], [
      {'date': '2026-12-15', 'amount': 20000, 'type': 'expense'},
    ], {'transactionIds': ['paid']});
    await t.pumpAndSettle();
    final saved = home.savedPhotos.single;
    expect(saved['asset'], 'image-0');
    expect(saved['thread'], 'chat-a');
    expect(saved['message'], 'message-a');
    expect(saved['position'], 1);
    expect(home.scanGroup.single['asset'], 'image-8');
  });
  test('ảnh chuyển khoản chỉ tạo bản nháp, không giữ số tài khoản', () {
    final day = DateTime(2026,12,17);
    const receipt = 'Chuyển khoản thành công\n250.000 VND\n16/12/2026\nSTK 0987654321\nMã GD ABC123';
    final item = transferDraft(receipt, day)!;
    expect(item['amount'], 250000);
    for (final text in [
      'Thành công! Người nhận A • 250.000 đ',
      'Đã thanh toán 250.000 đồng',
      'Payment successful VND 250,000',
      'Giao dịch: Thành công 250 000 VNĐ',
    ]) {
      final draft = transferDraft(text, day);
      expect(draft?['amount'], 250000, reason: text);
      expect(draft?['outgoing'], isNull);
    }
    for (final text in [
      'Payment unsuccessful VND 250,000',
      'Payment not completed VND 250,000',
      'Giao dịch chưa hoàn tất 250.000 đ',
      'Payment successful VND 250,50',
      'Payment successful VND 250,000.75',
    ]) {
      expect(transferDraft(text, day), isNull, reason: text);
    }
    expect(transferDraft('Payment successful VND 250,000.00', day)?['amount'], 250000);
    expect(item['outgoing'], true);
    for (final note in ['Ghi có', 'Chuyển giữa các tài khoản', 'Trả góp', 'Thanh toán thẻ tín dụng', 'Refund']) {
      expect(transferDraft('$receipt\n$note', day)!['outgoing'], isNull, reason: note);
    }
    expect(transferDraft(receipt.replaceFirst('250', '+250'), day)!['outgoing'], isNull);
    expect(transferDraft('$receipt\nGiao dịch bị hủy', day), isNull);
    for (final amount in ['250.000,00', '250,000.00']) {
      final draft = transferDraft(receipt.replaceFirst('250.000', amount), day)!;
      expect(draft['amount'], 250000);
      expect(draft['outgoing'], isNull);
    }
    for (final label in ['Số dư khả dụng', 'Phí giao dịch', 'Hạn mức', 'Balance']) {
      final head = 'Chuyển khoản thành công\n$label: 1.234.000 VND';
      expect(transferDraft(head, day), isNull);
      final d = transferDraft('$head\nSố tiền chuyển\n86.400 VND', day);
      expect(d?['amount'], 86400);
      expect(d?['outgoing'], isNull);
    }
    expect(transferDraft('$receipt\n123.000 VND', day), isNull);
    expect(transferDraft(receipt.replaceFirst('16/12', '18/12'), day), isNull);
    expect(transferDraft('$receipt\nPhí 1.000 VND',day)!['outgoing'], isNull);
    expect(transferDraft(receipt.replaceFirst('Chuyển khoản', 'Nhận tiền'),day)!['outgoing'],isNull);
    expect(item['date'], '2026-12-16');
    for (final printed in ['2026-12-16','16.12.2026','2026/12/16']) {
      expect(transferDraft(receipt.replaceFirst('16/12/2026',printed), day)?['date'], '2026-12-16');
    }
    expect(transferDraft('$receipt 2026-12-17', day),isNull);
    expect(transferDraft(receipt.replaceFirst('16/12/2026','2026-02-30'),day),isNull);
    expect(item.toString(), isNot(contains('0987654321')));
    expect(transferDraft('Giao dịch không thành công 100.000 đ',day),isNull);
    expect(transferDraft('Số dư 200.000 VND',day),isNull);
  });
  testWidgets('Chổi tách ảnh đã ghi và chưa ghi sổ, mở đúng ảnh gốc, không xóa hoặc lộ khi ẩn', (t) async {
    FlutterSecureStorage.setMockInitialValues({});
    const channel = MethodChannel('cloud.financialsteward.app/receipts');
    final calls = <MethodCall>[];
    final png = base64Decode('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII=');
    t.binding.defaultBinaryMessenger.setMockMethodCallHandler(channel, (call) async {
      calls.add(call);
      return call.method == 'receiptImage' ? png : null;
    });
    addTearDown(() => t.binding.defaultBinaryMessenger.setMockMethodCallHandler(channel, null));
    final book = PhotoBook();
    await t.pumpWidget(AIChatApp(book));
    await t.pumpAndSettle();
    final home = t.state<AIChatHome>(find.byType(AIChatApp));
    const day = '2026-12-29';
    final coffee = <String,dynamic>{'id':'coffee','type':'expense','category':'Cà phê','amount':35000,'date':day};
    home.update(() {
      home.active = home.hide = true;
      home.tab = 2;
      book.token = 'test';
      book.userId = 'gallery-owner';
      book.data['transactions'] = [coffee];
      home.receipts = {
        'paused':true, 'scanIds':['loan'], 'scanOrigin':{'ids':['coffee','loan']},
        'savedAssets':[
          {...coffee,'asset':'coffee.png','thread':'today','message':'album','position':0,'count':2},
          {'id':'removed','date':day,'type':'expense','amount':80000,'asset':'old.png'},
          {'id':'partial','date':day,'type':'payment','amount':2000000,'asset':'loan.png'},
        ],
        'pending':[{'id':'loan','asset':'loan.png','reading':{
          'date':day,'amount':2350000,'status':'success','direction':'out','counterparty':'Shinhan',
        }}],
      };
    });
    await t.pumpAndSettle();
    expect(find.byIcon(LucideIcons.brushCleaning), findsNothing);
    expect(find.textContaining('.000 ₫'), findsNothing);
    expect(calls, isEmpty);
    home.update(() => home.hide = false);
    await t.pumpAndSettle();
    expect(find.byIcon(LucideIcons.brushCleaning), findsOneWidget);
    await t.tap(find.byTooltip('Ảnh giao dịch'));
    await t.pumpAndSettle();
    expect(find.textContaining('Đã ghi sổ · 1'), findsOneWidget);
    expect(find.textContaining('Chưa ghi sổ · 1'), findsOneWidget);
    expect(find.textContaining('Cần kiểm tra · 1'), findsOneWidget);
    expect(find.text('2.350.000 ₫'), findsOneWidget);
    expect(find.textContaining('Ảnh 2 · 29/12/2026'), findsOneWidget);
    expect(find.text('Chọn ảnh để xóa'), findsOneWidget);
    for (final (number, asset) in [(2,'loan.png'), (1,'coffee.png')]) {
      final tile = find.byTooltip('Xem ảnh $number');
      await t.ensureVisible(tile);
      await t.tap(tile);
      await t.pumpAndSettle();
      expect(find.text('Ảnh $number'), findsOneWidget);
      expect(find.byTooltip('Phóng to'), findsOneWidget);
      expect(calls.lastWhere((call) => call.method == 'receiptImage').arguments, asset);
      await t.tap(find.byTooltip('Đóng'));
      await t.pumpAndSettle();
    }
    expect(calls.where((call) => call.method == 'delete'), isEmpty);
    expect(home.savedPhotos.map((row) => row['id']), ['coffee','removed','partial']);
    expect(home.pendingPhotos.single['id'], 'loan');
    expect(home.chat, isEmpty);
  });
  testWidgets('Dọn ảnh bỏ qua ảnh mới, ảnh chờ quét lại và kiểm tra khi xác nhận', (t) async {
    final book = PhotoBook();
    await t.pumpWidget(AIChatApp(book));
    await t.pumpAndSettle();
    final home = t.state<AIChatHome>(find.byType(AIChatApp));
    home.update(() {
      home.active = true;
      book.token = 'test';
      book.userId = 'user';
      home.receipts = {'cursor': 200.0, 'retryFrom': 120.0};
    });
    const channel = MethodChannel('cloud.financialsteward.app/receipts');
    final messenger = TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger;
    final deleted = <String>[];
    messenger.setMockMethodCallHandler(channel, (call) async {
      if (call.method == 'cleanup') {
        return [for (final n in [100, 150, 220]) {'id':'id$n', 'name':'photo$n', 'date':n.toDouble()}];
      }
      if (call.method == 'delete') deleted.addAll(List<String>.from(call.arguments));
      return null;
    });
    addTearDown(() => messenger.setMockMethodCallHandler(channel, null));
    home.update(() => home.tab = 2);
    await t.pumpAndSettle();
    home.cleanPhotos();
    await t.pumpAndSettle();
    expect(find.textContaining('Chưa có ảnh giao dịch'), findsOneWidget);
    expect(find.text('Xóa ảnh'), findsNothing);
    expect(await home.confirmPhotoDeletion(['other']), isFalse);
    expect(deleted, isEmpty);
  });
  testWidgets('chỉ xóa ảnh sau khi ghi sổ thành công, giữ ảnh mơ hồ và trùng', (t) async {
    FlutterSecureStorage.setMockInitialValues({});
    const channel = MethodChannel('cloud.financialsteward.app/receipts');
    const cache = MethodChannel('cloud.financialsteward.app/chat_photos');
    final messenger = TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger;
    final deleted = <String>[];
    final original = base64Decode('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII=');
    final copies = <String, List>{};
    messenger.setMockMethodCallHandler(cache, (call) async {
      if (call.method != 'save' && call.method != 'read') return null;
      final key = call.arguments['message'];
      if (call.method == 'save') copies[key] = call.arguments['images'];
      if (call.method == 'read' && call.arguments['thread'] == 'today') return copies[key];
      return null;
    });
    addTearDown(() => messenger.setMockMethodCallHandler(cache, null));
    messenger.setMockMethodCallHandler(channel, (call) async {
      if (call.method == 'receiptImage') return original;
      if (call.method == 'thumbnail') return base64Decode('AQI=');
      expectSync(call.method, 'delete');
      deleted.addAll(List<String>.from(call.arguments));
      return true;
    });
    addTearDown(() => messenger.setMockMethodCallHandler(channel, null));
    final sent = Completer<void>();
    var attempts = 0;
    final book = ChatPhotoBook(MockClient((req) async {
        if (req.method == 'GET') {
          return http.Response.bytes(utf8.encode(jsonEncode({
            'revision': attempts < 3 ? 0 : 1,
            'data': {'transactions': [
              if (attempts >= 3) {'id':'a','category':'Ăn uống','date':'2026-12-16','amount':85000,'type':'expense'},
            ]},
          })), 200);
        }
        expect(req.method,'PUT');
        final body = jsonDecode(utf8.decode(req.bodyBytes));
        final item = body['photoExpenses'].single;
        expect(item.keys, unorderedEquals(['id','amount','date','category']));
        expect(body.keys, unorderedEquals(['owner','revision','photoExpenses']));
        expect(req.body,isNot(contains('private-asset')));
        if(attempts == 2) sent.complete();
        return ++attempts == 1 ? http.Response('{}',503) : http.Response.bytes(utf8.encode(jsonEncode({
          'revision':body['revision']+1, 'transactions':[{...item,'type':'expense',if(attempts==2)'amount':1}],
          'conversationId':'today',
          'messages':[
            {'role':'user','deviceEvent':true,'content':'Tự nhận diện','messageId':'receipt-a'},
            {'role':'assistant','content':'Đã ghi chi','transactionIds':[item['id']]},
          ],
        })),200);
      }));
    await t.pumpWidget(AIChatApp(book));
    await t.pumpAndSettle();
    final home = t.state<AIChatHome>(find.byType(AIChatApp));
    final row = {'id':'a','category':'Ăn uống','date':'2026-12-16','amount':85000,'asset':'private-asset'};
    home.update(() {
      home.active=true;
      book.token='test';
      book.userId='test-user';
      book.data['transactions']=[];
      home.receipts={'pending':[row,{'id':'b','asset':'unclassified'}]};
    });
    book.data['transfers'] = [
      {'id':'m', 'from':'Bank','to':'Ví','amount':82000,'fee':3000,'date':'2026-12-16'},
    ];
    await home.recordPhotos();
    expect(attempts,0);
    expect(home.possibleDuplicate({...row,'amount':82000}),isTrue);
    book.data['transfers'] = [];
    book.data['transactions'] = [{...row,'id':'bill','type':'expense','amount':200000}];
    book.data['receivables'] = [
      for (final id in ['b1','b2'])
        {'billId':'bill','id':id,'amount':200000,'date':row['date'],
         if (id == 'b1') 'receipts':[{'date':row['date'],'amount':50000}]},
    ];
    book.data['payments'] = [{'date':row['date'],'principal':80000,'interest':4000,'fee':1000}];
    for (final amount in [600000,50000,85000]) {
      expect(home.possibleDuplicate({...row,'amount':amount}),isTrue);
    }
    await home.recordPhotos();
    book.data['transactions'] = [{...row,'type':'expense','amount':90000}];
    book.data['payments'] = [];
    await home.recordPhotos();
    book.data['transactions'] = [];
    home.pendingPhotos.add({...row,'id':'d'}..remove('category'));
    await home.recordPhotos();
    home.pendingPhotos.removeLast();
    expect(attempts,0);
    await home.recordPhotos();
    expect(deleted,isEmpty);
    expect(home.pendingPhotos,hasLength(2));
    await home.recordPhotos();
    expect(deleted,isEmpty);
    expect(book.items('transactions'),isEmpty);
    expect(home.pendingPhotos,hasLength(2));
    final saving = home.recordPhotos();
    await sent.future;
    await t.pumpAndSettle();
    expect(deleted,isEmpty);
    await saving;
    expect(find.text('Xóa ảnh'), findsNothing);
    expect(copies['receipt-a'], [original]);
    expect(home.savedPhotos.single['message'], 'receipt-a');
    final chatBeforeCleanup = List<String>.from(home.chat);
    for (final invalid in [[], [base64Decode('AQI=')], [original.sublist(0)..[0] ^= 1]]) {
      copies['receipt-a'] = invalid;
      final blocked = home.cleanSavedPhotos(refresh:false);
      await t.pumpAndSettle();
      expect(find.text('Xóa ảnh'), findsNothing);
      await blocked;
      expect(deleted, isEmpty);
      expect(home.savedPhotos.single['asset'], 'private-asset');
      expect(home.chat, chatBeforeCleanup);
      expect(home.photoStatus, contains('Chưa xóa 1 ảnh'));
    }
    copies['receipt-a'] = [original];
    final manual = home.cleanSavedPhotos(refresh:false);
    await t.pumpAndSettle();
    await t.tap(find.text('Xóa ảnh'));
    await t.pumpAndSettle();
    await manual;
    expect(deleted,['private-asset']);
    expect(home.conversationId, 'today');
    expect(home.chat, isNot(contains('Bạn · Tự nhận diện')));
    expect(home.transactionCards[home.chat.indexOf('Đã ghi chi')], ['a']);
    expect(home.pendingPhotos.single['id'],'b');
    expect(home.chat, chatBeforeCleanup);
    expect(home.photoStatus, contains('Đã chuyển 1 ảnh'));
    expect(home.photoStatus, contains('Còn 1 ảnh chờ xử lý'));
    home.pendingPhotos.add({...row,'id':'c','asset':'duplicate'});
    await home.recordPhotos();
    expect(attempts,3);
    expect(deleted,['private-asset']);
    expect(book.items('transactions'),hasLength(1));
    final linked = {...row,'id':'linked','asset':'matched'};
    final changed = {...row,'id':'changed','asset':'mismatch'};
    home.pendingPhotos.add(linked);
    home.pendingPhotos.add(changed);
    await home.dismissPhoto(linked, result:{'record':{'id':'a','type':'expense'}});
    await home.dismissPhoto(changed, result:{'record':{'id':'edited','type':'expense'}});
    expect(home.savedPhotos, hasLength(2));
    void attachCopy(String asset) {
      copies[asset] = [original];
      home.savedPhotos.singleWhere((e) => e['asset'] == asset).addAll(
        {'thread':'today','message':asset,'position':0,'count':1},
      );
    }
    attachCopy('matched');
    book.data['transactions'].add({...row,'id':'edited','amount':90000,'type':'expense'});
    final clean = home.cleanSavedPhotos(refresh:false);
    await t.pumpAndSettle();
    expect(find.text('Xóa 1 ảnh khỏi thư viện?'),findsOneWidget);
    await t.tap(find.text('Xóa ảnh'));
    await t.pumpAndSettle();
    await clean;
    expect(deleted,['private-asset','matched']);
    expect(home.pendingPhotos,hasLength(2));
    expect(home.chat, chatBeforeCleanup);
    expect(home.photoStatus, contains('Đã chuyển 1 ảnh'));
    expect(home.photoStatus, contains('không còn khớp với sổ'));
    await home.dismissPhoto({...row,'asset':'keep'}, result:{'record':{'id':'a','type':'expense'}});
    attachCopy('keep');
    final keep = home.cleanSavedPhotos(refresh:false);
    await t.pumpAndSettle();
    await t.tap(find.text('Giữ ảnh'));
    await t.pumpAndSettle();
    await keep;
    expect(home.savedPhotos.single['asset'],'keep');
    await home.cleanSavedPhotos(refresh:false,automatic:true);
    expect(deleted,['private-asset','matched']);
    expect(find.text('Xóa ảnh'),findsNothing);
  });
  testWidgets('xóa từ biên nhận: chỉ ảnh đã chọn, còn đủ giao dịch và bản sao trong chat', (t) async {
    FlutterSecureStorage.setMockInitialValues({});
    const receipts = MethodChannel('cloud.financialsteward.app/receipts');
    const cache = MethodChannel('cloud.financialsteward.app/chat_photos');
    final messenger = TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger;
    final bytes = base64Decode('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII=');
    final deleted = <String>[];
    var changed = false;
    messenger.setMockMethodCallHandler(cache, (call) async =>
        call.method == 'read' ? [bytes, bytes, bytes] : null);
    messenger.setMockMethodCallHandler(receipts, (call) async {
      if (call.method == 'receiptImage') return changed ? base64Decode('AQI=') : bytes;
      if (call.method == 'delete') deleted.addAll(List<String>.from(call.arguments));
      return true;
    });
    addTearDown(() {
      messenger.setMockMethodCallHandler(cache, null);
      messenger.setMockMethodCallHandler(receipts, null);
    });
    final rows = <J>[
      for (final i in [1, 2, 3])
        {'id': 't$i', 'type':'expense', 'date':'2026-12-16', 'category':'Ăn uống', 'amount':i * 35000},
    ];
    final book = ChatPhotoBook(MockClient((_) async => http.Response.bytes(
      utf8.encode(jsonEncode({'revision':1, 'data':{'transactions':rows}})), 200)));
    await t.pumpWidget(AIChatApp(book));
    await t.pumpAndSettle();
    final home = t.state<AIChatHome>(find.byType(AIChatApp));
    home.update(() {
      home.active = true;
      home.tab = 2;
      book.token = 'test';
      book.userId = 'owner';
      book.data['transactions'] = rows;
      home.receipts = {'savedAssets':[
        for (final (i,row) in rows.indexed)
          {...row, 'asset':'asset$i', 'thread':'abc', 'message':'xyz', 'count':3, 'position':i},
      ]};
      home.linkTransactions({'transactionIds':['t1','t2']});
      home.chat.add('Đã ghi 2 khoản.');
    });
    await t.pumpAndSettle();
    await t.tap(find.text('Xóa ảnh đã ghi sổ (2)'));
    await t.pumpAndSettle();
    expect(find.byType(CheckboxListTile), findsNWidgets(2));
    expect(deleted, isEmpty);
    await t.tap(find.byTooltip('Xem ảnh').first);
    await t.pumpAndSettle();
    expect(find.byTooltip('Phóng to'), findsOneWidget);
    await t.tap(find.byTooltip('Đóng'));
    await t.pumpAndSettle();
    await t.tap(find.byType(CheckboxListTile).last);
    await t.pumpAndSettle();
    expect(find.text('Xóa 1 ảnh khỏi thư viện?'), findsOneWidget);
    await t.tap(find.text('Xóa ảnh'));
    await t.pumpAndSettle();
    expect(deleted, ['asset0']);
    expect(home.savedPhotos.map((e) => e['asset']), ['asset1','asset2']);
    expect(book.items('transactions'), hasLength(3));
    home.cleanPhotos();
    await t.pumpAndSettle();
    changed = true;
    await t.tap(find.text('Xóa ảnh'));
    await t.pumpAndSettle();
    expect(deleted, ['asset0']);
    expect(home.savedPhotos, hasLength(2));
  });
  testWidgets('mất phản hồi ghi ảnh: đọc lại, giữ ảnh nếu mất mạng hoặc sổ đổi khi xác nhận', (t) async {
    FlutterSecureStorage.setMockInitialValues({});
    const channel = MethodChannel('cloud.financialsteward.app/receipts');
    const cache = MethodChannel('cloud.financialsteward.app/chat_photos');
    final messenger = TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger;
    final deleted = <String>[];
    final original = base64Decode('AQID');
    messenger.setMockMethodCallHandler(cache, (call) async =>
      call.method == 'read' && call.arguments['message'] == 'recovered' ? [original] : null);
    addTearDown(() => messenger.setMockMethodCallHandler(cache, null));
    messenger.setMockMethodCallHandler(channel, (call) async {
      if (call.method == 'receiptImage') return original;
      if (call.method == 'delete') deleted.addAll(List<String>.from(call.arguments));
      return true;
    });
    addTearDown(() => messenger.setMockMethodCallHandler(channel, null));
    final row = {'id':'photo-a','category':'Ăn uống','date':'2026-12-16','amount':85000};
    int writes = 0, reads = 0;
    final book = ChatPhotoBook(MockClient((req) async {
        if (req.method == 'PUT') {
          writes++;
          throw http.ClientException('lost acknowledgement');
        }
        if (req.method == 'POST' && req.url.path.endsWith('/ai/chats')) return http.Response('{}',200);
        reads++;
        if (reads == 2) return http.Response('{}',503);
        return http.Response.bytes(utf8.encode(jsonEncode({
          'revision':reads == 1 ? 1 : 2,
          'data':{'transactions':[if (reads == 1) {...row,'type':'expense'}]},
        })),200);
      }));
    await t.pumpWidget(AIChatApp(book));
    await t.pumpAndSettle();
    final home = t.state<AIChatHome>(find.byType(AIChatApp));
    home.update(() {
      home.active=true;
      book.token='test';
      book.userId='test-user';
      home.receipts={'pending':[{...row,'asset':'local-only'}]};
    });
    final saving = home.recordPhotos();
    await t.pumpAndSettle();
    expect(home.pendingPhotos,isEmpty);
    expect(home.savedPhotos.single['asset'],'local-only');
    await saving;
    final unlinked = home.cleanSavedPhotos(refresh:false);
    await t.pumpAndSettle();
    expect(find.text('Xóa ảnh'), findsNothing);
    await unlinked;
    expect(deleted, isEmpty);
    expect(reads, 1);
    // The ledger alone cannot prove that the screenshot was saved.
    home.savedPhotos.single.addAll({'thread':'today','message':'recovered','position':0,'count':1});
    final manual = home.cleanSavedPhotos(refresh:false);
    await t.pumpAndSettle();
    await t.tap(find.text('Xóa ảnh'));
    await t.pumpAndSettle();
    await manual;
    expect(home.error,contains('Chưa kiểm tra được sổ'));
    expect(home.savedPhotos,hasLength(1));
    final second = home.cleanSavedPhotos(refresh:false);
    await t.pumpAndSettle();
    await t.tap(find.text('Xóa ảnh'));
    await t.pumpAndSettle();
    await second;
    expect(home.error,contains('Sổ đã thay đổi'));
    expect(book.items('transactions'),isEmpty);
    expect(deleted,isEmpty);
    expect(writes,1);
    expect(reads,3);
  });
  testWidgets('Hội thoại quá dài hướng dẫn kiểm tra sổ trước khi thử lại', (t) async {
    final book = Book(web: false, apiUrl: 'https://api.example.test', deviceSession: NoDevice(), client: MockClient((req) async {
      if (req.url.path.endsWith('/ai/chat')) {
        return http.Response('{"code":"context_length_exceeded","error":"private secret"}', 422);
      }
      return http.Response('{}', 200);
    }));
    await t.pumpWidget(AIChatApp(book));
    await t.pumpAndSettle();
    final home = t.state<AIChatHome>(find.byType(AIChatApp));
    home.update(() { home.active = true; book.token = 'test-session'; book.userId = 'owner'; });
    await t.pumpAndSettle();
    await t.tap(find.text('Trợ lý'));
    await t.pumpAndSettle();
    await t.enterText(find.byKey(const ValueKey('assistant-input')), 'hi');
    await t.pump();
    await t.tap(find.byTooltip('Gửi tin nhắn'));
    await t.pumpAndSettle();
    expect(find.textContaining('Cuộc trò chuyện quá dài'), findsOneWidget);
    expect(find.textContaining('kiểm tra sổ'), findsOneWidget);
    expect(find.textContaining('private secret'), findsNothing);
  });
  testWidgets('Markdown hiện trước khi kết thúc stream, chỉ lưu một lần', (t) async {
    final chunks = StreamController<List<int>>();
    final book = Book(web: false, apiUrl: 'https://api.example.test', deviceSession: NoDevice(), client: MockClient.streaming((req, _) async {
      expect(req.headers['Accept'], 'application/x-ndjson');
      return http.StreamedResponse(chunks.stream, 200, headers: {'content-type': 'application/x-ndjson'});
    }));
    await t.pumpWidget(AIChatApp(book));
    await t.pumpAndSettle();
    final home = t.state<AIChatHome>(find.byType(AIChatApp));
    home.update(() { home.active = true; book.token = 'test-session'; book.userId = 'owner'; });
    await t.pumpAndSettle();
    await t.tap(find.text('Trợ lý'));
    await t.pumpAndSettle();
    await t.enterText(find.byKey(const ValueKey('assistant-input')), 'hi');
    await t.pump();
    await t.tap(find.byTooltip('Gửi tin nhắn'));
    await t.pump(const Duration(milliseconds: 250));
    expect(find.text('Đang suy nghĩ…'), findsOneWidget);
    chunks.add(utf8.encode('{"tool":"estimate_debt_payoff"}\n'));
    await t.pump();
    await t.pump();
    expect(find.text('Đang tính số tiền tất toán…'), findsOneWidget);
    chunks.add(utf8.encode('{"tool":"list_upcoming_payments"}\n'));
    await t.pump();
    await t.pump();
    expect(find.text('Đang xem lịch thanh toán…'), findsOneWidget);
    for (final byte in utf8.encode('{"delta":"**Chào**"}\n')) {
      chunks.add([byte]);
    }
    // Inspect the live stream before the animation and HTTP timeout finish.
    await t.pump();
    await t.pump(const Duration(milliseconds: 120));
    expect(t.widget<MarkdownBody>(find.byType(MarkdownBody)).data, '**Chào**');
    expect(home.aiMessages, isEmpty);
    expect(find.text('Đang viết…'), findsOneWidget);
    expect(find.text('Đang tổng hợp…'), findsNothing);
    chunks.add(utf8.encode('{"delta":" bạn"}\n{"proposal":{"message":"**Chào** bạn","title":"","dueAt":"","timeZone":""}}\n'));
    unawaited(chunks.close());
    await t.pump();
    await t.pumpAndSettle();
    expect(home.chat, ['Bạn · hi', '**Chào** bạn']);
    expect(find.text('Ước tính tất toán · Lịch thanh toán'), findsOneWidget);
    expect(home.aiMessages.length, 2);
    expect(find.text('Đang viết…'), findsNothing);
    expect(find.byType(MarkdownBody), findsOneWidget);
    home.message.text = 'Tin nhắn đang viết';
    home.chatDay = book.today.subtract(const Duration(days: 1));
    home.conversationId = 'yesterday';
    home.didChangeAppLifecycleState(AppLifecycleState.resumed);
    await t.pumpAndSettle();
    expect(home.chat, ['Bạn · hi', '**Chào** bạn']);
    expect(home.aiMessages, hasLength(2));
    expect(home.conversationId, 'yesterday');
    expect(home.message.text, 'Tin nhắn đang viết');
  });

  testWidgets('nói tiếp cuộc hôm qua giữ nguyên hội thoại và lịch sử', (t) async {
    String? sentThread;
    final book = Book(web: false, apiUrl: 'https://api.example.test', deviceSession: NoDevice(),
      client: MockClient((req) async {
        if (req.method == 'GET') {
          return http.Response.bytes(utf8.encode(jsonEncode({
            'conversationId':'old', 'messages':[
              {'role':'user','content':'Vay SaoMai'},
              {'role':'assistant','content':'Còn mấy kỳ?'},
              for (var i = 0; i < 3; i++) ...[
                {'role':'user','content':'Cú nhắn trong ứng dụng','deviceEvent':true,'note':true},
                {'role':'assistant','content':'Cú giữ lại ảnh chưa đối chiếu được với bản gốc trong thư viện.','note':true},
              ],
            ],
          })),200);
        }
        sentThread = jsonDecode(utf8.decode(req.bodyBytes))['conversationId'];
        return http.Response.bytes(utf8.encode(jsonEncode({
          'conversationId':'old',
          'proposal':{'message':'Có phí không?', 'title':'','dueAt':'','timeZone':''},
        })),200);
      }));
    await t.pumpWidget(AIChatApp(book));
    await t.pumpAndSettle();
    final home = t.state<AIChatHome>(find.byType(AIChatApp));
    home.update(() { home.active = true; home.tab = 2; book.token = 'test'; book.userId = 'test-user'; });
    await home.openChat('old');
    await t.pumpAndSettle();
    expect(home.viewingHistory, true);
    home.ask('Còn 30 kỳ');
    await t.pumpAndSettle();
    expect(sentThread, 'old');
    expect(home.conversationId, 'old');
    expect(home.viewingHistory, false);
    expect(home.chat, ['Bạn · Vay SaoMai', 'Còn mấy kỳ?', 'Bạn · Còn 30 kỳ', 'Có phí không?']);
    expect(home.aiMessages, hasLength(4));
    home.chatDay = book.today.subtract(const Duration(days: 1));
    home.checkChatDay();
    expect(home.conversationId, 'old');
    expect(home.chat, hasLength(4));
  });

  testWidgets('Đăng nhập: hỏi chi tiêu và hỏi tiếp qua AI, không gửi ghi chú riêng', (t) async {
    FlutterSecureStorage.setMockInitialValues({});
    final sent = <J>[];
    final book = Book(web:false, apiUrl:'https://api.example.test', deviceSession:NoDevice(),
      client: MockClient((r) async {
        sent.add({'path':r.url.path,...jsonDecode(utf8.decode(r.bodyBytes)) as J});
        return http.Response(jsonEncode({'conversationId':'today', 'proposal':{
          'message':'AI ${sent.length}', 'title':'','dueAt':'','timeZone':''}}),200);
      }));
    await t.pumpWidget(AIChatApp(book));
    await t.pumpAndSettle();
    final home = t.state<AIChatHome>(find.byType(AIChatApp));
    home.update(() {
      home.active = true;
      home.tab = 2;
      book.token = 'session';
      book.userId = 'owner';
      book.data['transactions'] = [{'date':iso(book.today),'category':'Cacao','amount':40000,'type':'expense','note':'riêng tư'}];
    });
    await t.pumpAndSettle();
    for (final text in ['nay tôi tiêu gì rồi', 'Còn hôm qua?']) {
      home.ask(text);
      await t.pumpAndSettle();
    }
    expect(sent, hasLength(2), reason:home.chat.toString());
    expect(sent.every((r) => r['agent'] == true && r['path'].endsWith('/ai/chat')), isTrue);
    expect(sent.last['conversationId'], 'today');
    expect(sent.last['messages'][1]['content'], 'AI 1');
    expect(jsonEncode(sent), isNot(contains('riêng tư')));
    expect(home.chat.last, 'AI 2');
  });
  testWidgets('Thanh toán: chỉ hiện gợi ý AI, Khác mở ô nhập', (t) async {
    FlutterSecureStorage.setMockInitialValues({});
    final sent = <String>[];
    final choices = <dynamic>[];
    final book = Book(web: false, apiUrl: 'https://api.example.test', deviceSession: NoDevice(),
      client: MockClient((r) async {
        if (r.url.path.endsWith('/ai/chat')) {
          choices.add(jsonDecode(utf8.decode(r.bodyBytes))['dueChoice']);
          sent.add(jsonDecode(utf8.decode(r.bodyBytes))['messages'].last['content']);
        }
        return http.Response.bytes(utf8.encode(jsonEncode({
          'proposal': {'message': 'Cú chưa ghi thanh toán.', 'title':'', 'dueAt':'', 'timeZone':''},
        })), 200);
      }));
    await t.pumpWidget(AIChatApp(book));
    await t.pumpAndSettle();
    final home = t.state<AIChatHome>(find.byType(AIChatApp));
    home.update(() {
      home.active = true;
      home.tab = 2;
      book.token = 'test';
      book.userId = 'test-user';
      home.aiGeneration = book.sessionGeneration;
      home.chat.add('Tổng chi');
      home.reportCards[home.chat.length - 1] = {
        'type': 'spending_limit', 'date': '2026-12-21', 'title': 'Tổng chi',
        'status': 'Hôm nay', 'amount': 670000,
        'from': '2026-12-21',
        'rows': [{'label': 'Ngân hàng > Phí đáo thẻ', 'amount': 670000}],
        'dueToday': [{'label': 'FE Credit (ngày và mức trả tạm tính)', 'amount': 1900000}],
        'dueNext': 5, 'spendNext': 2,
        'detail': 'Dự kiến trả hôm nay (chưa tính vào chi):\nFE Credit · 1.900.000 ₫. Bạn đã thanh toán khoản này chưa?',
      };
    });
    await t.pumpAndSettle();
    expect(find.text('Ngày và số tiền tạm tính'), findsOneWidget);
    expect(t.getTopRight(find.text('1.900.000 ₫')).dx,
        closeTo(t.getTopRight(find.text('670.000 ₫').last).dx, 1));
    expect(t.getTopLeft(find.text('Phí đáo thẻ')).dy, lessThan(t.getTopLeft(find.text('FE Credit')).dy));
    expect(find.text('Bạn đã thanh toán khoản này chưa?'), findsOneWidget);
    expect(find.text('Đã trả'), findsNothing);
    expect(find.text('Chưa trả'), findsNothing);
    for (final label in ['Xem tiếp', 'Xem tiếp chi tiêu', 'Khác']) {
      expect(find.text(label), findsOneWidget);
    }
    await t.tap(find.text('Khác'));
    await t.pumpAndSettle();
    expect(home.composerFocus.hasFocus, isTrue);
    expect(sent, isEmpty);
    final rent = {'label':'Tiền nhà','amount':3000000};
    home.update(() {
      home.conversationId = 'example';
      home.reportCards[0]!['dueToday'] = [...home.reportCards[0]!['dueToday'], rent];
    });
    await t.pumpAndSettle();
    await t.ensureVisible(find.text('Tiền nhà'));
    await t.tap(find.text('Tiền nhà'));
    await t.pumpAndSettle();
    expect(find.textContaining('Bạn đã trả Tiền nhà'), findsOneWidget);
    home.message.text = 'Chưa trả';
    await t.pumpAndSettle();
    await t.tap(find.byTooltip('Gửi tin nhắn'));
    await t.pumpAndSettle();
    expect(sent, ['Chưa trả']);
    expect(choices.single, rent);
    expect(find.text('Khác'), findsNothing);
    Future<void> tapSuggestion(String label) async {
      final count = sent.length;
      await t.tap(find.text(label));
      await t.pumpAndSettle();
      expect(home.message.text, isEmpty);
      expect(sent, hasLength(count + 1));
      expect(sent.last, label);
    }
    home.update(() {
      home.suggestions[home.chat.length - 1] = {'Mức chi mỗi ngày':'detail', 'Lập ngân sách tháng này':'plan'};
      home.reportCards[home.chat.length - 1] = {
        'type':'deadlines', 'title':'Cần trả trong 7 ngày tới',
        'status':'Theo hạn trả', 'date':'2026-12-21', 'amount':1900000,
      };
    });
    await t.pumpAndSettle();
    expect(find.text('Mức chi mỗi ngày'), findsOneWidget);
    expect(find.text('Khác'), findsOneWidget);
    await tapSuggestion('Lập ngân sách tháng này');
    home.update(() {
      home.suggestions[home.chat.length - 1] = {'Cân đối nhóm ăn uống':'plan'};
      home.reportCards[home.chat.length - 1] = {
        'type':'spending', 'title':'Khoản chi lớn nhất tháng này',
        'status':'Đã trừ tiền hoàn', 'date':'2026-12-21', 'from':'2026-12-01',
        'category':'ăn uống', 'rows':[
          {'label':'Ăn sáng','amount':90000,'detail':'02/12'},
          {'label':'Ăn sáng','amount':50000,'detail':'01/12'},
        ],
      };
    });
    await t.pumpAndSettle();
    expect(find.text('02/12'), findsOneWidget);
    expect(find.text('01/12'), findsOneWidget);
    await tapSuggestion('Cân đối nhóm ăn uống');
    home.update(() {
      home.linkReport({
        'suggestions': ['明天上午提醒我', 'Напомни завтра'],
        'suggestionTones': {'明天上午提醒我': 'positive', 'Напомни завтра': 'detail'},
      });
      home.chat.add('Bạn muốn Cú nhắc trả vào ngày nào, lúc mấy giờ?');
    });
    await t.pumpAndSettle();
    expect(find.text('Mai 9:00'), findsNothing);
    expect(find.text('明天上午提醒我'), findsOneWidget);
    expect(find.widgetWithIcon(OutlinedButton, LucideIcons.circleCheck), findsOneWidget);
    expect(find.widgetWithIcon(OutlinedButton, LucideIcons.chartColumn), findsOneWidget);
    await tapSuggestion('Напомни завтра');
    home.update(() {
      home.linkReport({'suggestions': ['Thử 17% thu nhập', 'Khác']});
      home.chat.add('Tháng này bạn muốn để riêng bao nhiêu dự phòng?');
    });
    await t.pumpAndSettle();
    expect(find.text('Khác'), findsOneWidget);
    expect(find.text('20% thu nhập'), findsNothing);
    await tapSuggestion('Thử 17% thu nhập');
    home.update(() {
      home.reportCards[home.chat.length - 1] = {
        'type':'spendable', 'title':'Sinh hoạt thiết yếu tham khảo', 'amount':4000000,
        'date':'2026-12-21', 'status':'Chỉ tính thử',
      };
    });
    await t.pumpAndSettle();
    final before = sent.length;
    await t.tap(find.text('Thử 4.000.000 ₫'));
    await t.pumpAndSettle();
    expect(sent, hasLength(before + 1));
    expect(sent.last, '4000000 đồng');
    expect(home.message.text, isEmpty);
    home.update(() {
      home.reportCards[home.chat.length - 1] = {
        'type':'spendable', 'title':'Thiếu cuối kỳ',
        'status':'Tính thử 2 tháng', 'date':iso(book.today),
        'amount':1000000, 'householdNet':-1000000,
        'householdHold':[2000000,0],
        'flexibleSaving':[1000000,0], 'flexibleBalance':[2500000,0],
        'rows':[{'label':'Tháng 1','amount':2000000,'detail':'Giữ lại cho tháng sau · Phương án khác: góp 1.000.000 ₫'}, {'label':'Tháng 2','amount':-3000000}],
      };
    });
    await t.pumpAndSettle();
    expect(t.widget<Text>(find.text('1.000.000 ₫').last).style?.color, home.red);
    expect(find.text('Tháng 2 · Thiếu cuối tháng'), findsOneWidget);
    expect(find.text('Góp 0 ₫ · Còn cuối tháng 0 ₫'), findsOneWidget);
    expect(find.text('Giảm trong tháng: 3.000.000 ₫'), findsOneWidget);
    expect(find.text('Dùng hằng tháng'), findsNothing);
    final firstMonth = find.widgetWithText(ChoiceChip, '1');
    await t.ensureVisible(firstMonth);
    await t.tap(firstMonth);
    await t.pumpAndSettle();
    home.update(() {});
    await t.pumpAndSettle();
    expect(find.text('Tháng 1 · Còn cuối tháng'), findsOneWidget);
    expect(find.text('Giữ lại cho tháng sau'), findsOneWidget);
    expect(find.text('Góp 1.000.000 ₫ · Còn cuối tháng 2.500.000 ₫'), findsOneWidget);
    home.update(() {
      home.reportCards[home.chat.length - 1] = {
        'type':'spendable', 'title':'Còn lại cuối kỳ',
        'status':'Tính thử 2 tháng', 'date':iso(book.today),
        'amount':2000000, 'householdNet':2000000,
        'householdHold':[0,0],
        'rows':[{'label':'Tháng 1','amount':-3000000}, {'label':'Tháng 2','amount':1000000}],
      };
    });
    await t.pumpAndSettle();
    expect(find.text('Tháng 1 · Còn cuối tháng'), findsOneWidget);
    expect(find.text('Lịch góp linh hoạt'), findsNothing);
    expect(t.widget<Text>(find.text('1.000.000 ₫')).style?.color, home.incomeColor);
    expect(find.text('Giảm trong tháng: 3.000.000 ₫'), findsOneWidget);
    home.update(() {
      home.hide = true;
    });
    await t.pumpAndSettle();
    expect(find.text('Tháng 1 · Còn cuối tháng'), findsNothing);
    expect(find.text('Giảm trong tháng: 3.000.000 ₫'), findsNothing);
    home.update(() {
      home.hide = false;
      home.conversationId = 'monthly-plan';
      home.reportCards[home.chat.length - 1] = {
        'type':'spendable', 'title':'Ngân sách linh hoạt cả tháng',
        'status':'Thiếu theo kế hoạch', 'date':iso(book.today.subtract(const Duration(days: 1))), 'amount':0,
        'rows':[{'label':'Dự phòng','amount':3000000}, {'label':'Thiếu theo kế hoạch','amount':1200000}],
        'revision':book.revision,
      };
    });
    await t.pumpAndSettle();
    expect(find.text('Dùng hằng tháng'), findsNothing);
    expect(find.textContaining('Kế hoạch cũ.'), findsOneWidget);
    home.update(() {
      final report = home.reportCards[home.chat.length - 1]!;
      report['date'] = iso(book.today);
      report['title'] = 'Tạm tính trước các khoản chưa ghi';
    });
    await t.pumpAndSettle();
    expect(find.text('Dùng hằng tháng'), findsNothing);
    final beforeDraft = sent.length;
    await t.tap(find.text('Dự phòng'));
    await t.pumpAndSettle();
    expect(home.message.text, 'Tính thử dự phòng ');
    expect(sent, hasLength(beforeDraft));
    home.message.clear();
    home.update(() => home.reportCards[home.chat.length - 1]!['title'] = 'Ngân sách linh hoạt cả tháng');
    await t.pumpAndSettle();
    expect(find.text('Dùng hằng tháng'), findsOneWidget);
    expect(find.textContaining('Chỉ lưu thu nhập'), findsOneWidget);
    expect(find.text('Cần bù trong tháng'), findsOneWidget);
    expect(find.text('1.200.000 ₫'), findsOneWidget);
    expect(find.text('0 ₫'), findsNothing);
    home.update(() {
      final rows = home.reportCards[home.chat.length - 1]!['rows'] as List;
      rows.add({'label':'Vượt trần linh hoạt','amount':300000});
      rows.add({'label':'Thiếu so với số dư hiện có','amount':500000});
    });
    await t.pumpAndSettle();
    expect(find.text('1.500.000 ₫'), findsOneWidget);
    expect(find.text('500.000 ₫'), findsOneWidget);
    home.update(() {
      final report = home.reportCards[home.chat.length - 1]!;
      report['amount'] = 7000000;
      (report['rows'] as List).removeRange(1, 3);
    });
    await t.pumpAndSettle();
    expect(find.text('Thiếu so với số dư hiện có'), findsOneWidget);
    expect(find.text('500.000 ₫'), findsOneWidget);
    expect(find.textContaining('Trần linh hoạt cả tháng: 7.000.000 ₫'), findsOneWidget);
    final beforeEdit = sent.length;
    await t.tap(find.text('Dự phòng'));
    await t.pumpAndSettle();
    expect(home.message.text, 'Tính thử dự phòng ');
    expect(sent, hasLength(beforeEdit));
    home.message.clear();
    home.update(() => book.revision++);
    await t.pumpAndSettle();
    expect(find.text('Dùng hằng tháng'), findsNothing);
    expect(find.text('Thử số khác'), findsNothing);
    home.update(() => home.suggestions[home.chat.length - 1] = {'Nếu giảm chi linh hoạt?':'plan'});
    await t.pumpAndSettle();
    await tapSuggestion('Nếu giảm chi linh hoạt?');
  });
  for (final kind in ['purchase', 'savings', 'spendable']) {
  testWidgets('Mở lại tư vấn $kind: giữ lời Cú và ẩn cả lời lẫn thẻ khi ẩn tiền', (t) async {
    FlutterSecureStorage.setMockInitialValues({});
    final book = Book(web: false, apiUrl: 'https://api.example.test', deviceSession: NoDevice(),
      client: MockClient((r) async => http.Response.bytes(utf8.encode(jsonEncode({
        'conversationId': 'thread',
        'messages': [
          {'role': 'user', 'content': 'Mua được không?'},
          {'role': 'assistant', 'content': 'Nên hoãn.', 'report': {
            'version': 1, 'type': kind, if (kind != 'purchase') 'showAdvice': true, 'amount': 650000,
            'currency': 'VND', 'title': 'Giá dự kiến', 'date': '2026-12-18',
            'status': 'Tính thử · Chưa ghi sổ',
            'rows': [{'label': 'Vượt trần', 'amount': 150000}],
          }},
        ],
      })), 200)));
    await t.pumpWidget(AIChatApp(book));
    await t.pumpAndSettle();
    final home = t.state<AIChatHome>(find.byType(AIChatApp));
    home.update(() { home.active = true; home.tab = 2; book.token = 'test'; book.userId = 'test-user'; });
    await home.openChat('latest');
    await t.pumpAndSettle();
    expect(find.textContaining('Nên hoãn.', findRichText: true), findsOneWidget);
    expect(find.text('150.000 ₫'), findsOneWidget);
    home.update(() => home.hide = true);
    await t.pumpAndSettle();
    expect(find.textContaining('Nên hoãn.', findRichText: true), findsNothing);
    expect(find.textContaining('.000 ₫'), findsNothing);
  });
  }
  testWidgets('Thẻ tiền có thể chi che số dư và câu hỏi khi ẩn tiền', (t) async {
    FlutterSecureStorage.setMockInitialValues({});
    final book = Book(web: false, apiUrl: 'https://api.example.test', deviceSession: NoDevice(),
      client: MockClient((r) async => http.Response.bytes(utf8.encode(jsonEncode({
        'conversationId': 'thread',
        'messages': [
          {'role': 'user', 'content': 'Còn bao nhiêu tiền tiêu được?'},
          {'role': 'assistant', 'content': 'Dư gốc 900.000 ₫', 'report': {
            'version': 1, 'type': 'spendable', 'amount': 450000,
            'currency': 'VND', 'title': 'Sau khoản đã biết', 'date': '2026-12-18',
            'status': 'Thiếu thông tin', 'detail': 'Dư gốc 900.000 ₫, trả bao nhiêu?',
            'rows': [{'label': 'Dự phòng', 'amount': 200000, 'detail':'Đã giữ 200.000 ₫'}],
          }},
        ],
      })), 200)));
    await t.pumpWidget(AIChatApp(book));
    await t.pumpAndSettle();
    final home = t.state<AIChatHome>(find.byType(AIChatApp));
    home.update(() { home.active = true; home.tab = 2; book.token = 'test'; book.userId = 'test-user'; });
    await home.openChat('latest');
    await t.pumpAndSettle();
    expect(find.text('450.000 ₫'), findsOneWidget);
    expect(find.textContaining('trả bao nhiêu?'), findsOneWidget);
    home.update(() => home.hide = true);
    await t.pumpAndSettle();
    expect(find.textContaining('.000 ₫'), findsNothing);
    expect(find.text('Đang ẩn chi tiết tài chính'), findsOneWidget);
  });
  testWidgets('Danh mục: chọn đúng loại, soạn gộp và khôi phục mà chưa gửi', (t) async {
    FlutterSecureStorage.setMockInitialValues({});
    final b = Book(web:false,apiUrl:'https://api.example.test',deviceSession:NoDevice(),
        client: MockClient((r) async => http.Response(jsonEncode({'categories':[
          {'name':'Quà','kind':'income','path':['Quà']},
          {'name':'Quà','kind':'expense','path':['Quà'],'archived':true},
        ]}), 200, headers: {'content-type':'application/json; charset=utf-8'})));
    await t.pumpWidget(AIChatApp(b));
    await t.pumpAndSettle();
    final h = t.state<AIChatHome>(find.byType(AIChatApp));
    h.update(() {
      h.active=true; h.tab=2; b.token='test'; b.userId='test-user';
    });
    await t.pumpAndSettle();
    h.categories();
    await t.pumpAndSettle();
    await t.enterText(find.byType(TextField).last, 'Quà');
    await t.pumpAndSettle();
    expect(find.widgetWithText(ListTile,'Quà'),findsOneWidget);
    expect(find.textContaining('Đã lưu trữ'),findsOneWidget);
    await t.tap(find.text('Thu · 1'));
    await t.pumpAndSettle();
    expect(find.textContaining('Đã lưu trữ'),findsNothing);
    await t.tap(find.widgetWithText(ListTile,'Quà'));
    await t.pumpAndSettle();
    await t.tap(find.text('Gộp vào nhóm khác'));
    await t.pumpAndSettle();
    expect(h.message.text,'Gộp danh mục thu Quà vào ');
    h.message.clear();
    h.categories();
    await t.pumpAndSettle();
    await t.ensureVisible(find.textContaining('Khôi phục với Cú'));
    await t.pumpAndSettle();
    await t.tap(find.textContaining('Khôi phục với Cú'));
    await t.pumpAndSettle();
    expect(h.message.text,'Khôi phục danh mục chi Quà');
    expect(h.chat,isEmpty);
  });
  testWidgets('Biên nhận phân biệt sắp hết và vượt hạn mức, ẩn cả chi tiết khi khóa số tiền', (t) async {
    FlutterSecureStorage.setMockInitialValues({});
    t.view.devicePixelRatio = 1;
    t.view.physicalSize = const Size(320, 780);
    addTearDown(t.view.resetPhysicalSize);
    addTearDown(t.view.resetDevicePixelRatio);
    final book = Book(web: false, apiUrl: 'https://api.example.test', deviceSession: NoDevice());
    await t.pumpWidget(AIChatApp(book));
    await t.pumpAndSettle();
    final home = t.state<AIChatHome>(find.byType(AIChatApp));
    const detail = 'Ngân sách tháng 100.000 ₫ · Chia đều từ hôm nay: 1.500 ₫/ngày';
    home.update(() {
      home.active = true;
      home.tab = 2;
      book.token = 'test';
      book.userId = 'test-user';
      book.data['transactions'] = [
        {'id':'a','category':'Ăn uống','date':'2026-12-16','amount':85000,'type':'expense'},
      ];
      home.linkTransactions({
        'transactionIds':['a'], 'importSummary':'Đã nhập 85.000 ₫',
        'spendingAlerts':[
          {'label':'Ăn uống · Ngân sách tháng còn', 'amount':15000, 'detail':detail},
          {'label':'Ăn sáng · Vượt ngân sách tháng', 'amount':5000},
        ],
      });
      home.chat.add('Đã ghi sổ.');
    });
    await t.pumpAndSettle();
    expect(find.text(detail), findsOneWidget);
    expect(t.widget<Icon>(find.byIcon(LucideIcons.triangleAlert)).color, home.red);
    expect(t.takeException(), isNull);
    home.update(() => home.hide = true);
    await t.pumpAndSettle();
    expect(find.textContaining('Ngân sách tháng'), findsNothing);
    expect(find.textContaining('Vượt ngân sách'), findsNothing);
    expect(find.textContaining('Đã nhập'), findsNothing);
  });
  testWidgets('Thẻ ngân sách lọc chi và hoàn theo ngày, không lộ số khi ẩn tiền', (t) async {
    FlutterSecureStorage.setMockInitialValues({});
    final book = Book(web: false, apiUrl: 'https://api.example.test', deviceSession: NoDevice());
    await t.pumpWidget(AIChatApp(book));
    await t.pumpAndSettle();
    final home = t.state<AIChatHome>(find.byType(AIChatApp));
    home.update(() {
      home.active = true;
      home.tab = 2;
      book.token = 'test';
      book.userId = 'test-user';
      book.data['transactions'] = [
        {'id':'a','type':'expense','category':'Cà phê','amount':200000,'date':'2024-12-05'},
        {'id':'b','type':'income','category':'Cà phê','amount':30000,'date':'2024-12-09','refundOf':'a'},
        {'id':'c','type':'expense','category':'Cà phê','amount':50000,'date':'2024-12-20'},
        {'id':'d','type':'expense','category':'Cà phê','amount':60000,'date':'2024-11-30'},
        {'id':'e','type':'expense','category':'Taxi','amount':70000,'date':'2024-12-07'},
      ];
      home.linkReport({'report': {
        'version':1, 'type':'budgets','currency':'VND','title':'Ngân sách tháng này',
        'status':'Còn lại theo nhóm','date':'2024-12-19',
        'rows':[{'label':'Cà phê','amount':-20000,'detail':'Chi ròng 170.000 ₫ / 150.000 ₫'}],
      }});
      home.chat.add('Vượt 20.000 ₫');
    });
    await t.pumpAndSettle();
    expect(find.text('Vượt 20.000 ₫'),findsOneWidget);
    expect(find.textContaining('170.000'),findsOneWidget);
    await t.tap(find.text('Cà phê'));
    await t.pumpAndSettle();
    expect(find.text('2 khoản · 2 ngày'), findsOneWidget);
    expect(find.text('170.000 ₫'), findsOneWidget);
    await t.tap(find.byTooltip('Đóng'));
    await t.pumpAndSettle();
    home.update(() => home.hide = true);
    await t.pumpAndSettle();
    expect(find.textContaining('.000 ₫'), findsNothing);
    expect(find.text('Xem mọi ngân sách'), findsOneWidget);
  });
  testWidgets('Lịch sử phân biệt đề xuất và khoản nợ đã ghi', (t) async {
    FlutterSecureStorage.setMockInitialValues({});
    final book = Book(web: false, apiUrl: 'https://api.example.test', deviceSession: NoDevice(),
      client: MockClient((r) async => http.Response.bytes(utf8.encode(jsonEncode({
        'conversationId': 'thread',
        'messages': [
          {'role': 'assistant', 'content': 'Kiểm tra đề xuất trước khi ghi sổ.', 'pendingKey': 'old'},
          {'role': 'assistant', 'content': 'Đã ghi sổ.', 'card': {
            'id': 'loan', 'version': 1, 'type': 'debt', 'amount': 50000000,
            'currency': 'VND', 'title': 'Shinhan', 'date': '2026-12-18',
            'status': 'Đã thêm khoản nợ', 'detail': 'Không tính lãi',
          }},
        ],
      })), 200)));
    await t.pumpWidget(AIChatApp(book));
    await t.pumpAndSettle();
    final home = t.state<AIChatHome>(find.byType(AIChatApp));
    home.update(() { home.active = true; home.tab = 2; book.token = 'test'; book.userId = 'test-user'; });
    await home.openChat('latest');
    await t.pumpAndSettle();
    expect(home.chat.first, contains('chưa có xác nhận'));
    expect(find.text('Shinhan'), findsOneWidget);
    expect(find.text('50.000.000 ₫'), findsOneWidget);
    expect(find.text('Không tính lãi · 0%/năm'), findsOneWidget);
    home.update(() {
      book.data['debts'] = <J>[{'id': 'loan', 'original': 50000000, 'apr': 12.5}];
      home.receiptCards.values.single['detail'] = 'Chưa rõ lãi suất (%/năm)';
    });
    await t.pumpAndSettle();
    expect(find.text('Lãi suất hiện tại 12,5%/năm'), findsOneWidget);
    home.update(() {
      home.receiptCards.values.single['detail'] = 'Lãi suất ≈ 14,63%/năm · Dư nợ giảm dần';
    });
    await t.pumpAndSettle();
    expect(find.text('Lãi suất hiện tại 12,5%/năm'), findsOneWidget);
    expect(find.textContaining('14,63'), findsNothing);
    home.update(() {
      home.receiptCards.values.single['detail'] = 'Lãi suất: 22%/năm';
    });
    await t.pumpAndSettle();
    expect(find.text('Lãi suất hiện tại 12,5%/năm'), findsOneWidget);
    expect(find.textContaining('22%/năm'), findsNothing);
    home.update(() {
      home.hide = true;
      home.receiptCards.values.single['detail'] = 'Lãi suất: 22%/năm · Lãi 500.000 ₫';
    });
    await t.pumpAndSettle();
    expect(find.text('Lãi suất hiện tại 12,5%/năm'), findsOneWidget);
    expect(find.textContaining('22%/năm'), findsNothing);
    expect(find.textContaining('.000 ₫'), findsNothing);
    home.update(() {
      home.hide = false;
      book.data['debts'] = <J>[{'id': 'loan', 'kind': 'card', 'original': 1000000,
        'balance': 2000000, 'interestExpected': 50000}];
      home.receiptCards.values.single['detail'] = 'Lãi suất: 22%/năm';
    });
    await t.pumpAndSettle();
    expect(find.text('Chưa rõ lãi suất (%/năm)'), findsOneWidget);
    expect(find.textContaining('Lãi cao'), findsNothing);
    expect(home.annualLabel(book.items('debts').single), 'Chưa rõ lãi suất (%/năm)');
    expect(home.annualLabel({...book.items('debts').single, 'apr': 24}), 'Lãi cao · 24%/năm');
    home.update(() {
      book.data['debts'] = <J>[{'id': 'loan', 'name': 'Shinhan', 'original': 50000000,
        'balance': 50000000, 'repaymentType': 'installment', 'minimum': 2000000,
        'dueDay': 25, 'createdAt': '2026-12-18', 'kind': 'bank'}];
      home.receiptCards.values.single['detail'] = 'Chưa rõ tiền lãi';
    });
    await t.pumpAndSettle();
    expect(find.textContaining('48%/năm'), findsNothing);
    await t.tap(find.text('Tính lãi và %/năm'));
    await t.pumpAndSettle();
    expect(home.message.text, 'Tính lãi và %/năm cho khoản Shinhan đã lưu. Còn ');
    expect(find.textContaining('Chưa rõ'), findsNothing);
  });
  for (final (fixed,hidden) in [(false,false),(true,false),(true,true)]) {
    testWidgets('Thẻ nợ hẹp (cố định: $fixed, ẩn: $hidden): không lặp tên, tách dư nợ, kỳ trả và lãi', (t) async {
      FlutterSecureStorage.setMockInitialValues({});
      t.view.devicePixelRatio = 1;
      t.view.physicalSize = const Size(360, 780);
      addTearDown(t.view.resetPhysicalSize);
      addTearDown(t.view.resetDevicePixelRatio);
      final book = Book(web: false, apiUrl: 'https://api.example.test', deviceSession: NoDevice(),
        client: MockClient((r) async => http.Response.bytes(utf8.encode(jsonEncode({'proposal': {
          'message': 'Check', 'title': '', 'dueAt': '', 'timeZone': '',
          'action': {'name': 'record_debt',
            if (fixed) 'preview': ['Còn 30 kỳ · Tổng trả 60.000.000 ₫\nLãi còn lại: 10.000.000 ₫ · Phí: 0 ₫\nLãi suất ≈ 14,63%/năm · Dư nợ giảm dần'],
            'arguments': {
            'name': 'Shinhan', 'lender': 'Shinhan', 'kind': 'bank',
            'repaymentType': 'installment', 'amount': 50000000,
            'minimum': 2000000, 'dueDay': 25,
            if (fixed) 'fixedPayment': 2000000 else 'interestExpected': 0,
          }},
        }})), 200)));
      await t.pumpWidget(AIChatApp(book));
      await t.pumpAndSettle();
      final home = t.state<AIChatHome>(find.byType(AIChatApp));
      home.update(() { home.active = true; book.token = 'test'; book.userId = 'test-user'; });
      home.hide = hidden;
      home.message.text = 'Ngày 25 hằng tháng';
      home.startTool('record_debt');
      await t.pumpAndSettle();
      await t.tap(find.byTooltip('Gửi tin nhắn'));
      await t.pumpAndSettle();
      home.update(() => home.receipts = {'pending': [
        {'id':'waiting','amount':123456,'date':'2026-12-18'}
      ]});
      await t.pumpAndSettle();
      expect(find.text('Đang hỏi'), findsNothing);
      expect(find.textContaining('Thêm khoản nợ · Shinhan'), findsOneWidget);
      expect(find.textContaining('Shinhan'), findsOneWidget);
      expect(find.textContaining('50.000.000 ₫'), hidden ? findsNothing : findsOneWidget);
      if (hidden) {
        expect(find.textContaining('Lãi suất ≈ 14,63%/năm'), findsOneWidget);
        expect(find.textContaining('10.000.000'), findsNothing);
      } else if (fixed) {
        expect(find.textContaining('Cố định 2.000.000 ₫/tháng'), findsOneWidget);
        expect(find.textContaining('Lãi còn lại: 10.000.000 ₫'), findsOneWidget);
        expect(find.textContaining('Lãi suất ≈ 14,63%/năm · Dư nợ giảm dần'), findsOneWidget);
        expect(find.textContaining('Chưa rõ tiền lãi'), findsNothing);
      } else {
        expect(find.textContaining('Tối thiểu 2.000.000 ₫/tháng · Ngày 25'), findsOneWidget);
        expect(find.textContaining('Không tính lãi · 0%/năm'), findsOneWidget);
      }
      home.sendFromComposer('không');
      await t.pumpAndSettle();
      expect(home.chat.last, contains('Chưa ghi sổ'));
    });
  }
  testWidgets('Trả nợ với Cú giữ bản nháp, chọn đúng khoản và hủy không ghi', (t) async {
    FlutterSecureStorage.setMockInitialValues({});
    final requests = <Map>[];
    final book = Book(web:false, apiUrl:'https://api.example.test', deviceSession:NoDevice(),
      client: MockClient((r) async {
        if (r.method == 'POST' && r.url.path.endsWith('/ai/chats')) return http.Response('{}', 200);
        requests.add(jsonDecode(utf8.decode(r.bodyBytes)));
        if (requests.length == 1 || requests.length == 3 || requests.length == 5) {
          return http.Response(jsonEncode({'continueEntry':true,
            if (requests.length == 5) 'loanChoice': {'id':'loan','label':'Tú · 2026-01-01','revision':8},
            if (requests.length == 3) 'paymentChoice': {'id':'abc','label':'Shinhan · Khoản 2','revision':7},
            'proposal':{
              'message':'Cho Cú biết phần lãi và phí nhé.','title':'','dueAt':'','timeZone':'',
            }}),200,headers:{'content-type':'application/json; charset=utf-8'});
        }
        return http.Response(jsonEncode({'proposal': {
          'message':'Check','title':'','dueAt':'','timeZone':'',
          'action':{'name':'record_debt_payment','arguments':{'debtId':'abc','principal':200000,'interest':5000,'fee':0}},
        }}),200);
      }));
    await t.pumpWidget(AIChatApp(book));
    await t.pumpAndSettle();
    final home = t.state<AIChatHome>(find.byType(AIChatApp));
    home.update(() { home.active=true; book.token='test'; book.userId='test-user'; });
    home.message.text='Trả gốc 200k';
    final debt = <String,dynamic>{'id':'abc','name':'Vay xe','balance':500000000,'kind':'bank','apr':9.6,'dueDay':19,'createdAt':'2025-01-01'};
    book.data['debts'] = [debt];
    debt.addAll({'minimum':4000000,'repaymentType':'interest_only'});
    home.select(DateTime(2026,12,19));
    await t.pumpAndSettle();
    await t.tap(find.text('Đã thanh toán'));
    await t.pumpAndSettle();
    expect(find.text('4.000.000'), findsOneWidget);
    expect(book.items('payments'),isEmpty);
    await t.binding.handlePopRoute();
    await t.pumpAndSettle();
    home.select(DateTime(2026,12,19));
    await t.pumpAndSettle();
    await t.tap(find.text('Chat với Cú'));
    await t.pumpAndSettle();
    expect(home.message.text,startsWith('Trả gốc'));
    await t.tap(find.byTooltip('Gửi tin nhắn'));
    await t.pumpAndSettle();
    expect(requests.single['targetId'],'abc');
    expect(requests.single['entryTool'],'record_debt_payment');
    expect(requests.single['selectedSchedule'], {'date':'2026-12-19','amount':4000000,'interest':4000000});
    expect(requests.single['messages'].toString(),isNot(contains('Vay xe')));
    expect(home.chat.last,'Cho Cú biết phần lãi và phí nhé.');
    expect(home.entryScope?.id, 'abc');
    home.message.text='Lãi 5k, không phí';
    await t.pump();
    await t.tap(find.byTooltip('Gửi tin nhắn'));
    await t.pumpAndSettle();
    expect(requests.last['targetId'],'abc');
    expect(requests.last['entryTool'],'record_debt_payment');
    expect(requests.last['selectedSchedule'],requests.first['selectedSchedule']);
    expect(find.textContaining('205.000 ₫'),findsOneWidget);
    expect(find.textContaining('Vay xe'),findsOneWidget);
    home.sendFromComposer('không');
    await t.pumpAndSettle();
    expect(home.entryScope, isNull);
    home.startTool('record_debt_payment',{'id':'abc','name':'Vay xe'});
    await t.pumpAndSettle();
    home.message.text='Hủy đi';
    await t.pump();
    await t.tap(find.byTooltip('Gửi tin nhắn'));
    await t.pumpAndSettle();
    expect(home.entryScope, isNull);
    expect(requests,hasLength(2));

    book.revision = 7;
    home.message.text='khoản 2';
    await t.pump();
    await t.tap(find.byTooltip('Gửi tin nhắn'));
    await t.pumpAndSettle();
    expect(requests.last['targetId'],isNull);
    expect(home.entryScope?.name, 'Shinhan · Khoản 2', reason: '${requests.length} ${home.chat.last}');
    expect(find.text('Trả nợ · Shinhan · Khoản 2'),findsOneWidget);
    book.revision = 8; // Không tự đổi phiên bản sổ khi đang bổ sung lãi.
    home.message.text='Lãi 5k, không phí';
    await t.pump();
    await t.tap(find.byTooltip('Gửi tin nhắn'));
    await t.pumpAndSettle();
    expect(requests,hasLength(3));
    expect(home.message.text,'Lãi 5k, không phí');
    expect(home.entryScope?.paymentRevision,7);
    home.startTool('record_debt_payment', {'id':'abc','name':'Shinhan · Khoản 2'});
    await t.pumpAndSettle();
    await t.tap(find.byTooltip('Gửi tin nhắn'));
    await t.pumpAndSettle();
    expect(requests.last['targetId'],'abc');
    expect(requests.last['revision'],8);
    expect(requests.last['entryTool'],'record_debt_payment');
    home.sendFromComposer('không');
    await t.pumpAndSettle();

    home.message.text='Tú trả mình 1 triệu tiền vay';
    await t.pump();
    await t.tap(find.byTooltip('Gửi tin nhắn'));
    await t.pumpAndSettle();
    expect(home.entryScope?.tool,'record_loan_repayment');
    expect(home.entryScope?.id,'loan');
    expect(home.entryScope?.paymentRevision,8);
    home.message.text='Hủy đi';
    await t.pump();
    await t.tap(find.byTooltip('Gửi tin nhắn'));
    await t.pumpAndSettle();
    expect(home.entryScope,isNull);
    expect(requests,hasLength(5));
  });
  testWidgets('Gợi ý trả lời ảnh giữ STT, không gửi lại ảnh hoặc che câu hỏi', (t) async {
    FlutterSecureStorage.setMockInitialValues({});
    final requests = <J>[];
    final book = NoChatPhotoBook(MockClient((r) async {
      if (r.url.path.endsWith('/ai/chat')) requests.add(jsonDecode(utf8.decode(r.bodyBytes)));
      return http.Response('{"proposal":{"message":"OK","title":"","dueAt":"","timeZone":""}}',200);
    }));
    await t.pumpWidget(AIChatApp(book));
    await t.pumpAndSettle();
    final h = t.state<AIChatHome>(find.byType(AIChatApp));
    h.update(() {
      h.active = true;
      h.tab = 2;
      book.token = 'test';
      book.userId = 'owner';
      h.aiGeneration = book.sessionGeneration;
      h.conversationId = 'thread';
      h.receipts = {'pending': <J>[{'id':'one','date':'2026-12-29','amount':35000}],
        'scanThread':'thread','scanQuestion':'Khoản này là cà phê?', 'scanIds':['one']};
      h.markdownReplies.add(0);
      h.suggestions[0] = {'Đúng, tiền cà phê':'positive'};
      h.chat.add('${"Thông tin đã biết. " * 20}\nKhoản này là cà phê?');
    });
    await t.pumpAndSettle();
    expect(find.textContaining('\nKhoản này là cà phê?'), findsOneWidget);
    await t.tap(find.text('Đúng, tiền cà phê'));
    await t.pumpAndSettle();
    expect(requests.single['scanItems'].single['amount'], 35000);
    expect(requests.single['messages'].last['content'], 'Đúng, tiền cà phê');
    expect(requests.single['contextImages'], isNull);
    expect(requests.single['images'], isNull);
  });
  for (final vision in [true, false]) {
    testWidgets('Tiếp tục đối chiếu đúng nhóm bị chặn, chờ xác nhận mới ghi (gửi ảnh: $vision)', (t) async {
      const key = 'cu.aiSharing.v1.https://api.example.test.owner';
      SharedPreferences.setMockInitialValues({key: 'Khác'});
      const channel = MethodChannel('cloud.financialsteward.app/receipts');
      var imageReads = 0;
      t.binding.defaultBinaryMessenger.setMockMethodCallHandler(channel, (call) async {
        if (call.method == 'receiptImage') imageReads++;
        return null;
      });
      addTearDown(() => t.binding.defaultBinaryMessenger.setMockMethodCallHandler(channel, null));
      const question = 'Ảnh 2 trả nợ cũ?';
      const day = '2026-12-29';
      final sent = <J>[];
      final book = NoChatPhotoBook(MockClient((r) async {
        if (r.method == 'GET') return http.Response.bytes(utf8.encode(jsonEncode({
          'conversationId':'old', 'messages':[
            {'role':'user','content':vision ? scanPrompt : 'Ảnh 2 là trả nợ', if (vision) 'messageId':'album'},
            {'role':'assistant','content':question},
            {'role':'user','content':'Có tiền thì trả'},
            {'role':'assistant','content':'Cú chưa ghi sổ. Hãy hoàn tất nhóm ảnh hoặc tạm dừng trước khi thực hiện thao tác khác.'},
          ],
        })), 200);
        if (!r.url.path.endsWith('/ai/chat') && !r.url.path.endsWith('/ai/confirm')) return http.Response('{}', 200);
        sent.add(jsonDecode(utf8.decode(r.bodyBytes)));
        return http.Response.bytes(utf8.encode(jsonEncode({
          'conversationId':'old','imageSources':[2],
          'proposal':{'message':'','title':'','dueAt':'','timeZone':'','action':{
            'name':'record_debt_payment','preview':['Nợ cũ'],
            'arguments':{'debtId':'debt','date':day,'principal':80000,'interest':0,'fee':0},
          }},
        })), 200);
      }));
      await t.pumpWidget(AIChatApp(book));
      await t.pumpAndSettle();
      final h = t.state<AIChatHome>(find.byType(AIChatApp));
      h.update(() {
        h.active = true;
        h.tab = 2;
        book.token = 'test';
        book.userId = 'owner';
        h.receipts = {if (vision) 'visionProvider':'Test AI', 'scanThread':'old', 'scanMessage':'other',
          'scanQuestion':'Ảnh 1 kỳ này lãi bao nhiêu?\n$question', 'scanIds':['one','two'], 'pending':<J>[
            {'id':'two','asset':'b','date':day,'amount':80000},
            {'id':'one','asset':'a','date':day,'amount':35000},
          ]};
      });
      await h.openChat('old');
      await t.pumpAndSettle();
      final button = find.text('Tiếp tục đối chiếu');
      expect(button, findsNothing);
      h.update(() => h.receipts['scanMessage'] = vision ? 'album' : null);
      await t.pumpAndSettle();
      await t.tap(button);
      await t.pumpAndSettle();
      expect(sent, isEmpty, reason:'Quyền chia sẻ đã đổi');
      await (await SharedPreferences.getInstance()).setString(key, 'Test AI');
      h.update(() => h.message.text = 'Đang soạn');
      await t.pumpAndSettle();
      expect(button, findsNothing);
      h.update(h.message.clear);
      await t.pumpAndSettle();
      await t.tap(button);
      await t.pumpAndSettle();
      expect(imageReads, 0, reason: 'Dùng kết quả đã đọc, không gửi lại ảnh khi tiếp tục.');
      expect(sent.single['images'], isNull);
      expect(sent.single['conversationId'], 'old');
      expect(sent.single['scanQuestion'], question);
      expect(sent.single['scanItems'].map((e) => e['amount']), [35000, 80000]);
      expect(sent.single['messages'][2]['content'], 'Có tiền thì trả');
      expect(find.text('Ghi trả nợ'), findsOneWidget);
      expect(h.pendingPhotos, hasLength(2));
      h.answerDecision('không');
      await t.pumpAndSettle();
      expect(sent, hasLength(1));
    });
  }
  testWidgets('Tự ghi chi, hỏi tiếp từng ảnh và không ghi thêm khi sửa sai', (t) async {
    FlutterSecureStorage.setMockInitialValues({});
    t.view.devicePixelRatio = 1;
    t.view.physicalSize = const Size(393, 852);
    addTearDown(t.view.resetPhysicalSize);
    addTearDown(t.view.resetDevicePixelRatio);
    final bodies = <J>[];
    final sent = <String>[];
    var writes = 0;
    J action = {
      'name': 'record_transaction',
      'arguments': {'type': 'expense', 'amount': 85000, 'date': '2026-12-16', 'category': 'Ăn trưa'},
      'signature': 'test',
    };
    final book = Book(web: false, apiUrl: 'https://api.example.test', deviceSession: NoDevice(), client: MockClient((request) async {
      final path = request.url.path;
      if (path.endsWith('/state')) return http.Response(jsonEncode({'revision':2,'data':{'transactions':[
        if (action['name'] == 'record_transactions')
          for (final row in action['arguments']['items']) {'id':row['category'], ...row as Map}
        else
          for (final id in ['other', 'chosen']) {'id':id, ...action['arguments'] as Map},
      ]}}), 200, headers: {'content-type':'application/json; charset=utf-8'});
      final body = jsonDecode(utf8.decode(request.bodyBytes));
      if (path.endsWith('/confirm')) {
        expect(body, {'confirmed': true, 'action': action});
        writes++;
        return http.Response(jsonEncode({'saved':true, 'transactionIds':
          action['name'] == 'record_transactions' ? [for (final row in action['arguments']['items']) row['category']] : ['chosen'],
        }), 200, headers: {'content-type':'application/json; charset=utf-8'});
      }
      expect(body['mode'], 'chat');
      bodies.add(body);
      sent.add(body['messages'].last['content']);
      final source = switch(sent.last) {'Ảnh số 2: ăn trưa' => 2, 'cà phê' => 1, _ => null};
      final report = sent.last == 'Báo cáo tháng này' || body['scanItems'] != null && source == null;
      return http.Response(jsonEncode({
        if (body['scanItems'] != null && source != null) 'imageSources':[source],
        if (body['pendingBatch'] != null) 'resolvedPending':'batch',
        if (body['pendingPhoto'] != null && !report && !sent.last.startsWith('sửa khoản')) 'resolvedPending':'photo',
        'proposal': {'message': report ? 'Tổng chi tháng này' : 'Check', 'title': '', 'dueAt': '', 'timeZone': '', if (!report) 'action': action}
      }), 200, headers: {'content-type': 'application/json; charset=utf-8'});
    }));
    await t.pumpWidget(AIChatApp(book));
    await t.pumpAndSettle();
    final home = t.state<AIChatHome>(find.byType(AIChatApp));
    home.update(() { home.active = true; book.token = 'test-session'; book.userId = 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa'; });
    await t.pumpAndSettle();
    await t.tap(find.text('Trợ lý'));
    await t.pumpAndSettle();
    Future<void> say(String text) async {
      await t.enterText(find.byKey(const ValueKey('assistant-input')), text);
      await t.pump();
      await t.tap(find.byTooltip('Gửi tin nhắn'));
      await t.pumpAndSettle();
      expect(find.text('Xác nhận lưu'), findsNothing);
    }
    expect(home.mentionedAmounts('1,5 triệu, 85k, 20.000 đ'), [1500000,85000,20000]);
    expect(home.expenseAmounts('ăn cơm 35.000 cà phê 65 nghìn đi xe ô tô hết 20'), [35000, 65000, 20000]);
    expect(home.expenseAmounts('cà phê 65 nghìn ngày 20'), [65000]);
    expect(home.expenseAmounts('cà phê 65k đi xe hết 20 phút'), [65000]);
    expect(home.expenseAmounts('đi xe hết 20'), isEmpty);
    await say('Chi ăn trưa 85k');
    expect(writes, 1);
    expect(home.chat.last, contains('Đã ghi sổ'));
    final card = find.textContaining('Đã ghi ·');
    await t.tap(card);
    await t.pumpAndSettle();
    await t.tap(find.text('Xóa giao dịch'));
    await t.pumpAndSettle();
    expect(find.text('Xác nhận xóa'), findsOneWidget);
    await t.tap(find.text('Hủy'));
    await t.pumpAndSettle();
    await t.tap(card);
    await t.pumpAndSettle();
    await t.tap(find.text('Ghi hoàn tiền'));
    await t.pumpAndSettle();
    expect(home.entryScope?.tool, 'record_refund');
    expect(home.entryScope?.id, 'chosen');
    expect(writes, 1);
    home.update(home.clearEntry);
    await t.pumpAndSettle();
    await t.tap(card);
    await t.pumpAndSettle();
    await t.tap(find.text('Sửa bằng AI'));
    await t.pumpAndSettle();
    expect(home.entryScope?.tool, 'correct_transaction');
    expect(home.entryScope?.id, 'chosen');
    home.update(() {
      home.clearEntry();
      home.linkReport({'report': {
        'version':1, 'currency':'VND', 'type':'transaction_choice', 'revision':book.revision,
        'category':'Ăn trưa', 'date':'2026-12-16', 'amount':-85000,
      }});
      home.chat.add('Chọn đúng giao dịch');
    });
    await t.pumpAndSettle();
    await t.tap(find.textContaining('Khoản 1'));
    await t.pumpAndSettle();
    await t.tap(find.text('Sửa bằng AI'));
    await t.pumpAndSettle();
    expect(home.entryScope?.id, 'other');
    expect(writes, 1);
    home.update(home.clearEntry);
    book.data['transactions'] = [];
    home.update(() => home.receipts = {'pending': [
      {'id': 'private', 'key': 'secret', 'amount': 85000, 'date': '2026-12-16', 'time':'12:10','outgoing':true},
      {'id': 'other', 'amount': 35000, 'date': '2026-12-16', 'time':'14:20'},
    ]});
    await t.pumpAndSettle();
    expect(find.text('2 ảnh chuyển khoản'), findsOneWidget);
    expect(find.text('Trả lời cả nhóm'), findsOneWidget);
    expect(find.textContaining('12:10'), findsOneWidget);
    final before = sent.length;
    home.update(() => home.pendingPhotos.add({
      'id':'duplicate','asset':'keep','amount':85000,'date':'2026-12-16',
    }));
    await t.pumpAndSettle();
    await say('Ảnh 3: trùng rồi!');
    expect(home.pendingPhotos.map((e)=>e['id']), ['private','other']);
    expect(home.savedPhotos,isEmpty);
    expect(home.message.text,isEmpty);
    expect(sent.length,before);
    expect(writes,1);
    for (final text in ['ảnh 3 ăn trưa', 'ảnh 2 và ảnh 1 ăn trưa', 'ảnh 1,2 ăn trưa', '1 tiền nhà, 2 cà phê']) {
      await say(text);
      expect(sent.last, text);
      expect(bodies.last['pendingPhoto'], isNull);
      expect(bodies.last['images'], isNull);
      expect(bodies.last['scanItems'], [
        {'amount':85000,'date':'2026-12-16','time':'12:10'},
        {'amount':35000,'date':'2026-12-16','time':'14:20'},
      ]);
      expect(writes,1);
    }
    home.update(() => home.receipts['pending'] = home.pendingPhotos.reversed.toList());
    await t.pumpAndSettle();
    await say('Ảnh số 2: ăn trưa');
    expect(sent.last, 'Ảnh số 2: ăn trưa');
    expect(bodies.last['scanItems'][1]['amount'],85000);
    expect(jsonEncode(bodies.last), isNot(contains('secret')));
    expect(writes,1);
    expect(home.decision, isNotNull);
    expect(home.pendingPhotos, hasLength(2));
    expect(find.text('Ghi 1 khoản'), findsOneWidget);
    await say('ừ');
    expect(writes, 2);
    expect(home.pendingPhotos.single['id'], 'other');
    expect(find.textContaining('14:20'), findsOneWidget);
    await say('Báo cáo tháng này');
    expect(home.chat.last,'Tổng chi tháng này');
    expect(home.entryPhoto,isNull);
    expect(home.pendingPhotos.single['id'],'other');
    await say('sửa khoản vừa rồi thành 85k');
    expect(sent.last,'sửa khoản vừa rồi thành 85k');
    expect(writes, 2);
    await say('cà phê');
    expect(bodies.last['scanItems'].single['amount'],35000);
    expect(writes, 2, reason:'Không lưu khi AI trả sai số tiền trên ảnh');
    expect(home.pendingPhotos.single['id'],'other');
    expect(book.revision, 2);
    home.update(() {
      home.clearEntry();
      home.receipts = {'pending': []};
    });
    action = {
      'name': 'record_transactions',
      'arguments': {'items': [
        for (final (category, amount) in [('Cơm', 35000), ('Cà phê', 65000), ('Xe', 20000)])
          {'category': category, 'amount': amount, 'date': '2026-12-16', 'type': 'expense'},
      ]},
      'signature': 'batch',
    };
    await say('Ăn cơm 35.000 cà phê 65 nghìn đi xe ô tô hết 20');
    expect(writes, 2);
    expect(home.chat.last, contains('đúng không?'));
    await say('Ừ giá xe như Cú vừa nói là chuẩn luôn');
    expect(sent.last,'Ừ giá xe như Cú vừa nói là chuẩn luôn');
    expect(bodies.last['pendingBatch']['missing']['amount'],20000);
    expect(writes, 3);
    await say('Tôi đã nói rõ rồi mà');
    expect(writes, 3);
    await say('Cơm 35k cà phê 65k đi xe');
    expect(home.chat.last, contains('Khoản Xe'));
    expect(writes, 3);
    action['arguments']['items'].last['amount'] = 25000;
    await say('Đi xe hôm ấy hết 25k nha');
    expect(sent.last,'Đi xe hôm ấy hết 25k nha');
    expect(bodies.last['pendingBatch']['missing']['amount'],isNull);
    expect(writes, 4);

    // Reopening chat removes the attachment; only the dated summary remains.
    home.newChat();
    home.chat.addAll([
      'Bạn · [Ảnh] thì lưu lại ngày 20 đi',
      'Không thể lưu hoặc ghi sổ. **20/12/2026:** Ăn tối 164.000đ; Bò Húc 15.000đ. Tổng **179.000đ**.',
      'Bạn · lưu đi',
      'Cú chưa ghi thêm khoản nào. Các khoản vừa nhắc: Ăn tối 164.000 ₫, Đồ uống 15.000 ₫.',
    ]);
    action['arguments']['items'] = [
      for (final (category, amount) in [('Ăn tối', 164000), ('Đồ uống', 15000)])
        {'type':'expense','date':'2026-12-20','amount':amount,'category':category},
    ];
    final rows = (action['arguments']['items'] as List).cast<J>();
    home.chat.add('Bạn · thì lưu đi');
    expect(home.matchesImageSummary('thì lưu đi', [...rows, {...rows.first, 'amount':179000}]), isFalse);
    expect(home.matchesImageSummary('lưu đi', [{...rows.first, 'date':'2026-12-21'}, rows.last]), isFalse);
    expect(home.matchesImageSummary('đừng lưu đi', rows), isFalse);
    home.chat.removeLast();
    await say('thì lưu đi');
    expect(writes, 5);
    expect(home.chat.last, contains('Đã ghi sổ'));
    await say('lưu đi');
    expect(writes, 5);
    home.newChat();
    home.chat.addAll([
      'Bạn · [Ảnh] đúng rồi ghi vào',
      'Không thể ghi sổ trực tiếp. **19/12/2026 — Chi ăn uống: 175.000 VND**, gồm 85.000, 50.000, 10.000 và 30.000 VND. Giao dịch 20:04 bị cắt, chưa tính.',
      'Bạn · À ăn uống ấy ghi vào',
      'Cú chưa đối chiếu được từng khoản. Bạn gửi lại ảnh hoặc nhắn ngày và số tiền từng khoản nhé.',
    ]);
    const group = 'tổng tất cả là ăn uống';
    final grouped = <String,dynamic>{'date':'2026-12-19','category':'Ăn uống','amount':175000,'type':'expense'};
    home.chat.add('Bạn · $group');
    expect(home.matchesImageSummary(group, [{...grouped, 'amount':175001}]), isFalse);
    expect(home.matchesImageSummary(group, [{...grouped, 'category':'Đi lại'}]), isFalse);
    expect(home.matchesImageSummary(group, [grouped]), isTrue);
    home.chat.removeLast();
    action['name'] = 'record_transaction';
    action['arguments'] = grouped;
    await say(group);
    expect(writes, 6);
    expect(home.chat.last, contains('Đã ghi sổ'));
    home.newChat();
    home.chat.addAll([
      'Bạn · Đáo thẻ ngân hàng Shinhan hết 670.000',
      'Phí đáo thẻ Shinhan **670.000 ₫**. Bạn đã thanh toán phí này chưa?',
    ]);
    action['arguments'] = {...grouped, 'category':'Ngân hàng', 'amount':670000};
    await say('Rồi');
    expect(writes, 6, reason: 'Phí đáo phải gắn với thẻ, không ghi chi rời');
    for (final amount in [175000, 123000]) {
      home.newChat();
      home.aiGeneration = book.sessionGeneration;
      home.chat.add('Bạn · [Ảnh] Ghi sổ giao dịch trong ảnh.');
      home.linkReport({'report': {
        'version':1, 'currency':'VND', 'type':'photo_draft', 'title':'Khoản chi từ ảnh',
        'amount':123000, 'date':'2026-12-19', 'detail':'Khoản này cho việc gì?',
      }, 'suggestions':['Bữa tối cùng gia đình']});
      home.chat.add('Chưa ghi sổ. Khoản này cho việc gì?');
      action['arguments'] = {...grouped, 'amount':amount};
      await say('tiền ăn tối');
      expect(bodies.last['pendingPhoto'], {'amount':123000,'date':'2026-12-19','outgoing':true});
      expect(writes, amount == 123000 ? 7 : 6);
    }
    home.newChat();
    home.chat.addAll([
      'Bạn · 35k chắc tiền caffe',
      'Thông tin chưa khớp với khoản đang chờ. Cú chưa ghi sổ.',
      'Bạn · là sao nhỉ chưa khớp chỗ nào',
      'Khoản **35.000 ₫ ngày 29/12**, bạn vừa nói có thể là tiền cà phê. Hiện chưa ghi sổ.\n\nBạn xác nhận đây là tiền cà phê nhé?',
    ]);
    action['arguments'] = {...grouped, 'date':'2026-12-29', 'amount':35000, 'category':'Ăn uống > Cafe'};
    final coffee = action['arguments'] as J;
    home.chat.add('Bạn · Đúng, tiền cà phê');
    for (final change in [{'amount':350000}, {'date':'2026-12-28'}, {'category':'Đi lại'}]) {
      expect(home.trustsProposal('đúng, tiền cà phê', [{...coffee, ...change}]), isFalse);
    }
    expect(home.trustsProposal('không đúng, tiền cà phê', [coffee]), isFalse);
    home.chat.removeLast();
    await say('Đúng, tiền cà phê');
    expect(writes, 8);
    expect(home.chat.last, contains('Đã ghi sổ'));
  });
  for (final cancel in [true, false]) {
    testWidgets(cancel ? 'hủy đề xuất AI không tạo lời nhắc' : 'đề xuất AI của phiên cũ không tạo lời nhắc', (t) async {
      var writes = 0;
      final book = Book(web: false, apiUrl: 'https://api.example.test', deviceSession: ChatDevice(), client: MockClient((request) async {
        if (request.method == 'POST' && request.url.path.endsWith('/ai/chats')) return http.Response('{}', 200);
        if (request.url.path.endsWith('/ai/chat')) {
          return http.Response(jsonEncode({'proposal': {'message': 'Kiểm tra lời nhắc', 'title': 'Trả tiền điện', 'dueAt': '2099-01-02T09:30:00+07:00', 'timeZone': 'Asia/Ho_Chi_Minh'}}), 200, headers: {'content-type': 'application/json; charset=utf-8'});
        }
        writes++;
        return http.Response('{}', 500);
      }));
      await t.pumpWidget(AIChatApp(book));
      await t.pumpAndSettle();
      final home = t.state<AIChatHome>(find.byType(AIChatApp));
      home.update(() { home.active = true; book.token = 'test-session'; book.userId = 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa'; });
      await t.pumpAndSettle();
      await t.tap(find.text('Trợ lý'));
      await t.pumpAndSettle();
      await t.enterText(find.byKey(const ValueKey('assistant-input')), 'Nhắc tôi trả tiền điện');
      await t.pump();
      await t.tap(find.byTooltip('Gửi tin nhắn'));
      await t.pumpAndSettle();
      if (!cancel) book.sample();
      home.sendFromComposer(cancel ? 'thôi' : 'ừ');
      await t.pumpAndSettle();
      expect(writes, 0);
    });
  }
  testWidgets('chat hướng dẫn kiểm tra yêu cầu chờ khi lưu mất phản hồi', (t) async {
    final device = ChatDevice();
    var writes = 0;
    final book = Book(web: false, apiUrl: 'https://api.example.test', deviceSession: device, client: MockClient((request) async {
        if (request.method == 'POST' && request.url.path.endsWith('/ai/chats')) return http.Response('{}', 200);
      if (request.url.path.endsWith('/ai/chat')) {
        return http.Response(jsonEncode({'proposal': {'message': 'Bạn muốn nhắc việc này?', 'title': 'Trả tiền điện', 'dueAt': '2099-01-02T09:30:00+07:00', 'timeZone': 'Asia/Ho_Chi_Minh'}}), 200, headers: {'content-type': 'application/json; charset=utf-8'});
      }
      writes++;
      throw http.ClientException('mất kết nối');
    }));
    await t.pumpWidget(AIChatApp(book));
    await t.pumpAndSettle();
    final home = t.state<AIChatHome>(find.byType(AIChatApp));
    home.update(() { home.active = true; book.token = 'test-session'; book.userId = 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa'; });
    await t.pumpAndSettle();
    await t.tap(find.text('Trợ lý'));
    await t.pumpAndSettle();
    await t.enterText(find.byKey(const ValueKey('assistant-input')), 'Nhắc tôi trả tiền điện');
    await t.pump();
    await t.tap(find.byTooltip('Gửi tin nhắn'));
    await t.pumpAndSettle();
    await t.enterText(find.byKey(const ValueKey('assistant-input')), 'ừ');
    await t.pump();
    await t.tap(find.byTooltip('Gửi tin nhắn'));
    await t.pumpAndSettle();
    expect(writes, 1);
    expect(device.pending, isNotNull);
    expect(home.chat.last, contains('có thể đã được lưu'));
    expect(home.chat.last, contains('Nhắc hạn'));
  });
  for (final monthly in [false, true]) testWidgets('đề xuất AI chỉ tạo lời nhắc sau xác nhận monthly=$monthly', (t) async {
    final writes = <Map<String, dynamic>>[];
    final device = ChatDevice();
    final book = Book(web: false, apiUrl: 'https://api.example.test', deviceSession: device, client: MockClient((request) async {
        if (request.method == 'POST' && request.url.path.endsWith('/ai/chats')) return http.Response('{}', 200);
      if (request.url.path.endsWith('/ai/chat')) {
        expect(jsonDecode(request.body)['monthlyReminders'], true);
        return http.Response(jsonEncode({'proposal': {'suggestions':['So sánh tiền điện tháng trước'], if (monthly) 'monthly': true, 'message': 'Bạn muốn nhắc việc này?', 'title': 'Trả tiền điện', 'dueAt': '2099-01-02T09:30:00+07:00', 'timeZone': 'Asia/Ho_Chi_Minh'}}), 200, headers: {'content-type': 'application/json; charset=utf-8'});
      }
      final payload = jsonDecode(request.body) as Map<String, dynamic>;
      writes.add(payload);
      return http.Response(jsonEncode({'reminder': {...payload, 'id': 'cccccccc-cccc-4ccc-8ccc-cccccccccccc', 'revision': 1}}), 200, headers: {'content-type': 'application/json; charset=utf-8'});
    }));
    await t.pumpWidget(AIChatApp(book));
    await t.pumpAndSettle();
    final home = t.state<AIChatHome>(find.byType(AIChatApp));
    home.update(() { home.active = true; book.token = 'test-session'; book.userId = 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa'; });
    await t.pumpAndSettle();
    await t.tap(find.text('Trợ lý'));
    await t.pumpAndSettle();
    await t.enterText(find.byKey(const ValueKey('assistant-input')), 'Nhắc tôi trả tiền điện');
    await t.pump();
    await t.tap(find.byTooltip('Gửi tin nhắn'));
    await t.pumpAndSettle();
    expect(writes, isEmpty);
    expect(home.decision, isNotNull, reason: '${home.chat}');
    expect(find.byType(AlertDialog), findsNothing);
    await t.enterText(find.byKey(const ValueKey('assistant-input')), 'Ừ, lưu đi');
    await t.pump();
    await t.tap(find.byTooltip('Gửi tin nhắn'));
    await t.pumpAndSettle();
    expect(find.text('So sánh tiền điện tháng trước'), findsOneWidget);
    expect(writes.single['monthly'], monthly ? true : null);
    expect(writes.single['title'], 'Trả tiền điện');
    expect(writes.single['dueAt'], '2099-01-02T09:30:00+07:00');
    expect(writes.single['timeZone'], 'Asia/Ho_Chi_Minh');
    expect(device.pending, isNull);
  });
  testWidgets('AI hết phiên đăng nhập sẽ thoát tài khoản', (t) async {
    const photoChannel = MethodChannel('cloud.financialsteward.app/chat_photos');
    final photoCalls = <String>[];
    TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger.setMockMethodCallHandler(photoChannel, (call) async { photoCalls.add(call.method); return null; });
    addTearDown(() => TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger.setMockMethodCallHandler(photoChannel, null));
    final book = Book(web: false, apiUrl: 'https://api.example.test', deviceSession: NoDevice(), client: MockClient((_) async => http.Response('{}', 401)));
    await t.pumpWidget(AIChatApp(book));
    await t.pumpAndSettle();
    final home = t.state<AIChatHome>(find.byType(AIChatApp));
    home.update(() { home.active = true; book.token = 'test-session'; book.userId = 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa'; });
    await t.pumpAndSettle();
    await t.tap(find.text('Trợ lý'));
    await t.pumpAndSettle();
    await t.enterText(find.byKey(const ValueKey('assistant-input')), 'Nhắc tôi trả tiền');
    await t.pump();
    await t.tap(find.byTooltip('Gửi tin nhắn'));
    await t.pumpAndSettle();
    expect(home.active, isFalse);
    expect(book.token, isEmpty);
    if (book.supportsChatPhotos) expect(photoCalls, contains('deleteOwner'));
  });
  testWidgets('hết phiên vẫn ẩn tài khoản khi dọn ảnh thất bại', (t) async {
    const channel = MethodChannel('cloud.financialsteward.app/chat_photos');
    TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger.setMockMethodCallHandler(channel, (_) async => throw PlatformException(code:'storage'));
    addTearDown(() => TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger.setMockMethodCallHandler(channel, null));
    final book = ChatPhotoBook(MockClient((_) async => http.Response('{}',401)));
    await t.pumpWidget(AIChatApp(book)); await t.pumpAndSettle();
    final h=t.state<AIChatHome>(find.byType(AIChatApp));
    h.update(() { h.active=true; h.tab=2; book.token='session'; book.userId='aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa'; });
    h.ask('Nhắc tôi trả tiền'); await t.pumpAndSettle();
    expect(h.active,isFalse);
    expect(book.token,isEmpty);
    expect(book.userId,isEmpty);
  });
  testWidgets('Trả nợ từ ảnh 2: khớp tổng gốc, lãi, phí và chỉ ghi sau xác nhận', (t) async {
    FlutterSecureStorage.setMockInitialValues({});
    final reads = <String>[];
    t.binding.defaultBinaryMessenger.setMockMethodCallHandler(const MethodChannel('cloud.financialsteward.app/receipts'), (call) async {
      if (call.method == 'receiptImage') reads.add(call.arguments as String);
      return base64Decode('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII=');
    });
    const day = '2026-12-29';
    const payment = <String, dynamic>{
      'debtId': 'loan', 'date': day, 'principal': 2000000, 'interest': 300000, 'fee': 50000,
    };
    final writes = <J>[];
    final book = NoChatPhotoBook(MockClient((r) async {
      final saved = {'id': 'paid', ...payment};
      if (r.url.path.endsWith('/ai/confirm')) {
        writes.add(jsonDecode(utf8.decode(r.bodyBytes)));
        return http.Response(jsonEncode({'saved': true, 'record': saved}), 200);
      }
      if (r.url.path.endsWith('/state')) {
        return http.Response(jsonEncode({'revision': 1, 'data': {'payments': [saved]}}), 200);
      }
      return http.Response('{}', 200);
    }));
    await t.pumpWidget(AIChatApp(book));
    await t.pumpAndSettle();
    final h = t.state<AIChatHome>(find.byType(AIChatApp));
    h.update(() {
      h.active = true;
      h.tab = 2;
      book.token = 'test';
      book.userId = 'owner';
      h.receipts = {'pending': <J>[
        {'id': 'one', 'date': day, 'amount': 10000000},
        {'id': 'two', 'date': day, 'amount': 2350000, 'asset': 'photo2'},
      ]};
    });
    Future<void> propose({int source = 2, J changes = const {}}) => h.confirmFinance({
      'name': 'record_debt_payment', 'arguments': {...payment, ...changes}, 'preview': ['Vay xe'],
    }, book.sessionGeneration, book.userId, h.aiEpoch, null, null, 'Ảnh 2 trả góp',
      fromFile: true, scan: h.scanGroup, sources: [source]);
    for (final invalid in [
      () => propose(source: 1), () => propose(source: 3),
      () => propose(changes: {'date': '2026-12-28'}), () => propose(changes: {'fee': 0}),
    ]) {
      final done = invalid();
      await t.pumpAndSettle();
      expect(h.decision, isNull);
      await done;
    }
    book.data['payments'] = [{'id': 'prior', ...payment}];
    final duplicate = propose();
    await t.pumpAndSettle();
    expect(h.decisionQuestion.toLowerCase(), allOf(contains('trùng'), contains('ảnh 2')));
    expect(h.answerDecision('không'), isTrue);
    await t.pumpAndSettle();
    await duplicate;

    book.data['payments'] = [{'id': 'other', ...payment, 'fee': 0}];
    final done = propose();
    await t.pumpAndSettle();
    expect(h.decisionQuestion.toLowerCase(), isNot(contains('trùng')));
    expect(writes, isEmpty);
    expect(h.pendingPhotos, hasLength(2));
    await t.ensureVisible(find.text('Xem ảnh 2'));
    await t.tap(find.text('Xem ảnh 2'));
    await t.pumpAndSettle();
    expect(find.text('Ảnh 2 / 2'), findsOneWidget);
    expect(reads, ['photo2']);
    await t.tap(find.byTooltip('Đóng'));
    await t.pumpAndSettle();
    expect(writes, isEmpty);
    await t.ensureVisible(find.text('Ghi trả nợ'));
    await t.tap(find.text('Ghi trả nợ'));
    await t.pumpAndSettle();
    await done;
    expect(writes.single['action']['arguments'], payment);
    expect(h.pendingPhotos.single['id'], 'one');
    expect(h.savedPhotos.single, containsPair('id', 'paid'));
    expect(h.savedPhotos.single['amount'], 2350000);
  });
  testWidgets('Phí đáo thẻ: một số tiền, một kỳ, không lặp nội dung trả nợ', (t) async {
    t.view.devicePixelRatio = 1;
    t.view.physicalSize = const Size(320, 720);
    addTearDown(t.view.resetPhysicalSize);
    addTearDown(t.view.resetDevicePixelRatio);
    final book = Book(web:false, apiUrl:'https://api.example.test', deviceSession:NoDevice());
    await t.pumpWidget(AIChatApp(book));
    await t.pumpAndSettle();
    final home = t.state<AIChatHome>(find.byType(AIChatApp));
    home.update(() { home.active = true; book.token = 'test'; book.userId = 'owner'; });
    await t.pumpAndSettle();
    await t.tap(find.text('Trợ lý'));
    await t.pumpAndSettle();
    const name = 'Shinhan – thẻ tín dụng (dư nợ CIC tạm tính)';
    final done = home.confirmFinance({
      'name':'record_debt_payment',
      'arguments': <String,dynamic>{'debtId':'card','cardMethod':'rollover','period':'2026-12',
        'date':'2026-12-21','principal':0,'interest':0,'fee':670000},
      'preview':['Phí đáo thẻ · Không giảm gốc hoặc số tối thiểu phải trả',name,
        'Kỳ 12/2026','Dư gốc sau khi trả: 37.000.000 ₫'],
    }, book.sessionGeneration, 'owner', home.aiEpoch, null, null, 'Đáo thẻ', fromFile:false);
    await t.pumpAndSettle();
    expect(find.textContaining('Phí đáo thẻ'), findsOneWidget);
    expect(find.textContaining(name), findsOneWidget);
    expect(find.textContaining('670.000'), findsOneWidget);
    expect(find.textContaining('Kỳ 12/2026'), findsOneWidget);
    expect(find.textContaining('Dư gốc sau'), findsNothing);
    expect(find.text('Xác nhận lưu'), findsOneWidget);
    await t.ensureVisible(find.text('Sửa'));
    await t.tap(find.text('Sửa'));
    await t.pumpAndSettle();
    expect(home.composerFocus.hasFocus, isTrue);
    expect(home.decision?.isCompleted, isFalse);
    home.update(() => home.hide = true);
    await t.pumpAndSettle();
    expect(find.textContaining('670.000'), findsNothing);
    expect(find.text('Xác nhận lưu'), findsNothing);
    home.update(() => home.hide = false);
    await t.pumpAndSettle();
    await t.ensureVisible(find.text('Bỏ qua'));
    await t.tap(find.text('Bỏ qua'));
    await t.pumpAndSettle();
    await done;
    expect(home.decision, isNull);
  });

  testWidgets('Chi phí thẻ chỉ cộng lãi và phí đã trả đúng thẻ', (t) async {
    final book = Book(web: false, apiUrl: 'https://api.example.test', deviceSession: NoDevice());
    await t.pumpWidget(AIChatApp(book));
    await t.pumpAndSettle();
    final home = t.state<AIChatHome>(find.byType(AIChatApp));
    home.update(() { home.active = true; home.hide = false; });
    await t.pumpAndSettle();
    home.sheet('Pay4', home.debtCosts({'id':'a','kind':'card'}, [
      {'debtId':'a','principal':1000000,'interest':200000,'fee':10000},
      {'debtId':'a','cardMethod':'rollover','fee':670000},
      {'debtId':'b','fee':120000},
    ], detail:true));
    await t.pumpAndSettle();
    expect(find.text('880.000 ₫'), findsOneWidget);
    expect(find.text('Phí 680.000 ₫'), findsOneWidget);
    expect(find.textContaining('670.000 ₫'), findsOneWidget);
    expect(find.textContaining('1.000.000'), findsNothing);
  });

  testWidgets('gửi ngay tin mới, bỏ phản hồi cũ và giữ nháp', (t) async {
    final response = Completer<http.Response>();
    final second = Completer<http.Response>();
    var requests = 0;
    final book = Book(web: false, apiUrl: 'https://api.example.test', deviceSession: NoDevice(), client: MockClient((_) {
      requests++;
      return requests == 1 ? response.future : second.future;
    }));
    await t.pumpWidget(AIChatApp(book));
    await t.pumpAndSettle();
    final home = t.state<AIChatHome>(find.byType(AIChatApp));
    home.update(() { home.active = true; book.token = 'test-session'; book.userId = 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa'; });
    await t.pumpAndSettle();
    await t.tap(find.text('Trợ lý'));
    await t.pumpAndSettle();
    await t.enterText(find.byKey(const ValueKey('assistant-input')), 'Nhắc tôi trả tiền');
    await t.pump();
    await t.tap(find.byTooltip('Gửi tin nhắn'));
    await t.pump(const Duration(milliseconds: 250));
    await t.enterText(find.byKey(const ValueKey('assistant-input')), 'Nhắc tôi việc khác');
    await t.pump();
    await t.tap(find.byTooltip('Gửi tin nhắn'));
    await t.pump(const Duration(milliseconds: 250));
    expect(find.text('Gửi một lần'), findsNothing);
    expect(requests, 2);
    expect(home.queuedMessages, isEmpty);
    expect(home.message.text, isEmpty);
    await t.enterText(find.byKey(const ValueKey('assistant-input')), 'đang viết');
    second.complete(http.Response('{"proposal":{"message":"[positive] OK","title":"","dueAt":"","timeZone":""}}', 200));
    await t.pumpAndSettle();
    response.complete(http.Response('{"proposal":{"message":"OLD","title":"","dueAt":"","timeZone":""}}', 200));
    await t.pumpAndSettle();
    expect(requests, 2);
    expect(home.queuedMessages, isEmpty);
    expect(home.message.text, 'đang viết');
    expect(find.textContaining('[positive]', findRichText: true), findsNothing);
    expect(home.chat, ['Bạn · Nhắc tôi trả tiền', 'Bạn · Nhắc tôi việc khác', '[positive] OK']);
  });
  testWidgets('hi, chào bạn, 5-1 gửi thẳng tới AI, giữ ngữ cảnh', (t) async {
    final requests = <List>[];
    final replies = ['Chào bạn!', 'Mình nghe đây.', '5 − 1 = 4'];
    final book = Book(web: false, apiUrl: 'https://api.example.test', deviceSession: NoDevice(), client: MockClient((request) async {
      final body = jsonDecode(utf8.decode(request.bodyBytes));
      expect(body['mode'], 'chat');
      requests.add(body['messages']);
      return http.Response.bytes(utf8.encode(jsonEncode({'proposal': {'message': replies[requests.length-1], 'title': '', 'dueAt': '', 'timeZone': ''}})), 200);
    }));
    await t.pumpWidget(AIChatApp(book));
    await t.pumpAndSettle();
    final home = t.state<AIChatHome>(find.byType(AIChatApp));
    home.update(() { home.active = true; book.token = 'test-session'; book.userId = 'owner'; });
    await t.pumpAndSettle();
    await t.tap(find.text('Trợ lý'));
    await t.pumpAndSettle();
    for (final (i, text) in ['hi', 'chào bạn', '5-1'].indexed) {
      await t.enterText(find.byKey(const ValueKey('assistant-input')), text);
      await t.pump();
      await t.tap(find.byTooltip('Gửi tin nhắn'));
      await t.pumpAndSettle();
      expect(requests.length, i+1);
      expect(home.message.text, isEmpty);
      expect(home.chat.last, replies[i]);
      expect(find.text('Dùng AI cho câu này?'), findsNothing);
    }
    expect(requests.last.map((m) => m['content']), ['hi', replies[0], 'chào bạn', replies[1], '5-1']);
    await t.tap(find.byTooltip('Cuộc trò chuyện mới'));
    await t.pumpAndSettle();
    expect(home.aiMessages, isEmpty);
  });
  testWidgets('nhận câu hỏi bổ sung từ AI', (t) async {
    final requests = <http.Request>[];
    final book = Book(web: false, apiUrl: 'https://api.example.test', deviceSession: NoDevice(), client: MockClient((request) async {
      requests.add(request);
      return http.Response(jsonEncode({'proposal': {'message': 'Bạn muốn nhắc lúc nào?', 'title': '', 'dueAt': '', 'timeZone': ''}}), 200, headers: {'content-type': 'application/json; charset=utf-8'});
    }));
    await t.pumpWidget(AIChatApp(book));
    await t.pumpAndSettle();
    final home = t.state<AIChatHome>(find.byType(AIChatApp));
    home.update(() { home.active = true; book.token = 'test-session'; book.userId = 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa'; });
    await t.pumpAndSettle();
    await t.tap(find.text('Trợ lý'));
    await t.pumpAndSettle();
    await t.enterText(find.byKey(const ValueKey('assistant-input')), 'Nhắc tôi trả tiền điện');
    await t.pump();
    await t.tap(find.byTooltip('Gửi tin nhắn'));
    await t.pumpAndSettle();
    expect(requests, hasLength(1));
    expect(requests.single.url.path, '/api/v1/ai/chat');
    expect(jsonDecode(requests.single.body)['consent'], isTrue);
    expect(home.chat.last, contains('Bạn muốn nhắc lúc nào?'));
    await t.enterText(find.byKey(const ValueKey('assistant-input')), 'Ngày mai lúc 9 giờ');
    await t.pump();
    await t.tap(find.byTooltip('Gửi tin nhắn'));
    await t.pumpAndSettle();
    expect(find.text('Gửi một lần'), findsNothing);
    await t.pumpAndSettle();
    expect(requests, hasLength(2));
    expect(jsonDecode(requests.last.body)['messages'], [
      {'role': 'user', 'content': 'Nhắc tôi trả tiền điện'},
      {'role': 'assistant', 'content': 'Bạn muốn nhắc lúc nào?'},
      {'role': 'user', 'content': 'Ngày mai lúc 9 giờ'},
    ]);
  });
  Future<void> openAssistant(WidgetTester t) async {
    t.view.devicePixelRatio = 1;
    t.view.physicalSize = const Size(393, 852);
    addTearDown(t.view.resetPhysicalSize);
    addTearDown(t.view.resetDevicePixelRatio);
    await t.pumpWidget(const Steward());
    await t.pumpAndSettle();
    await t.ensureVisible(find.text('Khám phá bằng dữ liệu mẫu'));
    await t.tap(find.text('Khám phá bằng dữ liệu mẫu'));
    await t.pumpAndSettle();
    expect(find.byKey(const ValueKey('assistant-input')), findsOneWidget);
  }

  testWidgets('Đọc tin cũ không bị kéo xuống khi câu trả lời dài thêm', (t) async {
    await openAssistant(t);
    final home = t.state<Home>(find.byType(Steward));
    final partial = ValueNotifier('Dòng đầu');
    home.update(() {
      home.chat.addAll(List.generate(20, (i) => 'Bạn · Tin nhắn $i'));
      home.streaming = partial;
    });
    await t.pumpAndSettle();
    final feed = find.byKey(const ValueKey('assistant-conversation'));
    expect(home.chatScroll.position.extentAfter, lessThan(2));
    await t.drag(feed, const Offset(0, 270));
    await t.pumpAndSettle();
    final offset = home.chatScroll.offset;
    partial.value += '\n\nNội dung mới ' * 20;
    await t.pumpAndSettle();
    expect(home.chatScroll.offset, closeTo(offset, 1));
    await t.tap(find.byTooltip('Về tin mới nhất'));
    await t.pumpAndSettle();
    expect(home.chatScroll.position.extentAfter, lessThan(2));
    home.update(() => home.streaming = null);
    await t.pumpAndSettle();
    partial.dispose();
  });

  testWidgets('kiểm tra bản nháp trước khi gửi và đọc tiền không kèm Markdown', (t) async {
    await openAssistant(t);
    expect(find.byTooltip('Cú lắng nghe'), findsOneWidget);
    await t.enterText(find.byKey(const ValueKey('assistant-input')), 'Còn 8 triệu');
    await t.pumpAndSettle();
    expect(find.byTooltip('Gửi tin nhắn'), findsOneWidget);
    expect(find.byTooltip('Cú lắng nghe'), findsNothing);
    expect(t.state<Home>(find.byType(Steward)).chat, isEmpty);
    expect(spokenReply('Còn **8.500.000₫**'), 'Còn 8500000 đồng');
  });

  testWidgets('lời chào không lộ khoản nợ, giữ bản nháp khi đổi bàn phím', (t) async {
    await openAssistant(t);
    final home = t.state<Home>(find.byType(Steward));
    const field = ValueKey('assistant-input');
    await t.enterText(find.byKey(field), 'alo');
    await t.testTextInput.receiveAction(TextInputAction.send);
    await t.pumpAndSettle();
    expect(home.chat.last, contains('Chào bạn'));
    await t.enterText(find.byKey(field), 'Tôi vừa uống cà phê');
    t.view.viewInsets = const FakeViewPadding(bottom: 340);
    await t.pumpAndSettle();
    expect(home.message.text, 'Tôi vừa uống cà phê');
    expect(t.getBottomLeft(find.byKey(field)).dy, lessThanOrEqualTo(512));
    expect(t.testTextInput.isVisible, isTrue);
    t.view.resetViewInsets();
  });

  testWidgets('Giữ Cú, trượt hủy hoặc thả để gửi đúng một lần', (t) async {
    SharedPreferences.setMockInitialValues({'owlSounds': false});
    const channel = MethodChannel('plugin.csdcorp.com/speech_to_text');
    final messenger = t.binding.defaultBinaryMessenger;
    messenger.setMockMethodCallHandler(channel, (call) async => true);
    Future<void> notify(String method, Object value) async {
      await messenger.handlePlatformMessage(channel.name,
        channel.codec.encodeMethodCall(MethodCall(method, value)), (_) {});
      await t.pump();
    }
    Future<void> words(int type, String text) => notify('textRecognition', jsonEncode({
      'resultType': type, 'alternates': [{'recognizedWords': text, 'confidence': 1.0}],
    }));
    await openAssistant(t);
    final home = t.state<Home>(find.byType(Steward));
    await t.tap(find.text('Thu chi'));
    await t.pumpAndSettle();
    home.message.text = 'Nội dung cũ';
    home.dictatedText = home.message.text;
    final pointer = await t.startGesture(t.getCenter(find.byKey(const ValueKey('owl-hold'))));
    await t.pump();
    final highlight = t.widget<AnimatedContainer>(find.ancestor(
      of: find.byKey(const ValueKey('owl-hold')),
      matching: find.byType(AnimatedContainer),
    ).first);
    expect((highlight.foregroundDecoration as BoxDecoration).color, isNot(Colors.transparent));
    expect(home.dictating, isFalse);
    await t.pump(const Duration(milliseconds: 600));
    await t.pump(const Duration(milliseconds: 350));
    expect(home.dictating, isTrue);
    expect(home.message.text, isEmpty);
    expect(home.dictatedText, isNull);
    await notify('notifyStatus','listening');
    await words(0, 'Nhầm');
    await pointer.moveBy(const Offset(0,-90));
    await t.pump();
    expect(find.text('Thả để hủy'), findsOneWidget);
    await pointer.up();
    await t.pumpAndSettle();
    expect(home.chat, isEmpty);
    expect(home.message.text, isEmpty);
    final mic = await t.startGesture(t.getCenter(find.byTooltip('Cú lắng nghe')));
    await t.pump(const Duration(milliseconds: 80));
    expect(home.dictating, isTrue);
    await notify('notifyStatus','listening');
    await words(0, 'Bỏ bản nháp');
    expect(find.byTooltip('Dừng nghe'), findsOneWidget);
    await mic.moveBy(const Offset(0, -90));
    await t.pump();
    await mic.up();
    await t.pumpAndSettle();
    expect(home.chat, isEmpty);
    expect(home.message.text, isEmpty);
    home.message.text = 'Không gửi phần này';
    final owl = await t.startGesture(t.getCenter(find.bySemanticsLabel('Chào Cú')));
    await t.pump(const Duration(milliseconds: 600));
    await notify('notifyStatus','listening');
    await words(0, 'Cuối');
    expect(home.micPress, isNotNull);
    expect(home.dictating, isTrue);
    expect(home.micReady, isTrue);
    await owl.up();
    expect(home.released, isTrue);
    await t.pump();
    expect(home.chat, isEmpty);
    await words(2, 'Cuối tháng');
    await notify('notifyStatus','done');
    await t.pumpAndSettle();
    expect(home.chat.first, 'Bạn · Cuối tháng');
    expect(home.chat.length, 2);
    expect(home.dictating, isFalse);
    final quick = await t.startGesture(t.getCenter(find.byTooltip('Cú lắng nghe')));
    await t.pump(const Duration(milliseconds: 80));
    await notify('notifyStatus','listening');
    await words(0, 'Số dư');
    final menuOwl = t.getCenter(find.byKey(const ValueKey('owl-hold')));
    final second = await t.startGesture(menuOwl);
    await t.pump(const Duration(milliseconds: 600));
    await second.moveBy(const Offset(0, -90));
    await t.pump();
    expect(home.cancelHold, isFalse);
    await second.up();
    await t.pump();
    expect(home.released, isFalse);
    final interrupted = await t.startGesture(menuOwl);
    await interrupted.cancel();
    await t.pump();
    expect(home.dictating, isTrue);
    await quick.up();
    await t.pump();
    await words(2, 'Số dư hiện tại');
    await notify('notifyStatus','done');
    await t.pumpAndSettle();
    expect(home.chat.where((line) => line == 'Bạn · Số dư hiện tại'), hasLength(1));
    expect(home.message.text, isEmpty);
  });

  testWidgets('Chạm Cú phát lại chuyển động, vẫn nhập được ngay', (t) async {
    await openAssistant(t);
    await t.tap(find.bySemanticsLabel('Chào Cú'));
    await t.pump();
    await t.pump(const Duration(milliseconds: 150));
    expect(t.hasRunningAnimations, isTrue);
    await t.enterText(find.byKey(const ValueKey('assistant-input')), 'Cà phê 40k');
    await t.pumpAndSettle();
    expect(find.text('Cà phê 40k'), findsOneWidget);
    expect(t.hasRunningAnimations, isFalse);
  });

  testWidgets('Trợ lý ở giữa, quay về đúng tab, giữ nội dung nháp', (t) async {
    await openAssistant(t);
    expect(t.widget<NavigationBar>(find.byType(NavigationBar)).selectedIndex, 1);
    await t.tap(find.byTooltip('Quay lại'));
    await t.pumpAndSettle();
    await t.tap(find.text('Thu chi'));
    await t.pumpAndSettle();
    await t.tap(find.text('Trợ lý'));
    await t.pumpAndSettle();
    await t.enterText(find.byKey(const ValueKey('assistant-input')), 'Nháp');
    await t.tap(find.byTooltip('Quay lại'));
    await t.pumpAndSettle();
    expect(t.widget<NavigationBar>(find.byType(NavigationBar)).selectedIndex, 2);
    await t.tap(find.text('Trợ lý'));
    await t.pumpAndSettle();
    expect(find.text('Nháp'), findsOneWidget);
  });

  testWidgets('câu nhắc không mở nhầm giao dịch', (t) async {
    await openAssistant(t);
    await t.enterText(
      find.byKey(const ValueKey('assistant-input')),
      'nhắc tôi ngày 15',
    );
    await t.pumpAndSettle();
    await t.tap(find.byTooltip('Gửi tin nhắn'));
    await t.pumpAndSettle();
    expect(find.text('Thêm giao dịch'), findsNothing);
    final reply = t.state<Home>(find.byType(Steward)).chat.last;
    expect(reply, contains('Chưa kết nối AI'));
    expect(reply, contains('Lời nhắc cá nhân'));
  });

  testWidgets('số tiền đứng đầu mở khoản chi, không trả danh sách nợ', (t) async {
    await openAssistant(t);
    await t.enterText(find.byKey(const ValueKey('assistant-input')), '40k tiền cacao uống');
    await t.pumpAndSettle();
    await t.tap(find.byTooltip('Gửi tin nhắn'));
    await t.pumpAndSettle();
    expect(find.text('Thêm giao dịch'), findsOneWidget);
    expect(find.text('cacao uống'), findsOneWidget);
    expect(find.text('40.000'), findsOneWidget);
    expect(find.text('Chi'), findsWidgets);
  });

  testWidgets('câu chi có số tiền vẫn mở giao dịch', (t) async {
    await openAssistant(t);
    await t.enterText(
      find.byKey(const ValueKey('assistant-input')),
      'Ăn trưa 85k',
    );
    await t.pumpAndSettle();
    await t.tap(find.byTooltip('Gửi tin nhắn'));
    await t.pumpAndSettle();
    expect(find.text('Thêm giao dịch'), findsOneWidget);
  });

  for (final viewport in [
    const Size(320, 640),
    const Size(320, 852),
    const Size(393, 852),
    const Size(1024, 852),
  ]) {
    testWidgets('chat layout and send at ${viewport.width}x${viewport.height}', (t) async {
      t.view.devicePixelRatio = 1;
      t.view.physicalSize = viewport;
      addTearDown(t.view.resetPhysicalSize);
      addTearDown(t.view.resetDevicePixelRatio);
      await t.pumpWidget(const Steward());
      await t.pumpAndSettle();
      await t.ensureVisible(find.text('Khám phá bằng dữ liệu mẫu'));
      await t.pumpAndSettle();
      await t.tap(find.text('Khám phá bằng dữ liệu mẫu'));
      await t.pumpAndSettle();
      await t.tap(find.text('Trợ lý'));
      await t.pumpAndSettle();
      expect(find.text('Hôm nay có 2 khoản cần trả'), findsOneWidget);
      expect(t.takeException(), isNull);
      await t.tap(find.byTooltip('Cài đặt'));
      await t.pumpAndSettle();
      await t.tap(find.text('Đêm trăng'));
      await t.pumpAndSettle();
      expect(t.state<Home>(find.byType(Steward)).dark, isTrue);
      expect(t.takeException(), isNull);
      t.view.viewInsets = const FakeViewPadding(bottom: 310);
      addTearDown(t.view.resetViewInsets);
      await t.pumpAndSettle();
      expect(find.byType(NavigationBar), findsNothing);
      expect(t.takeException(), isNull);
      await t.enterText(
        find.byKey(const ValueKey('assistant-input')),
        'Cuối tháng',
      );
      await t.pumpAndSettle();
      await t.tap(find.byTooltip('Gửi tin nhắn'));
      await t.pumpAndSettle();
      expect(t.state<Home>(find.byType(Steward)).chat.length, 2);
      expect(
        find.byWidgetPredicate(
          (w) =>
              w is SelectableText &&
              (w.data ?? '').contains('Dự kiến cuối tháng'),
        ),
        findsOneWidget,
      );
      expect(t.takeException(), isNull);
      t.view.resetViewInsets();
      await t.pumpAndSettle();
      await t.tap(find.byTooltip('Cuộc trò chuyện mới'));
      await t.pumpAndSettle();
      expect(find.text('Hôm nay có 2 khoản cần trả'), findsOneWidget);
      expect(t.takeException(), isNull);
    });
  }
  testWidgets('giới hạn 5000 ký tự không tính ngày hoặc tệp', (t) async {
    SharedPreferences.setMockInitialValues({});
    final sent = <J>[];
    final book = Book(web: false, apiUrl: 'https://api.example.test', deviceSession: NoDevice(),
      client: MockClient((r) async {
        if (r.method == 'POST' && r.url.path.endsWith('/ai/chats')) return http.Response('{}', 200);
        sent.add(jsonDecode(utf8.decode(r.bodyBytes)));
        return http.Response('{"proposal":{"title":"","message":"OK","dueAt":"","timeZone":""}}',200);
      }));
    await t.pumpWidget(AIChatApp(book));
    await t.pumpAndSettle();
    final h = t.state<AIChatHome>(find.byType(AIChatApp));
    h.update(() { h.active = true; h.tab = 2; book.token = 'session'; book.userId = 'owner'; });
    await t.pumpAndSettle();
    final text = List.filled(5000, 'ắ').join();
    h.update(() => h.startEntry(DateTime(2026, 12, 15)));
    h.message.text = text;
    h.ask(text);
    await t.pumpAndSettle();
    expect(sent.single['messageContext'], {'kind':'date','date':'2026-12-15'});
    expect(sent.single['messages'].last['content'], 'Ghi giao dịch ngày 2026-12-15: $text');
    h.message.text = 'Nói tiếp';
    h.ask(h.message.text);
    await t.pumpAndSettle();
    final prior = sent.last['messages'].first['content'] as String;
    expect(prior, startsWith('Ghi giao dịch ngày 2026-12-15: '));
    expect(prior, endsWith('[nội dung đã rút gọn; không suy đoán phần thiếu]'));
    expect(prior.runes.length, 5000);
    h.selectFiles([(name:'file.txt',text:'nội dung',image:null)]);
    h.message.text = text;
    h.ask(text);
    await t.pumpAndSettle();
    expect(sent.last['messageContext'], {'kind':'document'});
    expect(sent.last['messages'].last['content'], '[Tài liệu] $text');
    h.message.text = '${text}ắ';
    h.ask(h.message.text);
    await t.pumpAndSettle();
    expect(sent,hasLength(3));
  });

  testWidgets('không gửi tin, tệp trước khi đồng ý; thu hồi và đổi tài khoản hỏi lại', (t) async {
    SharedPreferences.setMockInitialValues({});
    final sent = <J>[];
    final book = Book(web: false, apiUrl: 'https://api.example.test', deviceSession: NoDevice(),
      client: MockClient((r) async {
        if (r.url.path.endsWith('/provider') && r.method == 'GET' && r.body.isEmpty) {
          return http.Response('{"provider":"Example AI"}',200);
        }
        sent.add(jsonDecode(utf8.decode(r.bodyBytes)));
        return http.Response('{"proposal":{"title":"","message":"OK","dueAt":"","timeZone":""}}',200);
      }));
    await t.pumpWidget(AIChatApp(book));
    await t.pumpAndSettle();
    final h = t.state<AIChatHome>(find.byType(AIChatApp));
    h.update(() {
      h.useSharingDialog = true;
      h.active = true;
      h.tab = 2;
      book.token = 'session';
      book.userId = 'owner';
    });
    await t.pumpAndSettle();
    h.selectFiles([(name:'file.txt',text:'private-data',image:null)]);
    h.message.text = 'Phân tích';
    Future<void> send() async {
      h.ask(h.message.text);
      await t.pumpAndSettle();
    }
    await send();
    expect(find.byType(AlertDialog), findsNothing);
    expect(find.textContaining('Example AI'), findsOneWidget);
    expect(sent,isEmpty);
    await t.tap(find.text('Để sau'));
    await t.pumpAndSettle();
    expect(sent,isEmpty);
    expect(h.message.text,'Phân tích');
    expect(h.chatFiles,hasLength(1));
    await send();
    await t.tap(find.text('Đồng ý và gửi'));
    await t.pumpAndSettle();
    expect(sent.single['document'],'private-data');
    expect(sent.single['provider'],'Example AI');
    h.update(() {
      h.clearEntry();
      h.receipts = {'cursor':1.0, 'pending': [
        {'asset':'private-image','id':'photo-1','amount':35000,'date':'2026-12-16'}
      ]};
    });
    await t.pumpAndSettle();
    await t.tap(find.text('Cho Cú đọc ảnh'));
    await t.pumpAndSettle();
    expect(find.text('Tự gửi ảnh giao dịch?'), findsOneWidget);
    await t.tap(find.descendant(of: find.byType(AlertDialog), matching: find.text('Để sau')));
    await t.pumpAndSettle();
    expect(h.visionEnabled, isFalse);
    expect(h.pendingPhotos, hasLength(1));
    expect(sent, hasLength(1));
    h.update(() => h.receipts = {});
    await t.pumpAndSettle();
    h.message.text = 'Câu khác';
    await send();
    expect(sent,hasLength(2));
    final revoked = h.aiSharing(settings:true);
    await t.pumpAndSettle();
    await t.tap(find.text('Ngừng chia sẻ'));
    await t.pumpAndSettle();
    await revoked;
    h.message.text = 'Hỏi lại';
    await send();
    expect(sent,hasLength(2));
    book.userId = 'other';
    await t.tap(find.text('Đồng ý và gửi'));
    await t.pumpAndSettle();
    expect(sent,hasLength(2));
    await send();
    expect(find.text('Đồng ý và gửi'),findsOneWidget);
    await t.tap(find.text('Để sau'));
    await t.pumpAndSettle();
  });
}
