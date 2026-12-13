import 'dart:convert';
import 'dart:math';
import 'package:http/http.dart' as http;
import 'session_client.dart'
    if (dart.library.js_interop) 'session_client_web.dart'
    as transport;

typedef J = Map<String, dynamic>;
String iso(DateTime t) => t.toIso8601String().substring(0, 10);
String dm(DateTime t) => '${t.day}/${t.month}';
String id() => DateTime.now().microsecondsSinceEpoch.toString();
String digits(int x) => x.abs().toString().replaceAllMapped(
  RegExp(r'(\d)(?=(\d{3})+$)'),
  (m) => '${m[1]}.',
);
String money(int n) => '${n < 0 ? "−" : ""}${digits(n)} ₫';
String short(int n) {
  var x = n.abs();
  final unit =
      x >= 1000000000
          ? 1000000000
          : x >= 1000000
          ? 1000000
          : x >= 1000
          ? 1000
          : 1;
  final amount = (x / unit)
      .toStringAsFixed(3)
      .replaceAll(RegExp(r'\.?0+$'), '')
      .replaceAll('.', ',');
  return '${n < 0 ? "−" : "+"}$amount${{1000000000: "tỷ", 1000000: "tr", 1000: "k", 1: ""}[unit]}';
}

int total(Iterable<int> values) => values.fold(0, (a, b) => a + b);
int numOf(dynamic x) => (x as num?)?.round() ?? 0;
List<J> list(J d, String k) => (d[k] as List? ?? []).cast<J>();

class Event {
  final String day, name, kind;
  final int value;
  final bool done;
  final J raw;
  Event(this.day, this.name, this.value, this.done, this.kind, this.raw);
}

class SessionApiError implements Exception {
  final int status;
  final String message;
  const SessionApiError(this.status, this.message);
  @override
  String toString() => message;
}

class Book {
  Book({http.Client? client, bool? web, String? apiUrl})
    : _client = client ?? transport.createSessionClient(),
      web = web ?? transport.cookieSession,
      apiUrl = apiUrl ?? url;
  final http.Client _client;
  final bool web;
  final String apiUrl;
  bool _webSignedIn = false;
  bool get canRestore => web && apiUrl.startsWith('https://');
  void dispose() => _client.close();
  J data = {};
  int revision = 0;
  String token = '', email = '';
  static const url = String.fromEnvironment('API_URL');
  bool get demo => token.isEmpty && !_webSignedIn;
  DateTime get today =>
      demo
          ? DateTime(2026, 12, 12)
          : DateTime.parse(
            iso(DateTime.now().toUtc().add(const Duration(hours: 7))),
          );
  List<J> items(String k) => list(data, k);
  void sample() {
    token = '';
    _webSignedIn = false;
    revision = 0;
    email = 'Bản trải nghiệm';
    data = {
      'version': 1,
      'transactions': [],
      'cashPlans': [],
      'cashOpening': {'date': '2026-12-01', 'amount': 10000000},
      'budgets': [
        {'category': 'Ăn uống', 'limit': 3000000},
        {'category': 'Đi chợ', 'limit': 1500000},
      ],
      'preferences': {
        'monthlyIncome': 25000000,
        'reserve': 4000000,
        'strategy': 'avalanche',
        'essentials': 9000000,
      },
      'debts': [],
      'payments': [],
    };
    for (final row in sampleData) {
      final day = row[0] as int,
          v = (row[1] as int) * 1000,
          name = row[2] as String;
      final date = iso(DateTime(2026, 12, day));
      final done = day < 12 || name == 'Ăn trưa';
      data[done ? 'transactions' : 'cashPlans'].add({
        'id': 's${data[done ? "transactions" : "cashPlans"].length}',
        'amount': v.abs(),
        'note': '',
        if (done) ...{
          'category': name,
          'date': date,
          'type': v > 0 ? 'income' : 'expense',
        } else ...{
          'title': name,
          'dueDate': date,
          'direction': v > 0 ? 'in' : 'out',
          'status': 'planned',
        },
      });
    }
  }

  Future<J> api(String path, {String method = 'GET', J? body}) async {
    if (!apiUrl.startsWith('https://')) {
      throw 'Chưa cấu hình API HTTPS. Bạn có thể dùng bản trải nghiệm.';
    }
    final req = http.Request(method, Uri.parse('$apiUrl/api/v1/$path'))
      ..followRedirects = false;
    req.headers['Content-Type'] = 'application/json';
    if (web) {
      req.headers['X-Steward-Web'] = '1';
    } else if (token.isNotEmpty) {
      req.headers['Authorization'] = 'Bearer $token';
    }
    if (body != null) req.bodyBytes = utf8.encode(jsonEncode(body));
    final response = await _client
        .send(req)
        .then(http.Response.fromStream)
        .timeout(const Duration(seconds: 15));
    if (response.statusCode == 409) {
      throw 'Dữ liệu đã thay đổi. Hãy đồng bộ lại trước khi lưu.';
    }
    if (response.statusCode >= 300) {
      throw SessionApiError(
        response.statusCode,
        response.statusCode == 401
            ? 'Phiên đăng nhập hết hạn hoặc thông tin đăng nhập không đúng.'
            : 'Không thể thực hiện yêu cầu (${response.statusCode}). Kiểm tra thông tin và thử lại.',
      );
    }
    return response.bodyBytes.isEmpty
        ? {}
        : jsonDecode(utf8.decode(response.bodyBytes)) as J;
  }

  Future<void> signIn(String mail, String password, bool create) async {
    final response = await api(
      create ? 'auth/register' : 'auth/login',
      method: 'POST',
      body: {'email': mail, 'password': password},
    );
    token = web ? '' : response['token'] as String;
    try {
      await reload();
      email = (response['user'] as J)['email'] as String;
      _webSignedIn = web;
    } catch (_) {
      token = '';
      _webSignedIn = false;
      rethrow;
    }
  }

  // The browser owns the HttpOnly cookie. No session secret is stored in Dart or JS.
  Future<bool> restoreSession() async {
    if (!canRestore) return false;
    try {
      final me = await api('me');
      await reload();
      email = (me['user'] as J)['email'] as String;
      _webSignedIn = true;
      return true;
    } on SessionApiError catch (e) {
      if (e.status == 401) {
        sample();
        return false;
      }
      rethrow;
    }
  }

  Future<void> reload() async {
    final r = await api('state');
    data = r['data'];
    revision = r['revision'];
  }

  Future<void> edit(void Function(J) change) async {
    final copy = jsonDecode(jsonEncode(data)) as J;
    change(copy);
    if (!demo) {
      final r = await api(
        'state',
        method: 'PUT',
        body: {'data': copy, 'revision': revision},
      );
      revision = r['revision'];
    }
    data = copy;
  }

  List<Event> events(DateTime month) {
    final out = <Event>[];
    void add(
      J x,
      String type,
      String name,
      String day,
      int value, [
      bool done = true,
    ]) {
      if (value != 0) out.add(Event(day, name, value, done, type, x));
    }

    for (final x in items('transactions')) {
      add(
        x,
        'transactions',
        x['category'],
        x['date'],
        numOf(x['amount']) * (x['type'] == 'income' ? 1 : -1),
      );
    }
    for (final x in items('cashPlans').where((e) => e['status'] == 'planned')) {
      add(
        x,
        'cashPlans',
        x['title'],
        x['dueDate'],
        numOf(x['amount']) * (x['direction'] == 'in' ? 1 : -1),
        false,
      );
    }
    for (final x in items('payments')) {
      add(
        x,
        'payments',
        'Trả nợ',
        x['date'],
        -numOf(x['principal']) - numOf(x['interest']) - numOf(x['fee']),
      );
    }
    for (final x in items('phuongEntries')) {
      final payout = x['kind'] == 'payout';
      add(
        x,
        'phuongEntries',
        payout ? 'Lĩnh phường' : 'Góp phường',
        x['date'],
        numOf(x['amount']) * (payout ? 1 : -1),
      );
    }
    for (final x in items('receivables')) {
      add(
        x,
        'receivables',
        'Cho ${x["borrower"]} vay',
        x['date'],
        -numOf(x['amount']),
      );
      int remaining = numOf(x['amount']);
      for (final r in list(x, 'receipts')) {
        add(
          r,
          'receipts',
          '${x["borrower"]} trả',
          r['date'],
          numOf(r['amount']),
        );
        remaining -= numOf(r['amount']);
      }
      if (remaining > 0 && (x['dueDate'] ?? '') != '') {
        add(
          x,
          'receivables',
          'Thu từ ${x["borrower"]}',
          x['dueDate'],
          remaining,
          false,
        );
      }
    }
    final prefix = iso(month).substring(0, 7);

    for (final g in items(
      'phuongGroups',
    ).where((g) => g['status'] == 'active')) {
      final anchor = DateTime.parse(g['startDate']);
      final logs = items('phuongEntries').where((e) => e['groupId'] == g['id']);
      final dates = (g['monthlyDays'] as List? ?? []).cast<int>();
      final plans = list(g, 'payoutPlans').toList();
      if (plans.isEmpty && g['payoutRound'] != null) {
        plans.add({
          'round': g['payoutRound'],
          'shareIndex': 1,
          'expectedNet': g['payoutExpected'],
        });
      }
      plans.removeWhere(
        (p) => logs.any(
          (e) =>
              e['kind'] == 'payout' &&
              (e['shareIndex'] ?? 1) == p['shareIndex'],
        ),
      );
      for (int i = 1; i <= numOf(g['rounds']); i++) {
        final offset = i - numOf(g['anchorRound'] ?? 1);
        final step = numOf(
          g['intervalDays'] ??
              (g['cycle'] == 'daily'
                  ? 1
                  : g['cycle'] == 'weekly'
                  ? 7
                  : 0),
        );
        final index = dates.indexOf(anchor.day) + offset;
        final m = anchor.month + offset * numOf(g['intervalMonths'] ?? 1);
        final t =
            dates.isNotEmpty
                ? DateTime(
                  anchor.year,
                  anchor.month + (index / dates.length).floor(),
                  dates[index % dates.length],
                )
                : step != 0
                ? DateTime(
                  anchor.year,
                  anchor.month,
                  anchor.day + offset * step,
                )
                : DateTime(
                  anchor.year,
                  m,
                  min(anchor.day, DateTime(anchor.year, m + 1, 0).day),
                );
        if (!iso(t).startsWith(prefix)) continue;
        int amount = numOf(g['contribution']) * numOf(g['shareCount'] ?? 1);
        bool covered = false;
        for (final e in logs) {
          if (e['kind'] == 'payout' && e['round'] < i) {
            amount += numOf(e['postPayoutIncrement']);
          }
          if (e['round'] == i) {
            if (e['kind'] == 'contribution') amount -= numOf(e['amount']);
            if (e['kind'] == 'payout') {
              amount -= numOf(e['withheldContribution']);
              covered |= e['coversRound'] == true;
            }
          }
        }
        amount = max(0, amount);
        for (final p in plans) {
          if (p['round'] < i) amount += numOf(p['expectedIncrement']);
          if (p['round'] == i) {
            covered |= p['coversRound'] == true;
            amount -= numOf(p['expectedWithheld']);
            add(
              g,
              'phuongGroups',
              'Lĩnh ${g["name"]}',
              iso(t),
              numOf(p['expectedNet']),
              false,
            );
          }
        }
        if (!covered && amount > 0) {
          add(
            g,
            'phuongGroups',
            '${g["name"]} · Kỳ $i',
            iso(t),
            -amount,
            false,
          );
        }
      }
    }

    for (final x in items('debts')) {
      if (x['origin'] == 'new_cash') {
        add(x, 'debts', x['name'], x['createdAt'], numOf(x['cashReceived']));
      }
      if (numOf(x['balance']) <= 0) continue;
      String due(int n) => iso(
        DateTime(
          month.year,
          month.month,
          min(n, DateTime(month.year, month.month + 1, 0).day),
        ),
      );
      final paid = items('payments').where(
        (p) =>
            p['debtId'] == x['id'] &&
            ((p['period'] ?? '') == '' ? p['date'] : p['period'])
                .toString()
                .startsWith(prefix),
      );
      final paidTotal = total(
        paid.map(
          (e) => numOf(e['principal']) + numOf(e['interest']) + numOf(e['fee']),
        ),
      );
      final schedule = list(x, 'installments');
      if (schedule.isNotEmpty) {
        var left = paidTotal;
        for (final r in schedule.where(
          (r) => r['date'].toString().startsWith(prefix),
        )) {
          final amount =
              numOf(r['principal']) + numOf(r['interest']) + numOf(r['fee']);
          add(x, 'debts', x['name'], r['date'], -max(0, amount - left), false);
          left = max(0, left - amount);
        }
        continue;
      }
      final minimum = numOf(x['minimum']);
      final remaining =
          (x['repaymentType'] == 'interest_only'
              ? minimum
              : min(minimum, numOf(x['balance']))) -
          paidTotal;
      final date = due(x['dueDay']);
      if (remaining > 0 && date.compareTo(x['createdAt']) >= 0) {
        add(x, 'debts', x['name'], date, -remaining, false);
      }
      if (remaining <= 0 && x['interestDueDay'] != null) {
        final interest =
            numOf(x['interestExpected']) -
            total(paid.map((p) => numOf(p['interest'])));
        if (interest > 0) {
          add(
            x,
            'debts',
            'Lãi ${x["name"]}',
            due(x['interestDueDay']),
            -interest,
            false,
          );
        }
      }
    }
    out.sort((a, b) => a.day.compareTo(b.day));
    return out;
  }

  int? cash(DateTime date, List<Event> events, {bool forecast = false}) {
    final opening = data['cashOpening'];
    if (opening == null || iso(date).compareTo(opening['date']) < 0) {
      return null;
    }
    return numOf(opening['amount']) +
        total(
          events
              .where(
                (x) =>
                    (forecast || x.done) &&
                    x.day.compareTo(opening['date']) >= 0 &&
                    x.day.compareTo(iso(date)) <= 0,
              )
              .map((x) => x.value),
        );
  }
}

const sampleData = <List<Object>>[
  [1, 12000, 'Lương'],
  [1, -180, 'Ăn uống'],
  [2, -4500, 'Tiền nhà'],
  [3, -90, 'Ăn sáng'],
  [4, 2000, 'Thu nợ'],
  [5, -500, 'Phường'],
  [6, -320, 'Đi chợ'],
  [7, -950, 'Điện nước'],
  [8, -120, 'Ăn uống'],
  [9, 3500, 'Dự án'],
  [10, -500, 'Phường'],
  [11, -180, 'Xăng xe'],
  [12, 3000, 'Tú trả nợ'],
  [12, -2500, 'Đáo thẻ'],
  [12, -500, 'Phường'],
  [12, -85, 'Ăn trưa'],
  [13, -260, 'Internet'],
  [15, 8000, 'Dự án'],
  [15, -500, 'Phường'],
  [16, -1200, 'Lãi vay'],
  [18, -650, 'Bảo hiểm'],
  [19, 1500, 'Thu nợ'],
  [20, -500, 'Phường'],
  [21, -3200, 'Đáo thẻ'],
  [23, -350, 'Điện'],
  [25, 12000, 'Lương'],
  [25, -500, 'Phường'],
  [27, -900, 'Trả góp'],
  [28, -250, 'Nước'],
  [30, -500, 'Phường'],
  [31, -4000, 'Trả nợ'],
];
