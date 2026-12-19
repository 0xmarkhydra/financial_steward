part of 'main.dart';

final _foreignNotice = RegExp(
  r'(?<![a-z])(?:usd|eur|gbp|jpy|cny|krw|aud|cad|sgd|thb|hkd|twd|chf|myr|inr|php|idr|nzd|aed|sar|mxn|brl|rub|sek|nok|dkk|kwd|bhd|qar|pln|zar|try|huf|czk|vuv|lak|khr|mmk|bdt|btc|eth|usdt|usdc|sol|bnb|xrp|doge)(?![a-z])|[$€£¥₩₹₿]',
);

final _unsettled = RegExp(
  r'\b(?:(?:khong|chua) (?:thanh cong|hoan tat|hoan thanh|duoc xu ly|thanh toan)|that bai|dang xu ly|dang cho|cho (?:duyet|xac nhan|xu ly|thanh toan)|da huy|bi huy|tu choi|tam giu|du kien|pending|processing|failed|unsuccessful|cancel(?:led|ed)?|not (?:successful|completed|paid)|incomplete|declined|rejected|reversed)\b',
);
final _statusLine = RegExp(
  r'^(?:trang thai(?: giao dich| gd)?|tinh trang(?: giao dich)?|(?:transaction |payment )?status)\b\s*:?\s*(.*)$',
  multiLine: true,
);
final _settled = RegExp(
  r'^(?:(?:giao dich )?thanh cong|(?:da )?(?:hoan tat|hoan thanh)|da thanh toan|da hach toan|success(?:ful)?|completed|posted|paid|settled)[.!]?$',
);

// Both inputs are accent-folded. OCR may put the status on the next line.
bool _unconfirmedNotice(String text) {
  if (_unsettled.hasMatch(text.replaceAll(RegExp(r'\s+'), ' '))) return true;
  for (final match in _statusLine.allMatches(text.replaceAll(RegExp(r'^[ \t]+', multiLine: true), ''))) {
    if (!_settled.hasMatch(match[1]!.trim())) return true;
  }
  return false;
}

final _unsafeNotice = RegExp(
  r'otp|xac thuc|mat khau|noi bo|giua cac tai khoan|tra no|tra gop|thanh toan the|tin dung|hoan tien|rut tien|giai ngan',
);

typedef BankNotice = ({String day, String kind, int amount, String ref});

// ponytail: one labelled VND movement per message. Use statement import for batches.
BankNotice? bankNotice(String raw, DateTime today) {
  if (raw.length > 12000) return null;
  final text = _unaccented(raw).replaceAll('\u00a0', ' ');
  if (_foreignNotice.hasMatch(text) || _unsafeNotice.hasMatch(text) || _unconfirmedNotice(text)) {
    return null;
  }
  String? date, kind;
  int? amount;
  var ref = '';
  for (final line in const LineSplitter().convert(text)) {
    final pair = line.trim().split(RegExp(r'\s*:\s*'));
    final key = pair.first.replaceAll(RegExp(r'\s+'), ' ');
    final value = pair.skip(1).join(':');
    if (const {
      'ngay',
      'ngay gd',
      'ngay giao dich',
      'thoi gian',
      'thoi gian giao dich',
      'transaction date',
    }.contains(key)) {
      final m = RegExp(
        r'^(\d{1,2})[/-](\d{1,2})[/-](\d{4})(?:[ Tt](?:[01]?\d|2[0-3]):[0-5]\d(?::[0-5]\d)?)?$',
      ).firstMatch(value);
      if (date != null || m == null) return null;
      final d = int.parse(m[1]!),
          month = int.parse(m[2]!),
          year = int.parse(m[3]!);
      final day = DateTime.utc(year, month, d);
      if (year < 1900 ||
          day.day != d ||
          day.month != month ||
          iso(day).compareTo(iso(today)) > 0) {
        return null;
      }
      date = iso(day);
    } else if (const {
      'ma gd',
      'ma giao dich',
      'ma tham chieu',
      'so tham chieu',
      'transaction id',
      'reference',
    }.contains(key)) {
      if (ref.isNotEmpty ||
          !RegExp(r'^[a-z0-9][a-z0-9./_-]{5,99}$').hasMatch(value)) {
        return null;
      }
      ref = value.toUpperCase();
    } else if (RegExp(
      r'^(?:(?:so tien )?(?:ghi no|ghi co)|tien ra|tien vao|so tien(?: giao dich)?|phat sinh|amount|debit|credit)$',
    ).hasMatch(key)) {
      final m = RegExp(
        r'^([+-]?) *(\d+|\d{1,3}(?:\.\d{3})+|\d{1,3}(?:,\d{3})+|\d{1,3}(?: \d{3})+) *(?:vnd|d|₫|dong)$',
      ).firstMatch(value);
      if (amount != null || m == null) return null;
      final out =
          key.endsWith('ghi no') ||
          key == 'tien ra' ||
          key == 'debit' ||
          m[1] == '-';
      final incoming =
          key.endsWith('ghi co') ||
          key == 'tien vao' ||
          key == 'credit' ||
          m[1] == '+';
      if (out == incoming) return null;
      kind = out ? 'Chi' : 'Thu';
      amount = int.tryParse(m[2]!.replaceAll(RegExp(r'\D'), ''));
      if (amount == null || amount <= 0 || amount > 9000000000000000) {
        return null;
      }
    } else if (!key.startsWith('so du') &&
        !key.startsWith('balance') &&
        RegExp(r'\d\s*(?:vnd|₫|dong\b|d\b)').hasMatch(line)) {
      return null;
    }
  }
  if (date == null || amount == null || kind == null) return null;
  return (day: date, kind: kind, amount: amount, ref: ref);
}

// ponytail: one UTF-8 plain body. HTML-only mail uses the visible text pasted by the user.
Future<BankNotice?> readBankEmail(Uint8List bytes, DateTime today) async {
  if (bytes.length > 1 << 20) return null;
  try {
    final raw = latin1.decode(bytes).replaceAll(RegExp(r'\r?\n'), '\r\n');
    final split = raw.indexOf('\r\n\r\n');
    if (split < 1 || split > 65536) return null;
    final headers = <String, String>{};
    for (final line in raw
        .substring(0, split)
        .replaceAll(RegExp(r'\r\n[ \t]+'), ' ')
        .split('\r\n')) {
      final colon = line.indexOf(':');
      if (colon < 1) return null;
      final key = line.substring(0, colon).toLowerCase();
      if (!key.startsWith('content-') && key != 'subject') continue;
      if (headers.containsKey(key)) return null;
      headers[key] = line.substring(colon + 1).trim();
    }
    String decodeText(List<int> data, String encoding) {
      if (encoding == 'base64') {
        data = base64.decode(ascii.decode(data).replaceAll(RegExp(r'\s+'), ''));
      } else if (encoding == 'quoted-printable') {
        final text = latin1.decode(data).replaceAll('=\r\n', '');
        if (RegExp(r'=(?![0-9a-fA-F]{2})').hasMatch(text)) {
          throw const FormatException();
        }
        data = latin1.encode(
          text.replaceAllMapped(
            RegExp(r'=([0-9a-fA-F]{2})'),
            (m) => String.fromCharCode(int.parse(m[1]!, radix: 16)),
          ),
        );
      } else if (encoding != '7bit' && encoding != '8bit') {
        throw const FormatException();
      }
      return utf8.decode(data);
    }

    final bodies = <String>[];
    var parts = 0;
    Future<void> visit(Map<String, String> h, List<int> data, int depth) async {
      if (depth > 3 || ++parts > 32) throw const FormatException();
      final type = MediaType.parse(h['content-type'] ?? 'text/plain');
      final disposition = h['content-disposition']?.toLowerCase() ?? 'inline';
      if (disposition.split(';').first.trim() != 'inline' ||
          disposition.contains('filename') ||
          type.parameters.containsKey('name')) {
        return;
      }
      final encoding =
          h['content-transfer-encoding']?.toLowerCase().trim() ?? '8bit';
      if (type.type == 'multipart') {
        final boundary = type.parameters['boundary'];
        if (!const {'mixed', 'alternative', 'related'}.contains(type.subtype) ||
            boundary == null ||
            boundary.isEmpty ||
            boundary.length > 70 ||
            !const {'7bit', '8bit', 'binary'}.contains(encoding)) {
          throw const FormatException();
        }
        // The enclosing MIME part consumes the closing boundary's CRLF.
        final stream = Stream<List<int>>.fromIterable([
          data,
          const [13, 10],
        ]).transform(MimeMultipartTransformer(boundary));
        await for (final part in stream) {
          final buffer = BytesBuilder(copy: false);
          await part.forEach(buffer.add);
          await visit(part.headers, buffer.takeBytes(), depth + 1);
        }
        return;
      }
      if (type.mimeType != 'text/plain') return;
      final charset = type.parameters['charset']?.toLowerCase() ?? 'utf-8';
      if (!const {'utf-8', 'utf8', 'us-ascii'}.contains(charset)) {
        throw const FormatException();
      }
      bodies.add(decodeText(data, encoding));
    }

    await visit(headers, latin1.encode(raw.substring(split + 4)), 0);
    if (bodies.length != 1) return null;
    final subject = utf8
        .decode(latin1.encode(headers['subject'] ?? ''))
        .replaceAll(RegExp(r'(?<=\?=)\s+(?==\?)'), '')
        .replaceAllMapped(
          RegExp(
            r'=\?(?:utf-8|us-ascii)\?([bq])\?([^?]+)\?=',
            caseSensitive: false,
          ),
          (m) {
            final base = m[1]!.toLowerCase() == 'b';
            return decodeText(
              ascii.encode(base ? m[2]! : m[2]!.replaceAll('_', ' ')),
              base ? 'base64' : 'quoted-printable',
            );
          },
        );
    final title = _unaccented(subject);
    if (title.contains('=?') || _unsafeNotice.hasMatch(title) || _unconfirmedNotice(title)) {
      return null;
    }
    return bankNotice(bodies.single, today);
  } on Exception {
    return null;
  }
}

extension BankEmail on Home {
  bool get canSendBankEmail =>
      active &&
      tab == 2 &&
      !b.demo &&
      !busy &&
      !aiBusy &&
      !loadingFile &&
      !dictating &&
      !deviceLocked &&
      !obscured &&
      chatFiles.isEmpty &&
      message.text.isEmpty &&
      entryPhoto == null &&
      entryScope == null &&
      entryDay == null &&
      pendingExpenses == null;

  void bankEmailSheet({BankNotice? initial}) {
    if (!canSendBankEmail) {
      ScaffoldMessenger.of(page).showSnackBar(
        const SnackBar(
          content: Text(
            'Đăng nhập và hoàn tất tin đang soạn trước khi nhập email.',
          ),
        ),
      );
      return;
    }
    final epoch = aiEpoch, generation = b.sessionGeneration;
    BankNotice? notice = initial;
    var revision = 0;
    var entered = false, purpose = '';
    sheet(initial == null ? 'Dán email ngân hàng' : 'Giao dịch từ email', [
      txt(
        initial != null
            ? 'Kiểm tra giao dịch đọc trên máy. Cú không gửi thư gốc hay tệp đính kèm.'
            : 'Dán một thông báo thu hoặc chi VND. Cú đọc ngay trên máy, không gửi email gốc.',
        14,
        muted,
      ),
      gap(),
      StatefulBuilder(
        builder: (context, refresh) {
          final row = notice;
          final valid = RegExp(
            r'^[\p{L}\p{M}][\p{L}\p{M} 0-9,./&()-]{1,79}$',
            unicode: true,
          ).hasMatch(purpose);
          return Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              if (initial == null)
                TextFormField(
                  minLines: 2,
                  maxLines: 4,
                  maxLength: 12000,
                  autocorrect: false,
                  enableSuggestions: false,
                  decoration: const InputDecoration(
                    labelText: 'Thông báo giao dịch',
                    hintText: 'Ngày GD: 03/09/2025\nSố tiền: -86.400 VND',
                  ),
                  onChanged:
                      (s) => refresh(() {
                        revision++;
                        entered = s.trim().isNotEmpty;
                        notice = bankNotice(s, b.today);
                        purpose = '';
                      }),
                ),
              if (row == null && entered)
                txt(
                  'Cần ngày, số tiền VND có dấu +/− hoặc dòng ghi nợ/ghi có. Không dùng OTP, thông báo chờ xử lý, chuyển nội bộ hoặc trả nợ.',
                  13,
                  muted,
                ),
              if (row != null) ...[
                txt(
                  '${row.kind} · ${cash(row.amount)} · ${localDate(row.day)}',
                  16,
                  ink,
                  FontWeight.w700,
                ),
                if (row.ref.isNotEmpty)
                  txt('Mã đối chiếu: ${row.ref}', 13, muted),
                gap(),
                TextFormField(
                  key: ValueKey(revision),
                  maxLength: 80,
                  decoration: InputDecoration(
                    labelText:
                        row.kind == 'Chi'
                            ? 'Bạn chi cho việc gì?'
                            : 'Bạn nhận tiền từ đâu?',
                    errorText:
                        purpose.isNotEmpty && !valid
                            ? 'Nhập mục đích ngắn, bắt đầu bằng chữ.'
                            : null,
                  ),
                  onChanged: (s) => refresh(() => purpose = s.trim()),
                ),
                txt(
                  'Khi gửi, Cú dùng ngày, chiều tiền, số tiền và mục đích để phân loại. Máy chủ dùng mã giao dịch nếu có để kiểm tra trùng, không gửi mã cho AI.',
                  13,
                  muted,
                ),
                gap(),
                if (valid)
                  button('Chỉ ghi giao dịch mới', () {
                    if (!mounted ||
                        !canSendBankEmail ||
                        epoch != aiEpoch ||
                        generation != b.sessionGeneration ||
                        notice != row) {
                      return;
                    }
                    close();
                    ask(
                      'Chỉ ghi dòng mới từ email ngân hàng',
                      bankEmail:
                          'Ngày\tLoại\tSố tiền\tNội dung\tMã giao dịch\tNguồn\n'
                          '${row.day}\t${row.kind}\t${row.amount}\t$purpose\t${row.ref}\tEmail ngân hàng',
                    );
                  }),
              ],
            ],
          );
        },
      ),
    ]);
  }
}
