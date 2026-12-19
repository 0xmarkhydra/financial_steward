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
  final workbook = zip.findFile('xl/workbook.xml');
  final uses1904 = workbook != null &&
      {'1', 'true'}.contains(nodes(xml(workbook), 'workbookPr').firstOrNull?.getAttribute('date1904'));
  final dateStyles = <int>{};
  final styles = zip.findFile('xl/styles.xml');
  if (styles != null) {
    final doc = xml(styles);
    final formats = {'14', '15', '16', '17', '22'};
    for (final fmt in nodes(doc, 'numFmt')) {
      final code = (fmt.getAttribute('formatCode') ?? '').toLowerCase();
      final id = fmt.getAttribute('numFmtId');
      if (id != null && code.contains('y') && code.contains('d')) formats.add(id);
    }
    final cells = nodes(doc, 'cellXfs').firstOrNull;
    if (cells != null) {
      for (final (i, xf) in nodes(cells, 'xf').indexed) {
        if (formats.contains(xf.getAttribute('numFmtId'))) dateStyles.add(i);
      }
    }
  }
  String cellValue(XmlElement c, String value) {
    final style = int.tryParse(c.getAttribute('s') ?? '0');
    if (!dateStyles.contains(style)) return value;
    final serial = double.tryParse(value);
    if (serial == null || !serial.isFinite || serial < (uses1904 ? 0 : 61) || serial > 2957000) return value;
    final epoch = uses1904 ? DateTime.utc(1904) : DateTime.utc(1899, 12, 30);
    return epoch.add(Duration(days: serial.floor())).toIso8601String().split('T').first;
  }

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
                : type == null || type == 'n'
                ? cellValue(c, value)
                : value;
        if (text.isNotEmpty) {
          final flat = text.replaceAll(RegExp(r'[\r\n]+'), ' ');
          cells.add('${c.getAttribute("r") ?? ""}: $flat');
        }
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

// The server parses each selection independently. Repeat column names and
// the sheet marker, never split a quoted CSV record across selections.
List<String> tableParts(String content, int limit, {required bool excel}) {
  final parts = <String>[];
  String? header;
  var sheet = '';
  var body = StringBuffer();
  var used = 0;
  void flush() {
    if (header == null) return;
    if (parts.length >= 500) throw 'Quá nhiều phần. Hãy chia tệp theo tháng.';
    parts.add('$header$body');
    body = StringBuffer();
    used = header!.runes.length;
  }

  var row = StringBuffer();
  var quoted = false;
  for (final line in const LineSplitter().convert(content)) {
    if (excel && RegExp(r'^sheet[0-9]+$').hasMatch(line)) {
      flush();
      header = null;
      sheet = '$line\n';
      continue;
    }
    if (quoted) row.write('\n');
    row.write(line);
    if (!excel && '"'.allMatches(line).length.isOdd) quoted = !quoted;
    if (quoted) continue;
    final record = row.toString();
    row = StringBuffer();
    if (record.isEmpty) continue;
    if (header == null) {
      header = '$sheet$record';
      used = header.runes.length;
      if (used > limit) throw 'Tiêu đề quá dài. Hãy rút gọn bảng.';
      continue;
    }
    final size = record.runes.length + 1;
    if (used + size > limit && body.isNotEmpty) flush();
    if (used + size > limit) throw 'Một dòng quá dài. Hãy tách bảng thành các cột ngắn hơn.';
    body.write('\n$record');
    used += size;
  }
  if (quoted) throw 'Bảng có ô thiếu dấu ngoặc kép. Kiểm tra tệp rồi thử lại.';
  flush();
  return parts;
}
