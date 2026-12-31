import 'dart:convert';

import 'package:app/book.dart';
import 'package:app/main.dart' show Receipts, scanPrompt;
import 'package:flutter/services.dart';
import 'package:flutter_secure_storage/flutter_secure_storage.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';
import 'package:shared_preferences/shared_preferences.dart';

import 'chat_ui_test.dart' show AIChatApp, AIChatHome, NoDevice;

class _Book extends Book {
  _Book(http.Client client)
      : super(web: false, apiUrl: 'https://api.example.test', deviceSession: NoDevice(), client: client);
  @override
  bool get supportsPhotoScan => true;
}

const _key = 'cu.aiSharing.v1.https://api.example.test.owner';
const _channel = MethodChannel('cloud.financialsteward.app/receipts');
final _png = base64Decode('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII=');
const _reading = {'status':'success', 'amount':35000, 'date':'2026-12-29', 'direction':'out', 'purpose':'Cafe'};

Future<AIChatHome> _open(WidgetTester t, J state, MockClient client,
    Future<dynamic> Function(MethodCall) native) async {
  SharedPreferences.setMockInitialValues({_key: 'Test AI'});
  final book = _Book(client);
  await t.pumpWidget(AIChatApp(book));
  await t.pumpAndSettle();
  final home = t.state<AIChatHome>(find.byType(AIChatApp));
  home.update(() {
    home.active = true;
    book.userId = 'owner';
    book.token = 'test-session';
    home.message.text = 'Bản nháp của tôi';
    home.conversationId = 'thread';
  });
  FlutterSecureStorage.setMockInitialValues({
    home.receiptKey('owner'): jsonEncode({'cursor':1.0, 'visionProvider':'Test AI', ...state}),
  });
  final messenger = t.binding.defaultBinaryMessenger;
  messenger.setMockMethodCallHandler(_channel, native);
  addTearDown(() => messenger.setMockMethodCallHandler(_channel, null));
  return home;
}

void main() {
  testWidgets('Đọc từng trang trước khi quét tiếp, giữ STT khi thiếu ảnh và không gửi lại sau khởi động', (t) async {
    final events = <String>[];
    final opened = <String>[];
    final requests = <J>[];
    var page = 0;
    final h = await _open(t, {
      'pending': [
        {'id':'old', 'asset':'old', 'date':'2026-12-26','amount':42000},
        {'id':'active','asset':'active','date':'2026-12-27','vision':true},
      ],
      'scanIds':['active'], 'scanThread':'thread',
    }, MockClient((req) async {
      final body = jsonDecode(utf8.decode(req.bodyBytes)) as J;
      requests.add(body);
      final n = (body['images'] as List).length;
      events.add('read $n');
      return http.Response(jsonEncode({'readings': [
        for (var i=0; i<n; i++)
          if (requests.length == 1 && i==1) {..._reading,'status':'skip'}
          else {..._reading,'amount':35000+i},
      ]}), 200);
    }), (call) async {
      if (call.method == 'receiptImage') {
        opened.add(call.arguments);
        if (call.arguments == 'p0') return null;
        if (call.arguments == 'p2') return Uint8List.fromList([1,2,3]);
        return _png;
      }
      if (call.method != 'scan') throw StateError(call.method);
      page++;
      events.add('scan $page');
      return {'cursor':1.0+page,'more':page==1,'texts':[
        for (var i=page==1 ? 0 : 12; i<(page==1 ? 12 : 13); i++)
          {'asset':'p$i','created':1800000000.0+i,'text':'Chuyển khoản thành công 15.000 VND SECRET'},
        {'asset':'otp','created':1800000000.0,'text':'Chuyển khoản thành công OTP 123456'},
      ]};
    });
    await t.runAsync(() => h.scanPhotos(retry:true));
    expect(events, ['scan 1','read 6','read 5','scan 2','read 1']);
    expect(opened, isNot(contains('active')));
    expect(opened, isNot(contains('otp')));
    for (final body in requests) {
      expect(body['readReceipts'], true);
      expect(body['owner'], 'owner');
      expect(body['provider'], 'Test AI');
      expect(body['messages'], [{'role':'user','content':scanPrompt}]);
      expect(body.containsKey('conversationId'), false);
      expect(body.toString(), isNot(contains('SECRET')));
    }
    J item(String asset) => h.pendingPhotos.singleWhere((e) => e['asset'] == asset);
    expect(item('old')['amount'], 42000);
    expect(item('old')['reading'], _reading);
    expect(item('p0')['reading'], isNull);
    expect(item('p2')['reading'], isNull);
    expect(item('p3')['reading']['amount'], 35002);
    expect(h.pendingPhotos.any((e) => e['asset']=='p1'), false);
    expect(h.scanGroup.single['id'], 'active');
    h.receipts = {};
    opened.clear();
    await t.runAsync(() => h.scanPhotos(retry:true));
    expect(opened, ['p0','p2']);
    expect(requests, hasLength(3));
    expect(item('p3')['reading']['amount'], 35002);
    expect(h.message.text, 'Bản nháp của tôi');
  });

  testWidgets('Không tự gửi ảnh khi thiếu quyền, đang ẩn, tạm dừng hoặc ở chat khác', (t) async {
    var reads = 0, sent = 0;
    final h = await _open(t, {
      'pending':[{'id':'old','asset':'old','date':'2026-12-26'}],
      'scanThread':'thread',
    }, MockClient((req) async {
      sent++;
      return http.Response('{}', 200);
    }), (call) async {
      if (call.method != 'scan') reads++;
      return {'cursor':2.0,'texts':[]};
    });
    h.hide = true;
    await h.scanPhotos(retry:true);
    h.hide = false;
    h.conversationId = 'other';
    await h.scanPhotos(retry:true);
    h.conversationId = 'thread';
    await h.saveQueue({...h.receipts,'paused':true});
    await h.scanPhotos(retry:true);
    await h.saveQueue({...h.receipts,'paused':false});
    await (await SharedPreferences.getInstance()).setString(_key,'New provider');
    await h.scanPhotos(retry:true);
    expect([reads,sent], [0,0]);
    expect(h.pendingPhotos.single['reading'], isNull);
  });

  testWidgets('Dừng trước khi gửi; thử lại nhóm chưa tới chat chỉ bỏ ảnh không hợp lệ khỏi hàng chờ', (t) async {
    var stop = false, sent = 0;
    final opened = <String>[];
    final h = await _open(t, {
      'pending':[
        for (final id in ['a','b','c']) {'id':id,'asset':id,'date':'2026-12-26','vision':true},
      ],
      'scanIds':['a','b'],
    }, MockClient((req) async {
      sent++;
      return http.Response(jsonEncode({'readings':[
        {..._reading,'status':'skip'},
        _reading,
        {..._reading,'status':'unclear'},
      ]}),200);
    }), (call) async {
      if (call.method=='scan') return {'cursor':2.0,'texts':[]};
      if (call.method!='receiptImage') throw StateError(call.method);
      opened.add(call.arguments);
      stop = true;
      return _png;
    });
    await h.scanPhotos(retry:true, stopped:()=>stop);
    expect(opened,['c']);
    expect(sent,0);
    await t.runAsync(() => h.startScanChat(retry:true));
    expect(sent,1);
    expect(h.scanGroup.map((e)=>e['id']), ['b','c']);
    expect(h.scanGroup.last['reading']['status'],'unclear');
    expect(h.receipts['scanIds'],isNull);
    expect(h.receipts['seen'],contains('a'));
  });

  testWidgets('Ảnh mới không phải chờ câu hỏi cũ, kể cả ở cuộc trò chuyện khác', (t) async {
    final asked = <J>[];
    final h = await _open(t, {
      'pending':[
        {'id':'a','asset':'a','date':'2026-12-26','vision':true,'waited':true,'reading':{..._reading,'status':'unclear'}},
        {'id':'b','asset':'b','date':'2026-12-27','vision':true},
      ],
      'scanIds':['a'], 'scanThread':'yesterday', 'scanMessage':'m', 'scanQuestion':'Ảnh 1 là gì?',
    }, MockClient((req) async {
      if (!req.url.path.endsWith('ai/chat')) return http.Response('{}', 200);
      final body = jsonDecode(utf8.decode(req.bodyBytes)) as J;
      if (body['readReceipts'] == true) return http.Response(jsonEncode({'readings':[_reading]}), 200);
      asked.add(body);
      return http.Response('{}', 500);
    }), (call) async {
      if (call.method=='scan') return {'cursor':2.0,'texts':[]};
      if (call.method!='receiptImage') throw StateError(call.method);
      return _png;
    });
    h.message.clear();
    await t.runAsync(() async {
      await h.scanPhotos(retry:true);
      await Future<void>.delayed(const Duration(milliseconds: 600));
    });
    expect((h.receipts['scanIds'] as List?) ?? h.scanGroup.map((e) => e['id']).toList(), ['b','a']);
    expect(h.scanPaused, false);
    expect(h.pendingPhotos, hasLength(2));
    // The same group is not raised again until another photo arrives.
    if (h.receipts['scanIds'] != null) expect(h.pendingPhotos.every((e) => e['waited'] == true), true);
    expect(asked.length, lessThanOrEqualTo(1));
  });

  testWidgets('Đọc ảnh lỗi thì Cú tự thử lại, không chờ người dùng bấm', (t) async {
    var reads = 0;
    final h = await _open(t, {
      'pending':[{'id':'a','asset':'a','date':'2026-12-26','vision':true}],
    }, MockClient((req) async {
      if (!req.url.path.endsWith('ai/chat')) return http.Response('{}', 200);
      return ++reads == 1 ? http.Response('{"error":"x"}', 502)
          : http.Response(jsonEncode({'readings':[_reading]}), 200);
    }), (call) async {
      if (call.method=='scan') return {'cursor':2.0,'texts':[]};
      return _png;
    });
    await t.runAsync(() async {
      await h.scanPhotos();
      expect(reads, 1);
      expect(h.photoRetry?.isActive, true);
      await Future<void>.delayed(const Duration(milliseconds: 5600));
    });
    expect(reads, 2);
    expect(h.pendingPhotos.single['reading']['status'], 'success');
    h.photoRetry?.cancel();
  });

  testWidgets('Bàn phím sửa dấu lúc gửi: ô nhập vẫn trống, câu trả lời vẫn gắn với ảnh', (t) async {
    J? sent;
    String? left;
    late final AIChatHome h;
    h = await _open(t, {
      'pending':[{'id':'a','asset':'a','date':'2026-12-29','vision':true,'waited':true,'reading':_reading}],
      'scanIds':['a'], 'scanThread':'thread', 'scanMessage':'m', 'scanQuestion':'Ảnh 1 là gì?',
    }, MockClient((req) async {
      if (req.url.path.endsWith('ai/chat')) {
        sent = jsonDecode(utf8.decode(req.bodyBytes)) as J;
        left = h.message.text;
      }
      return http.Response('{}', 500);
    }), (call) async => call.method == 'scan' ? {'cursor':2.0,'texts':[]} : _png);
    h.message.clear();
    await t.runAsync(() async {
      await h.scanPhotos(retry: true);
      h.soundOn = false;
      h.message.text = 'quà sinh nhật';
      h.ask('quà sinh nhat');
      for (var i = 0; i < 80 && sent == null; i++) {
        await Future<void>.delayed(const Duration(milliseconds: 25));
      }
    });
    expect(sent?['scanItems'], hasLength(1));
    expect(left, isEmpty);
    await t.pump(const Duration(seconds: 1));
    h.photoRetry?.cancel();
  });
}
