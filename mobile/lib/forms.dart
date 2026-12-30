part of 'main.dart';

const _webClient = '592917972162-tvdjgdio1iebqag3u5clpi4uuea6su27.apps.googleusercontent.com';
final _googleReady = GoogleSignIn.instance.initialize(
  clientId: kIsWeb ? _webClient : null,
  serverClientId: !kIsWeb && defaultTargetPlatform == TargetPlatform.android ? _webClient : null,
);

class _CategoryNode {
  _CategoryNode(this.name);
  final String name;
  final children = <String, _CategoryNode>{};
  final entries = <J>[];
}

class _WebGoogle extends StatefulWidget {
  const _WebGoogle(this.onToken);
  final ValueChanged<String> onToken;
  @override
  State<_WebGoogle> createState() => _WebGoogleState();
}

class _WebGoogleState extends State<_WebGoogle> {
  StreamSubscription<GoogleSignInAuthenticationEvent>? events;
  @override
  void initState() {
    super.initState();
    events = GoogleSignIn.instance.authenticationEvents.listen((event) {
      if (event is GoogleSignInAuthenticationEventSignIn && mounted && ModalRoute.of(context)?.isCurrent == true) {
        final token = event.user.authentication.idToken;
        if (token != null) widget.onToken(token);
      }
    }, onError: (Object _) {
      if (mounted) ScaffoldMessenger.maybeOf(context)?.showSnackBar(const SnackBar(content: Text('Google không xác thực được. Vui lòng thử lại.')));
    });
  }
  @override
  void dispose() {
    events?.cancel();
    super.dispose();
  }
  @override
  Widget build(BuildContext context) => SizedBox(
    height: 48,
    child: FutureBuilder<void>(
      future: _googleReady,
      builder: (_, snapshot) {
        if (snapshot.hasError) return const Center(child: Text('Không tải được đăng nhập Google.'));
        if (snapshot.connectionState != ConnectionState.done) return const Center(child: CircularProgressIndicator());
        return Center(child: googleWeb.renderButton(appLanguage));
      },
    ),
  );
}

Future<J?> socialProof(BuildContext context, String provider) async {
  String? token;
  try {
    if (provider == 'apple') {
      final browser = kIsWeb || defaultTargetPlatform == TargetPlatform.android;
      final random = math.Random.secure();
      String fresh() => base64UrlEncode(List.generate(32, (_) => random.nextInt(256))).replaceAll('=', '');
      final state = fresh(), nonce = fresh();
      final result = await SignInWithApple.getAppleIDCredential(
        state: state,
        nonce: nonce,
        webAuthenticationOptions: browser ? WebAuthenticationOptions(
          clientId: 'cloud.financialsteward.web',
          redirectUri: Uri.parse(kIsWeb ? 'https://quan-gia.codelocal.cloud/' : 'https://api-quan-gia.codelocal.cloud/api/v1/auth/apple/android'),
        ) : null,
        scopes: [AppleIDAuthorizationScopes.email],
      );
      token = result.identityToken;
      if (token != null) {
        // Bind the callback to this request. The API verifies the signed token.
        const mismatch = 'Phiên xác thực Apple không khớp.';
        final parts = token.split('.');
        if (result.state != state || parts.length != 3) throw mismatch;
        try {
          final claims = jsonDecode(utf8.decode(base64Url.decode(base64Url.normalize(parts[1]))));
          if (claims is! Map || claims['nonce'] != nonce) throw mismatch;
        } on FormatException {
          throw mismatch;
        }
      }
    } else if (kIsWeb) {
      token = await showDialog<String>(
        context: context,
        builder: (dialog) => AlertDialog(
          title: const Text('Xác nhận tài khoản Google'),
          content: _WebGoogle((value) => Navigator.pop(dialog, value)),
        ),
      );
      if (token == null) return null;
    } else {
      await _googleReady;
      await GoogleSignIn.instance.signOut();
      final account = await GoogleSignIn.instance.authenticate();
      token = account.authentication.idToken;
    }
  } on SignInWithAppleAuthorizationException catch (e) {
    if (e.code == AuthorizationErrorCode.canceled) return null;
    throw 'Apple không xác thực được. Vui lòng thử lại.';
  } on SignInWithAppleCredentialsException catch (e) {
    // The web plugin wraps Apple's popup errors in a credentials exception.
    if (kIsWeb && e.message.endsWith('popup_closed_by_user')) return null;
    throw 'Apple không xác thực được. Vui lòng thử lại.';
  } on GoogleSignInException catch (e) {
    if (e.code == GoogleSignInExceptionCode.canceled) return null;
    throw 'Google không xác thực được. Vui lòng thử lại.';
  }
  if (token == null || token.isEmpty) throw 'Không nhận được mã đăng nhập.';
  return {'provider': provider, 'idToken': token};
}

extension Panels on Home {
  Future<DateTime?> pick(DateTime d) => showDatePicker(
    context: page,
    initialDate: d,
    firstDate: DateTime(1900),
    lastDate: DateTime(2200),
  );
  Future<void> changeLanguage(String code) async {
    update(() => chosenLanguage = code);
    setDocumentLanguage(code);
    if (!await saveLanguage(code) && mounted) {
      update(() => error = tr(
        'Ngôn ngữ chỉ áp dụng trong phiên này.',
        'The language applies to this session only.',
        '语言仅在本次会话有效。',
        'Язык применяется только в этом сеансе.',
      ));
    }
  }

  void languageSettings() => sheet(tr('Ngôn ngữ', 'Language', '语言', 'Язык'), [
    for (final MapEntry(key: code, value: name) in languageNames.entries)
      action(
        name,
        code == appLanguage ? LucideIcons.check : LucideIcons.languages,
        () => changeLanguage(code),
      ),
  ]);

  void currencySettings() {
    if (!b.currencyOpen) return;
    sheet(tr('Loại tiền của sổ', 'Book currency', '账本货币', 'Валюта книги'), [
      txt(tr('Chọn trước khi ghi khoản đầu tiên. Khi sổ đã có số tiền thì không đổi được nữa.', 'Choose before the first entry. It cannot change once the book has amounts.', '请在记第一笔前选择。账本有金额后无法更改。', 'Выберите до первой записи. Когда в книге есть суммы, изменить нельзя.'), 14, muted),
      gap(),
      for (final code in ledgerCurrencies.keys)
        action(
          switch (code) {
            'USD' => tr('Đô la Mỹ', 'US dollar', '美元', 'Доллар США'),
            'EUR' => tr('Euro', 'Euro', '欧元', 'Евро'),
            'CNY' => tr('Nhân dân tệ', 'Chinese yuan', '人民币', 'Юань'),
            'RUB' => tr('Rúp Nga', 'Russian ruble', '俄罗斯卢布', 'Российский рубль'),
            _ => tr('Đồng Việt Nam', 'Vietnamese dong', '越南盾', 'Вьетнамский донг'),
          },
          code == ledgerCurrency ? LucideIcons.check : LucideIcons.coins,
          () => run(() => b.setCurrency(code)),
          '$code · ${ledgerCurrencies[code]}',
        ),
    ]);
  }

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
              ? 98.0
              : (size.maxHeight * .21).clamp(136.0, 245.0);
      final storyContent = Column(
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
              TextSpan(
                text: tr('Làm chủ tiền hôm nay.\n', 'Own your money today.\n', '今天掌握财富，\n', 'Управляй деньгами сегодня.\n'),
                children: [
                  TextSpan(
                    text: tr('Tự do chọn ngày mai.', 'Choose your tomorrow.', '明天自由选择。', 'Выбирай своё завтра.'),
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
                Positioned.fill(bottom: 30, child: owlFlight(artHeight - 30)),
                Positioned(
                  bottom: 6,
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
                              LucideIcons.coffee,
                              color: Color(0xffffd374),
                              size: 18,
                            ),
                            const SizedBox(width: 8),
                            txt(tr('Cà phê 40k', 'Coffee 40k', '咖啡 40k', 'Кофе 40k'), 14, Colors.white),
                            const SizedBox(width: 10),
                            const Icon(
                              LucideIcons.arrowRight,
                              color: Colors.white60,
                              size: 16,
                            ),
                            const SizedBox(width: 10),
                            txt(tr('Ăn uống', 'Dining', '餐饮', 'Питание'), 14, const Color(0xff86f5d6)),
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
      // Overlaid so the form keeps its place on small phones.
      final story = Stack(
        children: [
          SizedBox(width: double.infinity, child: storyContent),
          Positioned(
            top: 0,
            right: 0,
            child: Tooltip(
              message: tr('Đổi ngôn ngữ', 'Change language', '切换语言', 'Сменить язык'),
              child: TextButton.icon(
                style: TextButton.styleFrom(foregroundColor: Colors.white),
                onPressed: languageSettings,
                icon: const Icon(LucideIcons.languages, size: 18),
                label: Text(wide ? languageNames[appLanguage]! : appLanguage.toUpperCase()),
              ),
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
            if (kIsWeb || defaultTargetPlatform == TargetPlatform.android || defaultTargetPlatform == TargetPlatform.iOS) ...[
              for (final apple in [true, false]) ...[
                if (!apple && kIsWeb)
                  _WebGoogle((token) => auth(false, 'google', token))
                else
                OutlinedButton.icon(
                  style: OutlinedButton.styleFrom(
                    backgroundColor: apple ? Colors.black : Colors.white,
                    foregroundColor: apple ? Colors.white : Colors.black,
                    minimumSize: const Size(44, 50),
                    shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(16)),
                  ),
                  onPressed: busy ? null : () => auth(false, apple ? 'apple' : 'google'),
                  icon: apple ? const Icon(Icons.apple, size: 24) : Image.asset('assets/google_g.png', width: 20, height: 20),
                  label: Text(apple ? tr('Tiếp tục với Apple', 'Continue with Apple', '通过 Apple 继续', 'Войти через Apple') : tr('Tiếp tục với Google', 'Continue with Google', '通过 Google 继续', 'Войти через Google')),
                ),
                gap(10),
              ],
              if (!compact) ...[Center(child: Text(tr('hoặc dùng email', 'or use email', '或使用邮箱', 'или по почте'))), gap(12)],
            ],
            TextField(
              controller: mail,
              autofillHints: const [AutofillHints.email],
              keyboardType: TextInputType.emailAddress,
              textInputAction: TextInputAction.next,
              decoration: InputDecoration(
                labelText: tr('Email', 'Email', '邮箱', 'Эл. почта'),
                prefixIcon: Icon(LucideIcons.mail),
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
                labelText: tr('Mật khẩu', 'Password', '密码', 'Пароль'),
                prefixIcon: const Icon(LucideIcons.lock),
                suffixIcon: IconButton(
                  tooltip: showPassword ? tr('Ẩn mật khẩu', 'Hide password', '隐藏密码', 'Скрыть пароль') : tr('Hiện mật khẩu', 'Show password', '显示密码', 'Показать пароль'),
                  icon: Icon(
                    showPassword
                        ? LucideIcons.eyeOff
                        : LucideIcons.eye,
                    size: 20,
                  ),
                  onPressed: () => update(() => showPassword = !showPassword),
                ),
              ),
            ),
            gap(20),
            if (register && signupProvider != null) ...[
              txt('Khi đăng ký, bạn đồng ý để Cú dùng AI trả lời, ghi sổ và tự soát sổ, cả khi bạn không mở app. Tin nhắn, ảnh bạn gửi và dữ liệu sổ được gửi đến $signupProvider. Tắt được trong Cài đặt.', 12, muted),
              gap(12),
            ],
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
                register ? tr('Đăng ký', 'Sign up', '注册', 'Регистрация') : tr('Đăng nhập', 'Sign in', '登录', 'Войти'),
                style: const TextStyle(
                  fontSize: 17,
                  fontWeight: FontWeight.w700,
                ),
              ),
            ),
            if (!register)
              TextButton(onPressed: () => emailRecovery(reset: true), child: Text(tr('Quên mật khẩu?', 'Forgot password?', '忘记密码？', 'Забыли пароль?'))),
            gap(6),
            TextButton.icon(
              onPressed: () async {
                password.clear();
                try {
                  await b.sample();
                } catch (_) {
                  if (mounted) update(() => error = 'Chưa thể dọn ảnh của tài khoản trên thiết bị. Vui lòng thử lại.');
                  return;
                }
                if (!mounted) return;
                update(() {
                  active = true;
                  tab = 2;
                  error = '';
                  day = b.today;
                });
              },
              icon: const Icon(LucideIcons.eye),
              label: Text(tr('Khám phá bằng dữ liệu mẫu', 'Explore demo', '体验示例数据', 'Открыть демоверсию')),
            ),
            Center(
              child: txt(tr('Dữ liệu mẫu chỉ tồn tại trong phiên này.', 'Demo data lasts only for this session.', '示例数据仅在本次会话有效。', 'Демоданные доступны только в этом сеансе.'), 12, muted),
            ),
            TextButton(
              onPressed:
                  () => update(() {
                    showPassword = false;
                    register = !register;
                    error = '';
                    if (register) unawaited(loadSignupProvider());
                  }),
              child: Text(
                register ? tr('Đã có tài khoản? Đăng nhập', 'Already registered? Sign in', '已有账号？登录', 'Есть аккаунт? Войти') : tr('Tạo tài khoản mới', 'Create account', '创建账号', 'Создать аккаунт'),
              ),
            ),

            if (kIsWeb) ...[
              gap(),
              TextButton.icon(
                onPressed: openLegacy,
                icon: const Icon(LucideIcons.externalLink),
                label: Text(tr('Bản web nâng cao', 'Advanced web version', '高级网页版', 'Расширенная веб-версия')),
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
  void auth(bool create, [String? provider, String? googleToken]) => run(() async {
    final proof = googleToken != null
        ? {'provider': 'google', 'idToken': googleToken}
        : provider == null ? null : await socialProof(page, provider);
    if (!mounted || (provider != null && proof == null)) return;
    if (proof == null && (!mail.text.contains('@') || password.text.isEmpty)) {
      throw 'Kiểm tra email và mật khẩu.';
    }
    final agreed = register ? signupProvider : null;
    await b.signIn(mail.text.trim(), password.text, create, social: proof);
    if (agreed != null && b.userId.isNotEmpty) {
      await (await SharedPreferences.getInstance()).setString('cu.aiSharing.v1.${b.apiUrl}.${b.userId}', agreed);
      allowReview(agreed, b.userId);
    }

    password.clear();
    if (b.nativeSession && !b.remembered) {
      error = 'Chưa lưu được phiên trên máy. Bạn có thể tiếp tục dùng Cú, nhưng cần đăng nhập lại sau khi đóng ứng dụng.';
    }
    active = true;
    day = b.today;
    tab = 2;
    checkChatDay();
    unawaited(refreshNotifications());
    unawaited(scanPhotos());
    unawaited((create ? Future<void>.value() : openLatest()).then((_) {
      WidgetsBinding.instance.addPostFrameCallback((_) { if (mounted) unawaited(offerCheckIn()); });
    }));
  });
  Future<void> exitAccount() async {
    active = false;
    idleLock?.cancel();
    _aiProvider = null;
    lockAt = null;
    receipts = {};
    photoStatus = null;
    photoTask = null;
    photoReady = null;
    photoJob++;
    photoRetry?.cancel();
    scanAfterChat = false;
    password.clear();
    showPassword = false;
    mail.clear();
    message.clear();
    clearEntry();
    chat.clear();
    resetAiConversation();
    checkInTimer?.cancel();
    checkInTimer = null;
    midnight?.cancel();
    chatDay = null;
    await b.sample();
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
        sheetAnimationStyle:
            MediaQuery.disableAnimationsOf(page)
                ? AnimationStyle.noAnimation
                : const AnimationStyle(
                  duration: Duration(milliseconds: 280),
                  reverseDuration: Duration(milliseconds: 190),
                ),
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
                            tooltip: tr('Đóng', 'Close', '关闭', 'Закрыть'),
                            onPressed: () => Navigator.of(c).pop(),
                            style: IconButton.styleFrom(
                              backgroundColor: bg,
                              foregroundColor: muted,
                            ),
                            icon: const Icon(LucideIcons.x, size: 19),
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
  Widget action(String name, IconData icon, VoidCallback fn, [String? sub]) {
    final tint = switch (icon) {
      LucideIcons.trash2 || LucideIcons.logOut => red,
      LucideIcons.wallet || LucideIcons.piggyBank || LucideIcons.clipboardCheck => incomeColor,
      LucideIcons.messageCircle => dark ? const Color(0xffc9acff) : const Color(0xff7140c9),
      LucideIcons.bell || LucideIcons.bellRing || LucideIcons.calendarClock => dark ? const Color(0xffffca75) : const Color(0xffa55408),
      LucideIcons.history || LucideIcons.pencil => muted,
      _ => design.accent,
    };
    return ListTile(
        contentPadding: EdgeInsets.zero,
        leading: Container(
          width: 40,
          height: 40,
          decoration: BoxDecoration(
            color: tint.withAlpha(dark ? 42 : 23),
            borderRadius: BorderRadius.circular(13),
          ),
          child: Icon(icon, color: tint, size: 20),
        ),
        title: Text(name),
        subtitle: sub == null ? null : Text(sub),
        trailing: Icon(LucideIcons.chevronRight, size: 17, color: muted),
        onTap: () {
          close();
          fn();
        },
      );
  }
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

  void mobileDevices() => load(() async {
    final generation = b.sessionGeneration, owner = b.userId;
    final devices = (await b.api('auth/devices?all=1'))['devices'] as List;
    if (!mounted || !b.isReminderSession(generation, owner)) return;
    final local = MaterialLocalizations.of(page);
    String stamp(J d, [String key = 'createdAt']) {
      final time = DateTime.parse(d[key]).toLocal();
      return '${local.formatShortDate(time)} · ${local.formatTimeOfDay(TimeOfDay.fromDateTime(time), alwaysUse24HourFormat: true)}';
    }

    sheet('Thiết bị đăng nhập', [
      txt(
        'Mỗi lần đăng nhập tạo một phiên. Hạn có thể gia hạn khi sử dụng.',
        13,
        muted,
      ),
      if (devices.isEmpty)
        const Padding(
          padding: EdgeInsets.symmetric(vertical: 24),
          child: Text('Chưa có phiên đăng nhập.'),
        ),
      for (final d in devices.cast<J>())
        ListTile(
          contentPadding: EdgeInsets.zero,
          leading: Icon(switch (d['device']) {
            'Web' => LucideIcons.languages,
            'Phiên cũ' => LucideIcons.monitorSmartphone,
            _ => LucideIcons.smartphone,
          }, color: green),
          title: Text(d['current'] ? "${d['device']} · Phiên này" : d['device']),
          subtitle: Text([
            'Đăng nhập: ${stamp(d)}',
            if (d['expiresAt'] != null) "Hết hạn: ${stamp(d, 'expiresAt')}",
          ].join('\n')),
          trailing:
              d['current']
                  ? Icon(LucideIcons.circleCheck, color: green)
                  : IconButton(
                    tooltip: 'Đăng xuất thiết bị',
                    icon: Icon(LucideIcons.logOut, color: red),
                    onPressed: () async {
                      final ok = await showDialog<bool>(
                        context: page,
                        builder:
                            (c) => AlertDialog(
                              title: const Text('Đăng xuất thiết bị?'),
                              content: Text(
                                "Phiên ${d['device']} đăng nhập lúc ${stamp(d)} sẽ bị thu hồi.",
                              ),
                              actions: [
                                TextButton(
                                  onPressed: () => Navigator.pop(c),
                                  child: const Text('Hủy'),
                                ),
                                TextButton(
                                  onPressed: () => Navigator.pop(c, true),
                                  child: Text(tr('Đăng xuất', 'Sign out', '退出登录', 'Выйти')),
                                ),
                              ],
                            ),
                      );
                      if (ok != true ||
                          !mounted ||
                          !b.isReminderSession(generation, owner))
                        return;
                      close();
                      await run(() async {
                        await b.api(
                          "auth/devices/${d['id']}",
                          method: 'DELETE',
                        );
                      });
                      if (mounted &&
                          error.isEmpty &&
                          b.isReminderSession(generation, owner))
                        mobileDevices();
                    },
                  ),
        ),
    ]);
  });

  void chatConnections() => load(() async {
    final generation = b.sessionGeneration, owner = b.userId;
    bool current() => mounted && active && !deviceLocked && !obscured &&
        b.isReminderSession(generation, owner);
    if (!current()) return;
    final status = await b.api('mcp/status');
    if (!current()) return;
    final count = status['authorizedConnections'], writers = status['writeConnections'];
    if (count is! int || count < 0) throw 'Không đọc được số phiên kết nối.';
    final endpoint = '${b.apiUrl}/mcp';
    final ready = status['configured'] == true && status['oauthIssuer'] == b.apiUrl &&
        status['endpoint'] == endpoint && Uri.tryParse(endpoint)?.scheme == 'https';
    const groups = {
      'finance:read': 'Chỉ cần quyền đọc',
      'finance:write': 'Cần quyền đọc và ghi',
      'reminders:manage': 'Cần quyền quản lý lời nhắc',
    };
    final catalog = status['catalog'];
    final features = {
      if (catalog is Map)
        for (final key in groups.keys)
          if (catalog[key] case final List names)
            key: names.whereType<String>().toList(),
    };
    final total = features.values.expand((names) => names).length;
    var expanded = false;
    sheet('Kết nối ChatGPT', [
      box(Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
        txt(count == 0 ? 'Chưa có phiên kết nối' : '$count phiên còn hiệu lực', 17, ink, FontWeight.w700),
        if (count > 0) ...[
          gap(4),
          txt(writers is int && writers >= 0 && writers <= count
              ? 'Sổ thu chi: ${count - writers} chỉ đọc · $writers được đọc và ghi'
              : 'Chưa xác định được quyền ghi', 14, ink),
          gap(4),
          if (status['reminderConnections'] case final int n)
            txt('$n phiên được quản lý lời nhắc', 14, ink),
          txt('Gồm ChatGPT và các ứng dụng khác đã được cấp quyền.', 13, muted),
        ],
      ])),
      gap(),
      if (ready) ...[
        if (total > 0)
          StatefulBuilder(builder: (_, refresh) => Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              TextButton(
                onPressed: () => refresh(() => expanded = !expanded),
                child: Text(expanded ? 'Thu gọn danh sách' : 'Xem $total tính năng Cú hỗ trợ'),
              ),
              if (expanded) ...[
                txt('ChatGPT có thể chưa nhận đủ tính năng. Nếu thiếu, hãy mở Cài đặt › Ứng dụng trên ChatGPT, chọn Cú và làm mới danh sách công cụ nếu có.', 14, ink),
                for (final entry in features.entries) ...[
                  gap(12),
                  txt('${groups[entry.key]} · ${entry.value.length}', 15, ink, FontWeight.w700),
                  gap(6),
                  Wrap(spacing: 6, runSpacing: 6, children: [
                    for (final name in entry.value)
                      Container(
                        padding: const EdgeInsets.symmetric(vertical: 5, horizontal: 9),
                        decoration: BoxDecoration(color: green.withAlpha(18), borderRadius: BorderRadius.circular(10)),
                        child: txt(name, 13, ink),
                      ),
                  ]),
                ],
                gap(),
              ],
            ],
          )),
        txt('Trên ChatGPT web, mở Cài đặt › Ứng dụng. Nếu tài khoản hỗ trợ tạo ứng dụng, bật chế độ nhà phát triển rồi chọn Tạo ứng dụng.', 14, ink),
        gap(8),
        txt('Dán địa chỉ dưới đây vào ô URL máy chủ MCP, chọn OAuth và đăng nhập Cú để cấp quyền.', 14, ink),
        action('Sao chép địa chỉ', LucideIcons.copy, () => run(() async {
          if (!current()) return;
          try {
            await Clipboard.setData(ClipboardData(text: endpoint));
          } catch (_) {
            throw 'Không thể sao chép địa chỉ.';
          }
          if (current()) ScaffoldMessenger.of(page).showSnackBar(const SnackBar(content: Text('Đã sao chép địa chỉ kết nối.')));
        }), endpoint),
        txt('Quyền ghi cho phép thay đổi sổ thu chi, không chuyển tiền ngân hàng. Muốn đặt lịch từ ChatGPT, hãy cấp riêng quyền quản lý lời nhắc.', 13, muted),
      ] else
        txt('Địa chỉ kết nối chưa sẵn sàng. Thử lại sau nhé.', 14, muted),
      action('Cập nhật trạng thái', LucideIcons.refreshCw, chatConnections),
      if (count > 0)
        TextButton.icon(
          style: TextButton.styleFrom(foregroundColor: red),
          icon: const Icon(LucideIcons.lock),
          label: const Text('Ngắt tất cả kết nối'),
          onPressed: () async {
            if (!current()) return;
            final ok = await showDialog<bool>(
              context: page,
              builder: (c) => AlertDialog(
                title: const Text('Thu hồi quyền truy cập?'),
                content: const Text('ChatGPT và mọi ứng dụng đã kết nối sẽ mất quyền đọc và ghi. Sổ thu chi và phiên đăng nhập Cú vẫn được giữ.'),
                actions: [
                  TextButton(onPressed: () => Navigator.pop(c), child: const Text('Hủy')),
                  TextButton(onPressed: () => Navigator.pop(c, true), child: const Text('Thu hồi quyền')),
                ],
              ),
            );
            if (ok != true || !current() || busy) return;
            close();
            await run(() async {
              final result = await b.api('mcp/revoke', method: 'POST');
              if (!current()) return;
              if (result['revoked'] != true) throw 'Chưa xác nhận được việc thu hồi quyền.';
              ScaffoldMessenger.of(page).showSnackBar(const SnackBar(content: Text('Đã thu hồi quyền kết nối.')));
            });
            if (current() && error.isEmpty) chatConnections();
          },
        ),
    ]);
  });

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
                if (installedBuild != null)
                  txt('Build $installedBuild${runningPatch == null ? "" : " · #$runningPatch"}', 12, muted),
                if (runningPatch != null && installedBuild == null || readyPatch != null)
                  txt(readyPatch != null ? patchText : tr('Bản cập nhật #$runningPatch', 'Update #$runningPatch', '更新 #$runningPatch', 'Обновление №$runningPatch'), 12, muted),
                txt(tr('Tài khoản của bạn', 'Your account', '你的账号', 'Ваш профиль'), 14, ink, FontWeight.w700),
                gap(4),
                Text(
                  b.email,
                  style: TextStyle(color: muted, fontSize: 12),
                  overflow: TextOverflow.ellipsis,
                ),
              ],
            ),
          ),
          StatefulBuilder(
            builder:
                (_, refresh) => IconButton(
                  tooltip:
                      soundOn ? 'Tắt âm thanh của Cú' : 'Bật âm thanh của Cú',
                  icon: Icon(
                    soundOn
                        ? LucideIcons.volume2
                        : LucideIcons.volumeX,
                  ),
                  onPressed: () {
                    toggleSounds(!soundOn);
                    refresh(() {});
                  },
                ),
          ),
        ],
      ),
    ),
    gap(),
    action(
      dark ? 'Vịnh ngọc' : 'Đêm trăng',
      dark ? LucideIcons.sun : LucideIcons.moon,
      () => update(() => dark = !dark),
      'Chuyển giao diện',
    ),
    action(
      tr('Ngôn ngữ', 'Language', '语言', 'Язык'),
      LucideIcons.languages,
      languageSettings,
      languageNames[appLanguage]!,
    ),
    if (b.currencyOpen)
      action(tr('Loại tiền của sổ', 'Book currency', '账本货币', 'Валюта книги'), LucideIcons.coins, currencySettings, ledgerCurrency)
    else if (!b.demo)
      action(tr('Loại tiền của sổ', 'Book currency', '账本货币', 'Валюта книги'), LucideIcons.lock, () => sheet(tr('Loại tiền của sổ', 'Book currency', '账本货币', 'Валюта книги'), [
        txt(tr('Sổ đang dùng $ledgerCurrency và đã có số tiền nên không đổi được.', 'This book uses $ledgerCurrency and already has amounts, so it cannot change.', '账本使用 $ledgerCurrency 且已有金额，无法更改。', 'Книга ведётся в $ledgerCurrency и уже содержит суммы, изменить нельзя.'), 15, muted),
      ]), ledgerCurrency),
    action(
      'Số dư đầu kỳ',
      LucideIcons.piggyBank,
      openingBalance,
      'Thiết lập số tiền bắt đầu theo dõi',
    ),
    // The old pages show every amount as đồng.
    if (kIsWeb && !hasCents)
      action(
        'Bản tương thích',
        LucideIcons.externalLink,
        openLegacy,
        'Quản lý chi tiết trên giao diện web cũ',
      ),
    if (b.nativeSession && !b.demo)
      action(
        b.lockEnabled ? 'Tắt khóa ứng dụng' : 'Bật Face ID / vân tay',
        LucideIcons.fingerprint,
        () => run(() async {
          if (!await b.setDeviceLock(!b.lockEnabled)) {
            throw 'Chưa thay đổi khóa ứng dụng. Xác thực bằng Face ID, vân tay hoặc mã khóa.';
          }
          trackActivity();
        }),
        b.lockEnabled
            ? 'Khóa khi mở lại hoặc sau 5 phút không thao tác'
            : b.remembered ? 'Đã ghi nhớ đăng nhập trên máy này' : 'Bảo vệ phiên đăng nhập trên thiết bị',
      ),
    if (b.supportsPhotoScan && !b.demo)
      action(
        b.androidPhotos ? 'Ảnh trên Android' : 'Ảnh trên iPhone',
        LucideIcons.images,
        photoSettings,
        'Nhận diện chuyển khoản và dọn ảnh',
      ),
    action(tr('Nhắc hạn', 'Reminders', '提醒', 'Напоминания'), LucideIcons.bell, reminders),
    if (b.supportsNotifications && !b.demo)
      action(
        'Thông báo ${b.notificationDevice}',
        LucideIcons.bell,
        () => notificationSettings(),
      ),
    if (!b.demo && !hide) ...[
      action(tr('Gửi góp ý', 'Send feedback', '发送反馈', 'Отправить отзыв'), LucideIcons.messageSquareText, sendProductFeedback),
      if (chat.isNotEmpty)
        action(tr('Chia sẻ hội thoại', 'Share chat', '分享对话', 'Поделиться чатом'), LucideIcons.messageCircle,
            () => shareConversation(chat.length - 1), tr('Xem lại đoạn chat và tạo liên kết', 'Preview and create a link', '预览并创建链接', 'Просмотр и создание ссылки')),
      action(tr('Liên kết đã chia sẻ', 'Shared links', '已分享的链接', 'Общие ссылки'), LucideIcons.history, manageShares,
          tr('Xem hạn dùng hoặc thu hồi', 'Check expiry or revoke', '查看有效期或撤销', 'Срок действия и отзыв')),
    ],
    if (!b.demo) action(tr('Danh mục thu chi', 'Categories', '收支类别', 'Категории'), LucideIcons.pencil, categories,
        'Tạo nhóm, đổi tên và gộp với Cú'),
    if (!b.demo) action(tr('Quy tắc phân loại', 'Category rules', '分类规则', 'Правила категорий'), LucideIcons.pencil, () {
      final rules = list(b.data['preferences'], 'expenseAliases');
      sheet(tr('Quy tắc phân loại', 'Category rules', '分类规则', 'Правила категорий'), [
        txt('Chỉ áp dụng cho khoản chi mới. Ví dụ: Nhớ Gong Cha thuộc Trà sữa.', 14, muted),
        action('Thêm quy tắc với Cú', LucideIcons.messageCircle, () => chatBalance('Nhớ ')),
        for (final r in rules)
          action(r['name'], LucideIcons.pencil, () => sheet(r['name'], [
            action('Đổi nhóm', LucideIcons.pencil, () => chatBalance('Nhớ ${r["name"]} thuộc ')),
            action('Bỏ quy tắc', LucideIcons.messageCircle, () => chatBalance('Quên phân loại ${r["name"]}')),
          ]), r['group']),
      ]);
    }),
    if (!b.demo) action('Cú chủ động hỏi', LucideIcons.messageCircle, () => load(() async {
      final owner = b.userId;
      final prefs = await SharedPreferences.getInstance();
      if (!mounted || b.userId != owner) return;
      final key = 'cu.checkIn.$owner';
      final enabled = prefs.getBool(key) ?? true;
      final ok = await showDialog<bool>(context: page, builder: (context) => AlertDialog(
        title: Text(enabled ? 'Tắt câu hỏi chủ động?' : 'Bật câu hỏi chủ động?'),
        content: const Text('Cú tự nhắn vào chat buổi sáng khi có khoản sắp trả và buổi tối để tổng kết chi tiêu, thỉnh thoảng hỏi thêm khi bạn mở app. Nếu đã bật thông báo trên máy, Cú cũng nhắc lúc 20:00 giờ Việt Nam. Lời nhắc cá nhân vẫn giữ nguyên.'),
        actions: [
          TextButton(onPressed: () => Navigator.pop(context), child: Text(tr('Quay lại', 'Back', '返回', 'Назад'))),
          FilledButton(onPressed: () => Navigator.pop(context, true), child: Text(enabled ? 'Tắt' : 'Bật')),
        ],
      ));
      if (ok != true || !mounted || b.userId != owner) return;
      try {
        await b.api('proactive', method: 'PUT', body: {'enabled': !enabled});
      } on SessionApiError catch (e) {
        // A server without this feature never writes first.
        if (e.status != 404) rethrow;
      }
      if (!mounted || b.userId != owner) return;
      await prefs.setBool(key, !enabled);
      if (mounted && b.userId == owner) await refreshNotifications();
    }), 'Hỏi theo lịch thanh toán, mục tiêu tiết kiệm, ngân sách và chi tiêu'),
    if (!b.demo)
      action('Cú tự soát sổ', LucideIcons.eye, () => load(() => offerSteward(settings: true)),
          'AI tự kiểm tra khoản trùng, sai hoặc quá hạn khi bạn không mở app'),
    if (!b.demo)
      action('Chia sẻ với AI', LucideIcons.messageCircle, () => load(() async {
        await aiSharing(settings: true);
      }), 'Xem bên nhận dữ liệu và thay đổi quyền trên thiết bị này'),
    if (!b.demo)
      action('Kết nối ChatGPT', LucideIcons.messageCircle, chatConnections, 'Cấp quyền, xem phiên và ngắt kết nối'),
    if (!b.demo) action('Thiết bị đăng nhập', LucideIcons.monitorSmartphone, mobileDevices, 'Xem và đăng xuất phiên web, điện thoại khác'),
    action('Nhật ký', LucideIcons.history, journal),
    action(
      'Hỗ trợ và quyền riêng tư',
      LucideIcons.circleHelp,
      () => load(() async {
        final url = Uri.parse('https://quan-gia.codelocal.cloud/help.html');
        if (!await launchUrl(url, mode: LaunchMode.externalApplication)) {
          throw 'Mở $url trên trình duyệt để xem hướng dẫn.';
        }
      }),
    ),
    if (!b.demo && b.provider.isEmpty)
      action('Xác minh email', LucideIcons.lock, () => emailRecovery(reset: false)),
    if (!b.demo && b.provider.isEmpty)
      action('Đổi mật khẩu', LucideIcons.lock, changePassword),
    if (!b.demo) ...[
      action(tr('Xuất dữ liệu (JSON)', 'Export data (JSON)', '导出数据 (JSON)', 'Экспорт данных (JSON)'), LucideIcons.download,
          () => load(() async => exportJson()),
          tr('Mang toàn bộ sổ, lời nhắc và trò chuyện đi nơi khác', 'Take your book, reminders and chats elsewhere', '带走全部账本、提醒和对话', 'Забрать книгу, напоминания и чаты')),
      action(tr('Nhập dữ liệu (JSON)', 'Import data (JSON)', '导入数据 (JSON)', 'Импорт данных (JSON)'), LucideIcons.upload,
          () => unawaited(importJson()),
          tr('Từ tệp đã xuất', 'From an exported file', '从导出的文件', 'Из экспортированного файла')),
    ],
    if (!b.demo) action('Đồng bộ', LucideIcons.refreshCw, () => load(b.reload)),
    action(
      b.demo ? tr('Quay lại đăng nhập', 'Back to sign in', '返回登录', 'Вернуться ко входу') : tr('Đăng xuất', 'Sign out', '退出登录', 'Выйти'),
      LucideIcons.logOut,
      () => run(() async {
        if (!b.demo) await b.api('auth/logout', method: 'POST');
        await clearAndExit();
      }),
    ),
    if (!b.demo)
      action('Xóa tài khoản', LucideIcons.trash2, deleteAccount),
  ]);

  Future<bool> exportJson() async {
    final owner = b.userId, generation = b.sessionGeneration;
    final backup = await b.api('backup');
    if (!mounted || deviceLocked || obscured || !b.isReminderSession(generation, owner)) return false;
    update(() => loading = false); // The share sheet is now in front.
    return shareJson('cu-quan-gia-${iso(DateTime.now())}.json', const JsonEncoder.withIndent('  ').convert(backup));
  }

  /// Reads a file made by [exportJson], asks in the chat, then replaces the book.
  Future<void> importJson({bool asked = false}) async {
    if (b.demo || aiBusy || busy || loadingFile || deviceLocked || obscured) return;
    final owner = b.userId, generation = b.sessionGeneration, epoch = aiEpoch;
    bool current() => mounted && epoch == aiEpoch && b.isReminderSession(generation, owner);
    final J backup;
    update(() => loadingFile = true);
    try {
      final bytes = await pickJson();
      if (bytes == null) {
        // Only a request made in chat needs an answer there.
        if (asked && current()) {
          update(() => tell('Bạn chưa chọn tệp nên Cú chưa nhập gì. Khi cần bạn cứ nhắn “nhập dữ liệu JSON”.'));
        }
        return;
      }
      if (mounted && (obscured || deviceLocked)) {
        final wait = fileReturn ??= Completer<void>();
        await wait.future.timeout(const Duration(minutes: 2), onTimeout: () {});
        if (fileReturn == wait) fileReturn = null;
      }
      if (!current() || deviceLocked || obscured) return;
      final Object? file;
      try {
        file = jsonDecode(utf8.decode(bytes));
      } catch (_) {
        throw 'Tệp này không phải JSON đọc được.';
      }
      if (file is! J || file['format'] != 'financial-steward-finance' || file['finance'] is! J) {
        throw 'Tệp này không phải bản xuất của Cú Quản Gia. Chưa thay đổi gì.';
      }
      backup = file;
      await b.reload();
    } catch (e) {
      if (current()) update(() => tell(e is String ? e : 'Cú chưa đọc được tệp. Chưa thay đổi gì.'));
      return;
    } finally {
      if (mounted) update(() => loadingFile = false);
    }
    if (!current()) return;

    String count(J source) => [
      for (final (key, name) in const [('transactions', 'giao dịch'), ('debts', 'khoản nợ'), ('receivables', 'khoản cho vay')])
        if (source[key] case final List rows when rows.isNotEmpty) '${rows.length} $name',
    ].join(', ');
    int extra(String key) => backup[key] is List ? (backup[key] as List).length : 0;
    final revision = b.revision, now = count(b.data), next = count(backup['finance'] as J);
    update(() {
      tab = 2;
      aiBusy = true;
    });
    final yes = await askInChat([
      'Tệp có ${next.isEmpty ? 'sổ trống' : next}, ${extra('reminders')} lời nhắc, ${extra('chats')} cuộc trò chuyện.',
      if (now.isNotEmpty) 'Sổ hiện tại ($now) sẽ được thay bằng sổ trong tệp. Muốn giữ bản cũ thì tải JSON trước.',
      'Lời nhắc và trò chuyện đang có vẫn giữ nguyên.',
      'Cú nhập nhé? Nhắn “ừ” để nhập, hoặc “thôi”.',
    ].join('\n'), deletes: true);
    if (!current()) return;
    if (yes != true) {
      update(() {
        aiBusy = false;
        tell('Chưa nhập tệp. Sổ vẫn như cũ.');
      });
      resumeQueue();
      return;
    }
    await run(() async {
      try {
        final result = await b.api('backup', method: 'POST', body: {'owner': owner, 'revision': revision, 'backup': backup});
        if (current()) {
          update(() => tell('Đã nhập xong: ${next.isEmpty ? 'sổ trống' : next}, thêm ${result['reminders']} lời nhắc và ${result['chats']} cuộc trò chuyện.'));
        }
      } catch (e) {
        // A clear refusal changed nothing. A lost reply or a 5xx may have been saved.
        if (e is String || e is SessionApiError && e.status < 500) {
          if (current()) update(() => tell('Chưa nhập được tệp. Sổ vẫn như cũ.'));
          rethrow;
        }
        if (current()) update(() => tell('Mất kết nối khi đang nhập. Bạn xem lại sổ, nếu chưa có thì nhập lại tệp; Cú không ghi trùng.'));
      } finally {
        if (current()) update(() => aiBusy = false);
      }
      await b.reload(minimumRevision: revision);
      await refreshNotifications();
    });
    if (current()) resumeQueue();
  }

  static const _please = r'^(?:cú(?: ơi)?[, ]+)?(?:hãy |(?:giúp|cho) (?:tôi|mình|em) )?';
  static final _exportRequest = RegExp('$_please(?:tải|xuất|download|export)(?=[ ,]).*(?:json|dữ liệu|data)');
  static final _importRequest = RegExp('$_please(?:nhập|import|khôi phục|restore)(?=[ ,]).*(?:json|dữ liệu|data)');

  bool _command(String text, RegExp request) => !b.demo && !aiBusy && !busy && !loadingFile && chatFiles.isEmpty &&
      entryScope == null && !text.contains(RegExp(r'[?？]')) && request.hasMatch(text.trim().toLowerCase());
  bool wantsExport(String text) => _command(text, _exportRequest);
  bool wantsImport(String text) => _command(text, _importRequest);

  /// Handles "tải dữ liệu" and "nhập dữ liệu" without asking the AI.
  bool moveData(String text) {
    final saving = wantsExport(text);
    if (!saving && !wantsImport(text)) return false;
    update(() {
      message.clear();
      tell('Bạn · ${text.trim()}');
    });
    if (!saving) {
      unawaited(importJson(asked: true));
      return true;
    }
    load(() async {
      try {
        final saved = await exportJson();
        if (mounted) {
          update(() => tell(saved
              ? 'Đây là toàn bộ dữ liệu của bạn: sổ, lời nhắc và trò chuyện, dạng JSON. Tệp có thông tin tài chính, bạn giữ cẩn thận nhé.'
              : 'Chưa tải dữ liệu. Khi cần bạn cứ nhắn “tải dữ liệu JSON”.'));
        }
      } catch (e) {
        if (mounted) update(() => tell('Cú chưa tải được dữ liệu. Bạn thử lại nhé.'));
        rethrow;
      }
    });
    return true;
  }

  void emailRecovery({required bool reset}) => run(() async {
    final owner = b.userId, generation = b.sessionGeneration;
    bool current() => mounted && generation == b.sessionGeneration && owner == b.userId;
    final state = await b.api(reset ? 'auth/email-status' : 'me');
    if (!current()) return;
    final label = reset ? 'Quên mật khẩu' : 'Xác minh email';
    if (!reset && state['emailVerified'] == true) {
      sheet(label, [txt('${b.email} đã được xác minh.', 15)]);
      return;
    }
    if (state['emailEnabled'] != true) {
      sheet(label, [
        txt('Cú chưa hỗ trợ gửi mã qua email lúc này. Nếu bạn đăng nhập bằng Apple hoặc Google, hãy dùng lại nút đó.', 15),
        gap(),
        const SelectableText('Hỗ trợ: support@codelocal.cloud'),
        txt('Không gửi mật khẩu hoặc mã xác minh cho bất kỳ ai.', 13, muted),
      ]);
      return;
    }
    var address = reset ? mail.text.trim() : b.email;
    var code = '', next = '', repeat = '', warning = '';
    var sent = false, saving = false, done = false;
    sheet(label, [StatefulBuilder(builder: (context, refresh) {
      Future<void> submit({bool resend = false}) async {
        if (saving || !current()) return;
        final confirm = sent && !resend;
        if (!address.contains('@')) {
          refresh(() => warning = 'Nhập email đã đăng ký.');
          return;
        }
        if (confirm && code.isEmpty) {
          refresh(() => warning = 'Dán mã trong email.');
          return;
        }
        if (confirm && reset) {
          final size = utf8.encode(next).length;
          if (size < 12 || size > 72 || next != repeat) {
            refresh(() => warning = next != repeat ? 'Hai mật khẩu mới chưa khớp.' : 'Mật khẩu mới cần 12–72 byte.');
            return;
          }
        }
        refresh(() { saving = true; warning = ''; });
        try {
          final result = await b.api(reset ? 'auth/reset-password' : 'auth/verify-email', method: 'POST', body: {
            if (reset) 'email': address,
            if (confirm) 'code': code,
            if (confirm && reset) 'newPassword': next,
          });
          if (!current() || !context.mounted) return;
          if (result[confirm ? 'ok' : 'accepted'] != true) throw 'Chưa xác nhận được kết quả.';
          sent = true;
          done = confirm;
          if (resend) warning = 'Mỗi phút chỉ gửi một mã. Dùng mã mới nhất trong email.';
          if (done && reset) {
            mail.text = address;
            password.clear();
          }
        } catch (e) {
          warning = e is SessionApiError ? e.message : 'Chưa thể kết nối. Hãy thử lại.';
        } finally {
          if (context.mounted) refresh(() => saving = false);
        }
      }
      if (done) return Column(children: [
        txt(reset ? 'Đã đổi mật khẩu và đăng xuất mọi thiết bị. Hãy đăng nhập lại.' : 'Đã xác minh $address.', 15),
        gap(),
        FilledButton(onPressed: close, child: const Text('Xong')),
      ]);
      return Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
        if (!sent && reset)
          TextFormField(
            initialValue: address, enabled: !saving,
            keyboardType: TextInputType.emailAddress,
            autofillHints: const [AutofillHints.email],
            decoration: const InputDecoration(labelText: 'Email đã đăng ký'),
            onChanged: (v) => address = v.trim(),
          )
        else
          txt(address, 15),
        gap(),
        txt(sent ? 'Nếu đủ điều kiện, bạn sẽ nhận được mã có hiệu lực 10 phút. Chỉ nhập mã tại đây.'
            : reset ? 'Chỉ dành cho tài khoản đã xác minh email. Nếu dùng Apple hoặc Google, hãy đăng nhập bằng dịch vụ đó.'
            : 'Xác minh để dùng email này khi bạn quên mật khẩu.', 14, muted),
        if (sent) ...[
          gap(),
          TextFormField(
            key: const ValueKey('emailCode'), enabled: !saving,
            autocorrect: false, enableSuggestions: false,
            autofillHints: const [AutofillHints.oneTimeCode],
            decoration: const InputDecoration(labelText: 'Mã trong email'),
            onChanged: (v) => code = v.trim(),
          ),
          if (reset)
            for (final again in [false, true]) ...[
              gap(),
              TextFormField(
                obscureText: true, enabled: !saving,
                autocorrect: false, enableSuggestions: false,
                autofillHints: const [AutofillHints.newPassword],
                decoration: InputDecoration(labelText: again ? 'Nhập lại mật khẩu mới' : 'Mật khẩu mới (12–72 byte)'),
                onChanged: (v) { if (again) { repeat = v; } else { next = v; } },
              ),
            ],
        ],
        if (warning.isNotEmpty) Semantics(liveRegion: true, child: txt(warning, 14, red)),
        gap(),
        FilledButton(onPressed: saving ? null : () => submit(),
          child: Text(saving ? 'Đang xử lý…' : !sent ? 'Gửi mã' : reset ? 'Đặt lại mật khẩu' : 'Xác minh')),
        if (sent) TextButton(onPressed: saving ? null : () => submit(resend: true), child: const Text('Gửi lại mã')),
      ]);
    })]);
  });

  void changePassword() {
    final owner = b.userId, generation = b.sessionGeneration;
    form(
      'Đổi mật khẩu',
      const {
        'password': 'Mật khẩu hiện tại',
        'newPassword': 'Mật khẩu mới',
        'repeatPassword': 'Nhập lại mật khẩu mới',
      },
      (v, d, data) {},
      date: false,
      submit: 'Đổi và đăng xuất',
      custom: (v) async {
        if (!b.isReminderSession(generation, owner)) throw 'Phiên đã thay đổi.';
        final result = await b.api('auth/password', method: 'POST', body: v);
        if (result['changed'] != true) throw 'Chưa xác nhận được việc đổi mật khẩu.';
        if (b.isReminderSession(generation, owner)) await clearAndExit();
      },
    );
  }

  void deleteAccount() {
    final owner = b.userId, generation = b.sessionGeneration;
    form(
      'Xóa vĩnh viễn tài khoản\n${b.email}',
      b.provider.isEmpty ? {'password': 'Nhập mật khẩu để xác nhận'} : {},
      (v, d, data) {},
      date: false,
      custom: (v) async {
        if (!b.isReminderSession(generation, owner)) {
          throw 'Phiên đã thay đổi. Hãy đăng nhập lại để tiếp tục.';
        }
        if (b.provider.isNotEmpty) {
          final proof = await socialProof(page, b.provider);
          if (proof == null) throw 'Đã hủy xác nhận xóa tài khoản.';
          v.addAll(proof);
          if (!kIsWeb) v['device'] = defaultTargetPlatform == TargetPlatform.iOS ? 'iOS' : 'Android';
        }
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
        if (b.supportsChatPhotos && owner.isNotEmpty) {
          final pending = await b.chatPhotos.pendingDeletes(owner);
          if (pending?.contains('account') == true) {
            throw 'Yêu cầu xóa tài khoản trước chưa rõ kết quả. Vui lòng liên hệ hỗ trợ trước khi thử lại.';
          }
          await b.chatPhotos.prepareDeleteAccount(owner);
        }
        if (!b.isReminderSession(generation, owner)) throw 'Phiên đã thay đổi. Hãy đăng nhập lại để tiếp tục.';
        J result;
        try {
          result = await b.api('account', method: 'DELETE', body: v);
        } on SessionApiError catch (error) {
          // These statuses are returned before the server's DELETE statement.
          if (b.supportsChatPhotos && owner.isNotEmpty && {400, 403, 429}.contains(error.status)) {
            await b.chatPhotos.cancelDeleteAccount(owner);
            rethrow;
          }
          throw 'Chưa rõ tài khoản đã được xóa hay chưa. Ảnh được khóa trên thiết bị; vui lòng liên hệ hỗ trợ trước khi thử lại.';
        } catch (_) {
          throw 'Chưa rõ tài khoản đã được xóa hay chưa. Ảnh được khóa trên thiết bị; vui lòng liên hệ hỗ trợ trước khi thử lại.';
        }
        if (result['deleted'] != true) {
          throw 'Không thể xác nhận tài khoản đã được xóa. Hãy kiểm tra lại trước khi tiếp tục.';
        }
        final sameSession = b.isReminderSession(generation, owner);
        final failures = <String>[];
        if (b.supportsChatPhotos && owner.isNotEmpty) {
          try { await b.chatPhotos.commitDeleteAccount(owner); } catch (error) { failures.add(error.toString()); }
        }
        try {
          await b.clearDeletedReminder(owner, generation);
        } catch (error) {
          failures.add(error.toString());
        }
        if (owner.isNotEmpty) {
          if (b.supportsPhotoScan) {
            try {
              try {
                if (b.androidPhotos) {
                  final raw = await _vault.read(key: receiptKey(owner));
                  final tree = raw == null ? null : jsonDecode(raw)['tree'];
                  if (tree != null) await _photos.invokeMethod<void>('disable', {'tree': tree});
                }
              } finally {
                await _vault.delete(key: receiptKey(owner));
              }
            } catch (_) {
              failures.add('Không thể xóa dữ liệu quét ảnh trên thiết bị.');
            }
          }
          try {
            final prefs = await b.checkInPreferences();
            final key = 'cu.checkIn.$owner';
            if (prefs != null) {
              final removed = await Future.wait([
                for (final name in [key, '$key.last', '$key.slot', '$key.savings', '$key.notify',
                    'cu.aiSharing.v1.${b.apiUrl}.$owner'])
                  prefs.remove(name),
              ]);
              if (removed.contains(false)) throw 'remove';
            }
          } catch (_) {
            failures.add('Không thể xóa tùy chọn tài khoản trên thiết bị.');
          }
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
          failures.add(error.toString());
        }
        if (failures.isNotEmpty) throw failures.join(' ');
      },
      submit: 'Xóa tài khoản và dữ liệu',
    );
  }

  void journal() => load(() async {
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
          LucideIcons.calendarClock,
          personalReminders,
        ),
      if (a.isEmpty) txt('Bạn đã hoàn thành các khoản trong lịch.'),
      if (a.isNotEmpty)
        box(
          Row(
            children: [
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    txt('Chờ thu', 13, muted),
                    fit(cash(sum(a, 1)), 17, incomeColor),
                  ],
                ),
              ),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    txt('Cần trả', 13, muted),
                    fit(cash(-sum(a, -1)), 17, red),
                  ],
                ),
              ),
            ],
          ),
          color: bg,
        ),
      for (final (i, x) in a.indexed) ...[
        if (i == 0 || a[i - 1].day != x.day)
          Padding(
            padding: const EdgeInsets.only(top: 18, bottom: 4),
            child: txt(
              x.day == iso(b.today) ? 'Hôm nay' : localDate(x.day),
              14,
              muted,
              FontWeight.w600,
            ),
          ),
        transaction(
          x,
          onTap: () {
            close();
            select(DateTime.parse(x.day));
          },
        ),
      ],
      for (final x in b
          .items('rollovers')
          .where((x) => x['status'] == 'planned'))
        action(
          localDate(x['dueDate']),
          LucideIcons.creditCard,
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
    if (item['monthly'] == true && match != null) {
      final anchor = DateTime.parse(raw).toUtc().add(const Duration(hours: 7));
      final next = nextMonthlyReminder(anchor, DateTime.now().toUtc().add(const Duration(hours: 7)));
      return 'Ngày ${anchor.day} hằng tháng · ${match[4]}:${match[5]}\nKỳ tới: ${localDate(iso(next))} (GMT+7)';
    }
    return match == null
        ? '$raw ($zone)'
        : '${match[3]}/${match[2]}/${match[1]} ${match[4]}:${match[5]} ($zone)';
  }

  void personalReminders([String? cursor]) => load(() async {
    final owner = b.userId, generation = b.sessionGeneration;
    if (b.demo || owner.isEmpty) throw 'Hãy đăng nhập để xem lời nhắc.';
    final result = await b.api(
      cursor == null ? 'reminders' : 'reminders?cursor=$cursor',
    );
    if (!b.isReminderSession(generation, owner)) return;
    final pending = b.canRestore ? await b.pendingReminder() : null;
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
              (x.containsKey('monthly') && x['monthly'] is! bool) ||
              (x['monthly'] == true && x['timeZone'] != 'Asia/Ho_Chi_Minh') ||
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
              'Thử tắt thông báo ${b.notificationDevice}',
              LucideIcons.bellOff,
              () => changeNotifications(false),
            )
          else if (notification == null)
            action('Thử lại thông báo', LucideIcons.refreshCw, personalReminders)
          else ...[
            if (notification['permission'] == 'denied')
              txt(
                'Thông báo đang bị từ chối. Hãy bật trong Cài đặt ${b.notificationDevice}.',
                14,
                muted,
              ),
            if (notification['remoteOnly'] == true)
              action('Nguồn nhắc trên iPhone', LucideIcons.bell,
                  () => notificationSettings(), 'Kiểm tra kết nối máy chủ hoặc chuyển về lịch trên máy')
            else if (notification['enabled'] == true) ...[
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
                'Tắt thông báo ${b.notificationDevice}',
                LucideIcons.bellOff,
                () => changeNotifications(false),
              ),
            ] else if (notification['permission'] != 'denied')
              action(
                'Bật thông báo ${b.notificationDevice}',
                LucideIcons.bellRing,
                () => changeNotifications(true),
              ),
          ],
        ],
        if (pending != null && b.web)
          txt('Yêu cầu chờ chỉ được giữ trong tab này. Nếu tải lại trang, hãy kiểm tra danh sách trước khi tạo lại.', 13, muted),
        if (pending != null)
          action(
            'Kiểm tra lời nhắc chưa xác nhận',
            LucideIcons.refreshCw,
            () => confirmPendingReminder(pending),
          ),
        if (b.canRestore && pending == null) ...[
          if (!b.demo)
            action(
              'Nhắc với Cú',
              LucideIcons.messageCircle,
              () => startTool('reminder'),
            ),
          action('Thêm lời nhắc', LucideIcons.plus, reminderForm),
        ],
        if (reminders.isEmpty) txt('Chưa có lời nhắc nào.'),
        for (final item in reminders.cast<J>())
          action(
            item['title'],
            LucideIcons.calendar,
            () => reminderDetails(item),
            reminderWhen(item),
          ),
        if (cursor != null)
          action('Quay về đầu', LucideIcons.chevronsLeft, () => personalReminders()),
        if (next != null)
          action(
            'Trang tiếp',
            LucideIcons.chevronRight,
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

  void notificationSettings({bool sync = false}) => load(() async {
    final owner = b.userId, generation = b.sessionGeneration;
    final notification = await b.notificationStatus();
    if (!mounted || !b.isReminderSession(generation, owner)) return;
    final remoteOnly = notification['remoteOnly'] == true;
    J? remote;
    if (notification['remoteCapable'] == true && (remoteOnly || notification['enabled'] == true)) {
      try {
        remote = await b.api('push/remote');
      } catch (_) {
        // Local controls remain usable offline. Never infer that remote delivery stopped.
      }
      if (!mounted || !b.isReminderSession(generation, owner)) return;
    }
    void switchSource(bool useServer) async {
      if (!b.isReminderSession(generation, owner)) return;
      var changed = false;
      await run(() async {
        await b.changeRemoteSource(useServer, inForeground: pushGuard());
        changed = true;
      });
      if (changed && mounted && b.isReminderSession(generation, owner)) notificationSettings(sync: useServer);
    }
    var syncing = sync, started = false, syncExpired = false;
    String? syncError;
    sheet('Thông báo ${b.notificationDevice}', [
      if (remoteOnly) ...[
        txt(remote?['enabled'] == true && remote?['available'] == true
            ? 'Đang nhận lời nhắc từ máy chủ. Cú vẫn có thể nhắc lúc 20:00 theo cài đặt trên máy.'
            : 'Lịch trên iPhone đang tắt. Chưa xác nhận được thông báo từ máy chủ.',
            14, ink),
        if (notification['permission'] == 'authorized')
          action('Chuyển về lịch trên iPhone', LucideIcons.bell,
              () => switchSource(false), 'Cần mạng để ngắt nguồn nhắc cũ'),
        action('Tắt thông báo iPhone', LucideIcons.bellOff,
            () => changeNotifications(false, fromSettings: true, remote: true),
            'Ngắt lời nhắc từ máy chủ và trên iPhone này. Cần kết nối mạng.'),
      ] else if (remote?['available'] == true && notification['permission'] == 'authorized') ...[
        action('Nhận lời nhắc từ máy chủ', LucideIcons.refreshCw, () => switchSource(true),
            'Cập nhật thay đổi từ thiết bị khác. Giữ Cú mở tối đa 40 giây để xác minh. Máy chủ sẽ thay iPhone nhắc các lịch cá nhân.'),
      ],
      if (defaultTargetPlatform == TargetPlatform.android)
        txt('Android có thể báo trễ khi tiết kiệm pin. Mở Cú để cập nhật 50 lời nhắc gần nhất.', 14, muted),
      StatefulBuilder(
        builder: (context, refresh) {
          if (syncing && !started) {
            started = true;
            unawaited(() async {
              try {
                final total = await b.syncNotifications(checkInsOnly: remoteOnly);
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
                  'Thử tắt thông báo ${b.notificationDevice}',
                  LucideIcons.bellOff,
                  () => changeNotifications(false, fromSettings: true),
                )
              else ...[
                if (notification['permission'] == 'denied')
                  txt(
                    'Thông báo đang bị từ chối. Hãy bật trong Cài đặt ${b.notificationDevice}.',
                    14,
                    muted,
                  ),
                if (!remoteOnly && notification['enabled'] == true) ...[
                  if (notification['permission'] == 'authorized')
                    txt(
                      'Thông báo chỉ cập nhật khi mở ứng dụng; nội dung tài chính được ẩn.',
                      14,
                      muted,
                    ),
                  action(
                    'Tắt thông báo ${b.notificationDevice}',
                    LucideIcons.bellOff,
                    () => changeNotifications(false, fromSettings: true),
                  ),
                ] else if (!remoteOnly && notification['permission'] != 'denied')
                  action(
                    'Bật thông báo ${b.notificationDevice}',
                    LucideIcons.bellRing,
                    () => changeNotifications(true, fromSettings: true),
                  ),
              ],
            ],
          );
        },
      ),
    ]);
  });

  void changeNotifications(bool enable, {bool fromSettings = false, bool remote = false}) async {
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
        await b.disableNotifications(remote: remote);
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

  Widget notificationOffer() => Padding(
    padding: const EdgeInsets.fromLTRB(18, 8, 8, 0),
    child: Row(children: [
      Icon(LucideIcons.bellRing, size: 18, color: chatMuted),
      const SizedBox(width: 8),
      Expanded(child: Text('Bật thông báo để Cú nhắc khi có việc cần xem.',
          style: TextStyle(color: chatInk, fontSize: 13, height: 1.35))),
      TextButton(
        onPressed: busy ? null : () => run(() async {
          await answerNotificationOffer();
          await b.notificationStatus(enable: true);
          await refreshNotifications();
        }),
        child: const Text('Bật'),
      ),
      IconButton(
        tooltip: 'Để sau',
        onPressed: answerNotificationOffer,
        icon: Icon(LucideIcons.x, size: 16, color: chatMuted),
      ),
    ]),
  );

  Future<void> answerNotificationOffer() async {
    final owner = b.userId;
    update(() => askNotifications = false);
    final prefs = await b.checkInPreferences();
    await prefs?.setBool('cu.checkIn.$owner.notify', false);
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
          expired = result['reminder']['monthly'] != true && !due.isAfter(DateTime.now());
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
      action('Sửa lời nhắc', LucideIcons.pencil, () => reminderForm(item)),
    action('Xóa lời nhắc', LucideIcons.trash2, () => deleteReminder(item)),
  ]);

  void deleteReminder(J item) async {
    final owner = b.userId, generation = b.sessionGeneration;
    final confirmed = await showDialog<bool>(
      context: page,
      builder:
          (dialog) => AlertDialog(
            scrollable: true,
            title: Text(item['monthly'] == true ? 'Xóa cả chuỗi lời nhắc?' : 'Xóa lời nhắc?'),
            content: Text("${item['title']}\n${reminderWhen(item)}"),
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
    final anchor = chosen;
    var monthly = item?['monthly'] == true;
    bool ongoing() => item?['monthly'] == true && iso(chosen) == iso(anchor) &&
        !anchor.isAfter(DateTime.now().toUtc().add(const Duration(hours: 7)));
    var name = item?['title'] as String? ?? '', warning = '';
    String time() =>
        '${chosen.hour.toString().padLeft(2, '0')}:'
        '${chosen.minute.toString().padLeft(2, '0')}';
    String dueAt() => '${iso(chosen)}T${time()}:00+07:00';
    bool validTime() => ongoing() || DateTime.parse(dueAt()).isAfter(DateTime.now());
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
                  title: Text(monthly ? 'Ngày bắt đầu' : 'Ngày'),
                  trailing: Text(localDate(iso(chosen))),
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
                if (item == null)
                  SwitchListTile.adaptive(
                    title: const Text('Lặp hằng tháng'),
                    value: monthly,
                    onChanged: (value) => refresh(() => monthly = value),
                  ),
                if (monthly)
                  txt('Ngày ${chosen.day} hằng tháng.${chosen.day > 28 ? " Tháng thiếu ngày sẽ nhắc vào ngày cuối tháng." : ""}', 14, muted),
                if (warning.isNotEmpty) txt(warning, 13, red),
                button('Tiếp tục', () async {
                  final title = name.trim();
                  if (title.isEmpty ||
                      RegExp(r'[\x00-\x1f\x7f-\x9f]').hasMatch(title)) {
                    refresh(() => warning = 'Kiểm tra nội dung lời nhắc.');
                    return;
                  }
                  if (!validTime()) {
                    refresh(
                      () => warning = 'Hãy chọn thời gian trong tương lai.',
                    );
                    return;
                  }
                  final confirmed = await showDialog<bool>(
                    context: c,
                    builder:
                        (dialog) => AlertDialog(
                          scrollable: true,
                          title: Text(monthly ? (item == null ? 'Nhắc hằng tháng' : 'Sửa cả chuỗi lời nhắc?') : 'Xác nhận lời nhắc'),
                          content: Text(monthly
                              ? '$title\n${reminderWhen({"monthly": true, "dueAt": dueAt(), "timeZone": "Asia/Ho_Chi_Minh"})}'
                              : '$title\n${localDate(iso(chosen))} ${time()} (giờ Việt Nam)'),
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
                  if (!validTime()) {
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
                      await b.createReminder(title, chosen, monthly: monthly);
                    } else {
                      final due = dueAt();
                      final result = await b.api(
                        'reminders/${item['id']}',
                        method: 'PUT',
                        body: {
                          'title': title,
                          'dueAt': due,
                          'timeZone': 'Asia/Ho_Chi_Minh',
                          'revision': item['revision'],
                        },
                      );
                      if (!b.isReminderSession(generation, owner)) return;
                      final updated = result['reminder'];
                      if (updated is! J ||
                          updated['id'] != item['id'] ||
                          updated['title'] != title ||
                          (updated['monthly'] == true) != monthly ||
                          updated['timeZone'] != 'Asia/Ho_Chi_Minh' ||
                          updated['dueAt'] is! String ||
                          DateTime.tryParse(updated['dueAt']) !=
                              DateTime.tryParse(due) ||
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
    bool secret(String key) => const {'password', 'newPassword', 'repeatPassword'}.contains(key);
    bool amountField(String key) =>
        numbers.contains(key) &&
        !const {'round', 'rounds', 'dueDay', 'apr', 'shareIndex'}.contains(key);
    var chosen = start ?? day;
    final v = <String, dynamic>{
      for (final k in fields.keys) k: initial?[k]?.toString() ?? '',
    };
    for (final k in fields.keys.where(amountField)) {
      final amount = int.tryParse(v[k]);
      if (amount != null) v[k] = amountText(amount);
    }
    for (final e in options.entries) {
      v[e.key] = e.value.first;
    }
    String warning = '';
    sheet(title, [
      StatefulBuilder(
        builder:
            (c, refresh) => Column(
              children: [
                if (fields.containsKey('newPassword'))
                  txt('Mật khẩu mới dài 12–72 byte. Sau khi đổi, Cú sẽ đăng xuất mọi thiết bị và ngắt kết nối các ứng dụng như ChatGPT.', 14, muted),
                for (final e in options.entries)
                  DropdownButtonFormField<String>(
                    initialValue: v[e.key],
                    isExpanded: true,
                    decoration: e.key == 'wallet'
                        ? const InputDecoration(labelText: 'Ví')
                        : const InputDecoration(),
                    items: [
                      for (final o in e.value)
                        DropdownMenuItem(value: o, child: Text(o)),
                    ],
                    onChanged: (s) => refresh(() => v[e.key] = s),
                  ),
                for (final e in fields.entries) ...[
                  gap(),
                  if (e.key == 'overdueDate' || e.key == 'goalDate')
                    ListTile(
                      contentPadding: EdgeInsets.zero,
                      leading: const Icon(LucideIcons.calendar),
                      title: Text(e.value),
                      subtitle: Text(
                        v[e.key] == ''
                            ? 'Chưa chọn · không bắt buộc'
                            : localDate(v[e.key]),
                      ),
                      onTap: () async {
                        final d = await pick(
                          DateTime.tryParse(v[e.key]) ?? chosen,
                        );
                        if (d != null && c.mounted)
                          refresh(() => v[e.key] = iso(d));
                      },
                      trailing:
                          v[e.key] == ''
                              ? null
                              : IconButton(
                                tooltip: 'Bỏ chọn ngày',
                                icon: const Icon(LucideIcons.x),
                                onPressed: () => refresh(() => v[e.key] = ''),
                              ),
                    )
                  else
                    TextFormField(
                      initialValue: v[e.key],
                      inputFormatters:
                          amountField(e.key)
                              ? [
                                TextInputFormatter.withFunction((old, next) {
                                  if (next.text.isEmpty) return next;
                                  if (hasCents) return parseAmount(next.text) == null ? old : next;
                                  if (next.text.length < old.text.length &&
                                      next.text.replaceAll('.', '') ==
                                          old.text.replaceAll('.', ''))
                                    return next;
                                  final raw = next.text.replaceAll('.', '');
                                  if (!RegExp(r'^\d{1,12}$').hasMatch(raw))
                                    return old;
                                  final grouped = digits(int.parse(raw));
                                  final tail =
                                      next.text
                                          .substring(
                                            next.selection.end.clamp(
                                              0,
                                              next.text.length,
                                            ),
                                          )
                                          .replaceAll('.', '')
                                          .length;
                                  int pos = grouped.length;
                                  for (var n = tail; n > 0 && pos > 0;) {
                                    if (grouped[--pos] != '.') n--;
                                  }
                                  return TextEditingValue(
                                    text: grouped,
                                    selection: TextSelection.collapsed(
                                      offset: pos,
                                    ),
                                  );
                                }),
                              ]
                              : null,
                      obscureText: secret(e.key),
                      autocorrect: !secret(e.key),
                      enableSuggestions: !secret(e.key),
                      autofillHints: !secret(e.key) ? null : e.key == 'password'
                          ? const [AutofillHints.password]
                          : const [AutofillHints.newPassword],
                      keyboardType:
                          e.key == 'apr' || hasCents && amountField(e.key)
                              ? const TextInputType.numberWithOptions(
                                decimal: true,
                              )
                              : numbers.contains(e.key)
                              ? TextInputType.number
                              : TextInputType.text,
                      decoration: InputDecoration(
                        labelText: e.value,
                        filled: true,
                        fillColor: bg,
                        suffixText: amountField(e.key) ? currencySymbol : null,
                      ),
                      onChanged: (x) => v[e.key] = x,
                    ),
                ],
                if (date)
                  ListTile(
                    contentPadding: EdgeInsets.zero,
                    title: Text(
                      fields.containsKey('statementBalance')
                          ? 'Hạn thanh toán'
                          : 'Ngày',
                    ),
                    trailing: Text(localDate(iso(chosen))),
                    leading: const Icon(LucideIcons.calendar),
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
                        secret(k)
                            ? v[k] as String
                            : v[k].toString().trim();
                    if (numbers.contains(k)) {
                      if (k == 'apr') {
                        final rate = double.tryParse(text.replaceAll(',', '.'));
                        if (rate == null ||
                            !rate.isFinite ||
                            rate < 0 ||
                            rate > 1000) {
                          refresh(
                            () =>
                                warning =
                                    'Nhập lãi suất năm từ 0 đến 1.000%, ví dụ 19,5.',
                          );
                          return;
                        }
                        clean[k] = rate;
                        continue;
                      }
                      final n = amountField(k) ? parseAmount(text) : int.tryParse(text.replaceAll('.', ''));
                      if (n == null ||
                          n < 0 ||
                          n > 999999999999 ||
                          n == 0 &&
                              ![
                                'interest',
                                'fee',
                                'principal',
                                'saved',
                                'minimum',
                                'minimumDue',
                                'postPayoutIncrement', 'withheldContribution',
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
                      if (text.isEmpty && k != 'note' && k != 'overdueDate' && k != 'goalDate') {
                        refresh(() => warning = 'Nhập ${fields[k]}.');
                        return;
                      }
                      clean[k] = text;
                    }
                  }
                  if (clean.containsKey('newPassword')) {
                    final size = utf8.encode(clean['newPassword']).length;
                    if (size < 12 || size > 72 || clean['newPassword'] == clean['password']) {
                      refresh(() => warning = 'Dùng mật khẩu khác, dài 12–72 byte.');
                      return;
                    }
                    if (clean.remove('repeatPassword') != clean['newPassword']) {
                      refresh(() => warning = 'Hai mật khẩu mới chưa khớp.');
                      return;
                    }
                  }
                  close();
                  run(() async {
                    if (custom != null) {
                      await custom(clean);
                    } else {
                      await b.edit((data) => apply(clean, chosen, data));
                      celebrate();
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
    'shareIndex', 'postPayoutIncrement', 'withheldContribution',
    'saved', 'target',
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
  void adjustPurchase(J data, J row, int delta) {
    if (row['cardId'] == null) return;
    final card = list(data, 'debts').firstWhere((d) => d['id'] == row['cardId']);
    final next = numOf(card['balance']) + delta;
    if (next < 0) throw 'Dư nợ thẻ sẽ âm. Hãy đối chiếu các khoản đã trả trước.';
    card['balance'] = next;
  }

  void entry({
    String name = '',
    int value = 0,
    bool income = false,
    DateTime? date,
    Event? old,
  }) {
    final refund = old?.raw['refundOf'] != null;
    final hasRefunds = old?.kind == 'transactions' &&
        b.items('transactions').any((r) => r['refundOf'] == old!.raw['id']);
    final shared = old != null && old.kind == 'transactions' &&
        b.items('receivables').any((r) => r['billId'] == old.raw['id']);
    final planned = old != null && !old.done;
    final k = planned ? 'cashPlans' : 'transactions';
    const none = '—';
    final wallets = old == null || planned || old.onCard || refund ? <String>[] : b.walletBalances(b.today, events).keys.toList();
    form(
      old == null ? 'Thêm giao dịch' : refund ? 'Sửa khoản hoàn' : shared ? 'Sửa phần của bạn' : 'Sửa giao dịch',
      {if (!refund) 'title': 'Tên giao dịch', 'amount': 'Số tiền', 'note': 'Ghi chú'},
      (v, d, data) {
        final plus = refund || v['type'] == 'Thu';
        final plan = v['state'] == 'Dự kiến';
        final target = old == null ? (plan ? 'cashPlans' : 'transactions') : k;
        final record = <String, dynamic>{
          ...?old?.raw,
          'id': old?.raw['id'] ?? id(),
          'amount': v['amount'],
          'note': v['note'],
          if (target == 'transactions') ...{
            'type': plus ? 'income' : 'expense',
            'category': refund ? old!.raw['category'] : v['title'],
            'date': iso(d),
          } else ...{
            'direction': plus ? 'in' : 'out',
            'title': v['title'],
            'dueDate': iso(d),
            'status': 'planned',
          },
        };
        if (v['wallet'] == none) {
          record.remove('wallet');
        } else if (v['wallet'] != null) {
          record['wallet'] = v['wallet'];
        }
        final rows = data[target] ??= [];
        if (old != null) {
          if (!planned) {
            final entries = list(data, 'transactions');
            final current = entries.where((r) => r['id'] == old.raw['id']).firstOrNull;
            if (jsonEncode(current) != jsonEncode(old.raw)) throw 'Giao dịch đã thay đổi.';
            final source = refund ? entries.firstWhere((r) => r['id'] == record['refundOf']) : record;
            final refunds = entries.where((r) => r['refundOf'] == source['id']);
            var returned = 0;
            for (final row in refunds) {
              final item = row['id'] == record['id'] ? record : row;
              if (source['type'] != 'expense' || item['date'].compareTo(source['date']) < 0) {
                throw 'Ngày hoàn tiền phải từ ngày chi trở đi.';
              }
              returned += numOf(item['amount']);
              item['category'] = source['category'];
            }
            if (returned > numOf(source['amount'])) throw 'Tổng hoàn vượt số tiền đã chi.';
          }
          if (shared) {
            for (final r in list(data, 'receivables').where((r) => r['billId'] == old.raw['id'])) {
              if (list(r, 'receipts').any((p) => p['date'].toString().compareTo(iso(d)) < 0)) {
                throw 'Ngày hóa đơn phải trước hoặc trùng ngày thu lại tiền.';
              }
              r['date'] = iso(d);
              r['note'] = 'Chia hóa đơn · ${record["category"]}';
              if (record['wallet'] == null) {
                r.remove('wallet');
              } else {
                r['wallet'] = record['wallet'];
              }
            }
          }
          adjustPurchase(data, old.raw, (refund ? -1 : 1) * (numOf(record['amount']) - old.value.abs()));
          rows.removeWhere((x) => x['id'] == old.raw['id']);
        }
        rows.add(record);
      },
      initial: {
        'title': old?.name ?? name,
        'amount': old?.value.abs() ?? (value == 0 ? '' : value),
        'note': old?.raw['note'] ?? '',
      },
      start: old == null ? date : DateTime.parse(old.day),
      options: {
        if (wallets.isNotEmpty)
          'wallet': {old?.raw['wallet'] as String? ?? none, none, ...wallets}.toList(),
        if (!refund) 'type': shared || hasRefunds || old?.onCard == true ? ['Chi'] :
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

  List<int> expenseAmounts(String text) {
    final amounts = mentionedAmounts(text);
    if (hasCents) return amounts;
    // Chỉ kế thừa đơn vị nghìn khi câu kết bằng một khoản chi rõ ràng.
    final short = RegExp(r'(?:^|\s)(?:hết|tốn|mất|giá|chi|trả)\s+([1-9]\d{0,2})[.!]?$').firstMatch(text);
    if (short != null && amounts.isNotEmpty &&
        RegExp(r'\d\s*(?:nghìn|ngàn|k)(?:\s|[,;])').hasMatch(text.substring(0, short.start + 1))) {
      amounts.add(int.parse(short[1]!) * 1000);
    }
    return amounts;
  }

  List<int> mentionedAmounts(String query) {
    if (hasCents) return [for (final amount in centAmounts(query)) amount.value];
    final moneyPattern = RegExp(
      r'(?:^|[^0-9.,])(\d{1,3}(?:[.,]\d{3})+|\d+[.,]\d{1,2}(?=\s*(?:tr|triệu|k|nghìn|ngàn))|\d+)\s*(nghìn|ngàn|triệu|tr|k|đồng|vnd|đ|₫)?(?![a-z0-9])',
    );
    final amounts = <int>[];
    for (final match in moneyPattern.allMatches(query)) {
      final part = match[1]!;
      final n = RegExp(r'[.,]\d{1,2}$').hasMatch(part)
          ? double.tryParse(part.replaceAll(',', '.'))
          : int.tryParse(part.replaceAll(RegExp('[.,]'), ''));
      if (n == null || (match[2] == null && n < 1000)) continue;
      final scale = switch (match[2]) {
        'ngàn' || 'nghìn' || 'k' => 1000,
        'tr' || 'triệu' => 1000000,
        _ => 1,
      };
      amounts.add((n * scale).round());
    }
    return amounts;
  }

  Event transactionEvent(J x) => Event(
      x['date'],
      transactionTitle(x),
      numOf(x['amount']) * (x['type'] == 'income' ? 1 : -1),
      true,
      'transactions',
      x,
    );

  void chooseDeletion(String query) {
    final generation = b.sessionGeneration, revision = b.revision;
    final linked =
        b.items('cashPlans').map((x) => x['linkedTransactionId']).toSet();
    final rows =
        b
            .items('transactions')
            .where((x) => x['id'] != null && !linked.contains(x['id']))
            .toList()
          ..sort((a, b) => (b['date'] as String).compareTo(a['date']));
    final previous = chat.isEmpty ? '' : chat.last.toLowerCase();
    final consent = RegExp(
      r'^(?:(?:tôi|em|mình|anh|chị) )?(?:cho phép|đồng ý|xác nhận) (?:xóa|xoá|xoa)[.! ]*$',
    ).hasMatch(query);
    if (consent &&
        !previous.startsWith('bạn · ') &&
        RegExp('xóa|xoá').hasMatch(previous)) {
      query = previous.replaceAll('**', '');
    }
    final amounts = mentionedAmounts(query);
    final owed = <String,int>{};
    for (final r in b.items('receivables')) {
      if (r['billId'] case final String id) {
        owed[id] = (owed[id] ?? 0) + numOf(r['amount']);
      }
    }
    final billOnly = RegExp(r'đã chia|chia (?:hóa|hoá) đơn').hasMatch(query);
    if (billOnly && owed.isNotEmpty) rows.removeWhere((x) => !owed.containsKey(x['id']));
    final candidates =
        rows
            .where(
              (x) => amounts.isEmpty || amounts.contains(numOf(x['amount'])) ||
                  amounts.contains(numOf(x['amount']) + (owed[x['id']] ?? 0)),
            )
            .toList();
    final named =
        candidates
            .where(
              (x) => [x['category'], x['note']].any(
                (v) =>
                    v is String &&
                    v.trim().isNotEmpty &&
                    query.contains(v.trim().toLowerCase()),
              ),
            )
            .toList();
    final choices = named.isEmpty ? candidates : named;
    if (choices.length == 1 && (named.isNotEmpty || amounts.length == 1)) {
      confirmDeletion(transactionEvent(choices.single));
      return;
    }
    sheet('Chọn giao dịch cần xóa', [
      txt(
        choices.isEmpty
            ? 'Không có giao dịch có thể xóa.'
            : 'Chưa xóa khoản nào. Chọn một khoản để xác nhận.',
        14,
        muted,
      ),
      if (choices.isNotEmpty)
        ConstrainedBox(
          constraints: BoxConstraints(
            maxHeight: MediaQuery.sizeOf(page).height * .55,
          ),
          child: ListView.builder(
            shrinkWrap: true,
            itemCount: choices.length,
            itemBuilder: (_, i) {
              final x = choices[i];
              final amount =
                  numOf(x['amount']) * (x['type'] == 'income' ? 1 : -1);
              return ListTile(
                contentPadding: EdgeInsets.zero,
                title: Text(x['category']),
                subtitle: Text(
                  [
                    localDate(x['date']),
                    if ((x['note'] ?? '') != '') x['note'],
                  ].join(' · '),
                ),
                trailing: txt(
                  signed(amount),
                  14,
                  amount > 0 ? incomeColor : red,
                ),
                onTap: () {
                  close();
                  if (generation != b.sessionGeneration ||
                      revision != b.revision)
                    return;
                  confirmDeletion(transactionEvent(x));
                },
              );
            },
          ),
        ),
    ]);
  }

  int currentDebt(J debt) => b.paymentsThrough(iso(b.today)).balances[debt['id']] ?? numOf(debt['balance']);

  void confirmDeletion(Event e) {
    final future = e.day.compareTo(iso(b.today)) > 0;
    if (e.kind == 'transactions' && b.items('transactions').any((t) => t['refundOf'] == e.raw['id'])) {
      ScaffoldMessenger.of(page).showSnackBar(const SnackBar(content: Text('Cần xóa khoản hoàn liên kết trước khi xóa khoản chi gốc.')));
      return;
    }
    final generation = b.sessionGeneration, revision = b.revision;
    final shares = e.kind != 'transactions' ? <J>[] : b.items('receivables')
        .where((r) => r['billId'] == e.raw['id']).toList();
    if (shares.any((r) => list(r, 'receipts').isNotEmpty)) {
      ScaffoldMessenger.of(page).showSnackBar(const SnackBar(content: Text('Đã có tiền thu lại. Hãy đối chiếu trước khi xóa hóa đơn.')));
      return;
    }
    final owed = total(shares.map((r) => numOf(r['amount'])));
    sheet('Xác nhận xóa', [
      if (e.debt case final debt?) ...[
        box(Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
          txt(e.name, 16, ink, FontWeight.w600),
          gap(6),
          row(txt(localDate(e.day), 14, muted), fit(cash(-e.value), 19)),
          gap(4),
          txt(paymentParts(e), 13, muted),
        ]), color: bg),
        gap(),
        txt('Dư nợ sau khi xóa: ${cash(currentDebt(debt) + (future ? 0 : numOf(e.raw["principal"])))}', 15, ink, FontWeight.w600),
        txt('Chỉ xóa lần trả trong sổ. Không hoàn tác giao dịch ngân hàng.', 13, muted),
      ],
      if (e.loan case final loan?) ...[
        box(Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
          txt('Lần thu từ ${loan["borrower"]}', 16, ink, FontWeight.w600),
          gap(6),
          row(txt(localDate(e.day), 14, muted), fit(cash(e.value), 19)),
          gap(4),
          txt(loan['origin'] == 'opening' ? 'Nợ từ trước' : 'Khoản ${loan["billId"] == null ? "cho vay" : "chia hóa đơn"} ngày ${localDate(loan["date"])}', 13, muted),
        ]), color: bg),
        gap(),
        txt('Gốc còn phải thu sau khi xóa: ${cash(left(loan) + (future ? 0 : numOf(e.raw["amount"])))}', 15, ink, FontWeight.w600),
        if (!future && numOf(e.raw['interest']) > 0)
          txt('Thu nhập từ lãi giảm ${cash(numOf(e.raw["interest"]))}.', 13, muted),
        gap(8),
      ],
      if (shares.isNotEmpty) ...[
        txt('Xóa cả hóa đơn ${cash(owed - e.value)}', 18, ink, FontWeight.w700),
        txt(e.onCard ? 'Giảm dư nợ thẻ. Tiền mặt không đổi.' : 'Hoàn lại số tiền vào số dư theo sổ.', 13, muted),
        gap(8),
        for (final r in shares)
          txt('Bỏ khoản phải thu từ ${r["borrower"]}: ${cash(numOf(r["amount"]))}', 14, ink),
        gap(8),
        txt('Phần của bạn', 13, muted),
      ],
      if (e.loan == null && e.debt == null) box(
        Row(
          children: [
            transactionIcon(e),
            const SizedBox(width: 12),
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  title(e.name),
                  txt(localDate(e.day), 13, muted),
                  if ((e.raw['note'] ?? '') != '')
                    txt(e.raw['note'], 13, muted),
                ],
              ),
            ),
            const SizedBox(width: 8),
            Flexible(
              child: fit(e.transfer ? cash(e.displayAmount) : signed(e.value), 18, e.transfer ? ink : e.value < 0 ? red : incomeColor),
            ),
          ],
        ),
        color: bg,
      ),
      gap(),
      Row(
        children: [
          Expanded(
            child: OutlinedButton(onPressed: close, child: const Text('Hủy')),
          ),
          const SizedBox(width: 12),
          Expanded(
            child: FilledButton.icon(
              style: FilledButton.styleFrom(
                backgroundColor: const Color(0xffbd3146),
                foregroundColor: Colors.white,
              ),
              icon: const Icon(LucideIcons.trash2, size: 19),
              label: const Text('Xóa'),
              onPressed: () {
                close();
                if (generation != b.sessionGeneration) return;
                run(() async {
                  if (revision != b.revision)
                    throw 'Sổ đã thay đổi. Hãy chọn lại giao dịch.';
                  await b.edit((data) {
                    final rows = e.loan == null
                        ? data[e.kind] as List
                        : list(receiptOwner(data, e.loan!), 'receipts');
                    final index = rows.indexWhere(
                      (x) => x['id'] == e.raw['id'],
                    );
                    if (index < 0 ||
                        jsonEncode(rows[index]) != jsonEncode(e.raw))
                      throw 'Giao dịch đã thay đổi.';
                    if (shares.isNotEmpty) {
                      (data['receivables'] as List).removeWhere((r) => r['billId'] == e.raw['id']);
                    }
                    if (e.debt case final debt?) {
                      final current = paymentOwner(data, debt);
                      current['balance'] = numOf(current['balance']) + numOf(e.raw['principal']);
                    }
                    if (e.onCard) adjustPurchase(data, e.raw, e.value - owed);
                    rows.removeAt(index);
                  });
                  if (mounted && generation == b.sessionGeneration) {
                    ScaffoldMessenger.of(page).showSnackBar(
                      const SnackBar(content: Text('Đã xóa giao dịch.')),
                    );
                  }
                });
              },
            ),
          ),
        ],
      ),
    ]);
  }

  Widget scheduleActions(Event e) {
    final group = e.kind == 'phuongGroups';
    final received = group && e.value >= 0;
    void record() {
      if (group) {
        phuongEntry(e.raw, received ? 'payout' : 'contribution', null, e);
        return;
      }
      final statement = list(e.raw, 'cardStatements').where((s) => s['dueDate'] == e.day).firstOrNull;
      debtPayment(e.raw, scheduled: e, statement: statement, rollover: statement?['method'] == 'rollover');
    }
    final revision = b.revision, generation = b.sessionGeneration;
    void open(VoidCallback fn) {
      close();
      if (revision != b.revision || generation != b.sessionGeneration) {
        ScaffoldMessenger.of(page).showSnackBar(const SnackBar(content: Text('Sổ đã thay đổi. Bạn chọn lại kỳ nhé.')));
        return;
      }
      fn();
    }
    return Padding(padding: const EdgeInsets.symmetric(vertical: 10), child: Column(children: [
      button(received ? 'Đã lĩnh' : group ? 'Đã góp' : 'Đã thanh toán', () => open(record)),
      if (!b.demo) SizedBox(width: double.infinity, child: OutlinedButton.icon(
        icon: const Icon(LucideIcons.messageCircle, size: 18),
        label: const Text('Chat với Cú'),
        onPressed: () => open(() => startTool(group ? 'record_phuong_entry' : 'record_debt_payment', e.raw, e)),
      )),
    ]));
  }

  void showEvent(Event e) {
    if (Navigator.canPop(page)) close();
    if (e.kind == 'phuongGroups') {
      phuongHistory(e.raw, e);
      return;
    }
    if (e.marker) {
      manage(e.kind, e.raw);
      return;
    }
    final editable =
        ['transactions', 'cashPlans'].contains(e.kind) &&
        !b
            .items('cashPlans')
            .any((x) => x['linkedTransactionId'] == e.raw['id']);
    final shares = e.kind == 'transactions' ? b.items('receivables')
        .where((r) => r['billId'] == e.raw['id']).toList() : <J>[];
    final series = e.kind == 'cashPlans' ? e.raw['seriesId'] : null;
    final following = series == null ? <J>[] : b.items('cashPlans').where((p) =>
        p['seriesId'] == series && p['status'] == 'planned' &&
        (p['dueDate'] as String).compareTo(e.day) >= 0).toList();
    final revision = b.revision, generation = b.sessionGeneration;
    final pendingDebt = e.kind == 'debts' && !e.done && e.value < 0;
    final overdue = needsPaying(e) && e.day.compareTo(iso(b.today)) < 0;
    final estimate = e.estimated;
    final note = (e.raw['note'] ?? '').toString().trim();
    sheet(paymentName(e.name), [
      if (shares.isNotEmpty) ...[
        txt('Tổng hóa đơn ${cash(total(shares.map((r) => numOf(r["amount"]))) - e.value)}', 17, ink, FontWeight.w700),
        for (final r in shares)
          action(r['borrower'], LucideIcons.handshake, () => loanHistory(r),
              left(r) == 0 ? 'Đã thu đủ' : 'Còn phải thu ${cash(left(r))}'),
        txt('Phần của bạn', 13, muted),
      ],
      if (series != null) txt('Lịch định kỳ · Còn ${following.length} kỳ từ ${localDate(e.day)}', 13, muted),
      if (pendingDebt || estimate) ...[
        box(Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
          Row(children: [
            Icon(LucideIcons.calendarClock, color: design.accent, size: 19),
            const SizedBox(width: 7),
            Expanded(child: txt(estimate ? 'Dự phòng tạm tính' : overdue ? 'Quá hạn · Chưa ghi nhận trả' : 'Dự kiến trả', 14, overdue ? red : design.accent, FontWeight.w600)),
          ]),
          gap(8),
          fit(cash(e.value.abs()), 28, ink),
          gap(5),
          txt('${estimate ? "Mốc dự kiến" : "Ngày trả theo lịch"} · ${localDate(e.day)}', 14, muted),
          if (estimate) ...[
            gap(8),
            txt('Chưa xác minh ngày và số tiền phải trả. Chưa tính vào chi tiêu.', 13, muted),
          ],
        ]), color: design.accent.withAlpha(14)),
        if (estimate && !b.demo)
          action('Đối chiếu với Cú', LucideIcons.clipboardCheck,
              () => chatBalance('Đối chiếu lịch trả ${paymentName(e.name)} kỳ ${localDate(e.day)}. Ngày và số tiền thực tế là '),
              'Nhập thông tin hoặc gửi ảnh lịch trả'),
        if (pendingDebt) ...[
          gap(14),
          Row(children: [
            Expanded(child: txt('Dư nợ hiện tại', 14, muted)),
            Flexible(child: fit(cash(currentDebt(e.raw)), 16, ink)),
          ]),
          gap(8),
          rateBadge(e.raw),
          ...debtCosts(e.raw, b.paymentsThrough(iso(b.today)).paid, detail: false),
          if (!estimate) scheduleActions(e),
          action('Xem lịch sử trả nợ', LucideIcons.history, () => sheet(paymentName(e.name), [
            ...debtCosts(e.raw, b.paymentsThrough(iso(b.today)).paid, detail: true),
            ...paymentHistory(e.raw),
          ])),
        ],
      ] else box(
        Center(
          child: Column(
            children: [
              transactionIcon(e),
              gap(8),
              if (e.transfer) ...[
                fit(cash(e.displayAmount), 30, ink),
                gap(6),
                txt(e.value == 0 ? 'Chuyển nội bộ · Số dư không đổi' : 'Phí ${cash(-e.value)} · Chỉ phí tính vào chi tiêu', 13, muted),
                gap(8),
                fit('${e.raw["from"]}  ${signed(e.value - e.displayAmount)}', 15, ink),
                fit('${e.raw["to"]}  ${signed(e.displayAmount)}', 15, ink),
              ] else
                fit(signed(e.value), 30, e.value > 0 ? incomeColor : red),
              if (e.onCard)
                txt('${paymentSource(e.raw)} · Tiền mặt không đổi', 13, muted),
              if (e.debt case final debt?) ...[
                txt(paymentParts(e), 14, muted),
                gap(6),
                rateBadge({...debt, 'balance': currentDebt(debt)}),
              ],
              if (e.kind == 'receipts' && numOf(e.raw['interest']) > 0)
                fit('Gốc ${cash(numOf(e.raw["amount"]))} · Lãi ${cash(numOf(e.raw["interest"]))}', 14, muted),
              gap(6),
              txt(
                '${localDate(e.day)} · ${e.done && e.day.compareTo(iso(b.today)) > 0
                    ? "Ngày tương lai · Chưa tính vào sổ hôm nay"
                    : e.done
                    ? "Đã ghi nhận"
                    : e.value > 0
                    ? "Chờ thu"
                    : "Cần trả"}',
                14,
                muted,
              ),
            ],
          ),
        ),
        color: bg,
      ),
      if (!hide && e.raw['originalAmount'] != null)
        txt('Số tiền gốc: ' + originalLabel(e.raw), 14, muted),
      if (!hide && note.isNotEmpty)
        if (pendingDebt || estimate || note.length > 120)
          ExpansionTile(
            tilePadding: EdgeInsets.zero,
            title: txt('Ghi chú', 15, ink, FontWeight.w600),
            children: [SelectableText(note, style: TextStyle(fontSize: 14, height: 1.5, color: muted))],
          )
        else ...[gap(), txt(note)],
      gap(),
      if (e.kind == 'cashPlans' && !estimate)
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
      if (e.kind == 'transactions' && e.raw['type'] == 'expense' && !b.demo)
        refundAction(e),
      if (e.debt case final debt?)
        action('Sửa lần trả', LucideIcons.pencil, () => debtPayment(debt, old: e.raw),
            'Dư nợ hiện tại ${cash(currentDebt(debt))}'),
      if (e.loan case final loan?)
        action('Sửa lần thu', LucideIcons.pencil, () => loanReceipt(loan, old: e.raw),
            loan['origin'] == 'opening' ? 'Nợ từ trước' : 'Khoản ngày ${localDate(loan["date"])}'),
      if (e.transfer)
        action('Sửa chuyển nội bộ', LucideIcons.pencil, () {
          form('Sửa chuyển nội bộ', {'from':'Từ ví', 'to':'Đến ví', 'amount':'Số tiền chuyển', 'fee':'Phí'}, (v, date, data) {
            if (v['from'].toLowerCase() == v['to'].toLowerCase()) throw 'Chọn hai ví khác nhau.';
            if (iso(date).compareTo(iso(b.today)) > 0) throw 'Chỉ ghi lần chuyển đã thực hiện.';
            final row = list(data, 'transfers').firstWhere((x) => x['id'] == e.raw['id']);
            if (jsonEncode(row) != jsonEncode(e.raw)) throw 'Giao dịch đã thay đổi.';
            row.addAll({...v, 'date':iso(date)});
          }, initial:e.raw, start:DateTime.parse(e.day));
        }),
      if (editable)
        action(shares.isNotEmpty ? 'Sửa phần của bạn' : series == null ? 'Chỉnh sửa' : 'Sửa riêng kỳ này', LucideIcons.pencil, () => entry(old: e)),
      if (following.length > 1)
        action('Hủy từ kỳ này trở đi', LucideIcons.trash2, () async {
          final ok = await showDialog<bool>(context: page, builder: (context) => AlertDialog(
            title: Text('Hủy ${following.length} kỳ dự kiến?'),
            content: Text('${e.name} từ ${localDate(e.day)}. Các kỳ đã thu hoặc trả vẫn giữ nguyên.'),
            actions: [
              TextButton(onPressed: () => Navigator.pop(context), child: const Text('Quay lại')),
              TextButton(onPressed: () => Navigator.pop(context, true), child: Text('Xác nhận hủy', style: TextStyle(color: red))),
            ],
          ));
          if (ok != true || !mounted || b.sessionGeneration != generation) return;
          close();
          run(() => b.edit((data) {
            if (revision != b.revision) throw 'Lịch đã thay đổi. Hãy chọn lại kỳ.';
            final ids = following.map((p) => p['id']).toSet();
            for (final p in list(data, 'cashPlans')) {
              if (ids.contains(p['id']) && p['status'] == 'planned') p['status'] = 'cancelled';
            }
          }));
        }),
      if (e.kind == 'phuongEntries')
        for (final g in b.items('phuongGroups').where((g) => g['id'] == e.raw['groupId']))
          action('Sửa kỳ phường', LucideIcons.pencil, () => phuongEntry(g, e.raw['kind'], e.raw)),
      if (editable || e.transfer || e.loan != null || e.debt != null || e.kind == 'phuongEntries')
        action(
          e.debt != null ? 'Xóa lần trả' : e.loan != null ? 'Xóa lần thu' : shares.isNotEmpty ? 'Xóa cả hóa đơn' : series == null ? 'Xóa giao dịch' : 'Xóa riêng kỳ này',
          LucideIcons.trash2,
          () => confirmDeletion(e),
        ),
      if (pendingDebt && estimate)
        action('Nhập thanh toán thủ công', LucideIcons.pencil, () => manage(e.kind, e.raw))
      else if (!pendingDebt && modulesMap.containsKey(e.kind))
        action('Quản lý', LucideIcons.folder, () => module(e.kind)),
      action(
        'Xem trên lịch',
        LucideIcons.calendarDays,
        () => select(DateTime.parse(e.day)),
      ),
    ]);
  }

  void investments() {
    final groups = <String, List<J>>{};
    for (final row in b.items('investments')) {
      (groups[row['name']] ??= []).add(row);
    }
    void ask(String text) {close(); chatBalance(text);}
    Widget position(String name, List<J> rows) {
      int capital = 0, remaining = 0, received = 0, fees = 0;
      final history = <Widget>[];
      for (final x in rows) {
        final amount = numOf(x['amount']);
        final op = x['operation'];
        var detail = '';
        if (op == 'invest' || op == 'opening') {
          capital += amount;
          remaining += amount;
        } else if (op == 'fee') {
          fees += amount;
        } else {
          received += amount;
          final principal = (amount - numOf(x['interest'])).clamp(0, remaining).toInt();
          remaining -= principal;
          if (capital > 0) {
            detail = 'Hoàn vốn ${cash(principal)} · Lãi ${cash(amount - principal)}';
          }
          if (op == 'close') {
            if (remaining > 0) detail += ' · Mất vốn ${cash(remaining)}';
            remaining = 0;
          }
        }
        history.add(ListTile(
          contentPadding: EdgeInsets.zero,
          title: Text('${investmentTitle(x)} · ${cash(amount)}'),
          subtitle: Text([localDate(x['date']), x['wallet'], detail, x['note']]
              .whereType<String>().where((s) => s.isNotEmpty).join(' · ')),
        ));
      }
      final closed = rows.last['operation'] == 'close';
      final result = received - capital + remaining - fees;
      final rate = capital == 0 || hide ? '' : ' (${(100 * result / capital).toStringAsFixed(2).replaceAll('.', ',')}%)';
      return box(Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
        txt(name, 18, ink, FontWeight.w700),
        txt(closed ? 'Đã kết thúc' : capital == 0 ? 'Chưa rõ vốn' :
            remaining == 0 ? 'Đã hoàn vốn' : 'Vốn chưa thu hồi ${cash(remaining)}', 14, muted),
        gap(8),
        txt('Đã bỏ ${capital == 0 ? '—' : cash(capital)} · Đã nhận ${cash(received)}', 14, ink),
        if (fees > 0) txt('Phí trả riêng ${cash(fees)}', 14, muted),
        if (capital > 0) txt('${result < 0 ? 'Lỗ' : 'Lãi'} lũy kế ${cash(result.abs())}$rate',
            16, result < 0 ? red : incomeColor, FontWeight.w700),
        if (!closed) Wrap(children: [
          TextButton(onPressed: () => ask('Thu hồi $name '), child: const Text('Thu hồi')),
          TextButton(onPressed: () => ask('Đầu tư thêm vào $name '), child: const Text('Bỏ thêm')),
          TextButton(onPressed: () => ask('Kết thúc khoản đầu tư $name, nhận thêm '), child: const Text('Kết thúc')),
        ]),
        ExpansionTile(tilePadding: EdgeInsets.zero, title: const Text('Lịch sử'),
          children: [...history.reversed, TextButton(
            onPressed: () => ask('Hoàn tác lần ghi đầu tư gần nhất của $name'),
            child: const Text('Hoàn tác lần gần nhất'))]),
      ]));
    }
    sheet('Đầu tư', [
      if (groups.isEmpty) txt('Chưa có khoản đầu tư. Có thể nhờ Cú chuyển giao dịch cũ thành vốn.', 14, muted),
      for (final g in groups.entries) ...[position(g.key, g.value), gap()],
      button('Thêm khoản đầu tư', () => ask('Đầu tư ')),
      action('Ghi tiền thu hồi', LucideIcons.arrowDownLeft, () => ask('Thu hồi khoản đầu tư ')),
    ]);
  }

  void savingsGoals() {
    final goals = b.items('savingsGoals');
    final saved = total(goals.map((g) => numOf(g['saved'])));
    final balance = b.cash(b.today, events);
    sheet('Mục tiêu tiết kiệm', [
      txt('Đã dành riêng', 13, muted),
      fit(cash(saved), 26, ink),
      txt('Vẫn nằm trong số dư, không tính vào tiền có thể chi. Tách riêng với dự phòng.', 13, muted),
      if (balance != null && saved > balance && !hide)
        txt('Đã dành vượt số dư ' + cash(saved - balance), 13, red),
      for (final g in goals) ...[
        gap(12),
        tap(
          box(Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
            Row(children: [
              Expanded(child: txt(g['name'], 16, ink, FontWeight.w700)),
              const Icon(LucideIcons.chevronRight),
            ]),
            if (!hide) ...[
              gap(8),
              ExcludeSemantics(
                child: LinearProgressIndicator(
                  value: (g['saved'] / g['target']).clamp(0.0, 1.0).toDouble(),
                  minHeight: 8, color: incomeColor, backgroundColor: line,
                  borderRadius: BorderRadius.circular(8),
                ),
              ),
              gap(8),
              txt(cash(numOf(g['saved'])) + ' / ' + cash(numOf(g['target'])), 14, ink),
              if (g['saved'] >= g['target'])
                txt('Đã đạt mục tiêu', 13, incomeColor)
              else
                txt('Còn thiếu ' + cash(numOf(g['target']) - numOf(g['saved'])), 13, muted),
            ],
            if (g['dueDate'] != null)
              txt('Hạn ' + localDate(g['dueDate']), 13,
                  !hide && g['saved'] < g['target'] && g['dueDate'].compareTo(iso(b.today)) < 0 ? red : muted),
          ])),
          () {close(); manageGoal(g);},
        ),
      ],
      gap(),
      button('Tạo mục tiêu với Cú', () {close(); chatBalance('Tạo mục tiêu tiết kiệm ');}),
      if (goals.isNotEmpty)
        action('Xem tiến độ với Cú', LucideIcons.piggyBank, () => chatBalance('Tiến độ tiết kiệm của tôi')),
    ]);
  }

  void categories() => load(() async {
    final generation = b.sessionGeneration, owner = b.userId;
    final data = await b.api('state?view=categories&owner=$owner');
    if (!mounted || !b.isReminderSession(generation, owner)) return;
    final groups = list(data, 'defaults');
    final catalog = <J>[
      for (final group in groups) ...[
        {'kind':group['kind'],'name':group['name'],'path':[group['name']], 'standard':true},
        for(final item in (group['items'] as List? ?? const []))
          {'kind':group['kind'],'name':'${group["name"]} > $item','path':[group['name'],item],'standard':true},
      ],
    ];
    for (final row in list(data, groups.isEmpty ? 'categories':'personal')) {
      if (catalog.any((c)=>c['kind']==row['kind'] && c['name'].toString().toLowerCase()==row['name'].toString().toLowerCase())) continue;
      catalog.add(row);
    }
    var kind = 'expense', query = '';
    var limit = 40;
    final expanded = <String>{};
    String getKind() => kind == 'expense' ? 'chi' : 'thu';
    void createGroup([String parent = '']) {
      close();
      chatBalance('Tạo danh mục ${getKind()} ${parent.isEmpty ? '' : '$parent > '}');
    }
    void manage(J row) {
      close();
      final name = row['name'] as String;
      if(kind=='debt'){chatBalance('Tôi muốn ghi $name ');return;}
      final group = 'danh mục ${getKind()} $name';
      if (row['archived'] == true) {
        chatBalance('Khôi phục $group');
        return;
      }
      sheet(name, [
        if(kind=='expense' && !hide)
          action('Xem chi tiêu theo ngày',LucideIcons.calendarDays,
            ()=>categoryDays(name,events.where((e)=>e.spent!=0 && inCategory(e.spendingCategory,name))),
            'Tất cả thời gian · gồm cả mục con'),
        action('Ghi với Cú', LucideIcons.messageCircle, () => chatBalance('Ghi ${getKind()} vào danh mục $name, số tiền ')),
        action('Thêm nhóm con', LucideIcons.plus,
            () => chatBalance('Tạo $group > ')),
        if(row['standard']!=true) ...[
        if(catalog.any((r)=>r['kind']==kind && (r['name'] as String).startsWith('$name > ')))
          action('Đổi cả nhánh',LucideIcons.pencil,()=>chatBalance('Đổi tên cả nhánh $group gồm tất cả nhóm con thành ')),
        action('Đổi tên', LucideIcons.pencil, () => chatBalance('Đổi tên $group thành ')),
        action('Gộp vào nhóm khác', LucideIcons.messageCircle, () => chatBalance('Gộp $group vào ')),
        action('Lưu trữ', LucideIcons.folder, () => chatBalance('Lưu trữ $group'),
            'Ngừng ghi mới, giữ lịch sử'),
        ],
      ]);
    }

    sheet('Danh mục thu chi', [
      StatefulBuilder(builder: (context, refresh) {
        final roots = <String, _CategoryNode>{};
        for (final row in catalog) {
          if (row['kind'] != kind) continue;
          final path = (row['path'] as List).cast<String>();
          if (path.isEmpty || !_unaccented(path.join(' ')).contains(query)) continue;
          var children = roots;
          for (final (i, part) in path.indexed) {
            final node = children.putIfAbsent(part.toLowerCase(), () => _CategoryNode(part));
            children = node.children;
            if (i == path.length - 1) node.entries.add(row);
          }
        }

        Iterable<Widget> tree(Map<String, _CategoryNode> children, String parent, int depth) sync* {
          for (final node in children.values) {
            final name = node.name;
            final path = parent.isEmpty ? name : '$parent > $name';
            final branch = node.children.isNotEmpty;
            final open = branch && (query.isNotEmpty || expanded.contains(path));
            final row = node.entries.length == 1 ? node.entries.first : null;
            final archived = row?['archived'] == true;
            void toggle() => refresh(() {
              if (!expanded.remove(path)) expanded.add(path);
            });
            if (groups.isNotEmpty && depth == 0) {
              yield Padding(padding:const EdgeInsets.only(bottom:12),child:box(Column(
                crossAxisAlignment:CrossAxisAlignment.stretch,
                children:[
                  Row(children:[
                    categoryBadge(path, size: 36),
                    const SizedBox(width:10),
                    Expanded(child:TextButton(
                      style:TextButton.styleFrom(alignment:Alignment.centerLeft,padding:EdgeInsets.zero),
                      onPressed:row==null ? null : ()=>manage(row),
                      child:txt(name,16,archived?muted:ink,FontWeight.w700))),
                    if(kind!='debt' && !archived)
                      IconButton(tooltip:'Thêm hạng mục con vào $name',onPressed:()=>createGroup(path),
                        icon:Icon(LucideIcons.plus,color:green))
                    else const Icon(LucideIcons.chevronRight,size:18),
                  ]),
                  if(branch) Wrap(spacing:6,runSpacing:6,children:[
                    for(final child in node.children.values)
                      ActionChip(
                        label:Text(child.name,softWrap:true),
                        onPressed:child.entries.isEmpty ? ()=>createGroup('$path > ${child.name}') : ()=>manage(child.entries.last),
                        avatar:categoryBadge('$path > ${child.name}', size: 22),
                      ),
                  ]),
                  if(branch && node.children.values.any((c)=>c.children.isNotEmpty)) ...[
                    for(final child in node.children.values)
                      if(child.children.isNotEmpty) ...[
                        gap(8),
                        txt(child.name,13,muted,FontWeight.w600),
                        ...tree(child.children,'$path > ${child.name}',1),
                      ],
                  ],
                ],
              )));
              continue;
            }
            yield Padding(
              padding: EdgeInsets.only(left: math.min(depth, 4) * 14.0),
              child: ListTile(
                contentPadding: EdgeInsets.zero,
                minLeadingWidth: 24,
                leading: branch ? Icon(open ? LucideIcons.chevronDown : LucideIcons.chevronRight, color: archived ? muted : green, size: 22) : categoryBadge(path),
                title: txt(name, 15, archived ? muted : ink, branch ? FontWeight.w700 : FontWeight.w500),
                subtitle: archived ? txt('Đã lưu trữ · Khôi phục với Cú', 12, muted) : null,
                onTap: branch && query.isEmpty ? toggle : row == null ? null : () => manage(row),
                trailing: branch
                    ? IconButton(
                        tooltip: row == null ? 'Thêm nhóm con vào $name' : 'Quản lý $name',
                        icon: Icon(row == null ? LucideIcons.plus : LucideIcons.pencil, size: 19),
                        onPressed: () => row == null ? createGroup(path) : manage(row))
                    : const Icon(LucideIcons.chevronRight, size: 18),
              ),
            );
            if (node.entries.length > 1) {
              for (final entry in node.entries) {
                yield ListTile(title: Text(entry['name']), onTap: () => manage(entry));
              }
            }
            if (open) yield* tree(node.children, path, depth + 1);
          }
        }

        return Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
          Row(children: [
            for (final k in ['expense', 'income', if(groups.isNotEmpty) 'debt'])
              Expanded(child: Padding(
                padding: const EdgeInsets.symmetric(horizontal: 3),
                child: ChoiceChip(
                  showCheckmark: false,
                  labelStyle: TextStyle(fontFamily: 'Roboto', color: kind == k ? green : ink, fontWeight: FontWeight.w700),
                  label: Center(child: Text(groups.isEmpty ? '${k == 'expense' ? 'Chi' : 'Thu'} · ${catalog.where((r) => r['kind'] == k).length}' : const {'expense':'Chi tiêu','income':'Thu tiền','debt':'Vay nợ'}[k]!,textAlign:TextAlign.center)),
                  selected: kind == k,
                  onSelected: (_) => refresh(() {kind = k; query='';}),
                ),
              )),
          ]),
          gap(8),
          TextField(key:ValueKey(kind),
            decoration: const InputDecoration(
              prefixIcon: Icon(LucideIcons.search), hintText: 'Tìm danh mục'),
            onChanged: (s) => refresh(() => query = _unaccented(s.trim())),
          ),
          gap(),
          if(kind!='debt') FilledButton.icon(
            onPressed: () => createGroup(),
            icon: const Icon(LucideIcons.plus),
            label: Text('Tạo danh mục ${getKind()} với Cú'),
          ),
          gap(8),
          if (roots.isEmpty)
            Padding(padding: const EdgeInsets.symmetric(vertical: 20),
              child: txt(query.isEmpty ? 'Chưa có danh mục ${getKind()}. Bạn có thể tạo trước khi ghi giao dịch.' : 'Không tìm thấy danh mục.', 14, muted)),
          ...tree(roots, '', 0).take(limit),
          if (tree(roots, '', 0).skip(limit).isNotEmpty)
            TextButton(onPressed: () => refresh(() => limit += 40), child: const Text('Xem thêm')),
        ]);
      }),
    ]);
  });

  String periodName(J budget) => budget['period'] == 'day' ? 'ngày' : 'tuần';

  void managePeriodBudget(J budget) {
    final revision = b.revision, generation = b.sessionGeneration;
    final name = budget['category'] as String, unit = periodName(budget);
    J current(J d) {
      if (revision != b.revision || generation != b.sessionGeneration) {
        throw 'Sổ đã thay đổi, hãy mở lại ngân sách.';
      }
      return list(d, 'periodBudgets').singleWhere((x) =>
          x['category'] == name && x['period'] == budget['period']);
    }
    sheet('$name · mỗi $unit', [
      if (!b.demo)
        action('Hỏi Cú còn bao nhiêu', LucideIcons.messageCircle,
            () => chatBalance('Ngân sách $name ${unit == 'ngày' ? 'hôm nay' : 'tuần này'} còn bao nhiêu?')),
      action('Sửa hạn mức', LucideIcons.pencil, () {
        form('Hạn mức · $name', {'limit': 'Hạn mức $unit'}, (v, _, d) {
          if (numOf(v['limit']) <= 0) throw 'Hạn mức phải lớn hơn 0.';
          current(d)['limit'] = v['limit'];
        }, initial: budget, date: false);
      }),
      action('Xóa hạn mức', LucideIcons.trash2, () {
        sheet('Xóa hạn mức?', [
          txt('Bỏ hạn mức $unit “$name”. Các giao dịch vẫn được giữ lại.', 15, ink),
          gap(),
          button('Xác nhận xóa', () {
            close();
            // Keep the empty list: a missing one means an older client.
            run(() => b.edit((d) => list(d, 'periodBudgets').remove(current(d))));
          }),
          TextButton(onPressed: close, child: const Text('Hủy')),
        ]);
      }),
    ]);
  }

  Widget periodBudget(J x) {
    final limit = numOf(x['limit']), spent = b.periodSpent(x, b.today);
    final left = limit - spent;
    final color = left <= 0 ? red : incomeColor;
    return tap(Padding(
      padding: const EdgeInsets.symmetric(vertical: 15, horizontal: 4),
      child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
        row(
          Row(children: [
            categoryBadge(x['category'], size: 28),
            const SizedBox(width: 8),
            Expanded(child: txt(x['category'], 16, ink, FontWeight.w700)),
          ]),
          fit('${left < 0 ? "Vượt" : "Còn"} ${cash(left.abs())}', 14, color),
        ),
        gap(10),
        if (!hide && limit > 0) ...[
          ExcludeSemantics(child: LinearProgressIndicator(
            minHeight: 9,
            borderRadius: BorderRadius.circular(6),
            value: (spent / limit).clamp(0, 1).toDouble(),
            color: color,
            backgroundColor: color.withAlpha(28),
          )),
          gap(8),
        ],
        row(txt('${x['period'] == 'day' ? 'Hôm nay' : 'Tuần này'} ${cash(spent)} / ${cash(limit)}', 13, muted),
            Icon(LucideIcons.chevronRight, size: 18, color: muted)),
      ]),
    ), () {
      close();
      managePeriodBudget(x);
    });
  }

  void manageBudget(J budget) {
    final revision = b.revision, generation = b.sessionGeneration;
    final name = budget['category'] as String;
    J current(J d) {
      if (revision != b.revision || generation != b.sessionGeneration) {
        throw 'Sổ đã thay đổi, hãy mở lại ngân sách.';
      }
      return list(d, 'budgets').singleWhere((x) => x['category'] == name);
    }
    sheet(name, [
      if (!b.demo)
        action('Xem chi tháng này', LucideIcons.messageCircle,
            () => chatBalance('Tháng này chi danh mục $name bao nhiêu?')),
      action('Sửa hạn mức', LucideIcons.pencil, () {
        form('Hạn mức · $name', {'limit': 'Hạn mức tháng'},
            (v, _, d) => current(d)['limit'] = v['limit'], initial: budget, date: false);
      }),
      action('Xóa ngân sách', LucideIcons.trash2, () {
        sheet('Xóa ngân sách?', [
          txt('Bỏ hạn mức “$name”. Các giao dịch vẫn được giữ lại.', 15, ink),
          gap(),
          button('Xác nhận xóa', () {
            close();
            run(() => b.edit((d) => list(d, 'budgets').remove(current(d))));
          }),
          TextButton(onPressed: close, child: const Text('Hủy')),
        ]);
      }),
    ]);
  }

  void manageGoal(J g) {
    final revision = b.revision, generation = b.sessionGeneration;
    void check() {
      if (revision != b.revision || generation != b.sessionGeneration) throw 'Sổ đã thay đổi, hãy mở lại mục tiêu.';
    }
    sheet(g['name'], [
      action('Góp thêm với Cú', LucideIcons.plus, () => chatBalance('Góp thêm vào mục tiêu ' + g['name'] + ' ')),
      action('Rút bớt với Cú', LucideIcons.wallet, () => chatBalance('Rút từ mục tiêu ' + g['name'] + ' ')),
      action('Sửa mục tiêu', LucideIcons.pencil, () {
        form('Sửa mục tiêu', {'name':'Tên mục tiêu', 'target':'Số cần đạt', 'saved':'Đã dành', 'goalDate':'Hạn mục tiêu'},
          (v, _, d) {
            check();
            final goals = list(d, 'savingsGoals');
            final name = v['name'].toString().split(RegExp(r'\s+')).join(' ');
            if (goals.any((x) => x['id'] != g['id'] && x['name'].toLowerCase() == name.toLowerCase())) throw 'Tên mục tiêu đã có.';
            final row = goals.firstWhere((x) => x['id'] == g['id']);
            final date = v.remove('goalDate');
            row.addAll(v);
            row['name'] = name;
            if (date == '') {row.remove('dueDate');} else {row['dueDate'] = date;}
          }, date:false, start:b.today, initial:{...g,'goalDate':g['dueDate']});
      }),
      action('Xóa mục tiêu', LucideIcons.trash2, () {
        sheet('Xác nhận xóa', [
          txt('Xóa mục tiêu “' + g['name'] + '”? Khoản ' + cash(numOf(g['saved'])) + ' sẽ không còn được giữ riêng. Số dư không đổi.', 15, ink),
          gap(),
          button('Xác nhận xóa', () {
            close();
            run(() => b.edit((d) {
              check();
              list(d, 'savingsGoals').removeWhere((x) => x['id'] == g['id']);
            }));
          }),
          TextButton(onPressed:close, child:const Text('Hủy')),
        ]);
      }),
    ]);
  }

  static const modulesMap = {
    'debts': ('Khoản nợ', LucideIcons.landmark),
    'receivables': ('Cho vay', LucideIcons.handshake),
    'rollovers': ('Đáo hạn', LucideIcons.creditCard),
    'phuongGroups': ('Phường', LucideIcons.users),
    'budgets': ('Ngân sách', LucideIcons.piggyBank),
    'alerts': ('Nhắc hạn', LucideIcons.bell),
  };
  Color moduleColor(String k) => switch (k) {
    'debts' => const Color(0xff4563d7),
    'receivables' => const Color(0xff00846f),
    'phuongGroups' => const Color(0xffbf601e),
    'budgets' => const Color(0xffb43a72),
    'rollovers' => const Color(0xff8054bc),
    _ => const Color(0xff1479ae),
  };
  Widget moduleBadge(String k, {double size = 38}) {
    final color = moduleColor(k);
    return Container(
      width: size,
      height: size,
      decoration: BoxDecoration(
        color: color.withAlpha(dark ? 65 : 28),
        borderRadius: BorderRadius.circular(size * .35),
      ),
      child: Icon(
        modulesMap[k]!.$2,
        size: size * .54,
        color: dark ? Color.lerp(color, Colors.white, .55) : color,
      ),
    );
  }

  Widget modules() => LayoutBuilder(
    builder: (_, size) {
      final columns =
          size.maxWidth >= 610
              ? 6
              : size.maxWidth < 330 ||
                  MediaQuery.textScalerOf(page).scale(12) > 15
              ? 2
              : 3;
      return Wrap(
        spacing: 8,
        runSpacing: 8,
        children: [
          for (final e in modulesMap.entries)
            SizedBox(
              width: (size.maxWidth + 8) / columns - 8,
              child: Material(
                color: card,
                borderRadius: BorderRadius.circular(16),
                child: InkWell(
                  borderRadius: BorderRadius.circular(16),
                  onTap: () {
                    HapticFeedback.selectionClick();
                    module(e.key);
                  },
                  child: Padding(
                    padding: const EdgeInsets.symmetric(
                      horizontal: 7,
                      vertical: 9,
                    ),
                    child: Row(
                      children: [
                        moduleBadge(e.key, size: 32),
                        const SizedBox(width: 6),
                        Expanded(
                          child: Text(
                            e.value.$1,
                            style: TextStyle(
                              color: ink,
                              fontWeight: FontWeight.w600,
                              fontSize: 12,
                            ),
                          ),
                        ),
                      ],
                    ),
                  ),
                ),
              ),
            ),
        ],
      );
    },
  );
  String localDate(String raw) {
    final d = DateTime.tryParse(raw);
    return d == null ? raw : '${dm(d)}/${d.year}';
  }

  static const highRate = 20;
  int monthlyInterest(J x) => numOf(x['interestExpected']) > 0
      ? numOf(x['interestExpected'])
      : x['repaymentType'] == 'interest_only' ? numOf(x['minimum']) : 0;

  bool needsReconciliation(J x, {J? statement}) {
    if (numOf(x['balance']) <= 0) return false;
    if (statement != null) return b.statementEnded(statement, b.today);
    if (x['fixedPlan'] case final J plan) {
      return b.fixedMonth(x, b.today) >= numOf(plan['months']);
    }
    final last = list(x, 'installments').lastOrNull;
    return last != null && last['date'].toString().compareTo(iso(DateTime(b.today.year, b.today.month))) < 0;
  }

  bool missingSchedule(J x, {J? statement}) => needsReconciliation(x, statement: statement) || statement == null && x['dueDay'] != 0 && x['kind'] != 'card' && numOf(x['balance']) > 0 &&
      numOf(x['minimum']) == 0 && list(x, 'installments').isEmpty &&
      (monthlyInterest(x) == 0 || x['interestDueDay'] == null);

  num? scheduleRate(J x) {
    final rows = list(x, 'installments');
    if (rows.isEmpty || x['kind'] == 'card') return null;
    final start = DateTime.tryParse(x['createdAt'] ?? '');
    if (start == null) return null;
    var balance = numOf(x['original']), exposure = 0, interest = 0;
    for (final (i, row) in rows.indexed) {
      final month = start.month + i + 1;
      final day = math.min(b.debtDueDay(x, DateTime.utc(start.year, month)), DateTime.utc(start.year, month + 1, 0).day);
      if (balance <= 0 || row['date'] != iso(DateTime.utc(start.year, month, day))) return null;
      exposure += balance;
      interest += numOf(row['interest']);
      balance -= numOf(row['principal']);
    }
    return balance == 0 ? (interest * 120000 / exposure).round() / 100 : null;
  }

  num apr(J x) {
    final rate = (x['apr'] as num? ?? 0);
    if (rate > 0 || x['kind'] == 'card' || numOf(x['original']) <= 0) return rate;
    final plan = x['fixedPlan'];
    if (plan is J && plan['estimatedAnnualRate'] is num) return plan['estimatedAnnualRate'];
    if (list(x, 'installments').isNotEmpty) return scheduleRate(x) ?? 0;
    return monthlyInterest(x) * 1200 / numOf(x['original']);
  }
  bool needsRate(J x) => x['kind'] != 'card' && x['repaymentType'] == 'installment' &&
      x['fixedPlan'] == null && list(x, 'installments').isEmpty &&
      x['interestFree'] != true && apr(x) == 0 && numOf(x['balance']) > 0;

  void askRate(J x) => chatBalance('Tính lãi và %/năm cho khoản ${x["name"]} đã lưu. Còn ');

  bool expensive(J x) => numOf(x['balance']) > 0 && apr(x) >= highRate;

  String rateLabel(num rate) => rate.toStringAsFixed(2).replaceFirst(RegExp(r'\.?0+$'), '').replaceAll('.', ',');

  String annualLabel(J x) {
    final high = expensive(x);
    final rate = rateLabel(apr(x));
    return x['interestFree'] == true && apr(x) == 0
            ? 'Không tính lãi · 0%/năm'
            : apr(x) <= 0 && x['fixedPlan'] == null && scheduleRate(x) == null
            ? 'Chưa rõ lãi suất (%/năm)'
            : '${high ? "Lãi cao · " : ""}${(x["apr"] as num? ?? 0) == 0 ? "≈ " : ""}$rate%/năm';
  }

  Widget rateBadge(J x) {
    final high = expensive(x);
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 5),
      decoration: BoxDecoration(
        color: (high ? red : muted).withAlpha(dark ? 48 : 21),
        borderRadius: BorderRadius.circular(20),
      ),
      child: txt(
        annualLabel(x),
        12,
        high ? red : muted,
        FontWeight.w700,
      ),
    );
  }

  Widget debtHero(String title, String amount, String left, String right) =>
      Container(
        padding: const EdgeInsets.all(20),
        decoration: BoxDecoration(
          borderRadius: BorderRadius.circular(22),
          gradient: const LinearGradient(
            begin: Alignment.topLeft,
            end: Alignment.bottomRight,
            colors: [Color(0xff172849), Color(0xff304c9a)],
          ),
        ),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(
              children: [
                Expanded(child: txt(title, 14, Colors.white)),
                const Icon(
                  LucideIcons.wallet,
                  color: Colors.white70,
                ),
              ],
            ),
            gap(4),
            fit(amount, 31, Colors.white),
            gap(6),
            const Divider(color: Colors.white24),
            gap(4),
            Wrap(
              alignment: WrapAlignment.spaceBetween,
              spacing: 8,
              runSpacing: 4,
              children: [txt(left, 13, Colors.white), txt(right, 15, Colors.white, FontWeight.w600)],
            ),
          ],
        ),
      );

  List<Widget> debtOverview(List<J> stored) {
    final payments = b.paymentsThrough(iso(b.today));
    final source = {for (final d in stored) d['id']: d};
    final rows = <J>[
      for (final d in stored) {...d, 'balance': payments.balances[d['id']]},
    ];
    final due =
        b
            .events(b.today)
            .where(
              (e) =>
                  e.kind == 'debts' &&
                  !e.done &&
                  e.value < 0 &&
                  e.day.startsWith(iso(b.today).substring(0, 7)),
            )
            .toList();
    final next = <String, Event>{};
    for (final e in due) {
      next.putIfAbsent(e.raw['id'], () => e);
    }
    final following = DateTime(b.today.year, b.today.month + 1);
    for (final e in b.events(following)) {
      if (e.kind == 'debts' && !e.done && e.value < 0 &&
          e.day.startsWith(iso(following).substring(0, 7))) {
        next.putIfAbsent(e.raw['id'], () => e);
      }
    }
    final statements = b.installmentStatements(iso(b.today));
    final missing = rows.where((x) => missingSchedule(x, statement: statements[x['id']])).length;
    final ordered =
        rows.toList()..sort((a, z) {
          final active = numOf(
            z['balance'],
          ).sign.compareTo(numOf(a['balance']).sign);
          return active != 0 ? active : apr(z).compareTo(apr(a));
        });
    final count = rows.where(expensive).length;
    return [
      box(Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
        txt(tr('Tổng nợ', 'Total debt', '总债务', 'Общий долг'), 14, muted),
        gap(2),
        fit(cash(total(payments.balances.values)), 36, total(payments.balances.values) > 0 ? red : ink),
        gap(12),
        interestRow(),
        gap(10),
        Divider(color: line, height: 1),
        gap(10),
        row(txt('Còn trả tháng ${b.today.month}', 13, muted),
            fit(missing > 0 && due.isEmpty ? 'Chưa rõ' : cash(-sum(due)), 16, ink)),
      ])),
      if (missing > 0) ...[
        gap(8),
        txt('$missing khoản cần kiểm tra lịch trả, chưa tính vào tổng tháng này.', 13, muted),
      ],
      gap(14),
      if (count > 0) ...[
        txt(
          '$count khoản lãi cao · từ $highRate%/năm',
          13,
          red,
          FontWeight.w700,
        ),
        gap(10),
      ],
      for (final x in ordered) ...[
        tap(debtTile(x, next[x['id']], payments.paid, statement: statements[x['id']]), () {
          final debt = source[x['id']]!;
          close();
          if (x['kind'] == 'card') {
            manage('debts', debt);
            return;
          }
          sheet('Chi tiết khoản nợ', [
            ...debtCosts(x, payments.paid, detail: true),
            debtTile(x, next[x['id']], payments.paid, statement: statements[x['id']], detail: true),
            if (!b.demo && needsRate(x))
              action('Tính lãi và %/năm', LucideIcons.messageCircle,
                  () => askRate(x),
                  'Cho Cú biết số kỳ, tiền trả cố định và phí.'),
            if (!b.demo && numOf(x['balance']) > 0) action(
              'Ghi trả nợ với Cú',
              LucideIcons.messageCircle,
              () => startTool('record_debt_payment', debt),
            ),
            action(
              'Nhập thủ công',
              LucideIcons.pencil,
              () => manage('debts', debt),
            ),
            ...paymentHistory(debt),
          ]);
        }),
        gap(10),
      ],
    ];
  }

  List<Widget> debtCosts(J debt, List<J> paid, {required bool detail}) {
    var interest = 0, fees = 0, rollover = 0;
    for (final p in paid) {
      if (p['debtId'] != debt['id']) continue;
      interest += numOf(p['interest']);
      fees += numOf(p['fee']);
      if (p['cardMethod'] == 'rollover') rollover += numOf(p['fee']);
    }
    final cost = interest + fees;
    if (cost == 0) {
      return detail ? [txt('Sổ chưa ghi nhận lãi hoặc phí đã trả.', 13, muted), gap(10)] : [];
    }
    if (!detail) {
      return [
        gap(8),
        txt('Đã tốn ${cash(cost)} tiền lãi và phí', 14, ink, FontWeight.w700),
      ];
    }
    return [
      debtHero(
        'Bạn đã tốn · Theo sổ đến hôm nay',
        cash(cost),
        'Lãi ${cash(interest)}',
        'Phí ${cash(fees)}',
      ),
      gap(6),
      if (rollover > 0)
        txt('Phí đã bao gồm ${cash(rollover)} tiền đáo thẻ.', 13, muted),
      txt(debt['kind'] == 'card'
          ? 'Không tính tiền mua hàng và tiền trả gốc.'
          : 'Không tính tiền trả gốc.', 13, muted),
      gap(12),
    ];
  }

  // What the saved schedule still charges; null when it cannot be known.
  ({int? interestLeft, int feesLeft}) debtCostsLeft(J x, List<J> throughToday, {J? statement}) {
    final balance = numOf(x['balance']), original = numOf(x['original']);
    final plan = x['fixedPlan'] as J?;
    int? interestLeft;
    var feesLeft = 0;
    final rows = list(x, 'installments');
    final hasPlan = (plan != null || rows.isNotEmpty) && balance > 0;
    if (hasPlan && !needsReconciliation(x, statement: statement)) {
      final payments = throughToday.where((p) => p['debtId'] == x['id'] &&
          (statement == null || p['date'].compareTo(statement['asOf']) > 0));
      final prior = plan?['priorPaid'] as J?;
      final settled = numOf(statement?['paidPeriods']);
      final remaining = rows.skip(settled);
      final months = numOf(plan?['months']) - settled;
      final fees = plan == null ? total(remaining.map((r) => numOf(r['fee']))) :
          numOf(plan['fees']) - settled * numOf(plan['periodicFee']);
      final principal = statement == null ? original - numOf(prior?['principal']) : numOf(statement['after']);
      final interest = plan == null ? total(remaining.map((r) => numOf(r['interest']))) :
          (months - 1) * numOf(x['minimum']) + numOf(plan['lastPayment']) - principal - fees;
      int paid(String key) => total(payments.map((p) => numOf(p[key]))) - numOf(prior?[key]);
      final paidInterest = paid('interest'), paidFees = paid('fee');
      if (paidInterest >= 0 && paidInterest <= interest && paidFees >= 0 && paidFees <= fees) {
        interestLeft = interest - paidInterest;
        feesLeft = fees - paidFees;
      }
    }
    return (interestLeft: interestLeft, feesLeft: feesLeft);
  }

  // Interest across all debts, kept apart from principal and fees.
  ({int paid, int left, int unknown}) interestSummary() {
    final payments = b.paymentsThrough(iso(b.today));
    final statements = b.installmentStatements(iso(b.today));
    var left = 0, unknown = 0;
    for (final d in b.items('debts')) {
      final x = {...d, 'balance': payments.balances[d['id']]};
      if (numOf(x['balance']) <= 0 || x['interestFree'] == true) continue;
      final interest = debtCostsLeft(x, payments.paid, statement: statements[x['id']]).interestLeft;
      if (interest == null) {
        unknown++;
      } else {
        left += interest;
      }
    }
    return (paid: total(payments.paid.map((p) => numOf(p['interest']))), left: left, unknown: unknown);
  }

  // Three separate figures: total interest, already paid, still to pay.
  Widget interestRow({bool compact = false}) {
    final (:paid, :left, :unknown) = interestSummary();
    final active = b.items('debts').where((d) => numOf(d['balance']) > 0).length;
    // Never present a partial sum as the full cost.
    final unclear = unknown > 0 && unknown >= active;
    Widget figure(String label, String value) => Expanded(
      child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
        Text(label, maxLines: 1, overflow: TextOverflow.ellipsis, style: TextStyle(fontSize: 12, color: muted)),
        gap(2),
        fit(value, compact ? 14 : 15, ink),
      ]),
    );
    return Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
      Row(crossAxisAlignment: CrossAxisAlignment.start, children: [
        figure(tr('Lãi phải trả', 'Total interest', '应付利息', 'Всего процентов'), unclear ? 'Chưa rõ' : cash(paid + left)),
        const SizedBox(width: 10),
        figure(tr('Lãi đã trả', 'Interest paid', '已付利息', 'Уплачено'), cash(paid)),
        const SizedBox(width: 10),
        figure(tr('Lãi còn phải trả', 'Interest left', '剩余利息', 'Осталось'), unclear ? 'Chưa rõ' : cash(left)),
      ]),
      if (unknown > 0 && !compact) ...[
        gap(4),
        txt(unclear ? 'Chưa đủ lịch trả để tính lãi.' : 'Chưa gồm lãi của $unknown khoản chưa rõ lịch trả.', 12, muted, FontWeight.w400),
      ],
    ]);
  }

  Widget debtTile(J x, Event? due, List<J> throughToday, {J? statement, bool detail = false}) {
    final expired = needsReconciliation(x, statement: statement);
    final isCard = x['kind'] == 'card';
    final balance = numOf(x['balance']), original = numOf(x['original']);
    final paidPrincipal = total(throughToday.where((p) => p['debtId'] == x['id']).map((p) => numOf(p['principal'])));
    final adjusted = total(b.items('debtReconciliations')
        .where((r) => r['debtId'] == x['id'] && r['asOf'].compareTo(iso(b.today)) <= 0)
        .map((r) => numOf(r['before']) - numOf(r['after'])));
    final plan = x['fixedPlan'] as J?;
    final rows = list(x, 'installments');
    final hasPlan = (plan != null || rows.isNotEmpty) && balance > 0;
    final (:interestLeft, :feesLeft) = debtCostsLeft(x, throughToday, statement: statement);
    final contract = x['apr'] as num? ?? 0;
    final estimate = detail && contract > 0 && interestLeft != null
        ? (plan?['estimatedAnnualRate'] as num?) ?? scheduleRate(x)
        : null;
    final lender = (x['lender'] as String? ?? '').trim();
    final type =
        isCard
            ? 'Thẻ tín dụng'
            : switch (x['kind']) {
              'bank' => 'Vay ngân hàng',
              'personal' => 'Vay cá nhân',
              'installment' => 'Trả góp',
              _ => 'Khoản vay',
            };
    final late = due != null && due.day.compareTo(iso(b.today)) < 0;
    return box(
      Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              Icon(
                isCard
                    ? LucideIcons.creditCard
                    : LucideIcons.landmark,
                color: green,
                size: 21,
              ),
              const SizedBox(width: 10),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    txt(x['name'], 16, ink, FontWeight.w700),
                    txt(
                      [
                        type,
                        if (lender.isNotEmpty && lender != x['name']) lender,
                      ].join(' · '),
                      12,
                      muted,
                    ),
                  ],
                ),
              ),
              if (!detail) Icon(LucideIcons.chevronRight, color: muted),
            ],
          ),
          gap(12),
          Wrap(
            spacing: 10,
            runSpacing: 6,
            crossAxisAlignment: WrapCrossAlignment.center,
            children: [fit(cash(balance), 21, ink), rateBadge(x)],
          ),
          if (!detail) ...debtCosts(x, throughToday, detail: false),
          if (detail && needsRate(x)) ...[
            gap(6),
            txt('Cho Cú biết mức trả cố định, số kỳ còn lại và phí để tính lãi suất (%/năm).', 13, muted),
          ],
          if (hasPlan) ...[
            gap(6),
            if (interestLeft == null)
              txt('Cần đối chiếu lại lãi và phí', 13, red)
            else if (!detail)
              txt('Lãi còn phải trả theo kế hoạch: ${cash(interestLeft)}', 13, ink)
            else ...[
              if (estimate != null && (contract * 100).round() != (estimate * 100).round()) ...[
                txt('Theo lịch trả ≈ ${rateLabel(estimate)}%/năm',
                    13, estimate >= highRate ? red : ink, FontWeight.w700),
                txt('Khác lãi suất hợp đồng ở trên. Tiền lãi tính theo lịch đã lưu.', 12, muted),
                gap(8),
              ],
              row(txt('Lãi còn phải trả', 13, muted), fit(cash(interestLeft), 14, ink)),
              row(txt('Phí còn lại', 13, muted), fit(cash(feesLeft), 14, ink)),
              Divider(color: line),
              row(txt('Tổng còn trả theo lịch', 14, ink, FontWeight.w700),
                  fit(cash(balance + interestLeft + feesLeft), 16, ink)),
              gap(4),
            ],
            if (detail && interestLeft != null && contract == 0 && x['interestFree'] != true)
              txt(plan == null
                  ? scheduleRate(x) == null
                      ? 'Lịch không khớp kỳ tháng, chưa quy đổi %/năm.'
                      : 'Bình quân theo dư gốc đầu kỳ, không gồm phí. Kỳ đầu tính một tháng.'
                  : 'Ước tính theo dư nợ giảm dần, kỳ đầu sau một tháng.'
                  '${numOf(plan['periodicFee']) > 0 ? ' Đã trừ phí cố định ${cash(numOf(plan['periodicFee']))}/kỳ.' : numOf(plan['fees']) > 0 ? ' Phí phân bổ theo số tiền mỗi kỳ.' : ''}', 12, muted),
          ],
          if (!isCard && rows.isEmpty && balance > 0 && monthlyInterest(x) > 0) ...[
            gap(8),
            txt('Lãi ${cash(monthlyInterest(x))}/tháng · ngày ${x["interestDueDay"] ?? x["dueDay"]}', 14, ink, FontWeight.w700),
            if (detail && (x['apr'] as num? ?? 0) == 0)
              txt('Lãi suất ước tính từ 12 tháng tiền lãi trên gốc ban đầu.', 12, muted),
          ],
          if (!isCard && original > 0 && !hide) ...[
            gap(10),
            ExcludeSemantics(
              child: LinearProgressIndicator(
                value: (1 - balance / original).clamp(0, 1),
                backgroundColor: line,
                color: incomeColor,
                borderRadius: BorderRadius.circular(5),
                minHeight: 5,
              ),
            ),
            gap(5),
            txt(
              adjusted == 0
                  ? 'Đã trả ${((original - balance) * 100) ~/ original}% gốc'
                  : 'Dư gốc còn ${cash(balance)} trên ${cash(original)}',
              12,
              muted,
            ),
          ],
          if (detail && !isCard && !hide && adjusted != 0) ...[
            gap(6),
            row(txt('Gốc đã ghi trả', 13, muted), fit(cash(paidPrincipal), 14, ink)),
            row(txt(adjusted > 0 ? 'Giảm do đối soát' : 'Tăng do đối soát', 13, muted),
                fit(cash(adjusted.abs()), 14, ink)),
            txt('Đối soát không làm thay đổi số dư tiền.', 12, muted),
          ],
          if (statement != null && !hide && balance > 0) ...[
            gap(5),
            txt('Sao kê ${localDate(statement["asOf"])} · Đã trả ${numOf(statement["paidPeriods"])}/${numOf(statement["totalPeriods"])} kỳ', 12, muted),
          ],
          gap(10),
          if (due != null)
            row(
              txt(
                '${late ? "Đã qua hạn" : due.day.substring(0, 7) != iso(b.today).substring(0, 7) ? "Kỳ tới" : "Hạn" } ${localDate(due.day)}${isCard && due.name.startsWith("Phí đáo")
                    ? " · Phí đáo"
                    : isCard
                    ? " · Tối thiểu"
                    : ""}',
                13,
                late ? red : muted,
              ),
              fit(cash(-due.value), 15, late ? red : ink),
            )
          else if (isCard &&
              !list(
                x,
                'cardStatements',
              ).any((s) => s['period'] == iso(b.today).substring(0, 7)))
            txt('Chưa có sao kê tháng ${b.today.month}', 13, muted)
          else
            txt(
              balance == 0
                  ? 'Không còn dư nợ'
                  : expired ? 'Đã hết kỳ · Cần đối chiếu dư gốc'
                  : missingSchedule(x, statement: statement) ? 'Chưa có lịch trả' : 'Không có khoản chờ trả tháng ${b.today.month}',
              13,
              expired ? red : muted,
            ),
        ],
      ),
    );
  }

  void module(String k) {
    if (k == 'alerts') {
      reminders();
      return;
    }
    final rows = b.items(k);
    final periods = k == 'budgets' ? b.items('periodBudgets') : <J>[];
    final budgetLeft = <String, int>{};
    if (k == 'budgets') {
      final today = iso(b.today);
      for (final row in rows) {
        final name = row['category'] as String;
        budgetLeft[name] = numOf(row['limit']) - total(month.where((e) =>
            e.day.compareTo(today) <= 0 && inCategory(e.spendingCategory, name)).map((e) => e.spent));
      }
    }
    final (label, empty) = switch (k) {
      'debts' => (
        'Dư nợ hiện tại',
        'Thêm khoản vay hoặc thẻ tín dụng để theo dõi dư nợ và ngày thanh toán.',
      ),
      'receivables' => (
        'Còn phải thu',
        'Thêm người vay để theo dõi số tiền đã thu và còn lại.',
      ),
      'rollovers' => (
        'Chờ đáo hạn',
        'Chọn khoản nợ để đặt ngày đáo hạn và theo dõi phí.',
      ),
      'phuongGroups' => (
        'Dây phường',
        'Tạo dây phường để theo dõi từng kỳ góp, lĩnh và phí.',
      ),
      _ => (
        'Hạn mức tháng ${day.month}',
        'Đặt hạn mức cho từng danh mục để biết tháng này còn được chi bao nhiêu.',
      ),
    };
    final value = switch (k) {
      'receivables' => cash(total(rows.map(left))),
      'rollovers' => cash(
        total(
          rows
              .where((e) => e['status'] == 'planned')
              .map((e) => numOf(e['amount'])),
        ),
      ),
      'phuongGroups' => '${rows.length} dây',
      _ => '${rows.length} nhóm ngân sách',
    };
    sheet(modulesMap[k]!.$1, [
      if (periods.isNotEmpty) ...[
        txt('Hạn mức ngày và tuần', 13, muted),
        for (final x in periods) periodBudget(x),
        gap(),
      ],
      if (rows.isEmpty && periods.isNotEmpty)
        txt('Chưa đặt hạn mức tháng.', 13, muted)
      else if (rows.isEmpty)
        Center(
          child: Padding(
            padding: const EdgeInsets.symmetric(vertical: 22, horizontal: 16),
            child: Column(
              children: [
                moduleBadge(k, size: 68),
                gap(16),
                Text(
                  empty,
                  textAlign: TextAlign.center,
                  style: TextStyle(color: muted, fontSize: 15, height: 1.5),
                ),
              ],
            ),
          ),
        )
      else if (k == 'debts')
        ...debtOverview(rows)
      else ...[
        box(
          Row(
            children: [
              moduleBadge(k, size: 50),
              const SizedBox(width: 14),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [txt(label, 13, muted), fit(value, 24, ink)],
                ),
              ),
            ],
          ),
          color: moduleColor(k).withAlpha(dark ? 40 : 16),
        ),
        gap(12),
        if (k == 'budgets') ...[
          gap(8),
          txt('Các nhóm có thể trùng nhau. Chi ròng đã trừ tiền hoàn.', 13, muted),
        ],
        for (final x in rows) record(k, x, budgetLeft),
      ],
      gap(),
      if (!b.demo)
        button('Thêm với Cú', () {
          close();
          if (k == 'rollovers') {
            sheet('Chọn khoản nợ', [
              for (final x in b.items('debts'))
                action(
                  x['name'],
                  LucideIcons.creditCard,
                  () => startTool('create_rollover', x),
                ),
              if (b.items('debts').isEmpty)
                action(
                  'Thêm khoản nợ trước',
                  LucideIcons.plus,
                  () => startTool('record_debt'),
                ),
            ]);
            return;
          }
          startTool(switch (k) {
            'debts' => 'record_debt',
            'receivables' => 'record_loan_given',
            'phuongGroups' => 'create_phuong_group',
            _ => 'set_budget',
          });
        }),
      if (k == 'receivables')
        action('Nợ từ trước', LucideIcons.history, () => create(k, opening: true),
            'Chỉ ghi số còn phải thu, không trừ ví'),
      if (!b.demo && k == 'receivables')
        action('Chia hóa đơn', LucideIcons.messageCircle,
            () => chatBalance('Tôi đã trả cả hóa đơn '), 'Chỉ tính phần của bạn vào chi tiêu'),
      if (!b.demo)
        action('Nhập thủ công', LucideIcons.pencil, () => create(k))
      else
        button('Thêm mới', () {
          close();
          create(k);
        }),
    ]);
  }

  int left(J x, {bool includeFuture = false}) =>
      numOf(x['amount']) - total(list(x, 'receipts')
          .where((p) => includeFuture || p['date'].compareTo(iso(b.today)) <= 0)
          .map((p) => numOf(p['amount'])));
  Widget record(String k, J x, Map<String, int> budgetLeft) {
    final name = x['name'] ?? x['borrower'] ?? x['category'] ?? x['dueDate'];
    if (k == 'budgets') {
      final limit = numOf(x['limit']);
      final own = budgetLeft[name]!;
      final spent = limit - own;
      var remaining = own;
      String? shared;
      for (final entry in budgetLeft.entries) {
        final cap = math.max(0, entry.value);
        if (cap < remaining && inCategory(name, entry.key)) {
          remaining = cap;
          shared = entry.key;
        }
      }
      final color = remaining <= 0 ? red : incomeColor;
      return tap(Padding(
        padding: const EdgeInsets.symmetric(vertical: 15, horizontal: 4),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            row(
              Row(children: [
                categoryBadge(name, size: 28),
                const SizedBox(width: 8),
                Expanded(child: txt(name, 16, ink, FontWeight.w700)),
              ]),
              fit(
                '${remaining < 0 ? "Vượt" : "Còn"} ${cash(remaining.abs())}',
                14,
                color,
              ),
            ),
            gap(10),
            if (!hide && limit > 0) ...[
              ExcludeSemantics(
                child: LinearProgressIndicator(
                  minHeight: 9,
                  borderRadius: BorderRadius.circular(6),
                  value: (spent / limit).clamp(0, 1).toDouble(),
                  color: color,
                  backgroundColor: color.withAlpha(28),
                ),
              ),
              gap(8),
            ],
            row(txt('Chi ròng ${cash(spent)} / ${cash(limit)}', 13, muted),
                Icon(LucideIcons.chevronRight, size: 18, color: muted)),
            if (shared != null)
              txt('Riêng nhóm còn ${cash(own)} · Giới hạn bởi $shared', 13, muted),
          ],
        ),
      ), () {
        close();
        manageBudget(x);
      });
    }
    final value = switch (k) {
      'receivables' => left(x),
      'phuongGroups' => b.phuongRate(x, numOf(x['rounds'])).amount,
      _ => numOf(x['amount']),
    };
    final sub = switch (k) {
      'receivables' when (x['note'] ?? '').toString().startsWith('Chia hóa đơn · ') =>
        '${x["note"]} · ${localDate(x["date"])}',
      'receivables' when x['origin'] == 'opening' => 'Nợ từ trước',
      'receivables' => 'Cho vay ${localDate(x["date"])}',
      'phuongGroups' => [
        if ((x['organizer'] ?? '') != '') x['organizer'],
        '${x["shareCount"] ?? 1} suất', '${x["rounds"]} kỳ',
        if (list(x, 'rates').isNotEmpty) 'Mức từ kỳ ${list(x, "rates").last["round"]}',
      ].join(' · '),
      _ => x['status'] == 'planned' ? 'Chờ xử lý' : 'Đã xử lý',
    };
    return ListTile(
      contentPadding: EdgeInsets.zero,
      leading: moduleBadge(k),
      title: txt(
        k == 'rollovers' ? 'Hạn ${localDate(x["dueDate"])}' : name,
        15,
        ink,
        FontWeight.w600,
      ),
      subtitle: txt(sub, 12, muted),
      trailing: ConstrainedBox(
        constraints: BoxConstraints(
          maxWidth: math.min(204, MediaQuery.sizeOf(page).width * .37),
        ),
        child: fit(
          '${cash(value)}${k == "phuongGroups" ? " / kỳ" : ""}',
          15,
          ink,
        ),
      ),
      onTap: () {
        close();
        if (k == 'receivables') {
          loanHistory(x);
        } else if (k == 'phuongGroups') {
          phuongHistory(x);
        } else {
          manage(k, x);
        }
      },
    );
  }

  void create(String k, {bool opening = false}) {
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
        form(opening ? 'Nợ từ trước · Không trừ ví' : 'Cho vay', {
          'borrower': 'Người vay',
          'amount': opening ? 'Số còn phải thu' : 'Số tiền',
          'note': 'Ghi chú',
        }, (v, t, d) => add(d, {
          ...v, if (opening) 'origin': 'opening',
          'date': iso(opening ? b.today : t), 'receipts': [],
        }), date: !opening);
      case 'budgets':
        form('Ngân sách', {'category': 'Danh mục', 'limit': 'Hạn mức'}, (
          v,
          t,
          d,
        ) {
          final period = const {'Mỗi tuần': 'week', 'Mỗi ngày': 'day'}[v.remove('period')];
          if (period != null) {
            if (numOf(v['limit']) <= 0) throw 'Hạn mức phải lớn hơn 0.';
            (d['periodBudgets'] ??= []).removeWhere((x) =>
                x['category'] == v['category'] && x['period'] == period);
            d['periodBudgets'].add({...v, 'period': period});
            return;
          }
          (d[k] ??= []).removeWhere((x) => x['category'] == v['category']);
          d[k].add(v);
        }, date: false, options: const {'period': ['Mỗi tháng', 'Mỗi tuần', 'Mỗi ngày']});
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
              LucideIcons.creditCard,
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
            action('Thêm khoản nợ trước', LucideIcons.plus, () => create('debts')),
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
        'rolloverFee': 'Phí đáo dự kiến',
        'overdueDate': 'Ngày chuyển quá hạn',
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

  J paymentOwner(J data, J debt) {
    final current = list(data, 'debts').where((x) => x['id'] == debt['id']).firstOrNull;
    if (current == null || jsonEncode(current) != jsonEncode(debt)) {
      throw 'Khoản nợ đã thay đổi. Bạn chọn lại nhé.';
    }
    return current;
  }

  void debtPayment(J debt, {J? old, Event? scheduled, J? statement, bool rollover = false}) {
    final generation = b.sessionGeneration, revision = b.revision;
    final feeOnly = old == null ? rollover : old['cardMethod'] == 'rollover';
    final card = debt['kind'] == 'card';
    final label = old != null ? 'Sửa lần trả' : feeOnly ? 'Ghi phí đáo' : card ? 'Nạp thẻ' : 'Thanh toán';
    final amount = scheduled?.value.abs();
    final interest = scheduled?.interestDue;
    form(
      scheduled == null ? '$label · ${debt["name"]}' : 'Xác nhận · ${debt["name"]}\n${scheduleLabel(scheduled)}',

      {
        if (!feeOnly) 'principal': card ? 'Gốc theo phân bổ' : 'Gốc',
        if (!feeOnly && (debt['interestFree'] != true || numOf(old?['interest']) > 0))
          'interest': card ? 'Lãi theo phân bổ' : 'Lãi',
        'fee': feeOnly ? 'Phí dịch vụ đã trả' : 'Phí',
      },
      (v, t, data) {
        if (generation != b.sessionGeneration || revision != b.revision) throw 'Sổ đã thay đổi. Bạn chọn lại nhé.';
        final current = paymentOwner(data, debt);
        final date = iso(t);
        if (date.compareTo(iso(b.today)) > 0) throw 'Ngày trả không được sau hôm nay.';
        if (!(card && feeOnly) && date.compareTo(current['createdAt'] ?? '') < 0) {
          throw 'Ngày trả phải từ ngày bắt đầu khoản nợ đến hôm nay.';
        }
        final principal = numOf(v['principal']), interest = numOf(v['interest']), fee = numOf(v['fee']);
        final balance = numOf(current['balance']) + numOf(old?['principal']) - principal;
        if (balance < 0 || principal + interest + fee == 0) throw 'Kiểm tra gốc, lãi và phí.';
        if (current['interestFree'] == true && interest > 0) throw 'Khoản này không tính lãi.';
        final values = {'date': date, 'principal': principal, 'interest': interest, 'fee': fee};
        if (old == null) {
          (data['payments'] ??= []).add({
            ...values, 'id': id(), 'debtId': debt['id'], 'note': '',
            if (scheduled != null && statement == null) 'period': scheduled.day.substring(0, 7),
            if (statement != null) ...{
              'period': statement['period'], 'cardMethod': feeOnly ? 'rollover' : 'minimum',
            },
          });
        } else {
          final row = list(data, 'payments').where((p) => p['id'] == old['id']).firstOrNull;
          if (row == null || row['debtId'] != debt['id'] || jsonEncode(row) != jsonEncode(old)) {
            throw 'Lần trả đã thay đổi. Bạn chọn lại nhé.';
          }
          row.addAll(values);
        }
        current['balance'] = balance;
        if (old == null && !feeOnly) closeDebtPlan(data, current, list(data, 'payments').last);
      },
      initial: {
        'principal': old?['principal'] ?? (debt['interestFree'] == true && amount != null ? amount : card || interest == amount && amount != null ? 0 : ''),
        'interest': old?['interest'] ?? interest ?? 0,
        'fee': old?['fee'] ?? (feeOnly ? amount : null) ?? 0,
      },
      start: old != null ? DateTime.parse(old['date']) : scheduled != null && scheduled.day.compareTo(iso(b.today)) <= 0 ? DateTime.parse(scheduled.day) : b.today,
      submit: scheduled == null ? 'Lưu' : 'Xác nhận đã trả',
    );
  }

  void manageCard(J x) {
    final statements =
        list(x, 'cardStatements').toList()..sort(
          (a, c) => c['period'].toString().compareTo(a['period'].toString()),
        );
    String period(J s) => (s['period'] as String).split('-').reversed.join('/');
    final current = b.paymentsThrough(iso(b.today));
    final payments = current.paid;
    Widget statement(J s) {
      final (:minimum, :remaining) = cardStatementDue(x, s, payments);
      final rollover = s['method'] == 'rollover';
      final fee = rollover ? cardRolloverFeeRemaining(x, s, payments) : 0;
      final late =
          (minimum > 0 || fee > 0) && s['dueDate'].compareTo(iso(b.today)) < 0;
      return box(
        Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            row(
              txt('Sao kê ${period(s)}', 15, ink, FontWeight.w700),
              txt(rollover ? 'Đáo hạn' : 'Nạp tối thiểu', 13, muted),
            ),
            gap(5),
            fit(cash(numOf(s['statementBalance'])), 24, ink),
            gap(10),
            row(
              txt(
                late ? 'Đã qua hạn' : 'Hạn thanh toán',
                13,
                late ? red : muted,
              ),
              fit(localDate(s['dueDate']), 14, late ? red : ink),
            ),
            gap(8),
            row(
              txt('Tối thiểu còn thiếu', 13, muted),
              fit(
                minimum == 0 ? 'Đã đủ' : cash(minimum),
                16,
                minimum == 0
                    ? incomeColor
                    : late
                    ? red
                    : ink,
              ),
            ),
            if (!rollover && remaining > minimum) ...[
              gap(8),
              row(txt('Còn để trả hết sao kê', 13, muted), fit(cash(remaining), 16, ink)),
              gap(4),
              txt('Đã gồm mức tối thiểu. Phần chưa trả có thể phát sinh lãi.', 12, muted),
            ],
            if (rollover) ...[
              gap(8),
              row(
                txt('Phí đáo còn lại', 13, muted),
                fit(
                  fee == 0 ? 'Đã đủ' : cash(fee),
                  15,
                  fee == 0 ? incomeColor : ink,
                ),
              ),
              if (minimum > 0) ...[
                gap(8),
                txt(
                  'Phí đáo không trừ vào số tiền tối thiểu của ngân hàng.',
                  12,
                  muted,
                ),
              ],
            ],
            if ((s['overdueDate'] ?? '') != '' && minimum > 0) ...[
              gap(6),
              txt(
                'Ngày chuyển quá hạn: ${localDate(s["overdueDate"])}',
                13,
                muted,
              ),
            ],
          ],
        ),
        color: bg,
      );
    }

    sheet(x['name'], [
      ...debtCosts(x, payments, detail: true),
      debtHero(
        'Dư nợ thẻ hiện tại',
        cash(current.balances[x['id']]),
        'Kỳ sao kê',
        statements.isEmpty ? 'Chưa có' : period(statements.first),
      ),
      gap(10),
      rateBadge({...x, 'balance': current.balances[x['id']]}),
      if (!b.demo)
        action('Ghi chi bằng thẻ', LucideIcons.creditCard, () {
          startTool('record_card_purchase', x);
        }, 'Tăng dư nợ, chưa trừ tiền mặt'),
      if (!b.demo)
        action('Chia hóa đơn bằng thẻ', LucideIcons.handshake,
            () => startTool('record_shared_expense', x), 'Theo dõi riêng phần bạn trả hộ'),
      for (final e in (events.where((e) => e.onCard && e.raw['cardId'] == x['id']).toList()
          ..sort((a, c) => c.day.compareTo(a.day))).take(5))
        transaction(e),
      if (statements.isEmpty) ...[
        gap(),
        txt(
          'Chưa có sao kê. Thêm kỳ đầu tiên để theo dõi số tiền tối thiểu và hạn trả.',
          14,
          muted,
        ),
      ],
      for (final s in statements) ...[
        gap(),
        statement(s),
        action('Sửa sao kê / đổi phương thức', LucideIcons.pencil, () {
          editCardStatement(x, s);
        }),
        action('Ghi nạp thực tế vào ngân hàng', LucideIcons.creditCard, () {
          debtPayment(x, statement: s);
        }),
        if (s['method'] == 'rollover')
          action('Ghi phí đáo đã trả', LucideIcons.creditCard, () {
            debtPayment(x, statement: s, rollover: true);
          }),
      ],
      gap(),
      if (!b.demo)
        action(
          'Thêm sao kê với Cú',
          LucideIcons.messageCircle,
          () => startTool('set_card_statement', x),
        ),
      button('Thêm kỳ sao kê', () {
        close();
        editCardStatement(x);
      }),
      ...paymentHistory(x),
    ]);
  }

  void loanHistory(J loan) {
    final generation = b.sessionGeneration, revision = b.revision;
    final receipts = list(loan, 'receipts').reversed;
    final remaining = left(loan);
    final shared = loan['billId'] != null;
    final interest = total(receipts.where((r) => r['date'].compareTo(iso(b.today)) <= 0).map((r) => numOf(r['interest'])));
    final due = loan['dueDate'] as String? ?? '';
    final late = remaining > 0 && due.isNotEmpty && due.compareTo(iso(b.today)) < 0;
    sheet(loan['borrower'], [
      box(Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
        txt(loan['origin'] == 'opening' ? 'Nợ từ trước · Không trừ ví' : '${shared ? "Chia hóa đơn" : "Cho vay"} · ${localDate(loan["date"])}', 13, muted),
        if ((loan['note'] ?? '').toString().trim().isNotEmpty) txt(loan['note'], 13, muted),
        gap(6),
        row(txt(remaining == 0 ? 'Đã thu đủ gốc' : 'Còn phải thu'),
            fit(cash(remaining), 20, late ? red : green)),
        if (due.isNotEmpty && remaining > 0)
          txt('${late ? "Quá hạn" : "Hạn thu"} ${localDate(due)}', 13, late ? red : muted),
        gap(10),
        row(txt('Gốc đã thu', 13, muted), fit(cash(numOf(loan['amount']) - remaining))),
        if (interest > 0) row(txt('Lãi đã thu', 13, muted), fit(cash(interest))),
      ]), color: bg),
      if (!shared && loan['cardId'] == null && loan['origin'] == null)
        action('Chuyển thành nợ từ trước', LucideIcons.history, () {
          sheet('Nợ từ trước · ${loan["borrower"]}', [
            txt('Bỏ dòng tiền ra ${cash(numOf(loan["amount"]))} ngày ${localDate(loan["date"])}. Giữ nguyên các lần thu và số còn phải thu ${cash(remaining)}.'),
            gap(),
            button('Xác nhận chuyển', () {
              close();
              run(() async {
                await b.edit((data) {
                  if (generation != b.sessionGeneration || revision != b.revision) throw 'Sổ đã thay đổi. Bạn chọn lại nhé.';
                  final row = receiptOwner(data, loan);
                  row.remove('wallet');
                  row['origin'] = 'opening';
                });
              });
            }),
          ]);
        }, 'Giữ các lần thu, bỏ dòng tiền ra'),
      if (!shared || remaining > 0) ...[
        if (!b.demo) action('Ghi với Cú', LucideIcons.messageCircle, () => startTool('record_loan_repayment', loan)),
        action('Nhập thủ công', LucideIcons.pencil, () => loanReceipt(loan)),
      ],
      ...moneyHistory('thu', receipts.map((r) => loanReceiptEvent(loan, r)).toList()),
    ]);
  }

  String paymentParts(Event e) => [
    if (e.raw['cardMethod'] == 'rollover') 'Phí đáo thẻ',
    if (numOf(e.raw['principal']) > 0) 'Gốc ${cash(numOf(e.raw["principal"]))}',
    if (numOf(e.raw['interest']) > 0) 'Lãi ${cash(numOf(e.raw["interest"]))}',
    if (numOf(e.raw['fee']) > 0) 'Phí ${cash(numOf(e.raw["fee"]))}',
    if ((e.raw['period'] ?? '') != '') 'Kỳ ${e.raw["period"].split("-").reversed.join("/")}',
  ].join(' · ');

  List<Widget> paymentHistory(J debt) => moneyHistory('trả', b.items('payments')
      .where((p) => p['debtId'] == debt['id']).map((p) => debtPaymentEvent(debt, p)).toList());

  List<Widget> moneyHistory(String kind, List<Event> rows) {
    if (rows.isEmpty) return [];
    rows.sort((a, b) => b.day.compareTo(a.day));
    final today = iso(b.today);
    final future = rows.where((e) => e.day.compareTo(today) > 0).length;
    return [
      gap(8),
      title('Lịch sử $kind · ${rows.length - future} lần'),
      if (future > 0) txt('$future bản ghi ngày tương lai chưa tính vào số dư. Chạm để kiểm tra.', 13, muted),
      ConstrainedBox(
        constraints: BoxConstraints(maxHeight: MediaQuery.sizeOf(page).height * .4),
        child: ListView.builder(
          shrinkWrap: true,
          itemCount: rows.length,
          itemBuilder: (_, i) {
            final e = rows[i];
            return ListTile(
              contentPadding: EdgeInsets.zero,
              title: row(txt(localDate(e.day), 14), fit(signed(e.value), 15, e.value < 0 ? red : incomeColor)),
              subtitle: e.day.compareTo(today) > 0 ? txt('Ngày tương lai · Chưa tính', 12, muted)
                  : e.debt != null ? txt(paymentParts(e), 12, muted)
                  : numOf(e.raw['interest']) > 0
                      ? txt('Gốc ${cash(numOf(e.raw["amount"]))} · Lãi ${cash(numOf(e.raw["interest"]))}', 12, muted)
                      : null,
              trailing: const Icon(LucideIcons.chevronRight),
              onTap: () => showEvent(e),
            );
          },
        ),
      ),
    ];
  }

  J receiptOwner(J data, J loan) {
    final row = list(data, 'receivables').where((x) => x['id'] == loan['id']).firstOrNull;
    if (row == null || jsonEncode(row) != jsonEncode(loan)) {
      throw 'Khoản phải thu đã thay đổi. Bạn chọn lại nhé.';
    }
    return row;
  }

  void loanReceipt(J loan, {J? old}) {
    final generation = b.sessionGeneration, revision = b.revision;
    final shared = loan['billId'] != null;
    form(
      '${old == null ? "Thu từ" : "Sửa lần thu từ"} ${loan["borrower"]}',
      {'principal': shared ? 'Tiền hoàn trả' : 'Gốc thu về',
       if (!shared || numOf(old?['interest']) > 0) 'interest': 'Lãi thực nhận'},
      (v, date, data) {
        if (generation != b.sessionGeneration || revision != b.revision) throw 'Sổ đã thay đổi. Bạn chọn lại nhé.';
        final row = receiptOwner(data, loan);
        final day = iso(date);
        if (day.compareTo(iso(b.today)) > 0) throw 'Ngày thu không được sau hôm nay.';
        if (row['origin'] != 'opening' && day.compareTo(row['date']) < 0) {
          throw 'Ngày thu phải từ ${localDate(row["date"])} đến hôm nay.';
        }
        final principal = numOf(v['principal']), interest = numOf(v['interest']);
        if (principal + interest == 0) throw 'Nhập tiền gốc hoặc lãi.';
        if (shared && interest > 0) throw 'Khoản chia hóa đơn không tính lãi.';
        if (principal > left(row, includeFuture: true) + numOf(old?['amount'])) throw 'Vượt số còn phải thu.';
        final values = {'amount': principal, 'interest': interest, 'date': day};
        if (old == null) {
          (row['receipts'] ??= []).add({...values, 'id': id()});
        } else {
          list(row, 'receipts').singleWhere((r) => r['id'] == old['id']).addAll(values);
        }
      },
      start: old == null ? b.today : DateTime.parse(old['date']),
      initial: {'principal': old?['amount'] ?? left(loan, includeFuture: true), 'interest': old?['interest'] ?? 0},
    );
  }

  void phuongEntry(J g, String kind, [J? old, Event? scheduled]) {
    final payout = kind == 'payout';
    final shares = numOf(g['shareCount'] ?? 1);
    final generation = b.sessionGeneration, revision = b.revision;
    form(g['name'], {
      'round': 'Kỳ',
      'amount': payout ? 'Thực lĩnh sau khấu trừ' : 'Số tiền',
      if (payout && shares > 1) 'shareIndex': 'Suất lĩnh (1–$shares)',
      if (payout) 'withheldContribution': 'Tiền góp đã trừ khi lĩnh',
      if (payout) 'postPayoutIncrement': 'Tăng mỗi kỳ sau khi lĩnh',
    }, (v, t, data) {
      if (generation != b.sessionGeneration || revision != b.revision) throw 'Sổ đã thay đổi. Hãy chọn lại kỳ.';
      if (iso(t).compareTo(iso(b.today)) > 0) throw 'Chỉ ghi tiền đã góp hoặc đã lĩnh.';
      final round = numOf(v['round']);
      if (round > g['rounds']) throw 'Kỳ vượt giới hạn.';
      final rows = data['phuongEntries'] ??= <J>[];
      final others = list(data, 'phuongEntries').where((e) => e['groupId'] == g['id'] && e['id'] != old?['id']);
      final rate = b.phuongRate(g, round);
      var left = rate.amount;
      for (final e in others) {
        if (e['kind'] == 'payout') {
          if (payout && (e['shareIndex'] ?? 1) == (v['shareIndex'] ?? 1)) throw 'Suất này đã lĩnh.';
          if (e['round'] >= rate.from && e['round'] < round) left += numOf(e['postPayoutIncrement']);
          if (e['round'] == round) left -= e['coversRound'] == true ? left : numOf(e['withheldContribution']);
        } else if (e['round'] == round && e['kind'] == 'contribution') {
          left -= numOf(e['amount']);
        }
      }
      if (payout && numOf(v['shareIndex']) > shares) throw 'Suất vượt số lượng đã đăng ký.';
      if (kind == 'contribution' && v['amount'] > left || payout && numOf(v['withheldContribution']) > math.max(0, left)) {
        throw 'Kỳ $round còn phải góp ${cash(math.max(0, left))}.';
      }
      if (payout && old?['coversRound'] == true && v['withheldContribution'] != 0 && v['withheldContribution'] != left) {
        throw 'Khoản lĩnh này đã trừ đủ tiền góp của kỳ.';
      }
      final changes = {...v, 'date': iso(t)};
      if (old == null) {
        rows.add({...changes, 'id': id(), 'groupId': g['id'], 'kind': kind, 'note': ''});
      } else {
        list(data, 'phuongEntries').singleWhere((e) => e['id'] == old['id']).addAll(changes);
      }
    }, start: old != null ? DateTime.parse(old['date']) : scheduled != null && scheduled.day.compareTo(iso(b.today)) <= 0 ? DateTime.parse(scheduled.day) : b.today, initial: {
      if (kind == 'contribution') 'amount': b.phuongBase(g),
      if (scheduled != null) 'round': scheduled.round,
      if (scheduled != null && scheduled.value != 0) 'amount': scheduled.value.abs(),
      if (payout) 'withheldContribution': 0,
      if (payout) 'postPayoutIncrement': 0,
      ...?old,
    });
  }

  void phuongHistory(J g, [Event? scheduled]) {
    final entries = b.items('phuongEntries').where((e) => e['groupId'] == g['id'])
        .map(b.phuongEvent).toList()..sort((a, b) => b.day.compareTo(a.day));
    final today = iso(b.today);
    final paid = entries.where((e) => e.day.compareTo(today) <= 0);
    final shares = g['shareCount'] ?? 1;
    final open = g['status'] == 'active' || g['status'] == 'paused';
    sheet(g['name'], [
      if (scheduled != null)
        box(Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
          txt('${scheduled.value < 0 ? scheduled.day.compareTo(today) < 0 ? "Quá hạn góp" : "Dự kiến góp" : "Dự kiến lĩnh"} · Kỳ ${scheduled.round} · ${localDate(scheduled.day)}', 14, design.accent, FontWeight.w600),
          gap(6),
          fit(scheduled.value == 0 ? 'Chưa rõ số tiền' : cash(scheduled.value.abs()), 26, ink),
        ]), color: design.accent.withAlpha(14)),
      gap(8),
      txt('Góp ban đầu · $shares suất × ${cash(numOf(g["contribution"]))}', 13, muted),
      if (scheduled == null && list(g, 'rates').isEmpty) fit('${cash(b.phuongBase(g))} / kỳ', 23, ink),
      for (final rate in list(g, 'rates'))
        txt('Từ kỳ ${rate["round"]} · ${cash(numOf(rate["amount"]))}/kỳ', 15, ink, FontWeight.w600),
      gap(),
      for (final item in const {'contribution':'Đã góp', 'payout':'Đã lĩnh', 'fee':'Phí'}.entries)
        row(txt(item.value, 14, muted), txt(cash(total(paid.where((e) => e.raw['kind'] == item.key)
            .map((e) => e.value.abs()))), 15, ink, FontWeight.w600)),
      if (open && scheduled != null)
        scheduleActions(scheduled)
      else if (open && !b.demo)
        action('Chat với Cú', LucideIcons.messageCircle, () => startTool('record_phuong_entry', g)),
      if (open) action('Nhập thủ công', LucideIcons.pencil, () => manage('phuongGroups', g)),
      if (!open) txt(g['status'] == 'draft' ? 'Dây chưa kích hoạt' : 'Dây đã kết thúc', 14, muted),
      for (final e in entries)
        ListTile(contentPadding: EdgeInsets.zero, title: txt(e.name, 14, ink),
          subtitle: txt(localDate(e.day) + (e.day.compareTo(today) > 0 ? ' · Chưa tính' : ''), 12, muted),
          trailing: txt(signed(e.value), 14, e.value > 0 ? incomeColor : red),
          onTap: () => showEvent(e)),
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
        debtPayment(x);
      case 'receivables':
        loanReceipt(x);
      case 'phuongGroups':
        sheet(x['name'], [
          action('Góp phường', LucideIcons.pencil, () => phuongEntry(x, 'contribution')),
          action('Lĩnh phường', LucideIcons.pencil, () => phuongEntry(x, 'payout')),
          action('Phí phường', LucideIcons.pencil, () => phuongEntry(x, 'fee')),
        ]);
      case 'rollovers':
        sheet('Đáo hạn', [
          box(
            Column(
              children: [
                moduleBadge(k, size: 48),
                gap(8),
                fit(cash(x['amount']), 28, ink),
                gap(8),
                txt(
                  'Hạn ${localDate(x["dueDate"])} · Phí ${cash(x["fee"])}',
                  14,
                  muted,
                ),
              ],
            ),
            color: bg,
          ),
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
