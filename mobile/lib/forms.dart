part of 'main.dart';

extension Panels on Home {
  Future<DateTime?> pick(DateTime d) => showDatePicker(
    context: page,
    initialDate: d,
    firstDate: DateTime(1900),
    lastDate: DateTime(2200),
  );
  Widget login() => ListView(
    padding: const EdgeInsets.all(20),
    children: [
      ClipRRect(
        borderRadius: BorderRadius.circular(28),
        child: Image.asset(
          'assets/bay${dark ? 1 : 0}.png',
          height: 206,
          fit: BoxFit.cover,
          alignment: Alignment.centerRight,
        ),
      ),
      gap(20),
      title(register ? 'Tạo tài khoản' : 'Quản gia tài chính'),
      txt('An tâm hôm nay, chủ động ngày mai.', 16, muted),
      gap(8),
      txt(
        'Lịch dòng tiền, công nợ và kế hoạch tài chính trong một nơi.',
        14,
        muted,
      ),
      gap(24),
      TextField(
        controller: mail,
        keyboardType: TextInputType.emailAddress,
        decoration: const InputDecoration(
          labelText: 'Email',
          prefixIcon: Icon(Icons.mail_outline),
        ),
      ),
      gap(),
      TextField(
        controller: password,
        obscureText: true,
        decoration: const InputDecoration(
          labelText: 'Mật khẩu',
          prefixIcon: Icon(Icons.lock_outline),
        ),
      ),
      gap(20),
      button(register ? 'Đăng ký' : 'Đăng nhập', () => auth(register)),
      TextButton(
        onPressed:
            () => update(() {
              register = !register;
              error = '';
            }),
        child: Text(
          register ? 'Đã có tài khoản? Đăng nhập' : 'Tạo tài khoản mới',
        ),
      ),
      const Divider(),
      TextButton.icon(
        onPressed: () {
          password.clear();
          update(() {
            b.sample();
            active = true;
            error = '';
            day = b.today;
          });
        },
        icon: const Icon(Icons.sailing_outlined),
        label: const Text('Khám phá bằng dữ liệu mẫu'),
      ),
      Center(child: txt('Dữ liệu mẫu chỉ tồn tại trong phiên này.', 12, muted)),
      if (kIsWeb) ...[
        gap(),
        TextButton.icon(
          onPressed: openLegacy,
          icon: const Icon(Icons.open_in_browser),
          label: const Text('Bản tương thích · nghiệp vụ nâng cao & MCP'),
        ),
      ],
    ],
  );
  void auth(bool create) => run(() async {
    if (!mail.text.contains('@') || password.text.isEmpty) {
      throw 'Kiểm tra email và mật khẩu.';
    }
    await b.signIn(mail.text.trim(), password.text, create);
    password.clear();
    active = true;
    day = b.today;
  });
  void exitAccount() {
    password.clear();
    mail.clear();
    chat.clear();
    b.sample();
    active = false;
    restoreFailed = false;
    register = false;
    week = false;
    day = b.today;
    tab = 0;
    filter = 0;
    query = '';
    hide = false;
  }

  void close() => Navigator.of(page).pop();
  Future<void> sheet(String label, List<Widget> children) =>
      showModalBottomSheet<void>(
        showDragHandle: true,
        useSafeArea: true,
        isScrollControlled: true,
        backgroundColor: card,
        constraints: const BoxConstraints(maxWidth: 640),
        shape: const RoundedRectangleBorder(
          borderRadius: BorderRadius.vertical(top: Radius.circular(28)),
        ),
        context: page,
        builder:
            (c) => SafeArea(
              child: Padding(
                padding: EdgeInsets.only(
                  bottom: MediaQuery.viewInsetsOf(c).bottom,
                ),
                child: SingleChildScrollView(
                  padding: const EdgeInsets.fromLTRB(20, 0, 20, 24),
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    mainAxisSize: MainAxisSize.min,
                    children: [title(label), ...children],
                  ),
                ),
              ),
            ),
      );
  Widget action(String name, IconData icon, VoidCallback fn, [String? sub]) =>
      ListTile(
        contentPadding: EdgeInsets.zero,
        leading: CircleAvatar(
          backgroundColor: green.withAlpha(23),
          child: Icon(icon, color: green, size: 20),
        ),
        title: Text(name),
        subtitle: sub == null ? null : Text(sub),
        trailing: const Icon(Icons.chevron_right),
        onTap: () {
          close();
          fn();
        },
      );
  void settings() => sheet('Quản gia', [
    txt(b.email, 14, muted),
    gap(),
    action(
      dark ? 'Vịnh ngọc' : 'Đêm trăng',
      dark ? Icons.wb_sunny_outlined : Icons.dark_mode_outlined,
      () => update(() => dark = !dark),
      'Chuyển giao diện',
    ),
    action(
      'Số dư đầu kỳ',
      Icons.savings_outlined,
      () => form(
        'Số dư đầu kỳ',
        {'amount': 'Số dư'},
        (v, d, data) {
          data['cashOpening'] = {'date': iso(d), 'amount': v['amount']};
        },
        initial: b.data['cashOpening'],
        start:
            b.data['cashOpening'] == null
                ? b.today
                : DateTime.parse(b.data['cashOpening']['date']),
      ),
    ),
    if (kIsWeb)
      action(
        'Bản tương thích',
        Icons.open_in_browser,
        openLegacy,
        'Nghiệp vụ nâng cao và kết nối MCP',
      ),
    action('Nhắc hạn', Icons.notifications_none, reminders),
    action('Nhật ký', Icons.history, journal),
    if (!b.demo) action('Đồng bộ', Icons.sync, () => run(b.reload)),
    action(
      b.demo ? 'Quay lại đăng nhập' : 'Đăng xuất',
      Icons.logout,
      () => run(() async {
        if (!b.demo) await b.api('auth/logout', method: 'POST');
        exitAccount();
      }),
    ),
    if (!b.demo)
      action(
        'Xóa tài khoản',
        Icons.delete_outline,
        () => form(
          'Xóa vĩnh viễn tài khoản',
          {'password': 'Nhập mật khẩu để xác nhận'},
          (v, d, data) {},
          date: false,
          custom: (v) async {
            await b.api('account', method: 'DELETE', body: v);
            exitAccount();
          },
          submit: 'Xóa tài khoản và dữ liệu',
        ),
      ),
  ]);
  void journal() => run(() async {
    final records =
        b.demo
            ? b.items('transactions')
            : list(await b.api('journal'), 'events');
    if (mounted) {
      sheet('Nhật ký', [
        for (final x in records)
          ListTile(
            title: Text(x['title'] ?? x['category'] ?? ''),
            subtitle: Text(x['createdAt'] ?? x['date'] ?? ''),
            trailing: txt(cash(numOf(x['amount']))),
          ),
      ]);
    }
  });
  void reminders() {
    final a = month.where((x) => !x.done).toList();
    sheet('Nhắc hạn tháng ${day.month}', [
      if (a.isEmpty) txt('Bạn đã hoàn thành các khoản trong lịch.'),
      for (final x in a)
        action(
          x.name,
          Icons.event_outlined,
          () => select(DateTime.parse(x.day)),
          '${x.day}  ·  ${signed(x.value)}',
        ),
      for (final x in b
          .items('rollovers')
          .where((x) => x['status'] == 'planned'))
        action(
          x['dueDate'],
          Icons.credit_card,
          () => module('rollovers'),
          cash(x['amount']),
        ),
    ]);
  }

  void form(
    String title,
    Map<String, String> fields,
    void Function(J, DateTime, J) apply, {
    J? initial,
    DateTime? start,
    bool date = true,
    Map<String, List<String>> options = const {},
    Future<void> Function(J)? custom,
    String submit = 'Lưu',
  }) {
    var chosen = start ?? day;
    final v = <String, dynamic>{
      for (final k in fields.keys) k: initial?[k]?.toString() ?? '',
    };
    for (final e in options.entries) {
      v[e.key] = e.value.first;
    }
    String warning = '';
    sheet(title, [
      StatefulBuilder(
        builder:
            (c, refresh) => Column(
              children: [
                for (final e in options.entries)
                  DropdownButtonFormField<String>(
                    value: v[e.key],
                    items: [
                      for (final o in e.value)
                        DropdownMenuItem(value: o, child: Text(o)),
                    ],
                    onChanged: (s) => refresh(() => v[e.key] = s),
                  ),
                for (final e in fields.entries) ...[
                  gap(),
                  TextFormField(
                    initialValue: v[e.key],
                    obscureText: e.key == 'password',
                    keyboardType:
                        numbers.contains(e.key)
                            ? TextInputType.number
                            : TextInputType.text,
                    decoration: InputDecoration(labelText: e.value),
                    onChanged: (x) => v[e.key] = x,
                  ),
                ],
                if (date)
                  ListTile(
                    contentPadding: EdgeInsets.zero,
                    title: const Text('Ngày'),
                    trailing: Text(iso(chosen)),
                    leading: const Icon(Icons.calendar_today_outlined),
                    onTap: () async {
                      final d = await pick(chosen);
                      if (d != null && c.mounted) refresh(() => chosen = d);
                    },
                  ),
                if (warning.isNotEmpty) txt(warning, 13, red),
                gap(),
                button(submit, () {
                  final clean = J.of(v);
                  for (final k in fields.keys) {
                    final text =
                        k == 'password'
                            ? v[k] as String
                            : v[k].toString().trim();
                    if (numbers.contains(k)) {
                      final n = int.tryParse(text.replaceAll('.', ''));
                      if (n == null ||
                          n < 0 ||
                          n > 999999999999 ||
                          n == 0 &&
                              ![
                                'interest',
                                'fee',
                                'principal',
                                'apr',
                                'minimum',
                              ].contains(k) ||
                          k == 'dueDay' && n > 31 ||
                          k == 'rounds' && n > 1000) {
                        refresh(() => warning = 'Kiểm tra ${fields[k]}.');
                        return;
                      }
                      clean[k] = n;
                    } else {
                      if (text.isEmpty && k != 'note') {
                        refresh(() => warning = 'Nhập ${fields[k]}.');
                        return;
                      }
                      clean[k] = text;
                    }
                  }
                  close();
                  run(() async {
                    if (custom != null) {
                      await custom(clean);
                    } else {
                      await b.edit((data) => apply(clean, chosen, data));
                      if (date) day = chosen;
                    }
                  });
                }),
              ],
            ),
      ),
    ]);
  }

  static const numbers = {
    'amount',
    'limit',
    'minimum',
    'principal',
    'interest',
    'fee',
    'dueDay',
    'apr',
    'rounds',
    'contribution',
    'round',
  };
  void entry({
    String name = '',
    int value = 0,
    bool income = false,
    DateTime? date,
    Event? old,
  }) {
    final planned = old != null && !old.done;
    final k = planned ? 'cashPlans' : 'transactions';
    form(
      old == null ? 'Thêm giao dịch' : 'Sửa giao dịch',
      {'title': 'Tên giao dịch', 'amount': 'Số tiền (₫)', 'note': 'Ghi chú'},
      (v, d, data) {
        final plus = v['type'] == 'Thu';
        final plan = v['state'] == 'Dự kiến';
        final target = old == null ? (plan ? 'cashPlans' : 'transactions') : k;
        final record = <String, dynamic>{
          ...?old?.raw,
          'id': old?.raw['id'] ?? id(),
          'amount': v['amount'],
          'note': v['note'],
          if (target == 'transactions') ...{
            'type': plus ? 'income' : 'expense',
            'category': v['title'],
            'date': iso(d),
          } else ...{
            'direction': plus ? 'in' : 'out',
            'title': v['title'],
            'dueDate': iso(d),
            'status': 'planned',
          },
        };
        final rows = data[target] ??= [];
        if (old != null) rows.removeWhere((x) => x['id'] == old.raw['id']);
        rows.add(record);
      },
      initial: {
        'title': old?.name ?? name,
        'amount': old?.value.abs() ?? (value == 0 ? '' : value),
        'note': old?.raw['note'] ?? '',
      },
      start: old == null ? date : DateTime.parse(old.day),
      options: {
        'type':
            (old?.value ?? (income ? 1 : -1)) > 0
                ? ['Thu', 'Chi']
                : ['Chi', 'Thu'],
        if (old == null)
          'state':
              (date ?? day).isAfter(b.today)
                  ? ['Dự kiến', 'Đã xong']
                  : ['Đã xong', 'Dự kiến'],
      },
    );
  }

  void showEvent(Event e) {
    if (Navigator.canPop(page)) close();
    final editable =
        ['transactions', 'cashPlans'].contains(e.kind) &&
        !b
            .items('cashPlans')
            .any((x) => x['linkedTransactionId'] == e.raw['id']);
    sheet(e.name, [
      txt(signed(e.value), 26, e.value > 0 ? green : red, FontWeight.bold),
      gap(),
      txt('${e.day} · ${e.done ? "Đã ghi nhận" : "Dự kiến"}'),
      if (e.raw['note'] != '') txt(e.raw['note'] ?? ''),
      gap(),
      if (e.kind == 'cashPlans')
        button(e.value > 0 ? 'Xác nhận đã thu' : 'Xác nhận đã trả', () {
          close();
          run(
            () => b.edit((data) {
              final plan = list(
                data,
                'cashPlans',
              ).firstWhere((x) => x['id'] == e.raw['id']);
              if (plan['status'] != 'planned') throw 'Đã xử lý.';
              final key = id();
              plan.addAll({
                'status': 'completed',
                'completedAt': iso(b.today),
                'linkedTransactionId': key,
              });
              data['transactions'].add({
                'id': key,
                'amount': e.value.abs(),
                'category': e.name,
                'note': plan['note'],
                'date': iso(b.today),
                'type': e.value > 0 ? 'income' : 'expense',
              });
            }),
          );
        }),
      if (editable)
        action('Chỉnh sửa', Icons.edit_outlined, () => entry(old: e)),
      if (editable)
        action(
          'Xóa giao dịch',
          Icons.delete_outline,
          () => sheet('Xác nhận xóa', [
            txt(e.name),
            gap(),
            button('Xóa', () {
              close();
              run(
                () => b.edit(
                  (data) =>
                      data[e.kind].removeWhere((x) => x['id'] == e.raw['id']),
                ),
              );
            }),
          ]),
        ),
      if (modulesMap.containsKey(e.kind))
        action('Quản lý', Icons.folder_outlined, () => module(e.kind)),
      action(
        'Xem trên lịch',
        Icons.calendar_month,
        () => select(DateTime.parse(e.day)),
      ),
    ]);
  }

  static const modulesMap = {
    'debts': ('Khoản nợ', Icons.account_balance_outlined),
    'receivables': ('Cho vay', Icons.handshake_outlined),
    'rollovers': ('Đáo hạn', Icons.credit_card),
    'phuongGroups': ('Phường', Icons.groups_outlined),
    'budgets': ('Ngân sách', Icons.savings_outlined),
    'alerts': ('Nhắc hạn', Icons.notifications_none),
  };
  Widget modules() => box(
    GridView.count(
      shrinkWrap: true,
      physics: const NeverScrollableScrollPhysics(),
      crossAxisCount: 3,
      mainAxisExtent: 86,
      mainAxisSpacing: 8,
      crossAxisSpacing: 8,
      children: [
        for (final e in modulesMap.entries)
          tap(
            Container(
              decoration: BoxDecoration(
                color: green.withAlpha(dark ? 20 : 9),
                borderRadius: BorderRadius.circular(16),
                border: Border.all(color: line),
              ),
              padding: const EdgeInsets.symmetric(horizontal: 3, vertical: 6),
              child: Column(
                mainAxisAlignment: MainAxisAlignment.center,
                children: [
                  CircleAvatar(
                    radius: 17,
                    backgroundColor: green.withAlpha(22),
                    child: Icon(e.value.$2, color: green, size: 20),
                  ),
                  gap(5),
                  Flexible(child: fit(e.value.$1, 12)),
                ],
              ),
            ),
            () => module(e.key),
          ),
      ],
    ),
    pad: 7,
  );
  void module(String k) {
    if (k == 'alerts') {
      reminders();
      return;
    }
    final rows = b.items(k);
    sheet(modulesMap[k]!.$1, [
      if (rows.isEmpty)
        Padding(
          padding: const EdgeInsets.symmetric(vertical: 20),
          child: txt(
            'Chưa có dữ liệu. Thêm khoản đầu tiên để theo dõi.',
            14,
            muted,
          ),
        ),
      for (final x in rows) record(k, x),
      gap(),
      button('Thêm mới', () {
        close();
        create(k);
      }),
    ]);
  }

  int left(J x) =>
      numOf(x['amount']) -
      total(list(x, 'receipts').map((p) => numOf(p['amount'])));
  Widget record(String k, J x) {
    final name = x['name'] ?? x['borrower'] ?? x['category'] ?? x['dueDate'];
    if (k == 'budgets') {
      final spent =
          -sum(
            month.where(
              (e) => e.done && e.kind == 'transactions' && e.name == name,
            ),
            -1,
          );
      return Padding(
        padding: const EdgeInsets.symmetric(vertical: 10),
        child: Column(
          children: [
            row(txt(name), fit('${cash(spent)} / ${cash(x["limit"])}', 13)),
            gap(6),
            LinearProgressIndicator(
              value: (spent / x['limit']).clamp(0, 1).toDouble(),
              color: spent > x['limit'] ? red : green,
            ),
          ],
        ),
      );
    }
    final value =
        k == 'receivables'
            ? left(x)
            : x['amount'] ?? x['balance'] ?? x['contribution'];
    return action(
      name,
      modulesMap[k]!.$2,
      () => manage(k, x),
      '${cash(value)} · ${x["lender"] ?? x["organizer"] ?? x["dueDate"] ?? x["date"] ?? ""}',
    );
  }

  void create(String k) {
    void add(J d, J x) {
      (d[k] ??= []).add({'id': id(), 'note': '', ...x});
    }

    switch (k) {
      case 'debts':
        form(
          'Thêm khoản nợ',
          {
            'name': 'Tên khoản nợ',
            'lender': 'Bên cho vay',
            'amount': 'Dư nợ ban đầu',
            'apr': 'Lãi suất năm (%)',
            'minimum': 'Tối thiểu mỗi tháng',
            'dueDay': 'Ngày đến hạn (1–31)',
          },
          (v, t, d) {
            final amount = v.remove('amount');
            final kind = v.remove('kind');
            add(d, {
              ...v,
              'original': amount,
              'balance': amount,
              'kind':
                  {
                    'Ngân hàng': 'bank',
                    'Thẻ': 'card',
                    'Cá nhân': 'personal',
                    'Trả góp': 'installment',
                  }[kind],
              'createdAt': iso(t),
              'origin': 'opening_spent',
            });
          },
          options: {
            'kind': ['Ngân hàng', 'Thẻ', 'Cá nhân', 'Trả góp'],
          },
        );
      case 'receivables':
        form('Cho vay', {
          'borrower': 'Người vay',
          'amount': 'Số tiền',
          'note': 'Ghi chú',
        }, (v, t, d) => add(d, {...v, 'date': iso(t), 'receipts': []}));
      case 'budgets':
        form('Ngân sách tháng', {'category': 'Danh mục', 'limit': 'Hạn mức'}, (
          v,
          t,
          d,
        ) {
          (d[k] ??= []).removeWhere((x) => x['category'] == v['category']);
          d[k].add(v);
        }, date: false);
      case 'phuongGroups':
        form(
          'Dây phường mới',
          {
            'name': 'Tên dây',
            'organizer': 'Chủ phường',
            'contribution': 'Tiền góp mỗi kỳ',
            'rounds': 'Số kỳ',
          },
          (v, t, d) {
            final cycle = v.remove('cycle');
            add(d, {
              ...v,
              'cycle':
                  {
                    'Ngày': 'daily',
                    'Tuần': 'weekly',
                    'Tháng': 'monthly',
                  }[cycle],
              'role': 'member',
              'startDate': iso(t),
              'status': 'active',
            });
          },
          options: {
            'cycle': ['Ngày', 'Tuần', 'Tháng'],
          },
        );
      case 'rollovers':
        sheet('Chọn khoản nợ', [
          for (final x in b.items('debts'))
            action(
              x['name'],
              Icons.credit_card,
              () => form(
                'Lịch đáo hạn',
                {'amount': 'Số tiền', 'fee': 'Phí'},
                (v, t, d) => add(d, {
                  ...v,
                  'debtId': x['id'],
                  'kind': x['kind'] == 'card' ? 'card' : 'loan',
                  'funding': 'own',
                  'status': 'planned',
                  'dueDate': iso(t),
                  'completedAt': '',
                }),
                initial: {'fee': 0},
              ),
            ),
          if (b.items('debts').isEmpty)
            action('Thêm khoản nợ trước', Icons.add, () => create('debts')),
        ]);
    }
  }

  void manage(String k, J x) {
    J item(J d) => list(d, k).firstWhere((y) => y['id'] == x['id']);
    switch (k) {
      case 'debts':
        form(
          'Thanh toán · ${x["name"]}',
          {'principal': 'Gốc', 'interest': 'Lãi', 'fee': 'Phí'},
          (v, t, d) {
            final debt = item(d);
            if (v['principal'] > debt['balance'] ||
                v['principal'] + v['interest'] + v['fee'] == 0) {
              throw 'Kiểm tra gốc, lãi và phí.';
            }
            debt['balance'] -= v['principal'];
            (d['payments'] ??= []).add({
              ...v,
              'date': iso(t),
              'id': id(),
              'debtId': x['id'],
              'note': '',
            });
          },
          initial: {'interest': 0, 'fee': 0},
        );
      case 'receivables':
        form(
          'Thu từ ${x["borrower"]}',
          {'amount': 'Số tiền thu'},
          (v, t, d) {
            if (v['amount'] > left(x)) throw 'Vượt số còn phải thu.';
            item(d)['receipts'].add({...v, 'date': iso(t), 'id': id()});
          },
          initial: {'amount': left(x)},
        );
      case 'phuongGroups':
        form(
          x['name'],
          {'round': 'Kỳ', 'amount': 'Số tiền'},
          (v, t, d) {
            if (v['round'] > x['rounds']) throw 'Kỳ vượt giới hạn.';
            final kind =
                {'Góp': 'contribution', 'Lĩnh': 'payout', 'Phí': 'fee'}[v
                    .remove('kind')];
            (d['phuongEntries'] ??= []).add({
              ...v,
              'date': iso(t),
              'id': id(),
              'groupId': x['id'],
              'kind': kind,
              'note': '',
            });
          },
          options: {
            'kind': ['Góp', 'Lĩnh', 'Phí'],
          },
          initial: {'amount': x['contribution']},
        );
      case 'rollovers':
        sheet('Đáo hạn', [
          txt('${x["dueDate"]} · ${cash(x["amount"])}'),
          gap(),
          txt('Phí ${cash(x["fee"])}'),
          gap(),
          if (x['status'] == 'planned')
            button('Đánh dấu đã xử lý', () {
              close();
              run(
                () => b.edit(
                  (d) => item(d).addAll({
                    'status': 'completed',
                    'completedAt': iso(b.today),
                  }),
                ),
              );
            })
          else
            txt('Đã đóng'),
        ]);
    }
  }
}
