import 'dart:convert';
import 'dart:typed_data';
import 'package:app/main.dart';
import 'package:app/book.dart';
import 'package:app/office.dart';
import 'package:archive/archive.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';
import 'chat_ui_test.dart' show AIChatApp, AIChatHome, NoDevice;

void main() {
  Uint8List office(Map<String, String> parts) {
    final a = Archive();
    parts.forEach((name, s) => a.addFile(ArchiveFile.string(name, s)));
    return Uint8List.fromList(ZipEncoder().encode(a));
  }

  test('Word nối các đoạn định dạng, Excel giữ ô và chỉ đọc giá trị', () {
    final doc = office({
      'word/document.xml':
          '<w:document xmlns:w="urn:test"><w:p><w:r><w:t>Tiền </w:t></w:r><w:r><w:t>nhà</w:t></w:r></w:p></w:document>',
    });
    expect(readOffice(('docx', doc)), 'Tiền nhà');
    final xls = office({
      'xl/sharedStrings.xml': '<sst><si><t>Tiền thuê</t></si></sst>',
      'xl/worksheets/sheet1.xml':
          '<worksheet><row><c r="A1" t="s"><v>0</v></c><c r="C1"><f>SUM(C2:C5)</f><v>5600000</v></c></row></worksheet>',
    });
    expect(
      readOffice(('xlsx', xls)).trim(),
      'sheet1\nA1: Tiền thuê | C1: 5600000',
    );
    expect(() => readOffice(('docx', xls)), throwsFormatException);
    expect(
      transferDraft(
        'Chuyển khoản thành công 125.000 VND',
        DateTime(2026),
        useFallbackDate: false,
      )!['date'],
      isNull,
    );
  });

  testWidgets(
    'Chỉ gửi phần chữ đã duyệt, không gửi tên tệp hoặc OCR riêng tư',
    (t) async {
      final calls = <String>[];
      final b = Book(
        web: false,
        apiUrl: 'https://example.invalid',
        deviceSession: NoDevice(),
        client: MockClient((r) async {
          calls.add(utf8.decode(r.bodyBytes));
          return http.Response(
            '{"proposal":{"message":"OK","title":"","timeZone":"","dueAt":""}}',
            200,
          );
        }),
      );
      await t.pumpWidget(AIChatApp(b));
      await t.pumpAndSettle();
      final h = t.state<AIChatHome>(find.byType(AIChatApp));
      h.update(() {
        h.active = true;
        b.token = 'test';
        b.userId = 'test';
      });
      h.go(2);
      await t.pumpAndSettle();
      final preview = h.reviewFile((
        name: 'private.png',
        text: '125000',
        image: true,
      ), local: 'secret account');
      await t.pumpAndSettle();
      await t.enterText(find.byType(TextFormField), '120000');
      await t.pump();
      await t.tap(find.text('Dùng để phân tích'));
      await t.pumpAndSettle();
      await preview;
      expect(calls, isEmpty);
      await t.tap(find.byTooltip('Gửi tin nhắn'));
      await t.pumpAndSettle();
      expect(jsonDecode(calls.single)['document'], '120000');
      expect(calls.single, isNot(contains('secret')));
      expect(calls.single, isNot(contains('private')));
      expect(h.chatFiles, hasLength(1));
      await t.enterText(
        find.byKey(const ValueKey('assistant-input')),
        'Khoản này là gì?',
      );
      await t.pump();
      await t.tap(find.byTooltip('Gửi tin nhắn'));
      await t.pumpAndSettle();
      final second = jsonDecode(calls.last);
      expect(second['document'], '120000');
      expect(second['messages'], hasLength(3));
      expect(second['messages'][1]['content'], 'OK');
      h.selectFiles([
        ...h.chatFiles,
        (name: 'other.csv', text: '456', image: false),
      ]);
      await t.pumpAndSettle();
      h.ask('So sánh hai tệp');
      await t.pumpAndSettle();
      final third = jsonDecode(calls.last);
      expect(third['document'], 'Tệp 1:\n120000\n\nTệp 2:\n456');
      expect(third['messages'], hasLength(1));
      h.newChat();
      await t.pumpAndSettle();
      expect(h.chatFiles, isEmpty);
      expect(h.fileMessages, isEmpty);
    },
  );
}
