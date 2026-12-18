import 'dart:convert';
import 'dart:typed_data';
import 'package:archive/archive.dart';
import 'package:xml/xml.dart';

String readOffice((String, Uint8List) file) {
  final (ext, bytes) = file;
  if (['txt', 'csv', 'md', 'tsv'].contains(ext)) return utf8.decode(bytes);
  final zip = ZipDecoder().decodeBytes(bytes, throwOnError: true);
  const invalid = FormatException('Tệp Office không hợp lệ hoặc quá lớn.');
  if (zip.length > 2000) throw invalid;
  int remaining = 12 << 20;
  XmlDocument xml(ArchiveFile? f) {
    if (f == null || !f.isFile || f.size < 0 || f.size > remaining)
      throw invalid;
    remaining -= f.size;
    final s = utf8.decode(f.content);
    if (s.contains('<!DOCTYPE')) throw invalid;
    return XmlDocument.parse(s);
  }

  Iterable<XmlElement> nodes(XmlNode n, String tag) =>
      n.descendantElements.where((e) => e.name.local == tag);
  if (ext == 'docx') {
    final doc = xml(zip.findFile('word/document.xml'));
    return nodes(
      doc,
      'p',
    ).map((p) => nodes(p, 't').map((t) => t.innerText).join()).join('\n');
  }
  final shared = zip.findFile('xl/sharedStrings.xml');
  final strings =
      shared == null
          ? <String>[]
          : nodes(xml(shared), 'si').map((e) => e.innerText).toList();
  final out = StringBuffer();
  for (final f in zip.where(
    (f) => RegExp(r'^xl/worksheets/sheet\d+\.xml$').hasMatch(f.name),
  )) {
    final sheet = xml(f);
    final start = out.length;
    for (final row in nodes(sheet, 'row')) {
      final cells = <String>[];
      for (final c in row.childElements.where((e) => e.name.local == 'c')) {
        final type = c.getAttribute('t');
        final value = nodes(c, 'v').firstOrNull?.innerText ?? '';
        final text =
            type == 's'
                ? strings[int.parse(value)]
                : type == 'inlineStr'
                ? nodes(c, 't').map((n) => n.innerText).join()
                : value;
        if (text.isNotEmpty) cells.add('${c.getAttribute("r") ?? ""}: $text');
      }
      if (cells.isNotEmpty) {
        if (out.length == start)
          out.writeln(f.name.split('/').last.split('.').first);
        out.writeln(cells.join(' | '));
      }
      if (out.length > 500000) throw 'Bảng quá dài. Hãy chia tệp theo tháng.';
    }
  }
  return out.toString();
}
