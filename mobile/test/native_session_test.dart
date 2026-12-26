import 'dart:convert';
import 'dart:async';
import 'package:app/book.dart';
import 'package:app/device_session.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:flutter/foundation.dart';
import 'package:flutter/services.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';

class FakeDevice extends DeviceSession {
  String? saved;
  bool unlocked = true;
  @override
  bool get supported => true;
  @override
  Future<bool> available() async => true;
  @override
  Future<bool> authenticate() async => unlocked;
  @override
  Future<String?> read(String url) async => saved;
  @override
  Future<void> write(String url, String token) async => saved = token;
  @override
  Future<void> clear(String url) async => saved = null;
}

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();
  const defaultPhotoChannel=MethodChannel('cloud.financialsteward.app/chat_photos');
  setUp(() => TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger.setMockMethodCallHandler(defaultPhotoChannel,(call) async => call.method=='pendingDeletes' ? <String>[] : null));
  tearDown(() => TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger.setMockMethodCallHandler(defaultPhotoChannel,null));
  test('hai lần đăng nhập đảo phản hồi vẫn dọn ảnh owner cũ', () async {
    const old='aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa', next='bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb';
    const channel=MethodChannel('cloud.financialsteward.app/chat_photos');
    final first=Completer<http.Response>(), second=Completer<http.Response>(), started=Completer<void>();
    final calls=<MethodCall>[];
    var count=0;
    debugDefaultTargetPlatformOverride=TargetPlatform.android;
    TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger.setMockMethodCallHandler(channel,(call) async {
      calls.add(call);
      if(call.method=='pendingDeletes') return <String>[];
      return null;
    });
    addTearDown(() { debugDefaultTargetPlatformOverride=null; TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger.setMockMethodCallHandler(channel,null); });
    final book=Book(web:false,apiUrl:'https://api.example.test',deviceSession:FakeDevice(),client:MockClient((req) async {
      if(req.url.path.endsWith('/login')) {
        if(++count==1) { started.complete(); return first.future; }
        return second.future;
      }
      return http.Response(jsonEncode({'data':<String,dynamic>{},'revision':1}),200);
    }))..userId=old..token='old-token';
    final login1=book.signIn('first@example.invalid','test',false).then<Object?>((_) => null,onError:(Object e)=>e);
    await started.future;
    final login2=book.signIn('second@example.invalid','test',false);
    second.complete(http.Response(jsonEncode({'token':'new-token','user':{'id':next,'email':'second@example.invalid'}}),200));
    await login2;
    first.complete(http.Response(jsonEncode({'token':'old-result','user':{'id':old,'email':'first@example.invalid'}}),200));
    expect(await login1,isNotNull);
    expect(book.userId,next);
    expect(calls.where((c)=>c.method=='deleteOwner').map((c)=>c.arguments['owner']),[old]);
  });
  for (final fail in ['auth','cleanup']) {
    test('thử lại sau lỗi $fail vẫn dọn ảnh tài khoản cũ', () async {
      const old='aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa', next='bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb';
      const channel=MethodChannel('cloud.financialsteward.app/chat_photos');
      var failOnce=true;
      final calls=<MethodCall>[];
      debugDefaultTargetPlatformOverride=TargetPlatform.android;
      TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger.setMockMethodCallHandler(channel,(call) async {
        calls.add(call);
        if(call.method=='prepareDeleteOwner' && fail=='cleanup' && failOnce) { failOnce=false; throw PlatformException(code:'storage'); }
        if(call.method=='pendingDeletes') return <String>[];
        return null;
      });
      addTearDown(() { debugDefaultTargetPlatformOverride=null; TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger.setMockMethodCallHandler(channel,null); });
      final book=Book(web:false,apiUrl:'https://api.example.test',deviceSession:FakeDevice(),client:MockClient((req) async {
        if(req.url.path.endsWith('/login')) {
          if(fail=='auth' && failOnce) { failOnce=false; return http.Response('{}',401); }
          return http.Response(jsonEncode({'token':'new-token','user':{'id':next,'email':'next@example.invalid'}}),200);
        }
        return http.Response(jsonEncode({'data':<String,dynamic>{},'revision':1}),200);
      }))..userId=old..token='old-token';
      await expectLater(book.signIn('next@example.invalid','test',false),throwsA(anything));
      await book.signIn('next@example.invalid','test',false);
      expect(book.userId,next);
      expect(calls.where((c)=>c.method=='deleteOwner').map((c)=>c.arguments['owner']),[old]);
    });
  }
  test('bản chưa có bộ nhớ ảnh vẫn khôi phục phiên và đăng nhập lại', () async {
    debugDefaultTargetPlatformOverride = TargetPlatform.iOS;
    addTearDown(() => debugDefaultTargetPlatformOverride = null);
    TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger.setMockMethodCallHandler(defaultPhotoChannel, null);
    final book = Book(web:false, apiUrl:'https://api.example.test', deviceSession:FakeDevice()..saved='token',
        client:MockClient((req) async => http.Response(jsonEncode({
          'token':'new-token', 'user':{'id':'owner','email':'test@example.invalid'},
          'data':{'version':1}, 'revision':1,
        }),200)));
    await book.restoreSession();
    expect(book.userId, 'owner');
    expect(book.supportsChatPhotos, isFalse);
    await book.signIn('test@example.invalid','test',false);
    expect(book.token,'new-token');
  });
  test('không bỏ qua lỗi mất kênh ảnh sau khi đã dùng', () async {
    final photos = Book(web:false).chatPhotos;
    await photos.recoverOwner('owner');
    TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger.setMockMethodCallHandler(defaultPhotoChannel, null);
    await expectLater(photos.recoverOwner('owner'), throwsA(isA<MissingPluginException>()));
    expect(photos.supported, isTrue);
  });
  test('lỗi phục hồi ảnh sau khi tải sổ không giữ dữ liệu tài khoản', () async {
    const owner='aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa';
    const channel=MethodChannel('cloud.financialsteward.app/chat_photos');
    debugDefaultTargetPlatformOverride=TargetPlatform.android;
    TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger.setMockMethodCallHandler(channel,(call) async {
      if(call.method=='pendingDeletes') throw PlatformException(code:'storage');
      return null;
    });
    addTearDown(() { debugDefaultTargetPlatformOverride=null; TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger.setMockMethodCallHandler(channel,null); });
    final book=Book(web:false,apiUrl:'https://api.example.test',deviceSession:FakeDevice(),client:MockClient((req) async {
      if(req.url.path.endsWith('/login')) return http.Response(jsonEncode({'token':'token','user':{'id':owner,'email':'test@example.invalid'}}),200);
      return http.Response(jsonEncode({'data':{'private':'private data'},'revision':1}),200);
    }));
    await expectLater(book.signIn('test@example.invalid','test',false),throwsA(isA<PlatformException>()));
    expect(book.token,isEmpty);
    expect(book.userId,isEmpty);
    expect(book.data,isNot(contains('private')));
  });
  test('khôi phục phiên thất bại tại ảnh không giữ sổ trong bộ nhớ', () async {
    const owner='aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa';
    const channel=MethodChannel('cloud.financialsteward.app/chat_photos');
    debugDefaultTargetPlatformOverride=TargetPlatform.android;
    TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger.setMockMethodCallHandler(channel,(call) async {
      if(call.method=='pendingDeletes') throw PlatformException(code:'storage');
      return null;
    });
    addTearDown(() { debugDefaultTargetPlatformOverride=null; TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger.setMockMethodCallHandler(channel,null); });
    final device=FakeDevice()..saved='token';
    final book=Book(web:false,apiUrl:'https://api.example.test',deviceSession:device,client:MockClient((req) async {
      if(req.url.path.endsWith('/me')) return http.Response(jsonEncode({'user':{'id':owner,'email':'test@example.invalid'}}),200);
      return http.Response(jsonEncode({'data':{'private':'private data'},'revision':1}),200);
    }));
    await expectLater(book.restoreSession(),throwsA(isA<PlatformException>()));
    expect(book.token,isEmpty);
    expect(book.userId,isEmpty);
    expect(book.data,isNot(contains('private')));
    expect(device.saved,'token');
  });
  test('lỗi phục hồi ảnh của phiên cũ không xóa dữ liệu phiên mới', () async {
    const owner='aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa';
    const channel=MethodChannel('cloud.financialsteward.app/chat_photos');
    final started=Completer<void>(), release=Completer<void>();
    debugDefaultTargetPlatformOverride=TargetPlatform.android;
    TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger.setMockMethodCallHandler(channel,(call) async {
      if(call.method=='pendingDeletes') { started.complete(); await release.future; throw PlatformException(code:'storage'); }
      return null;
    });
    addTearDown(() { debugDefaultTargetPlatformOverride=null; TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger.setMockMethodCallHandler(channel,null); });
    final book=Book(web:false,apiUrl:'https://api.example.test',deviceSession:FakeDevice()..saved='token',client:MockClient((req) async {
      if(req.url.path.endsWith('/me')) return http.Response(jsonEncode({'user':{'id':owner,'email':'test@example.invalid'}}),200);
      return http.Response(jsonEncode({'data':{'private':'old'},'revision':1}),200);
    }));
    final restoring=book.restoreSession();
    await started.future;
    final clearing=book.sample();
    book.token='new-token'; book.userId='bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb'; book.data['private']='new';
    release.complete(); expect(await restoring,isNull); await clearing;
    expect(book.token,'new-token');
    expect(book.data['private'],'new');
  });
  test('lỗi dọn ảnh vẫn xóa dữ liệu tài khoản khỏi bộ nhớ', () async {
    const owner='aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa';
    const channel=MethodChannel('cloud.financialsteward.app/chat_photos');
    debugDefaultTargetPlatformOverride=TargetPlatform.android;
    TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger.setMockMethodCallHandler(channel,(_) async => throw PlatformException(code:'storage'));
    addTearDown(() { debugDefaultTargetPlatformOverride=null; TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger.setMockMethodCallHandler(channel,null); });
    final book=Book(web:false,deviceSession:FakeDevice())..userId=owner..token='session';
    book.data['private']='riêng tư';
    await expectLater(book.sample(),throwsA(isA<PlatformException>()));
    expect(book.userId,isEmpty);
    expect(book.token,isEmpty);
    expect(book.data, isNot(contains('private')));
  });
  test('đăng nhập thất bại không giữ dữ liệu của tài khoản cũ', () async {
    final book=Book(web:false,deviceSession:FakeDevice(),client:MockClient((_) async => http.Response('{}',401)))
      ..userId='aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa'..token='session';
    book.data['private']='riêng tư';
    await expectLater(book.signIn('next@example.invalid','bad',false),throwsA(anything));
    expect(book.userId,isEmpty);
    expect(book.token,isEmpty);
    expect(book.data,isNot(contains('private')));
  });
  test('đăng nhập cùng owner đợi dọn ảnh của phiên cũ', () async {
    const owner='aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa';
    const channel=MethodChannel('cloud.financialsteward.app/chat_photos');
    final prepared=Completer<void>(), release=Completer<void>(), calls=<String>[];
    debugDefaultTargetPlatformOverride=TargetPlatform.android;
    TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger.setMockMethodCallHandler(channel,(call) async {
      calls.add(call.method);
      if(call.method=='prepareDeleteOwner') { prepared.complete(); await release.future; }
      if(call.method=='pendingDeletes') return <String>[];
      return null;
    });
    addTearDown(() { debugDefaultTargetPlatformOverride=null; TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger.setMockMethodCallHandler(channel,null); });
    final book=Book(web:false,apiUrl:'https://api.example.test',deviceSession:FakeDevice(),client:MockClient((req) async {
      if(req.url.path.endsWith('/login')) return http.Response(jsonEncode({'token':'token','user':{'id':owner,'email':'test@example.invalid'}}),200);
      return http.Response(jsonEncode({'data':{'transactions':[]},'revision':1}),200);
    }))..userId=owner;
    final clearing=book.sample(); await prepared.future;
    var finished=false;
    final login=book.signIn('test@example.invalid','test',false).then((_) { finished=true; });
    await Future<void>.delayed(Duration.zero);
    expect(finished,isFalse);
    release.complete(); await Future.wait([clearing,login]);
    expect(calls.indexOf('deleteOwner'),lessThan(calls.indexOf('pendingDeletes')));
    expect(book.userId,owner);
  });
  test('chuyển tài khoản chờ đánh dấu và xóa ảnh trước khi đổi owner', () async {
    const old='aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa', next='bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb';
    const channel=MethodChannel('cloud.financialsteward.app/chat_photos');
    final prepared=Completer<void>(), release=Completer<void>(), calls=<String>[];
    debugDefaultTargetPlatformOverride=TargetPlatform.android;
    TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger.setMockMethodCallHandler(channel,(call) async {
      calls.add(call.method);
      if (call.method=='prepareDeleteOwner') { prepared.complete(); await release.future; }
      if (call.method=='pendingDeletes') return <String>[];
      return null;
    });
    addTearDown(() { debugDefaultTargetPlatformOverride=null; TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger.setMockMethodCallHandler(channel,null); });
    final book=Book(web:false,apiUrl:'https://api.example.test',deviceSession:FakeDevice(),client:MockClient((req) async {
      if (req.url.path.endsWith('/login')) return http.Response(jsonEncode({'token':'token','user':{'id':next,'email':'next@example.invalid'}}),200);
      return http.Response(jsonEncode({'data':{'transactions':[]},'revision':1}),200);
    }))..userId=old;
    final login=book.signIn('next@example.invalid','test',false);
    await prepared.future;
    expect(book.userId,isEmpty);
    release.complete(); await login;
    expect(book.userId,next);
    expect(calls, containsAllInOrder(['prepareDeleteOwner','deleteOwner']));
  });
  test('chế độ trải nghiệm vô hiệu phiên trước khi dọn ảnh', () async {
    const owner='aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa';
    const channel=MethodChannel('cloud.financialsteward.app/chat_photos');
    final prepared=Completer<void>(), release=Completer<void>();
    debugDefaultTargetPlatformOverride=TargetPlatform.android;
    TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger.setMockMethodCallHandler(channel,(call) async {
      if (call.method=='prepareDeleteOwner') { prepared.complete(); await release.future; }
      return null;
    });
    addTearDown(() { debugDefaultTargetPlatformOverride=null; TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger.setMockMethodCallHandler(channel,null); });
    final book=Book(web:false,deviceSession:FakeDevice())..userId=owner;
    final sample=book.sample(); await prepared.future;
    expect(book.userId,isEmpty);
    release.complete(); await sample;
    expect(book.userId,isEmpty);
  });
  test('giữ ảnh chờ khi xóa chưa rõ, dọn khi server xác nhận không còn chat', () async {
    const owner='aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa', thread='bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb';
    const channel=MethodChannel('cloud.financialsteward.app/chat_photos');
    final calls=<String>[];
    debugDefaultTargetPlatformOverride=TargetPlatform.android;
    TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger.setMockMethodCallHandler(channel,(call) async {
      calls.add(call.method);
      if (call.method=='pendingDeletes') return <String>[thread];
      return null;
    });
    addTearDown(() { debugDefaultTargetPlatformOverride=null; TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger.setMockMethodCallHandler(channel,null); });
    var deleted=false;
    final book=Book(web:false,apiUrl:'https://api.example.test',deviceSession:FakeDevice(),client:MockClient((req) async {
      expect(req.method, 'DELETE');
      if (!deleted) throw http.ClientException('offline');
      return http.Response('{}',404);
    }))
      ..userId=owner ..token='session';
    await book.reconcileChatPhotoDeletes(owner,book.sessionGeneration);
    expect(calls, ['pendingDeletes']);
    deleted=true;
    await book.reconcileChatPhotoDeletes(owner,book.sessionGeneration);
    expect(calls, ['pendingDeletes','pendingDeletes','deleteThread']);
  });
  test('đăng nhập lại cùng tài khoản không xóa ảnh chat', () async {
    const owner = 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa';
    const channel = MethodChannel('cloud.financialsteward.app/chat_photos');
    final calls = <String>[];
    debugDefaultTargetPlatformOverride = TargetPlatform.android;
    TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger.setMockMethodCallHandler(channel, (call) async { calls.add(call.method); return null; });
    addTearDown(() {
      debugDefaultTargetPlatformOverride = null;
      TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger.setMockMethodCallHandler(channel, null);
    });
    final book = Book(web: false, apiUrl: 'https://api.example.test', deviceSession: FakeDevice(), client: MockClient((req) async {
      if (req.url.path.endsWith('/login')) return http.Response(jsonEncode({'token':'token','user':{'id':owner,'email':'test@example.invalid'}}),200);
      return http.Response(jsonEncode({'data': {'transactions': []}, 'revision': 1}), 200);
    }))..userId = owner;
    await book.signIn('test@example.invalid','test',false);
    expect(calls, isNot(contains('deleteOwner')));
  });
  test('khôi phục thành công cũ không mở lại sau khi phiên mới thay thế', () async {
    final device = FakeDevice()..saved = 'old-token';
    final sent = Completer<void>(), reply = Completer<http.Response>();
    final old = Book(web: false, apiUrl: 'https://api.example.test', deviceSession: device,
        client: MockClient((req) async {
          if (req.url.path.endsWith('/me')) {
            return http.Response(jsonEncode({'user': {'id': 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa', 'email': 'old@example.invalid'}}), 200);
          }
          sent.complete();
          return reply.future;
        }));
    final newer = Book(web: false, apiUrl: 'https://api.example.test', deviceSession: device,
        client: MockClient((_) async => http.Response('{}', 200)));
    final restoring = old.restoreSession();
    await sent.future;
    newer.token = 'new-token';
    expect(await newer.enableRememberedSession(), true);
    reply.complete(http.Response(jsonEncode({'data': {'private': 'old'}, 'revision': 1}), 200));
    expect(await restoring, isNull);
    expect(old.token, isEmpty);
    expect(old.data, isNot(contains('private')));
    expect(device.saved, 'new-token');
  });

  test('khôi phục cũ không xóa phiên mới của Book khác', () async {
    final device = FakeDevice()..saved = 'old-token';
    final sent = Completer<void>(), reply = Completer<http.Response>();
    final old = Book(web: false, apiUrl: 'https://api.example.test', deviceSession: device,
        client: MockClient((_) { sent.complete(); return reply.future; }));
    final newer = Book(web: false, apiUrl: 'https://api.example.test', deviceSession: device,
        client: MockClient((_) async => http.Response('{}', 200)));
    final restoring = old.restoreSession();
    await sent.future;
    newer.token = 'new-token';
    expect(await newer.enableRememberedSession(), true);
    reply.complete(http.Response('{}', 401));
    expect(await restoring, isNull);
    expect(device.saved, 'new-token');
  });

  test(
    'native restore requires device authentication and removes expired token',
    () async {
      final device = FakeDevice();
      var expired = false;
      var requests = 0;
      final client = MockClient((req) async {
        requests++;
        if (req.url.path.endsWith('/login')) {
          return http.Response(
            jsonEncode({
              'token': 'test-token',
              'user': {'email': 'test@example.invalid'},
            }),
            200,
          );
        }
        expect(req.headers['Authorization'], 'Bearer test-token');
        if (expired) return http.Response('{}', 401);
        if (req.url.path.endsWith('/me')) {
          return http.Response(
            jsonEncode({
              'user': {'email': 'test@example.invalid'},
            }),
            200,
          );
        }
        return http.Response(
          jsonEncode({
            'data': {'transactions': []},
            'revision': 1,
          }),
          200,
        );
      });
      Book newBook() => Book(
        client: client,
        web: false,
        apiUrl: 'https://api.example.test',
        deviceSession: device,
      );
      final book = newBook();
      await book.signIn('test@example.invalid', 'test-only', false);
      expect(device.saved, isNull);
      expect(await book.enableRememberedSession(), true);
      expect(device.saved, 'test-token');
      device.unlocked = false;
      final n = requests;
      final locked = newBook();
      await expectLater(locked.restoreSession(), throwsA(isA<String>()));
      expect(requests, n);
      expect(locked.token, isEmpty);
      device.unlocked = true;
      final restored = newBook();
      expect(await restored.restoreSession(), true);
      expect(restored.remembered, true);
      expect(restored.email, 'test@example.invalid');
      expired = true;
      expect(await newBook().restoreSession(), false);
      expect(device.saved, isNull);
    },
  );

  test('web never accesses native persistent storage', () async {
    final device = FakeDevice()..saved = 'native-secret';
    final book = Book(
      web: true,
      deviceSession: device,
      apiUrl: 'https://api.example.test',
      client: MockClient((_) async => http.Response('{}', 401)),
    );
    expect(await book.restoreSession(), false);
    expect(await book.enableRememberedSession(), false);
    expect(device.saved, 'native-secret');
  });
}
