import 'dart:typed_data';
import 'package:flutter/services.dart';

const _channel = MethodChannel('cloud.financialsteward.app/receipts');
void listenPaste(bool Function(Future<Uint8List?> Function())? handler) {}
void setDocumentLanguage(String code) {}
Future<Uint8List?> clipboardImage() =>
    _channel.invokeMethod<Uint8List>('pasteImage');
Future<String> extractLocal(Uint8List bytes, bool pdf) async =>
    await _channel.invokeMethod<String>(pdf ? 'pdf' : 'ocr', bytes) ?? '';
