part of 'main.dart';

extension Panels on Home {
  Future<DateTime?> pick(DateTime d) => showDatePicker(
    context: page,
    initialDate: d,
    firstDate: DateTime(1900),
    lastDate: DateTime(2200),
  );
  Widget login() => LayoutBuilder(
    builder: (context, size) {
      final wide = size.maxWidth >= 800;
      final compact = size.maxHeight < 700;
      final keyboard = MediaQuery.viewInsetsOf(context).bottom > 0;
      final still = MediaQuery.disableAnimationsOf(context);
      final artHeight =
          wide
              ? 340.0
              : compact
              ? 155.0
              : (size.maxHeight * .29).clamp(200.0, 280.0);
      final story = Column(
        children: [
          gap(
            wide
                ? 36
                : compact
                ? 12
                : 22,
          ),
          const Text(
            'Cú Quản Gia Thu Chi',
            style: TextStyle(
              color: Color(0xffc3d8ff),
              fontWeight: FontWeight.w500,
              fontSize: 15,
            ),
          ),
          gap(10),
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: 12),
            child: Text.rich(
              const TextSpan(
                text: 'Làm chủ tiền hôm nay.\n',
                children: [
                  TextSpan(
                    text: 'Tự do chọn ngày mai.',
                    style: TextStyle(color: Color(0xffffd374)),
                  ),
                ],
              ),
              textAlign: TextAlign.center,
              style: TextStyle(
                color: Colors.white,
                fontSize:
                    wide
                        ? 38
                        : size.maxWidth < 360
                        ? 24
                        : 30,
                fontWeight: FontWeight.w700,
                letterSpacing: -.9,
                height: 1.15,
              ),
            ),
          ),
          SizedBox(
            height: artHeight,
            child: Stack(
              alignment: Alignment.center,
              children: [
                Positioned.fill(
                  child: TweenAnimationBuilder<double>(
                    duration:
                        still
                            ? Duration.zero
                            : const Duration(milliseconds: 900),
                    tween: Tween(begin: .85, end: 1),
                    curve: Curves.easeOutBack,
                    builder:
                        (_, v, child) =>
                            Transform.scale(scale: v, child: child),
                    child: ShaderMask(
                      blendMode: BlendMode.dstIn,
                      shaderCallback:
                          (r) => const RadialGradient(
                            radius: .68,
                            colors: [
                              Colors.white,
                              Colors.white,
                              Colors.transparent,
                            ],
                            stops: [0, .58, 1],
                          ).createShader(r),
                      child: Image.asset(
                        'assets/owl.webp',
                        fit: BoxFit.cover,
                        excludeFromSemantics: true,
                      ),
                    ),
                  ),
                ),
                Positioned(
                  bottom: 14,
                  left: 12,
                  right: 12,
                  child: TweenAnimationBuilder<double>(
                    duration:
                        still
                            ? Duration.zero
                            : const Duration(milliseconds: 1400),
                    tween: Tween(begin: 0, end: 1),
                    builder:
                        (_, v, child) => Transform.translate(
                          offset: Offset(0, 15 * (1 - v)),
                          child: Opacity(opacity: v, child: child),
                        ),
                    child: FittedBox(
                      fit: BoxFit.scaleDown,
                      child: Container(
                        padding: const EdgeInsets.symmetric(
                          horizontal: 14,
                          vertical: 10,
                        ),
                        decoration: BoxDecoration(
                          color: const Color(0xff152f62),
                          border: Border.all(color: Colors.white24),
                          borderRadius: BorderRadius.circular(25),
                        ),
                        child: Row(
                          mainAxisSize: MainAxisSize.min,
                          children: [
                            const Icon(
                              Icons.local_cafe_rounded,
                              color: Color(0xffffd374),
                              size: 18,
                            ),
                            const SizedBox(width: 8),
                            txt('Cà phê 40k', 14, Colors.white),
                            const SizedBox(width: 10),
                            const Icon(
                              Icons.arrow_forward_rounded,
                              color: Colors.white60,
                              size: 16,
                            ),
                            const SizedBox(width: 10),
                            txt('Ăn uống', 14, const Color(0xff86f5d6)),
                          ],
                        ),
                      ),
                    ),
                  ),
                ),
              ],
            ),
          ),
        ],
      );
      final form = Container(
        padding: EdgeInsets.fromLTRB(
          wide ? 36 : 22,
          compact ? 18 : 26,
          wide ? 36 : 22,
          16,
        ),
        decoration: BoxDecoration(
          color: bg,
          borderRadius: BorderRadius.circular(32),
        ),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            TextField(
              controller: mail,
              autofillHints: const [AutofillHints.email],
              keyboardType: TextInputType.emailAddress,
              textInputAction: TextInputAction.next,
              decoration: const InputDecoration(
                labelText: 'Email',
                prefixIcon: Icon(Icons.mail_outline),
              ),
            ),
            gap(),
            TextField(
              controller: password,
              autofillHints:
                  register
                      ? const [AutofillHints.newPassword]
                      : const [AutofillHints.password],
              obscureText: !showPassword,
              onSubmitted: (_) {
                if (!busy) auth(register);
              },
              decoration: InputDecoration(
                labelText: 'Mật khẩu',
                prefixIcon: const Icon(Icons.lock_outline),
                suffixIcon: IconButton(
                  tooltip: showPassword ? 'Ẩn mật khẩu' : 'Hiện mật khẩu',
                  icon: Icon(
                    showPassword
                        ? Icons.visibility_off_outlined
                        : Icons.visibility_outlined,
                    size: 20,
                  ),
                  onPressed: () => update(() => showPassword = !showPassword),
                ),
              ),
            ),
            gap(20),
            FilledButton(
              style: FilledButton.styleFrom(
                backgroundColor: const Color(0xffffce55),
                foregroundColor: const Color(0xff0c2144),
                minimumSize: const Size(44, 54),
                shape: RoundedRectangleBorder(
                  borderRadius: BorderRadius.circular(16),
                ),
              ),
              onPressed: () => auth(register),
              child: Text(
                register ? 'Đăng ký' : 'Đăng nhập',
                style: const TextStyle(
                  fontSize: 17,
                  fontWeight: FontWeight.w700,
                ),
              ),
            ),
            gap(6),
            TextButton(
              onPressed:
                  () => update(() {
                    showPassword = false;
                    register = !register;
                    error = '';
                  }),
              child: Text(
                register ? 'Đã có tài khoản? Đăng nhập' : 'Tạo tài khoản mới',
              ),
            ),

            TextButton.icon(
              onPressed: () {
                password.clear();
                update(() {
                  b.sample();
                  active = true;
                  tab = 2;
                  error = '';
                  day = b.today;
                });
              },
              icon: const Icon(Icons.auto_awesome_rounded),
              label: const Text('Khám phá bằng dữ liệu mẫu'),
            ),
            Center(
              child: txt('Dữ liệu mẫu chỉ tồn tại trong phiên này.', 12, muted),
            ),
            if (kIsWeb) ...[
              gap(),
              TextButton.icon(
                onPressed: openLegacy,
                icon: const Icon(Icons.open_in_browser),
                label: const Text('Bản web nâng cao · MCP'),
              ),
            ],
          ],
        ),
      );
      return SingleChildScrollView(
        keyboardDismissBehavior: ScrollViewKeyboardDismissBehavior.onDrag,
        child: ConstrainedBox(
          constraints: BoxConstraints(minHeight: size.maxHeight),
          child:
              wide
                  ? Row(
                    children: [
                      Expanded(child: story),
                      const SizedBox(width: 36),
                      SizedBox(width: 410, child: form),
                    ],
                  )
                  : Column(
                    mainAxisAlignment: MainAxisAlignment.center,
                    children: [if (!keyboard) story, form],
                  ),
        ),
      );
    },
  );
  void auth(bool create) => run(() async {
    if (!mail.text.contains('@') || password.text.isEmpty) {
      throw 'Kiểm tra email và mật khẩu.';
    }
    await b.signIn(mail.text.trim(), password.text, create);

    password.clear();
    active = true;
    day = b.today;
    tab = 2;
    checkChatDay();
    unawaited(refreshNotifications());
    unawaited(scanPhotos());
    if (!create) await openChat('latest');
  });
  void exitAccount() {
    receipts = {};
    password.clear();
    showPassword = false;
    mail.clear();
    message.clear();
    clearEntry();
    chat.clear();
    resetAiConversation();
    midnight?.cancel();
    chatDay = null;
    b.sample();
    active = false;
    restoreFailed = false;
    deviceLocked = false;
    authenticating = false;
    unlockOnResume = false;
    obscured = false;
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
                    children: [
                      Row(
                        children: [
                          Expanded(child: title(label)),
                          IconButton(
                            tooltip: 'Đóng',
                            onPressed: () => Navigator.of(c).pop(),
                            icon: const Icon(Icons.close_rounded),
                          ),
                        ],
                      ),
                      gap(8),
                      ...children,
                    ],
                  ),
                ),
              ),
            ),
      );
  Widget action(String name, IconData icon, VoidCallback fn, [String? sub]) =>
      ListTile(
        contentPadding: EdgeInsets.zero,
        leading: Container(
          width: 40,
          height: 40,
          decoration: BoxDecoration(
            color: green.withAlpha(18),
            borderRadius: BorderRadius.circular(13),
          ),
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
  void openingBalance() => form(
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
  );

  void settings() => sheet('Cú Quản Gia Thu Chi', [
    box(
      Row(
        children: [
          assistantAvatar(size: 42),
          const SizedBox(width: 12),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                txt('Tài khoản của bạn', 14, ink, FontWeight.w700),
                gap(4),
                Text(
                  b.email,
                  style: TextStyle(color: muted, fontSize: 12),
                  overflow: TextOverflow.ellipsis,
                ),
              ],
            ),
          ),
        ],
      ),
    ),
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
      openingBalance,
      'Thiết lập số tiền bắt đầu theo dõi',
    ),
    if (kIsWeb)
      action(
        'Bản tương thích',
        Icons.open_in_browser,
        openLegacy,
        'Nghiệp vụ nâng cao và kết nối MCP',
      ),
    if (b.nativeSession && !b.demo)
      action(
        b.remembered ? 'Tắt ghi nhớ đăng nhập' : 'Bật Face ID / vân tay',
        Icons.fingerprint,
        () => run(() async {
          if (b.remembered) {
            await b.clearDeviceSession();
          } else if (!await b.enableRememberedSession()) {
            throw 'Chưa thể xác thực thiết bị. Kiểm tra Face ID, vân tay hoặc mã khóa.';
          }
        }),
        b.remembered
            ? 'Mở khóa khi quay lại ứng dụng'
            : 'Lưu phiên an toàn trên thiết bị',
      ),
    if (b.supportsNotifications && !b.demo)
      action(
        'Ảnh trên iPhone',
        Icons.photo_library_outlined,
        photoSettings,
        'Nhận diện chuyển khoản và dọn ảnh',
      ),
    action('Nhắc hạn', Icons.notifications_none, reminders),
    if (b.supportsNotifications && !b.demo)
      action(
        'Thông báo iPhone',
        Icons.notifications_outlined,
        () => notificationSettings(),
      ),
    action('Nhật ký', Icons.history, journal),
    action(
      'Hỗ trợ và quyền riêng tư',
      Icons.help_outline_rounded,
      () => run(() async {
        final url = Uri.parse('https://quan-gia.codelocal.cloud/help.html');
        if (!await launchUrl(url, mode: LaunchMode.externalApplication)) {
          throw 'Mở $url trên trình duyệt để xem hướng dẫn.';
        }
      }),
    ),
    if (!b.demo) action('Đồng bộ', Icons.sync, () => run(b.reload)),
    action(
      b.demo ? 'Quay lại đăng nhập' : 'Đăng xuất',
      Icons.logout,
      () => run(() async {
        if (!b.demo) await b.api('auth/logout', method: 'POST');
        await clearAndExit();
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
            final owner = b.userId, generation = b.sessionGeneration;
            final lease = b.supportsNotifications ? b.notificationLease : null;
            if (lease != null) {
              try {
                await b.bindNotifications(owner, generation, lease);
              } catch (_) {
                // Account deletion must remain possible if the device bridge fails.
              }
            }
            if (!b.isReminderSession(generation, owner)) {
              throw 'Phiên đã thay đổi. Hãy đăng nhập lại để tiếp tục.';
            }
            final result = await b.api('account', method: 'DELETE', body: v);
            if (result['deleted'] != true) {
              throw 'Không thể xác nhận tài khoản đã được xóa. Hãy kiểm tra lại trước khi tiếp tục.';
            }
            final sameSession = b.isReminderSession(generation, owner);
            Object? reminderFailure;
            try {
              await b.clearDeletedReminder(owner, generation);
              if (b.supportsNotifications)
                await _vault.delete(key: receiptKey(owner));
            } catch (error) {
              reminderFailure = error;
            }
            try {
              if (sameSession &&
                  b.sessionGeneration == generation + 1 &&
                  b.userId.isEmpty) {
                await clearAndExit(
                  notificationOwner: owner,
                  notificationLease: lease,
                );
              } else {
                await b.clearNotifications(owner, lease: lease);
              }
            } catch (error) {
              if (reminderFailure != null) {
                throw 'Không thể xóa bản nháp lời nhắc trên thiết bị. $error';
              }
              rethrow;
            }
            if (reminderFailure != null) throw reminderFailure;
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
      if (!b.demo)
        action(
          'Lời nhắc cá nhân',
          Icons.event_note_outlined,
          personalReminders,
        ),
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

  String reminderWhen(J item) {
    final raw = item['dueAt'] as String;
    final match = RegExp(
      r'^(\d{4})-(\d{2})-(\d{2})T(\d{2}):(\d{2})',
    ).firstMatch(raw);
    final zone =
        item['timeZone'] == 'Asia/Ho_Chi_Minh'
            ? 'giờ Việt Nam'
            : item['timeZone'];
    return match == null
        ? '$raw ($zone)'
        : '${match[3]}/${match[2]}/${match[1]} ${match[4]}:${match[5]} ($zone)';
  }

  void personalReminders([String? cursor]) => run(() async {
    final owner = b.userId, generation = b.sessionGeneration;
    if (b.demo || owner.isEmpty) throw 'Hãy đăng nhập để xem lời nhắc.';
    final result = await b.api(
      cursor == null ? 'reminders' : 'reminders?cursor=$cursor',
    );
    if (!b.isReminderSession(generation, owner)) return;
    final pending = b.nativeSession ? await b.pendingReminder() : null;
    if (!b.isReminderSession(generation, owner)) return;
    final reminders = result['reminders'];
    final next = result['nextCursor'];
    if (next != null &&
        (next is! String ||
            !RegExp(
              r'^[0-9a-fA-F]{8}(-[0-9a-fA-F]{4}){3}-[0-9a-fA-F]{12}$',
            ).hasMatch(next))) {
      throw 'Không thể đọc trang lời nhắc tiếp theo. Hãy thử lại.';
    }
    if (reminders is! List ||
        reminders.any(
          (x) =>
              x is! J ||
              x['id'] is! String ||
              !RegExp(
                r'^[0-9a-fA-F]{8}(-[0-9a-fA-F]{4}){3}-[0-9a-fA-F]{12}$',
              ).hasMatch(x['id']) ||
              x['title'] is! String ||
              x['timeZone'] is! String ||
              x['dueAt'] is! String ||
              DateTime.tryParse(x['dueAt']) == null ||
              x['revision'] is! int ||
              x['revision'] < 1,
        )) {
      throw 'Không thể đọc danh sách lời nhắc. Hãy thử lại.';
    }
    J? notification;
    int? notificationTotal;
    String? notificationError;
    var notificationExpired = false;
    if (b.supportsNotifications) {
      try {
        notification = await b.notificationStatus();
        if (notification['enabled'] == true &&
            notification['permission'] == 'authorized') {
          notificationTotal = await b.syncNotifications();
        }
      } on SessionApiError catch (e) {
        notificationExpired = e.status == 401;
        notificationError =
            notificationExpired
                ? e.message
                : 'Chưa thể đồng bộ thông báo. Hãy kết nối mạng và thử lại.';
      } catch (_) {
        notificationError =
            'Chưa thể đồng bộ thông báo. Hãy kết nối mạng và thử lại.';
      }
      if (!b.isReminderSession(generation, owner)) return;
    }
    if (mounted) {
      sheet('Lời nhắc cá nhân', [
        if (!b.supportsNotifications)
          txt('Ứng dụng chưa có thông báo hệ thống cho lời nhắc.', 14, muted)
        else ...[
          if (notificationError != null) txt(notificationError, 14, red),
          if (notificationExpired)
            action(
              'Thử tắt thông báo iPhone',
              Icons.notifications_off_outlined,
              () => changeNotifications(false),
            )
          else if (notification == null)
            action('Thử lại thông báo', Icons.sync, personalReminders)
          else ...[
            if (notification['permission'] == 'denied')
              txt(
                'Thông báo đang bị từ chối. Hãy bật trong Cài đặt iPhone.',
                14,
                muted,
              ),
            if (notification['enabled'] == true) ...[
              if (notification['permission'] == 'authorized')
                txt(
                  'Thông báo chỉ cập nhật khi mở ứng dụng; nội dung tài chính được ẩn.',
                  14,
                  muted,
                ),
              if (notificationTotal != null && notificationTotal > 50)
                txt(
                  'Chỉ đặt lịch 50 lời nhắc gần nhất. Hãy mở ứng dụng để cập nhật.',
                  14,
                  muted,
                ),
              action(
                'Tắt thông báo iPhone',
                Icons.notifications_off_outlined,
                () => changeNotifications(false),
              ),
            ] else if (notification['permission'] != 'denied')
              action(
                'Bật thông báo iPhone',
                Icons.notifications_active_outlined,
                () => changeNotifications(true),
              ),
          ],
        ],
        if (pending != null)
          action(
            'Kiểm tra lời nhắc chưa xác nhận',
            Icons.sync,
            () => confirmPendingReminder(pending),
          ),
        if (b.nativeSession && pending == null)
          action('Thêm lời nhắc', Icons.add, reminderForm),
        if (reminders.isEmpty) txt('Chưa có lời nhắc nào.'),
        for (final item in reminders.cast<J>())
          action(
            item['title'],
            Icons.event_outlined,
            () => reminderDetails(item),
            reminderWhen(item),
          ),
        if (cursor != null)
          action('Quay về đầu', Icons.first_page, () => personalReminders()),
        if (next != null)
          action(
            'Trang tiếp',
            Icons.navigate_next,
            () => personalReminders(next),
          ),
        if (cursor != null || next != null)
          txt(
            'Danh sách có thể thay đổi giữa các trang. Tải lại nếu cần.',
            12,
            muted,
          ),
      ]);
    }
  });

  void notificationSettings({bool sync = false}) => run(() async {
    final owner = b.userId, generation = b.sessionGeneration;
    final notification = await b.notificationStatus();
    if (!mounted || !b.isReminderSession(generation, owner)) return;
    var syncing = sync, started = false, syncExpired = false;
    String? syncError;
    sheet('Thông báo iPhone', [
      StatefulBuilder(
        builder: (context, refresh) {
          if (syncing && !started) {
            started = true;
            unawaited(() async {
              try {
                final total = await b.syncNotifications();
                if (total == null) {
                  syncError =
                      'Chưa thể đồng bộ thông báo. Hãy kết nối mạng và thử lại.';
                }
              } on SessionApiError catch (e) {
                syncExpired = e.status == 401;
                syncError =
                    syncExpired
                        ? e.message
                        : 'Chưa thể đồng bộ thông báo. Hãy kết nối mạng và thử lại.';
              } catch (_) {
                syncError =
                    'Chưa thể đồng bộ thông báo. Hãy kết nối mạng và thử lại.';
              }
              if (context.mounted && b.isReminderSession(generation, owner)) {
                refresh(() => syncing = false);
              }
            }());
          }
          return Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              if (syncing) txt('Đang đồng bộ thông báo...', 14, muted),
              if (syncError != null) txt(syncError!, 14, red),
              if (syncExpired)
                action(
                  'Thử tắt thông báo iPhone',
                  Icons.notifications_off_outlined,
                  () => changeNotifications(false, fromSettings: true),
                )
              else ...[
                if (notification['permission'] == 'denied')
                  txt(
                    'Thông báo đang bị từ chối. Hãy bật trong Cài đặt iPhone.',
                    14,
                    muted,
                  ),
                if (notification['enabled'] == true) ...[
                  if (notification['permission'] == 'authorized')
                    txt(
                      'Thông báo chỉ cập nhật khi mở ứng dụng; nội dung tài chính được ẩn.',
                      14,
                      muted,
                    ),
                  action(
                    'Tắt thông báo iPhone',
                    Icons.notifications_off_outlined,
                    () => changeNotifications(false, fromSettings: true),
                  ),
                ] else if (notification['permission'] != 'denied')
                  action(
                    'Bật thông báo iPhone',
                    Icons.notifications_active_outlined,
                    () => changeNotifications(true, fromSettings: true),
                  ),
              ],
            ],
          );
        },
      ),
    ]);
  });

  void changeNotifications(bool enable, {bool fromSettings = false}) async {
    final owner = b.userId, generation = b.sessionGeneration;
    var changed = false;
    var sync = false;
    await run(() async {
      if (!b.isReminderSession(generation, owner)) return;
      if (enable) {
        final status = await b.notificationStatus(enable: true);
        sync =
            status['enabled'] == true && status['permission'] == 'authorized';
      } else {
        await b.disableNotifications();
      }
      changed = true;
    });
    if (changed && mounted && b.isReminderSession(generation, owner)) {
      if (fromSettings) {
        notificationSettings(sync: sync);
      } else {
        personalReminders();
      }
    }
  }

  void confirmPendingReminder(J pending) async {
    final owner = b.userId, generation = b.sessionGeneration;
    final choice = await showDialog<String>(
      context: page,
      builder:
          (dialog) => AlertDialog(
            title: const Text('Kiểm tra lại lời nhắc'),
            content: Text(
              '${pending['title']}\n${reminderWhen(pending)}\nYêu cầu cũ sẽ được gửi lại với cùng mã.',
            ),
            actions: [
              TextButton(
                onPressed: () => Navigator.pop(dialog),
                child: const Text('Hủy'),
              ),
              TextButton(
                onPressed: () => Navigator.pop(dialog, 'discard'),
                child: const Text('Bỏ yêu cầu chờ'),
              ),
              TextButton(
                onPressed: () => Navigator.pop(dialog, 'retry'),
                child: const Text('Xác nhận lại'),
              ),
            ],
          ),
    );
    if (choice == null || !mounted) return;
    if (choice == 'discard') {
      final discard = await showDialog<bool>(
        context: page,
        builder:
            (dialog) => AlertDialog(
              title: const Text('Bỏ yêu cầu chờ?'),
              content: const Text(
                'Lời nhắc có thể đã được lưu trên máy chủ. Bỏ yêu cầu chờ không xóa lời nhắc đó; kiểm tra danh sách trước khi tạo lại để tránh trùng.',
              ),
              actions: [
                TextButton(
                  onPressed: () => Navigator.pop(dialog, false),
                  child: const Text('Hủy'),
                ),
                TextButton(
                  onPressed: () => Navigator.pop(dialog, true),
                  child: const Text('Xác nhận bỏ'),
                ),
              ],
            ),
      );
      if (discard != true) return;
    }
    var saved = false, expired = false;
    await run(() async {
      if (!b.isReminderSession(generation, owner)) return;
      try {
        if (choice == 'discard') {
          await b.discardPendingReminder(pending['requestKey']);
        } else {
          final result = await b.retryReminder();
          final due = DateTime.parse(result['reminder']['dueAt'] as String);
          expired = !due.isAfter(DateTime.now());
        }
      } catch (_) {
        if (!b.isReminderSession(generation, owner)) return;
        rethrow;
      }
      saved = true;
    });
    if (saved && mounted && b.isReminderSession(generation, owner)) {
      if (expired) {
        await showDialog<void>(
          context: page,
          builder:
              (dialog) => AlertDialog(
                title: const Text('Lời nhắc đã quá hạn'),
                content: const Text(
                  'Lời nhắc đã được lưu nhưng đã quá hạn nên không đặt thông báo. Hãy sửa giờ để được nhắc.',
                ),
                actions: [
                  TextButton(
                    onPressed: () => Navigator.pop(dialog),
                    child: const Text('Đã hiểu'),
                  ),
                ],
              ),
        );
      }
      if (mounted && b.isReminderSession(generation, owner))
        personalReminders();
    }
  }

  void reminderDetails(J item) => sheet('Lời nhắc', [
    txt(item['title'], 16, ink, FontWeight.w700),
    txt(reminderWhen(item), 14, muted),
    if (item['timeZone'] == 'Asia/Ho_Chi_Minh')
      action('Sửa lời nhắc', Icons.edit_outlined, () => reminderForm(item)),
    action('Xóa lời nhắc', Icons.delete_outline, () => deleteReminder(item)),
  ]);

  void deleteReminder(J item) async {
    final owner = b.userId, generation = b.sessionGeneration;
    final confirmed = await showDialog<bool>(
      context: page,
      builder:
          (dialog) => AlertDialog(
            title: const Text('Xóa lời nhắc?'),
            content: Text(item['title']),
            actions: [
              TextButton(
                onPressed: () => Navigator.pop(dialog, false),
                child: const Text('Hủy'),
              ),
              TextButton(
                onPressed: () => Navigator.pop(dialog, true),
                child: const Text('Xác nhận xóa'),
              ),
            ],
          ),
    );
    if (confirmed != true) return;
    var deleted = false;
    await run(() async {
      if (!b.isReminderSession(generation, owner)) {
        throw 'Phiên đã thay đổi. Hãy đăng nhập lại để tiếp tục.';
      }
      final result = await b.api(
        'reminders/${item['id']}',
        method: 'DELETE',
        body: {'revision': item['revision']},
      );
      if (!b.isReminderSession(generation, owner)) return;
      if (result['deleted'] != true) {
        throw 'Chưa xác nhận được việc xóa. Hãy tải lại danh sách.';
      }
      b.reminderChanged();
      deleted = true;
    });
    if (deleted && mounted && b.isReminderSession(generation, owner)) {
      personalReminders();
    }
  }

  void reminderForm([J? item]) {
    final owner = b.userId, generation = b.sessionGeneration;
    // ponytail: UTC stores Vietnam wall-clock fields; use time zones for other regions.
    var chosen =
        item == null
            ? DateTime.now().toUtc().add(const Duration(hours: 7, minutes: 5))
            : DateTime.parse(
              item['dueAt'],
            ).toUtc().add(const Duration(hours: 7));
    var name = item?['title'] as String? ?? '', warning = '';
    String time() =>
        '${chosen.hour.toString().padLeft(2, '0')}:'
        '${chosen.minute.toString().padLeft(2, '0')}';
    bool future() => DateTime.parse(
      '${iso(chosen)}T${time()}:00+07:00',
    ).isAfter(DateTime.now());
    sheet(item == null ? 'Thêm lời nhắc' : 'Sửa lời nhắc', [
      StatefulBuilder(
        builder:
            (c, refresh) => Column(
              children: [
                TextFormField(
                  initialValue: name,
                  decoration: const InputDecoration(labelText: 'Nội dung'),
                  maxLength: 200,
                  onChanged: (value) => name = value,
                ),
                ListTile(
                  title: const Text('Ngày'),
                  trailing: Text(iso(chosen)),
                  onTap: () async {
                    final date = await pick(chosen);
                    if (date != null && c.mounted) {
                      refresh(
                        () =>
                            chosen = DateTime.utc(
                              date.year,
                              date.month,
                              date.day,
                              chosen.hour,
                              chosen.minute,
                            ),
                      );
                    }
                  },
                ),
                ListTile(
                  title: const Text('Giờ (Việt Nam)'),
                  trailing: Text(time()),
                  onTap: () async {
                    final value = await showTimePicker(
                      context: c,
                      initialTime: TimeOfDay(
                        hour: chosen.hour,
                        minute: chosen.minute,
                      ),
                    );
                    if (value != null && c.mounted) {
                      refresh(
                        () =>
                            chosen = DateTime.utc(
                              chosen.year,
                              chosen.month,
                              chosen.day,
                              value.hour,
                              value.minute,
                            ),
                      );
                    }
                  },
                ),
                if (warning.isNotEmpty) txt(warning, 13, red),
                button('Tiếp tục', () async {
                  final title = name.trim();
                  if (title.isEmpty ||
                      RegExp(r'[\x00-\x1f\x7f-\x9f]').hasMatch(title)) {
                    refresh(() => warning = 'Kiểm tra nội dung lời nhắc.');
                    return;
                  }
                  if (!future()) {
                    refresh(
                      () => warning = 'Hãy chọn thời gian trong tương lai.',
                    );
                    return;
                  }
                  final confirmed = await showDialog<bool>(
                    context: c,
                    builder:
                        (dialog) => AlertDialog(
                          title: const Text('Xác nhận lời nhắc'),
                          content: Text(
                            '$title\n${iso(chosen)} ${time()} (giờ Việt Nam)',
                          ),
                          actions: [
                            TextButton(
                              onPressed: () => Navigator.pop(dialog, false),
                              child: const Text('Hủy'),
                            ),
                            TextButton(
                              onPressed: () => Navigator.pop(dialog, true),
                              child: const Text('Xác nhận lưu'),
                            ),
                          ],
                        ),
                  );
                  if (confirmed != true || !c.mounted) return;
                  if (!future()) {
                    refresh(
                      () => warning = 'Hãy chọn thời gian trong tương lai.',
                    );
                    return;
                  }
                  Navigator.of(c).pop();
                  var saved = false;
                  await run(() async {
                    if (!b.isReminderSession(generation, owner)) {
                      throw 'Phiên đã thay đổi. Hãy đăng nhập lại để tiếp tục.';
                    }
                    if (item == null) {
                      await b.createReminder(title, chosen);
                    } else {
                      final dueAt = '${iso(chosen)}T${time()}:00+07:00';
                      final result = await b.api(
                        'reminders/${item['id']}',
                        method: 'PUT',
                        body: {
                          'title': title,
                          'dueAt': dueAt,
                          'timeZone': 'Asia/Ho_Chi_Minh',
                          'revision': item['revision'],
                        },
                      );
                      if (!b.isReminderSession(generation, owner)) return;
                      final updated = result['reminder'];
                      if (updated is! J ||
                          updated['id'] != item['id'] ||
                          updated['title'] != title ||
                          updated['timeZone'] != 'Asia/Ho_Chi_Minh' ||
                          updated['dueAt'] is! String ||
                          DateTime.tryParse(updated['dueAt']) !=
                              DateTime.tryParse(dueAt) ||
                          updated['revision'] != item['revision'] + 1) {
                        throw 'Chưa xác nhận được thay đổi. Hãy tải lại danh sách.';
                      }
                      b.reminderChanged();
                    }
                    saved = true;
                  });
                  if (saved &&
                      mounted &&
                      b.isReminderSession(generation, owner)) {
                    personalReminders();
                  }
                }),
              ],
            ),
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
                    initialValue: v[e.key],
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
                                'minimumDue',
                                'statementBalance',
                                'rolloverFee',
                              ].contains(k) ||
                          k == 'dueDay' && n > 31 ||
                          k == 'rounds' && n > 1000) {
                        refresh(() => warning = 'Kiểm tra ${fields[k]}.');
                        return;
                      }
                      clean[k] = n;
                    } else {
                      if (text.isEmpty && k != 'note' && k != 'overdueDate') {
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
    'statementBalance',
    'minimumDue',
    'rolloverFee',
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
  Widget modules() => LayoutBuilder(
    builder: (_, constraints) {
      final compact =
          constraints.maxWidth < 340 ||
          MediaQuery.textScalerOf(page).scale(12) > 14;
      return Wrap(
        runSpacing: 10,
        children: [
          for (final (i, e) in modulesMap.entries.indexed)
            SizedBox(
              width: constraints.maxWidth / (compact ? 3 : 6),
              child: tap(
                Column(
                  children: [
                    Container(
                      width: 44,
                      height: 44,
                      decoration: BoxDecoration(
                        color: card,
                        borderRadius: BorderRadius.circular(16),
                      ),
                      child: Icon(
                        e.value.$2,
                        size: 22,
                        color:
                            dark
                                ? green
                                : const [
                                  Color(0xff2857c4),
                                  Color(0xff087b66),
                                  Color(0xff8054bc),
                                  Color(0xffce622d),
                                  Color(0xffb74472),
                                  Color(0xff33639f),
                                ][i],
                      ),
                    ),
                    gap(6),
                    Padding(
                      padding: const EdgeInsets.symmetric(horizontal: 2),
                      child: fit(e.value.$1, 11, ink),
                    ),
                  ],
                ),
                () => module(e.key),
              ),
            ),
        ],
      );
    },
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

  void editCardStatement(J x, [J? old]) {
    final current = old == null ? null : DateTime.tryParse(old['dueDate']);
    form(
      'Sao kê · ${x["name"]}',
      {
        'statementBalance': 'Dư nợ cuối kỳ theo sao kê',
        'minimumDue': 'Thanh toán tối thiểu theo sao kê',
        'rolloverFee': 'Phí đáo dự kiến (0 nếu nạp tối thiểu)',
        'overdueDate': 'Ngày chuyển quá hạn (YYYY-MM-DD, nếu có)',
      },
      (v, t, d) {
        final debt = list(d, 'debts').firstWhere((y) => y['id'] == x['id']);
        final dueDate = iso(t), period = dueDate.substring(0, 7);
        final method = v['method'] == 'Đáo hạn' ? 'rollover' : 'minimum';
        if (old != null && old['period'] != period) {
          throw 'Không đổi kỳ của sao kê đã lưu; hãy tạo kỳ mới.';
        }
        if (v['minimumDue'] > v['statementBalance']) {
          throw 'Tối thiểu không thể lớn hơn dư nợ cuối kỳ.';
        }
        if (method == 'minimum' && v['rolloverFee'] != 0) {
          throw 'Nạp tối thiểu không có phí đáo.';
        }
        final overdue = v['overdueDate'] as String;
        if (overdue.isNotEmpty) {
          final parsed = DateTime.tryParse(overdue);
          if (parsed == null ||
              iso(parsed) != overdue ||
              overdue.compareTo(dueDate) < 0) {
            throw 'Kiểm tra ngày chuyển quá hạn.';
          }
        }
        final rows = list(debt, 'cardStatements').toList();
        if (old == null && rows.any((s) => s['period'] == period)) {
          throw 'Kỳ này đã có sao kê. Hãy chỉnh sửa bản ghi hiện có.';
        }
        rows.removeWhere((s) => s['period'] == period);
        rows.add({
          'period': period,
          'dueDate': dueDate,
          if (overdue.isNotEmpty) 'overdueDate': overdue,
          'statementBalance': v['statementBalance'],
          'minimumDue': v['minimumDue'],
          'method': method,
          if (method == 'rollover') 'rolloverFee': v['rolloverFee'],
        });
        debt['cardStatements'] = rows;
      },
      start: current ?? b.today,
      initial: {
        'statementBalance': old?['statementBalance'] ?? '',
        'minimumDue': old?['minimumDue'] ?? '',
        'rolloverFee': old?['rolloverFee'] ?? 0,
        'overdueDate': old?['overdueDate'] ?? '',
      },
      options: {
        'method':
            old?['method'] == 'rollover'
                ? ['Đáo hạn', 'Nạp tối thiểu']
                : ['Nạp tối thiểu', 'Đáo hạn'],
      },
    );
  }

  void recordCardPayment(J x, J statement, {required bool rollover}) {
    form(
      rollover ? 'Ghi phí đáo · ${x["name"]}' : 'Nạp thẻ · ${x["name"]}',
      rollover
          ? {'fee': 'Phí dịch vụ đã trả'}
          : {
            'principal': 'Gốc theo phân bổ',
            'interest': 'Lãi theo phân bổ',
            'fee': 'Phí ngân hàng',
          },
      (v, t, d) {
        if (iso(t).compareTo(iso(b.today)) > 0) {
          throw 'Ngày thực trả không được ở tương lai.';
        }
        final debt = list(d, 'debts').firstWhere((y) => y['id'] == x['id']);
        final principal = rollover ? 0 : numOf(v['principal']);
        final interest = rollover ? 0 : numOf(v['interest']);
        final fee = numOf(v['fee']);
        if (principal > numOf(debt['balance']) ||
            principal + interest + fee <= 0) {
          throw 'Kiểm tra số tiền và phân bổ.';
        }
        debt['balance'] = numOf(debt['balance']) - principal;
        (d['payments'] ??= []).add({
          'id': id(),
          'debtId': x['id'],
          'date': iso(t),
          'period': statement['period'],
          'cardMethod': rollover ? 'rollover' : 'minimum',
          'principal': principal,
          'interest': interest,
          'fee': fee,
          'note': '',
        });
      },
      initial: {'principal': 0, 'interest': 0, 'fee': 0},
      start: b.today,
    );
  }

  void manageCard(J x) {
    final statements =
        list(x, 'cardStatements').toList()..sort(
          (a, c) => c['period'].toString().compareTo(a['period'].toString()),
        );
    sheet('Thẻ tín dụng · ${x["name"]}', [
      if (statements.isEmpty)
        txt(
          'Chưa có sao kê. Nhập kỳ thanh toán trước khi ghi nạp tối thiểu hoặc phí đáo.',
        ),
      for (final s in statements) ...[
        gap(),
        txt(
          '${s["period"]} · ${s["method"] == "rollover" ? "Đáo hạn" : "Nạp tối thiểu"}',
          16,
        ),
        txt(
          'Hạn: ${s["dueDate"]} · Dư nợ sao kê: ${cash(s["statementBalance"])}',
        ),
        txt(
          'Tối thiểu còn thiếu: ${cash(cardMinimumRemaining(x, s, b.items("payments")))}',
        ),
        if (s['method'] == 'rollover')
          txt(
            'Phí đáo còn dự kiến: ${cash(cardRolloverFeeRemaining(x, s, b.items("payments")))}',
          ),
        if (s['overdueDate'] != null)
          txt('Ngày chuyển quá hạn: ${s["overdueDate"]}'),
        action('Sửa sao kê / đổi phương thức', Icons.edit_outlined, () {
          close();
          editCardStatement(x, s);
        }),
        action('Ghi nạp thực tế vào ngân hàng', Icons.payment, () {
          close();
          recordCardPayment(x, s, rollover: false);
        }),
        if (s['method'] == 'rollover')
          action('Ghi phí đáo đã trả', Icons.credit_card, () {
            close();
            recordCardPayment(x, s, rollover: true);
          }),
      ],
      gap(),
      button('Thêm kỳ sao kê', () {
        close();
        editCardStatement(x);
      }),
    ]);
  }

  void manage(String k, J x) {
    J item(J d) => list(d, k).firstWhere((y) => y['id'] == x['id']);
    switch (k) {
      case 'debts':
        if (x['kind'] == 'card') {
          manageCard(x);
          return;
        }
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
