import 'dart:async';
import 'dart:typed_data';
import 'package:app/chat_photo_cache.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();
  const owner='aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa', thread='bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb', message='cccccccc-cccc-4ccc-8ccc-cccccccccccc';
  const channel=MethodChannel('cloud.financialsteward.app/chat_photos');
  late ChatPhotoCache cache;
  setUp(() { cache=ChatPhotoCache(); });
  tearDown(() { TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger.setMockMethodCallHandler(channel,null); });
  test('account deletion invalidates queued save before native write', () async {
    final calls=<String>[], started=Completer<void>(), release=Completer<void>();
    TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger.setMockMethodCallHandler(channel,(call) async {
      calls.add(call.method);
      if(call.method=='read') { started.complete(); await release.future; return <Uint8List>[]; }
      return null;
    });
    final read=cache.read(owner,thread,message);
    await started.future;
    final save=cache.save(owner,thread,message,[Uint8List.fromList([1])]);
    final clear=cache.deleteOwner(owner);
    release.complete(); await Future.wait([read,save,clear]);
    expect(await save,isFalse);
    expect(calls,['read','prepareDeleteOwner','deleteOwner']);
  });
  test('thread deletion invalidates only that thread', () async {
    final calls=<String>[], started=Completer<void>(), release=Completer<void>();
    TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger.setMockMethodCallHandler(channel,(call) async {
      calls.add(call.method);
      if(call.method=='read') { started.complete(); await release.future; return <Uint8List>[]; }
      return null;
    });
    final read=cache.read(owner,thread,message); await started.future;
    final save=cache.save(owner,thread,message,[Uint8List.fromList([1])]);
    final clear=cache.deleteThread(owner,thread); release.complete();
    await Future.wait([read,save,clear]); expect(calls,['read','deleteThread']);
  });
  test('late acknowledgement cannot recreate a deleted thread', () async {
    final calls=<String>[];
    TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger.setMockMethodCallHandler(channel,(call) async {
      calls.add(call.method); return null;
    });
    await cache.deleteThread(owner,thread);
    expect(await cache.save(owner,thread,message,[Uint8List.fromList([1])]),isFalse);
    expect(calls,['deleteThread']);
  });
  test('prepared thread remains blocked when delete outcome is unknown', () async {
    final calls=<String>[];
    TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger.setMockMethodCallHandler(channel,(call) async {
      calls.add(call.method); return null;
    });
    await cache.prepareDeleteThread(owner,thread);
    // A timeout is not proof that the server rejected deletion.
    await cache.save(owner,thread,message,[Uint8List.fromList([1])]);
    expect(calls,['prepareDeleteThread']);
    await cache.deleteThread(owner,thread);
    expect(calls,['prepareDeleteThread','deleteThread']);
  });
  test('cancel account deletion cannot unblock a newer logout', () async {
    final cancelStarted=Completer<void>(), release=Completer<void>(), calls=<String>[];
    TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger.setMockMethodCallHandler(channel,(call) async {
      calls.add(call.method);
      if(call.method=='cancelDeleteAccount') { cancelStarted.complete(); await release.future; }
      return null;
    });
    await cache.prepareDeleteAccount(owner);
    final cancel=cache.cancelDeleteAccount(owner);
    await cancelStarted.future;
    final logout=cache.deleteOwner(owner);
    release.complete(); await Future.wait([cancel,logout]);
    expect(await cache.save(owner,thread,message,[Uint8List.fromList([1])]),isFalse);
    expect(calls,isNot(contains('save')));
  });
}
