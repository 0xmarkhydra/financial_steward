part of 'main.dart';

final _foreignNotice = RegExp(r'(?<![a-z])(?:usd|eur|gbp|jpy|cny|krw|aud|cad|sgd|thb|hkd|twd|chf|myr|inr|php|idr|nzd|aed|sar|mxn|brl|rub|sek|nok|dkk|kwd|bhd|qar|pln|zar|try|huf|czk|vuv|lak|khr|mmk|bdt|btc|eth|usdt|usdc|sol|bnb|xrp|doge)(?![a-z])|[$€£¥₩₹₿]');

typedef BankNotice = ({String day, String kind, int amount, String ref});

// ponytail: one labelled VND movement per message. Use statement import for batches.
BankNotice? bankNotice(String raw, DateTime today) {
  if (raw.length > 12000) return null;
  final text = _unaccented(raw).replaceAll('\u00a0', ' ');
  if (_foreignNotice.hasMatch(text) || RegExp(
    r'otp|xac thuc|mat khau|khong thanh cong|chua thanh cong|that bai|dang xu ly|dang cho|bi huy|da huy|tu choi|pending|failed|cancel|unsuccessful|declined|reversed|noi bo|giua cac tai khoan|tra no|tra gop|thanh toan the|tin dung|hoan tien|rut tien|giai ngan',
  ).hasMatch(text)) {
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

  void bankEmailSheet() {
    if (!canSendBankEmail) {
      ScaffoldMessenger.of(page).showSnackBar(
        const SnackBar(
          content: Text('Hoàn tất tin đang soạn trước khi dán email.'),
        ),
      );
      return;
    }
    final epoch = aiEpoch, generation = b.sessionGeneration;
    BankNotice? notice;
    var revision = 0;
    var entered = false, purpose = '';
    sheet('Dán email ngân hàng', [
      txt(
        'Dán một thông báo thu hoặc chi VND. Cú đọc ngay trên máy, không gửi email gốc.',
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
