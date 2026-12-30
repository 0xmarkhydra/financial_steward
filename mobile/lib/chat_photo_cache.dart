import 'dart:async';
import 'dart:typed_data';
import 'package:flutter/services.dart';

// Serializes lifecycle operations; native storage enforces protection and limits.
class ChatPhotoCache {
  static const _channel = MethodChannel('cloud.financialsteward.app/chat_photos');
  bool? _available;
  bool get supported => _available != false;
  Future<void> _tail = Future.value();
  final _owners = <String,int>{}, _threads = <String,int>{};
  final _blocked = <String>{};
  final _deletedThreads = <String>{};
  void allowOwner(String owner) => _blocked.remove(owner);
  Future<T> _run<T>(Future<T> Function() operation) {
    final result = _tail.then((_) => operation());
    _tail = result.then<void>((_) {}, onError: (Object _, StackTrace __) {});
    return result;
  }
  Future<bool> save(String owner,String thread,String message,List<Uint8List> images, {bool Function()? current}) {
    if (_blocked.contains(owner) || _deletedThreads.contains('$owner/$thread')) return Future.value(false);
    final ownerVersion=_owners[owner]??0, key='$owner/$thread', threadVersion=_threads[key]??0;
    final copy=[for(final image in images) image.asUnmodifiableView()];
    return _run(() async {
      if (_blocked.contains(owner) || _deletedThreads.contains(key) || (_owners[owner]??0)!=ownerVersion || (_threads[key]??0)!=threadVersion || current?.call()==false) return false;
      await _channel.invokeMethod<void>('save',{'owner':owner,'thread':thread,'message':message,'images':copy});
      return true;
    });
  }
  Future<List<Uint8List>> read(String owner,String thread,String message) => _run(() async {
    final result=await _channel.invokeListMethod<Uint8List>('read',{'owner':owner,'thread':thread,'message':message});
    return result ?? [];
  });
  Future<void> deleteOwner(String owner) {
    _blocked.add(owner);
    _owners[owner]=(_owners[owner]??0)+1;
    return _run(() async {
      await _channel.invokeMethod<void>('prepareDeleteOwner',{'owner':owner});
      await _channel.invokeMethod<void>('deleteOwner',{'owner':owner});
    });
  }
  Future<void> barrier() => _run(() async {});
  Future<void> prepareDeleteThread(String owner,String thread) {
    final key='$owner/$thread'; _deletedThreads.add(key); _threads[key]=(_threads[key]??0)+1;
    return _run(() => _channel.invokeMethod<void>('prepareDeleteThread',{'owner':owner,'thread':thread}));
  }
  Future<void> prepareDeleteAccount(String owner) {
    _blocked.add(owner);
    _owners[owner]=(_owners[owner]??0)+1;
    return _run(() => _channel.invokeMethod<void>('prepareDeleteAccount', {'owner':owner}));
  }
  Future<void> cancelDeleteAccount(String owner) async {
    final version = _owners[owner] ?? 0;
    await _run(() => _channel.invokeMethod<void>('cancelDeleteAccount', {'owner':owner}));
    if ((_owners[owner] ?? 0) == version) _blocked.remove(owner);
  }
  Future<void> commitDeleteAccount(String owner) =>
      _run(() => _channel.invokeMethod<void>('commitDeleteAccount', {'owner':owner}));
  Future<void> recoverOwner(String owner) async {
    List<String>? pending;
    try {
      pending = await pendingDeletes(owner);
      _available = true;
    } on MissingPluginException {
      // Older native releases have no photo channel. Never mask a failed cleanup.
      if (_available == true) rethrow;
      _available = false;
      return;
    }
    if (pending?.contains('owner') == true) await deleteOwner(owner);
  }
  Future<List<String>?> pendingDeletes(String owner) =>
      _run(() => _channel.invokeListMethod<String>('pendingDeletes', {'owner':owner}));
  Future<void> deleteThread(String owner,String thread) {
    final key='$owner/$thread'; _deletedThreads.add(key); _threads[key]=(_threads[key]??0)+1;
    return _run(() => _channel.invokeMethod<void>('deleteThread',{'owner':owner,'thread':thread}));
  }
}
