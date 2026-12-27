import 'dart:js_interop';
import 'dart:typed_data';

@JS('document.documentElement.lang')
external set _documentLanguage(String code);
void setDocumentLanguage(String code) => _documentLanguage = code;

@JS('cuPaste')
external set _paste(JSFunction? handler);
@JS('cuClipboard')
external JSPromise<_Blob?> _clipboard();
@JS('cuExtract')
external JSPromise<JSString> _extract(JSUint8Array bytes, JSBoolean pdf);

extension type _Blob(JSObject _) implements JSObject {
  external int get size;
  external JSPromise<JSArrayBuffer> arrayBuffer();
}

Future<Uint8List?> _read(_Blob? blob) async {
  if (blob == null) return null;
  if (blob.size > 10485760) throw const FormatException('Ảnh vượt quá 10 MB.');
  return (await blob.arrayBuffer().toDart).toDart.asUint8List();
}

void listenPaste(bool Function(Future<Uint8List?> Function())? handler) {
  _paste =
      handler == null
          ? null
          : ((_Blob blob) => handler(() => _read(blob))).toJS;
}

Future<Uint8List?> clipboardImage() async => _read(await _clipboard().toDart);
Future<String> extractLocal(Uint8List bytes, bool pdf) async =>
    (await _extract(bytes.toJS, pdf.toJS).toDart).toDart;
