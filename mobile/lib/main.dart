import 'package:google_sign_in/google_sign_in.dart';
import 'google_button.dart'
    if (dart.library.js_interop) 'google_button_web.dart'
    as googleWeb;
import 'package:sign_in_with_apple/sign_in_with_apple.dart';
import 'dart:async';
import 'dart:collection';
import 'language.dart';
import 'package:shorebird_code_push/shorebird_code_push.dart';
import 'package:file_selector/file_selector.dart';
import 'package:image_picker/image_picker.dart' show ImagePicker, ImageSource;
import 'document_native.dart' if (dart.library.js_interop) 'document_web.dart';
import 'office.dart';
import 'package:http_parser/http_parser.dart' show MediaType;
import 'package:mime/mime.dart' show MimeMultipartTransformer;
import 'package:audioplayers/audioplayers.dart';
import 'package:share_plus/share_plus.dart';
import 'package:shared_preferences/shared_preferences.dart';
import 'dart:math' as math;
import 'dart:convert';
import 'package:crypto/crypto.dart' show Hmac, sha256;
import 'dart:typed_data';
import 'dart:ui' as ui;
import 'package:flutter/services.dart'
    show
        MissingPluginException,
        HapticFeedback,
        SystemUiOverlayStyle,
        TextInputFormatter,
        MethodChannel,
        PlatformException,
        Clipboard,
        ClipboardData;
import 'package:flutter_secure_storage/flutter_secure_storage.dart';
import 'package:flutter_tts/flutter_tts.dart';
import 'package:speech_to_text/speech_to_text.dart';
import 'package:flutter_markdown_plus/flutter_markdown_plus.dart';
import 'package:flutter/material.dart';
import 'package:image/image.dart' as img;
import 'package:lucide_icons_flutter/lucide_icons.dart';
import 'package:flutter/foundation.dart'
    show kIsWeb, kReleaseMode, compute, defaultTargetPlatform, listEquals;
import 'package:url_launcher/url_launcher.dart';
import 'package:flutter_localizations/flutter_localizations.dart';
import 'book.dart';
import 'design.dart';
part 'forms.dart';
part 'patch_notice.dart';
part 'chat_sharing.dart';
part 'attachments.dart';
part 'bank_email.dart';
part 'effects.dart';
part 'voice.dart';
part 'receipts.dart';
part 'receipt_cards.dart';
part 'category_spending.dart';

class _QueuedMessage {
  _QueuedMessage(this.text);
  final String text;
  int? bubble;
  bool uncertain = false;
  List<ChatFile> files = [];
  List<J> fileHistory = [];
  ({String tool, String? id, String? name, int? paymentRevision})? scope;
  DateTime? day;
  J? photo;
  ({List<J> known, J missing, bool inferred})? pending;
}

class QueuedMessages extends ListBase<String> {
  final _items = <_QueuedMessage>[];
  @override
  int get length => _items.length;
  @override
  set length(int value) {
    if (value > _items.length) throw UnsupportedError('Cannot expand queue');
    _items.length = value;
  }

  @override
  String operator [](int index) => _items[index].text;
  @override
  void operator []=(int index, String value) =>
      _items[index] = _QueuedMessage(value);
  @override
  void add(String value) => _items.add(_QueuedMessage(value));
  @override
  void insert(int index, String value) =>
      _items.insert(index, _QueuedMessage(value));
  @override
  String removeAt(int index) => _items.removeAt(index).text;
}

Future<void> main() async {
  WidgetsFlutterBinding.ensureInitialized();
  await Future.wait([
    Book.detectNotifications(),
    Book.detectPhotos(),
    loadLanguage(),
  ]);
  runApp(const Steward());
}

class Steward extends StatefulWidget {
  const Steward({super.key});
  @override
  State<Steward> createState() => Home();
}

class Home extends State<Steward> with WidgetsBindingObserver {
  final b = Book();
  J receipts = {};
  bool scanning = false;
  Timer? photoRetry;
  // Photo work runs beside the app: `busy` would block every touch.
  String? photoTask;
  int photoJob = 0;
  VoidCallback? photoReady;
  bool scanAfterChat = false;
  bool requestingPhotos = false;
  String? photoStatus;
  late final speech = SpeechToText();
  late final reader = FlutterTts();
  String? dictatedText;
  bool dictating = false,
      cancelHold = false,
      released = false,
      micReady = false;
  Completer<String>? holdResult;
  (int, double)? micPress;
  final voiceLevel = ValueNotifier<double>(0);
  int? reading;
  int voiceEpoch = 0;
  int tab = 0, filter = 0, beforeChat = 0;
  bool moreTotals = false;
  bool dark = false,
      week = false,
      hide = false,
      busy = false,
      loading = false,
      openingLatest = false;
  AudioPlayer? player;
  bool soundOn = false, soundChanged = false;
  int spark = 0, soundEpoch = 0;
  bool showPassword = false;
  bool register = false, restoring = false, restoreFailed = false;
  int _restoreAttempt = 0;
  bool active = const bool.fromEnvironment('DEMO');
  Timer? idleLock;
  DateTime? lockAt;
  void trackActivity() {
    idleLock?.cancel();
    lockAt = null;
    if (!active || !b.lockEnabled || deviceLocked || obscured) return;
    const timeout = Duration(minutes: 5);
    lockAt = DateTime.now().add(timeout);
    idleLock = Timer(timeout, () {
      if (!mounted || !active || !b.lockEnabled || deviceLocked) return;
      FocusManager.instance.primaryFocus?.unfocus();
      update(() => deviceLocked = true);
    });
  }

  bool deviceLocked = false, authenticating = false, obscured = false;
  bool unlockOnResume = false;
  AppLifecycleState lifecycle = AppLifecycleState.resumed;
  String query = '', error = '';
  final mail = TextEditingController(),
      password = TextEditingController(),
      message = TextEditingController();
  final chat = <String>[];
  bool aiBusy = false;
  final queuedMessages = QueuedMessages();
  bool queuePaused = false;
  bool queueNeedsReview = false;
  bool uncertainDraft = false;

  bool get canQueueText =>
      chatFiles.isEmpty &&
      entryPhoto == null &&
      entryDay == null &&
      entryScope == null &&
      !showPendingPhotos &&
      !loadingFile &&
      !deviceLocked &&
      !obscured &&
      !viewingHistory;

  // A message keeps its own attachments, so the composer is free while Cú answers.
  bool get canQueue =>
      entryPhoto == null &&
      entryDay == null &&
      entryScope == null &&
      !loadingFile &&
      !deviceLocked &&
      !obscured &&
      !viewingHistory;

  Completer<void>? interruptibleTurn;

  /// Opens the system share sheet; false when the person closes it.
  Future<bool> shareJson(String name, String text) async {
    final box = page.findRenderObject() as RenderBox?;
    try {
      final result = await SharePlus.instance.share(
        ShareParams(
          files: [
            XFile.fromData(
              utf8.encode(text),
              mimeType: 'application/json',
              name: name,
            ),
          ],
          fileNameOverrides: [name],
          // iPad anchors the sheet to a rectangle.
          sharePositionOrigin:
              box == null
                  ? null
                  : Rect.fromLTWH(0, 0, box.size.width, box.size.height / 2),
        ),
      );
      return result.status != ShareResultStatus.dismissed;
    } on MissingPluginException {
      throw 'Bản app này chưa lưu được tệp. Hãy cập nhật app rồi thử lại.';
    }
  }

  Future<Uint8List?> pickJson() async {
    final file = await openFile(
      acceptedTypeGroups: const [
        XTypeGroup(
          label: 'JSON',
          extensions: ['json'],
          mimeTypes: ['application/json'],
          uniformTypeIdentifiers: ['public.json'],
        ),
      ],
    );
    if (file == null) return null;
    // The server accepts 16 MB including the envelope.
    if (await file.length() > 15 << 20) throw 'Tệp vượt quá 15 MB.';
    return file.readAsBytes();
  }

  // Everything shown in the chat belongs to the conversation. The server stores its
  // own replies; lines written on the device wait here until it has them too.
  final _notes =
      <
        ({
          String key,
          String role,
          String content,
          String thread,
          int epoch,
          int generation,
        })
      >[];
  bool _savingNotes = false;

  /// Adds a line written on this device to the chat and to the saved conversation.
  void tell(String line, {String? full}) {
    chat.add(line);
    noteChat(full ?? line);
  }

  void tellAll(List<String> lines) => lines.forEach(tell);

  void noteChat(String line) {
    if (b.demo || b.userId.isEmpty || line.trim().isEmpty) return;
    final mine = line.startsWith('Bạn · ');
    _notes.add((
      key: b.requestKey(),
      role: mine ? 'user' : 'assistant',
      content: String.fromCharCodes(
        (mine ? line.substring(6) : line).runes.take(5000),
      ),
      thread: conversationId,
      epoch: aiEpoch,
      generation: b.sessionGeneration,
    ));
    scheduleMicrotask(() => unawaited(saveNotes()));
  }

  Future<void> saveNotes() async {
    // A turn in progress is saved first, so the order stays as shown.
    if (_savingNotes || aiBusy || openingLatest || !mounted) return;
    _notes.removeWhere((n) => n.generation != b.sessionGeneration);
    if (_notes.isEmpty) return;
    _savingNotes = true;
    try {
      while (mounted && _notes.isNotEmpty && !aiBusy) {
        final first = _notes.first;
        final batch =
            _notes
                .takeWhile(
                  (n) => n.epoch == first.epoch && n.thread == first.thread,
                )
                .take(20)
                .toList();
        final thread =
            first.epoch == aiEpoch && conversationId.isNotEmpty
                ? conversationId
                : first.thread;
        final result = await b.api(
          'ai/chats',
          method: 'POST',
          body: {
            'owner': b.userId,
            'conversationId': thread,
            'key': first.key,
            'lines': [
              for (final n in batch) {'role': n.role, 'content': n.content},
            ],
          },
        );
        if (!mounted || first.generation != b.sessionGeneration) return;
        _notes.removeWhere(batch.contains);
        final saved = result['conversationId'];
        if (saved is! String) continue;
        for (final (i, n) in _notes.indexed) {
          if (n.thread.isEmpty && n.epoch == first.epoch) {
            _notes[i] = (
              key: n.key,
              role: n.role,
              content: n.content,
              thread: saved,
              epoch: n.epoch,
              generation: n.generation,
            );
          }
        }
        if (first.epoch == aiEpoch && conversationId.isEmpty)
          conversationId = saved;
      }
    } on SessionApiError catch (e) {
      // The conversation was deleted, or an older server cannot store notes.
      if (const {400, 404, 405, 413}.contains(e.status)) _notes.clear();
    } catch (_) {
      // Offline: kept in memory and retried.
    } finally {
      _savingNotes = false;
    }
  }

  /// Puts the answer buttons back when the last saved line is still an open bill.
  void restoreDueQuestion() {
    final last = chat.lastOrNull;
    if (last == null || !last.startsWith('Theo lịch, ')) return;
    final now = DateTime.now().toUtc().add(const Duration(hours: 7));
    final dues = b.dueWindow(now);
    final focus = dues.where((e) => b.debtPrompt(e, now) == last).firstOrNull;
    if (focus == null) return;
    checkInPrompt = last;
    reportCards[chat.length - 1] = {
      'type': 'debtWindow',
      'date': iso(now),
      'revision': b.revision,
      ...debtWindowFunds(now),
      'dues': dues,
      'focus': focus,
    };
  }

  void sendFromComposer(String text) {
    if (answerDecision(text)) return;
    if (moveData(text)) return;
    if (answerUnpaid(text)) return;
    final turn = interruptibleTurn;
    if (turn != null &&
        streaming != null &&
        canQueueText &&
        activeTools.isEmpty &&
        queuedMessages.isEmpty &&
        !queueNeedsReview &&
        !busy &&
        pendingPhotos.isEmpty &&
        text.trim().isNotEmpty &&
        text.trim().runes.length <= 5000) {
      turn.complete();
      interruptibleTurn = null;
      aiEpoch++;
      update(() {
        streaming = null;
        aiBusy = false;
      });
    }
    followChat.value = true;
    submitText(text);
  }

  /// Suggestions are a starting point: fill the composer so they can be edited first.
  void draftPrompt(String text) {
    if (message.text.isEmpty) {
      message.value = TextEditingValue(
        text: text,
        selection: TextSelection.collapsed(offset: text.length),
      );
    }
    composerFocus.requestFocus();
  }

  void submitText(String text) {
    if (!aiBusy) return ask(text);
    if (!canQueue || text.trim().isEmpty && !photosOnly) return;
    if (text.trim().runes.length > 5000) {
      ScaffoldMessenger.of(page).showSnackBar(
        const SnackBar(
          content: Text('Tin nhắn dài quá. Bạn rút gọn còn 5.000 ký tự nhé.'),
        ),
      );
      return;
    }
    update(() {
      if (queuedMessages.isEmpty) queuePaused = false;
      final item =
          _QueuedMessage(text.trim())
            ..files = chatFiles.toList()
            ..fileHistory = [
              for (final row in photosOnly ? <J>[] : fileMessages) {...row},
            ];
      // Documents stay in the composer for follow-up questions; photos belong to one message.
      if (photosOnly) chatFiles.clear();
      queuedMessages._items.add(item);
      message.clear();
    });
    composerFocus.requestFocus();
  }

  void sendNextText() {
    if (mounted &&
        active &&
        !aiBusy &&
        !busy &&
        queuedMessages.isNotEmpty &&
        aiGeneration == b.sessionGeneration) {
      if (queueNeedsReview) {
        if (!canQueueText ||
            message.text.isNotEmpty ||
            pendingExpenses != null) {
          ScaffoldMessenger.of(page).showSnackBar(
            const SnackBar(
              content: Text(
                'Hãy xử lý nội dung, tệp hoặc ngữ cảnh đang soạn trước khi xem tin chờ.',
              ),
            ),
          );
          return;
        }
        update(() {
          final item = queuedMessages._items.first;
          final uncertain = item.uncertain;
          final draft = queuedMessages.removeAt(0);
          message.value = TextEditingValue(
            text: draft,
            selection: TextSelection.collapsed(offset: draft.length),
          );
          chatFiles.addAll(item.files);
          fileMessages
            ..clear()
            ..addAll(item.fileHistory);
          entryScope = item.scope;
          entryDay = item.day;
          entryPhoto = item.photo;
          pendingExpenses = item.pending;
          if (uncertain) {
            uncertainDraft = true;
            tell(
              'Chưa rõ yêu cầu này đã được xử lý đến đâu. Hãy kiểm tra lịch sử và sổ trước khi gửi lại để tránh ghi trùng.',
            );
          }
          if (queuedMessages.isEmpty) queueNeedsReview = false;
        });
        composerFocus.requestFocus();
        return;
      }
      if (entryPhoto != null ||
          entryDay != null ||
          entryScope != null ||
          deviceLocked ||
          obscured ||
          viewingHistory)
        return;
      queuePaused = false;
      ask(queuedMessages.first, queued: true);
    }
  }

  void resumeQueue() {
    if (mounted &&
        queuedMessages.isNotEmpty &&
        !queuePaused &&
        !queueNeedsReview)
      sendNextText();
  }

  // Cú asks in the chat and the next message answers.
  Completer<bool>? decision;
  String decisionQuestion = '';
  bool decisionDeletes = false;
  String? decisionReply;
  bool get replyBlocked => aiBusy && decision == null;

  String maskMoney(String text) =>
      hide ? text.replaceAll(maskedAmount, '••••') : text;

  static final _yes = RegExp(
    r'^(?:(?:ừ|ừm|ừa|uh|ờ|ok|oke|okay|okie|yes|yep|có|đồng ý|đúng|chuẩn|được|xác nhận|làm|lưu|ghi|是|好|да)(?: (?:lại|vào|sổ|rồi|đi|nhé|nha|luôn|cú|ạ))*(?:[ ,]+|$))+$',
  );
  static final _yesDelete = RegExp(
    r'^(?:(?:ừ|ừm|ừa|uh|ờ|ok|oke|okay|okie|yes|yep|có|đồng ý|đúng|chuẩn|được|xác nhận|làm|xóa|xoá|是|好|да)(?: (?:rồi|đi|nhé|nha|luôn|cú|ạ))*(?:[ ,]+|$))+$',
  );
  static final _no = RegExp(
    r'^(?:không|ko|k|thôi|hủy|huỷ|đừng|bỏ|no|cancel|不|нет)(?:[ ,]+(?:không|thôi|cần|phải|lưu|ghi|làm|xóa|xoá|hủy|huỷ|bỏ|qua|nữa|đi|nhé|nha|cú|ạ))*$',
  );

  /// Returns true, false, or null when the person moved on to something else.
  Future<bool?> askInChat(String question, {bool deletes = false}) async {
    final epoch = aiEpoch, response = Completer<bool>();
    update(() {
      decision = response;
      decisionQuestion = question;
      decisionDeletes = deletes;
      decisionReply = null;
    });
    final yes = await response.future.timeout(
      const Duration(minutes: 5),
      onTimeout: () => false,
    );
    if (!mounted || epoch != aiEpoch) return null;
    final reply = decisionReply;
    update(() {
      decision = null;
      tell(maskMoney(question), full: question);
      if (reply != null) tell('Bạn · $reply');
    });
    return reply == null ? null : yes;
  }

  bool answerDecision(String text) {
    final pending = decision;
    if (pending == null ||
        pending.isCompleted ||
        deviceLocked ||
        obscured ||
        text.trim().isEmpty && chatFiles.isEmpty)
      return false;
    final answer = text.trim().toLowerCase().replaceAll(
      RegExp(r'[\s.!,]+$'),
      '',
    );
    final yes = (decisionDeletes ? _yesDelete : _yes).hasMatch(answer);
    if (chatFiles.isEmpty && (yes || _no.hasMatch(answer))) {
      decisionReply = text.trim();
      message.clear();
      pending.complete(yes);
      return true;
    }
    pending.complete(false);
    return false;
  }

  ({List<J> known, J missing, bool inferred})? pendingExpenses;
  final suggestions = <int, Map<String, String>>{};
  final reportCards = <int, J>{};
  final receiptCards = <int, J>{};
  final spendWarnings = <int, List<J>>{};
  final transactionCards = <int, List<String>>{};
  final importSummaries = <int, String>{};
  final financeCards =
      <
        int?,
        ({
          String label,
          String title,
          String date,
          int amount,
          String? debt,
          List<J> budgets,
          J? payment,
        })
      >{};
  final chatScroll = ScrollController(keepScrollOffset: false);
  final followChat = ValueNotifier(true);
  ValueNotifier<String>? streaming;
  final markdownReplies = <int>{};
  final usedTools = <int, String>{};
  final activeTools = <String>{};
  bool lastWasSpending = false;
  final chatFiles = <ChatFile>[];
  final sentPhotos = <int, List<Uint8List>>{};
  final fileMessages = <J>[];
  bool loadingFile = false;
  Completer<void>? fileReturn;
  void resumeFile() {
    if (deviceLocked || obscured) return;
    fileReturn?.complete();
    fileReturn = null;
  }

  final composerFocus = FocusNode();
  int aiEpoch = 0;
  String conversationId = '';
  DateTime? chatDay;
  Timer? midnight, checkInTimer;
  String? checkInPrompt;
  bool viewingHistory = false;

  bool checkingIn = false,
      checkingMessages = false,
      unreadCu = false,
      askNotifications = false;
  final seenProactive = <String>{};
  final proactiveReplies = <int>{};

  // Cú writes from the server at set times; show it without waiting for a reopen.
  Future<void> syncProactive({DateTime? at}) async {
    final owner = b.userId, generation = b.sessionGeneration, epoch = aiEpoch;
    bool blocked() =>
        !mounted ||
        !active ||
        !b.isReminderSession(generation, owner) ||
        epoch != aiEpoch ||
        lifecycle != AppLifecycleState.resumed ||
        deviceLocked ||
        obscured ||
        aiBusy ||
        busy ||
        openingLatest ||
        viewingHistory;
    final hour =
        (at ?? DateTime.now().toUtc().add(const Duration(hours: 7))).hour;
    if (checkingMessages ||
        owner.isEmpty ||
        b.demo ||
        hour < 8 ||
        hour >= 22 ||
        blocked())
      return;
    checkingMessages = true;
    try {
      final data = await b.api('ai/chats/latest?owner=$owner');
      if (blocked() || data['messages'] is! List) return;
      final fresh =
          (data['messages'] as List)
              .whereType<J>()
              .where(
                (m) =>
                    m['role'] == 'assistant' &&
                    m['proactive'] is String &&
                    !seenProactive.contains(m['proactive']),
              )
              .toList();
      if (fresh.isEmpty) return;
      update(() {
        if (conversationId.isEmpty &&
            chat.isEmpty &&
            data['conversationId'] is String) {
          conversationId = data['conversationId'];
        }
        aiGeneration ??= generation;
        for (final item in fresh) {
          seenProactive.add(item['proactive']);
          proactiveReplies.add(chat.length);
          markdownReplies.add(chat.length);
          chat.add(item['content'] as String);
        }
        if (tab != 2) unreadCu = true;
      });
      if (tab != 2 && ModalRoute.of(page)?.isCurrent == true) {
        ScaffoldMessenger.of(page).showSnackBar(
          SnackBar(
            content: Text(
              tr(
                'Cú vừa nhắn cho bạn.',
                'New message from Cú.',
                'Cú 发来新消息。',
                'Новое сообщение от Cú.',
              ),
            ),
            action: SnackBarAction(
              label: 'Xem',
              onPressed: () {
                if (mounted && active) go(2);
              },
            ),
          ),
        );
      }
    } catch (_) {
      // Quiet background check; the next one retries.
    } finally {
      checkingMessages = false;
    }
  }

  // Set while a due question is being answered, so Cú can move to the next one.
  int? _dueRevision;
  DateTime? _checkInClock;
  bool _askOnOpen = false;

  J? get dueCard {
    final card = reportCards[chat.length - 1];
    return checkInPrompt != null &&
            chat.lastOrNull == checkInPrompt &&
            card?['type'] == 'debtWindow' &&
            card?['syncing'] == null
        ? card
        : null;
  }

  Event dueFocus(J card) =>
      card['focus'] as Event? ??
      b.debtFocus(card['dues'] as List<Event>, card['date'])!;

  static final _unpaid = RegExp(
    r'^(?:chưa|chưa trả|chưa thanh toán)(?: (?:nhé|nha|cú|ạ|đâu|khoản này))*$',
  );

  /// "Chưa" needs no AI: remember it, then ask about the next bill.
  bool answerUnpaid(String text) {
    final card = dueCard;
    if (card == null ||
        aiBusy ||
        busy ||
        deviceLocked ||
        obscured ||
        chatFiles.isNotEmpty ||
        entryScope != null ||
        entryPhoto != null ||
        !_unpaid.hasMatch(
          text.trim().toLowerCase().replaceAll(RegExp(r'[\s.!,]+$'), ''),
        ))
      return false;
    final focus = dueFocus(card);
    final today = card['date'] as String;
    final tomorrow = iso(
      DateTime.parse('${today}T00:00:00Z').add(const Duration(days: 1)),
    );
    final until = focus.day.compareTo(tomorrow) > 0 ? focus.day : tomorrow;
    final when =
        until == tomorrow ? 'ngày mai' : 'ngày ${dm(DateTime.parse(until))}';
    update(() {
      checkInPrompt = null;
      message.clear();
      tell('Bạn · ${text.trim()}');
      tell(
        'Cú nhớ là ${paymentName(focus.name)} chưa trả. Cú sẽ hỏi lại $when.',
      );
    });
    unawaited(() async {
      await b.askDueLater(focus, until);
      await refreshNotifications();
      await offerCheckIn(at: _checkInClock, next: true);
    }());
    return true;
  }

  /// [next] continues with another bill right after an answer, skipping the usual pause.
  Future<void> offerCheckIn({DateTime? at, bool next = false}) async {
    final owner = b.userId, generation = b.sessionGeneration;
    if (checkingIn || owner.isEmpty || b.demo || openingLatest) return;
    final opened = _askOnOpen;
    next = next || opened;
    _askOnOpen = false;
    _checkInClock = at;
    final proactive = proactiveReplies.contains(chat.length - 1);
    final now = at ?? DateTime.now().toUtc().add(const Duration(hours: 7));
    if (now.hour < 8 || now.hour >= 22) return;
    checkingIn = true;
    try {
      final prefs = await b.checkInPreferences();
      if (prefs == null) return;
      final key = 'cu.checkIn.$owner';
      final epoch = aiEpoch, revision = b.revision, length = chat.length;
      bool blocked() =>
          epoch != aiEpoch ||
          revision != b.revision ||
          length != chat.length ||
          !mounted ||
          !active ||
          !b.isReminderSession(generation, owner) ||
          prefs.getBool(key) == false ||
          lifecycle != AppLifecycleState.resumed ||
          busy ||
          aiBusy ||
          deviceLocked ||
          obscured ||
          hide ||
          viewingHistory ||
          tab != 2 ||
          dictating ||
          message.text.isNotEmpty ||
          entryScope != null ||
          entryDay != null ||
          chatFiles.isNotEmpty ||
          pendingPhotos.isNotEmpty ||
          pendingExpenses != null ||
          queuedMessages.isNotEmpty ||
          loadingFile ||
          reportCards[chat.length - 1]?['syncing'] != null ||
          reportCards[chat.length - 1]?['type'] == 'photo_draft' ||
          !next && composerFocus.hasFocus ||
          ModalRoute.of(page)?.isCurrent != true;
      final slot =
          '${iso(now)}:${now.hour < 12
              ? 0
              : now.hour < 18
              ? 1
              : 2}';
      final previous = prefs.getString('$key.slot')?.split('|');
      if (blocked() ||
          !next &&
              (previous?.first == slot ||
                  now.millisecondsSinceEpoch -
                          (prefs.getInt('$key.last') ?? 0) <
                      10800000))
        return;
      final debts = b.dueWindow(now);
      final focus = b.nextDue(debts, now, prefs, again: opened);
      final remind = focus != null;
      if (!remind && (next || proactive)) return;
      int? trial;
      if (!remind && now.hour >= 12 && aiGeneration == generation) {
        for (final card in reportCards.values.toList().reversed) {
          if (card['date'] != iso(now) ||
              card['type'] != 'spendable' ||
              !const {
                'Còn lại theo mức dự tính hôm nay',
                'Có thể chi linh hoạt thêm hôm nay',
              }.contains(card['title']))
            continue;
          if (card['rows'] case [
            {'label': 'Mức bạn chọn', 'amount': final int amount},
            ...,
          ]) {
            trial = amount;
            break;
          }
        }
      }
      final daily =
          trial != null && trial > 0 ? await b.dailyCheckIn(now) : null;
      if (blocked()) return;
      final local =
          remind
              ? b.debtPrompt(focus, now)
              : b.checkIn(
                now,
                skipDebts: true,
                trial: trial,
                dailyLimit: daily?.limit,
                dailyReason: daily?.reason,
                shownBudget:
                    previous?.first == '${iso(now)}:0' && previous?.length == 2
                        ? previous!.last
                        : null,
              );
      final warning =
          now.hour < 18 &&
                  local?.startsWith('Theo lịch, ') != true &&
                  prefs.getString('$key.week') != iso(now)
              ? await b.weekCheckIn(now)
              : null;
      if (blocked()) return;
      final notice =
          !remind &&
                  warning == null &&
                  now.hour >= 12 &&
                  prefs.getString('$key.savings') != iso(now)
              ? await b.savingsCheckIn(now)
              : null;
      if (blocked()) return;
      final prompt =
          notice == null
              ? warning ?? local
              : "Tiết kiệm · ${notice['title']} · ${notice['status']}. ${notice['detail']}";
      if (prompt == null || chat.lastOrNull == prompt) return;
      update(() {
        if (aiGeneration != generation) resetAiConversation();
        aiGeneration = generation;
        checkInPrompt = prompt;
        if (remind) {
          reportCards[chat.length] = {
            'type': 'debtWindow',
            'date': iso(now),
            'revision': revision,
            ...debtWindowFunds(now),
            'dues': debts,
            'focus': focus,
          };
        }
        if (notice != null) reportCards[chat.length] = notice;
        tell(prompt);
      });
      if (remind) await b.markDueAsked(focus, now, prefs);
      if (warning != null) await prefs.setString('$key.week', iso(now));
      if (notice != null) await prefs.setString('$key.savings', iso(now));
      await prefs.setString(
        '$key.slot',
        now.hour < 12 && !remind && warning == null
            ? '$slot|${b.noticeId(prompt)}'
            : slot,
      );
      await prefs.setInt('$key.last', now.millisecondsSinceEpoch);
    } finally {
      checkingIn = false;
    }
  }

  void checkChatDay() {
    midnight?.cancel();
    if (!mounted || !active || b.demo) return;
    final today = b.today;
    if (chatDay == null && aiGeneration == null)
      aiGeneration = b.sessionGeneration;
    if (chatDay != null && today != chatDay && !aiBusy) {
      update(() {
        final sameSession = aiGeneration == b.sessionGeneration;
        final pending =
            sameSession
                ? List<_QueuedMessage>.of(queuedMessages._items)
                : <_QueuedMessage>[];
        final pendingDraft = sameSession && uncertainDraft;
        chat.clear();
        if (!sameSession) clearEntry();
        resetAiConversation();
        uncertainDraft = pendingDraft;
        for (final item in pending) {
          item.bubble = null;
        }
        queuedMessages._items.addAll(pending);
        aiGeneration = b.sessionGeneration;
        if (pending.isNotEmpty) {
          queuePaused = true;
          queueNeedsReview = true;
          tell(
            'Tin đang chờ thuộc ngày trước. Hãy xem lại ngữ cảnh và nội dung trước khi gửi.',
          );
          if (pending.any((item) => item.uncertain)) {
            tell(
              'Có tin chưa rõ kết quả. Hãy kiểm tra lịch sử và sổ trước khi gửi lại để tránh ghi trùng.',
            );
          }
        }
        if (pendingDraft)
          tell(
            'Có tin chưa rõ kết quả. Hãy kiểm tra lịch sử và sổ trước khi gửi lại để tránh ghi trùng.',
          );
      });
    }
    if (!aiBusy) chatDay = today;
    checkInTimer ??= Timer.periodic(const Duration(minutes: 5), (_) async {
      await saveNotes();
      await syncProactive();
      await offerCheckIn();
    });
    final next = DateTime.utc(
      today.year,
      today.month,
      today.day + 1,
    ).subtract(const Duration(hours: 7));
    final delay = next.difference(DateTime.now().toUtc());
    if (delay > Duration.zero) midnight = Timer(delay, checkChatDay);
  }

  ShorebirdUpdater? updater;
  Timer? patchCheck, patchFade;
  int? runningPatch, readyPatch;
  bool checkingPatch = false, downloadingPatch = false, showPatch = false;
  bool patchModalShown = false;
  DateTime? lastPatchCheck;

  int? aiGeneration;
  final aiMessages = <J>[];

  void clearChatCards() {
    financeCards.clear();
    transactionCards.clear();
    importSummaries.clear();
    receiptCards.clear();
    spendWarnings.clear();
    reportCards.clear();
    suggestions.clear();
    proactiveReplies.clear();
  }

  void resetAiConversation() {
    followChat.value = true;
    stopVoice();
    aiEpoch++;
    interruptibleTurn = null;
    queuedMessages.clear();
    queueNeedsReview = false;
    uncertainDraft = false;
    resolveSharing(false);
    if (decision?.isCompleted == false) decision!.complete(false);
    decision = null;
    clearChatCards();
    sentPhotos.clear();
    pendingExpenses = null;
    checkInPrompt = null;
    viewingHistory = false;
    conversationId = '';
    streaming = null;
    activeTools.clear();
    if (chat.isEmpty) {
      expandedReply = null;
      markdownReplies.clear();
      usedTools.clear();
    }
    lastWasSpending = false;
    aiBusy = false;
    aiGeneration = null;
    aiMessages.clear();
  }

  late DateTime day;
  late BuildContext page;
  late List<Event> events;
  @override
  void initState() {
    super.initState();
    b.onSpendAlerts = (rows) {
      if (!mounted || !active || deviceLocked || obscured || hide) return;
      final text = rows
          .map((row) => "${row['label']} ${cash(numOf(row['amount']))}")
          .join('\n');
      ScaffoldMessenger.maybeOf(
        page,
      )?.showSnackBar(SnackBar(content: Text(text)));
    };
    listenPaste((paste) {
      if (!mounted ||
          !composerFocus.hasFocus ||
          !active ||
          tab != 2 ||
          dictating ||
          loadingFile ||
          deviceLocked ||
          obscured ||
          ModalRoute.of(page)?.isCurrent != true)
        return false;
      unawaited(readFile(paste));
      return true;
    });
    loadSounds();
    WidgetsBinding.instance.addObserver(this);
    if (kReleaseMode &&
        !kIsWeb &&
        const {
          TargetPlatform.iOS,
          TargetPlatform.android,
        }.contains(defaultTargetPlatform)) {
      WidgetsBinding.instance.addPostFrameCallback((_) {
        if (!mounted) return;
        updater = ShorebirdUpdater();
        unawaited(refreshPatch());
      });
    }
    day = b.today;
    restoring = !active && b.canRestore;
    unawaited(initializeSession());
  }

  Future<void> initializeSession() async {
    try {
      await b.sample();
      if (mounted && !active && b.canRestore) await restoreSession();
    } catch (_) {
      if (mounted)
        update(() {
          restoring = false;
          error = 'Chưa thể dọn ảnh trên thiết bị. Vui lòng thử lại.';
        });
    }
  }

  Future<void> restoreSession() async {
    final attempt = ++_restoreAttempt;
    update(() {
      restoring = true;
      restoreFailed = false;
      error = '';
    });
    try {
      final restored = await b.restoreSession();
      if (attempt != _restoreAttempt || restored == null) return;
      update(() {
        active = restored;
        if (restored) tab = 2;
        day = b.today;
      });
      if (restored) {
        checkChatDay();
        unawaited(
          openLatest().then((_) async {
            await scanPhotos();
            await offerCheckIn();
          }),
        );
        unawaited(refreshNotifications(verifyDevice: true));
      }
    } catch (e) {
      if (attempt != _restoreAttempt) return;
      update(() {
        restoreFailed = true;
        error =
            e is String
                ? e
                : 'Không thể kiểm tra phiên. Kết nối lại rồi thử lại; phiên chưa bị xóa.';
      });
    } finally {
      if (attempt == _restoreAttempt) update(() => restoring = false);
    }
  }

  @override
  void dispose() {
    idleLock?.cancel();
    patchCheck?.cancel();
    patchFade?.cancel();
    WidgetsBinding.instance.removeObserver(this);
    midnight?.cancel();
    fileReturn?.complete();
    fileReturn = null;
    photoRetry?.cancel();
    checkInTimer?.cancel();
    resolveSharing(false);
    if (decision?.isCompleted == false) decision!.complete(false);
    stopVoice();
    soundEpoch++;
    player?.dispose();
    chatScroll.dispose();
    followChat.dispose();
    voiceLevel.dispose();
    b.onSpendAlerts = null;
    b.dispose();
    mail.dispose();
    password.dispose();
    listenPaste(null);
    composerFocus.dispose();
    message.dispose();
    super.dispose();
  }

  @override
  void didChangeAppLifecycleState(AppLifecycleState state) {
    lifecycle = state;
    if (state == AppLifecycleState.resumed) unawaited(refreshPatch());
    if (state != AppLifecycleState.resumed) _foregroundEpoch++;
    if (state != AppLifecycleState.resumed) hush();
    if ((state == AppLifecycleState.hidden ||
            state == AppLifecycleState.paused ||
            state == AppLifecycleState.detached) &&
        (dictating || reading != null)) {
      update(stopVoice);
    }
    if (state == AppLifecycleState.resumed && chatDay != null) checkChatDay();
    if (!b.nativeSession || !active || b.demo) return;
    update(() {
      obscured = state != AppLifecycleState.resumed;
      if ((state == AppLifecycleState.paused ||
              state == AppLifecycleState.hidden) &&
          b.lockEnabled) {
        if (deviceLocked && !unlockOnResume) lockAt = null;
        deviceLocked = true;
        unlockOnResume = !authenticating;
      }
    });
    if (state == AppLifecycleState.resumed) {
      if (deviceLocked && unlockOnResume) {
        unlockOnResume = false;
        if (lockAt?.isAfter(DateTime.now()) == true &&
            idleLock?.isActive == true) {
          update(() => deviceLocked = false);
        } else {
          unawaited(unlockDevice());
        }
      }
      resumeFile();
      unawaited(refreshNotifications(verifyDevice: true));
      unawaited(scanPhotos());
      unawaited(syncProactive().then((_) => resumeCheckIn()));
      resumeQueue();
    }
  }

  Future<void> resumeCheckIn() async {
    if (deviceLocked || obscured || !active || busy || aiBusy) return;
    final card = reportCards[chat.length - 1];
    if (checkInPrompt != null && card != null && card['type'] == 'debtWindow') {
      if (card['syncing'] == true) return;
      final owner = b.userId, generation = b.sessionGeneration;
      update(() => card['syncing'] = true);
      try {
        await b.reload();
      } catch (_) {
        if (mounted && b.isReminderSession(generation, owner)) {
          update(() => card['syncing'] = false);
        }
        return;
      }
      if (!mounted || !b.isReminderSession(generation, owner)) return;
      update(() => card.remove('syncing'));
      return;
    }
    await offerCheckIn();
  }

  bool _renewingPush = false;
  int _foregroundEpoch = 0;
  bool Function() pushGuard() {
    final epoch = _foregroundEpoch;
    return () => _canVerifyPush && epoch == _foregroundEpoch;
  }

  bool get _canVerifyPush =>
      mounted &&
      active &&
      !deviceLocked &&
      !obscured &&
      lifecycle == AppLifecycleState.resumed;

  Future<void> refreshNotifications({bool verifyDevice = false}) async {
    if (!active || !b.supportsNotifications || b.demo || b.userId.isEmpty)
      return;
    final owner = b.userId, generation = b.sessionGeneration;
    final lease = b.notificationLease;
    try {
      final status = await b.notificationStatus();
      if (!b.isReminderSession(generation, owner)) return;
      if (await b.notificationOpened() &&
          mounted &&
          b.isReminderSession(generation, owner)) {
        // Tapping a message from Cú opens the chat on that question.
        if (tab != 2) go(2);
        _askOnOpen = true;
        if (!openingLatest) unawaited(offerCheckIn());
      }
      final remote = status['remoteOnly'] == true;
      final prefs = await b.checkInPreferences();
      if (!b.isReminderSession(generation, owner)) return;
      final ask =
          !remote &&
          status['enabled'] != true &&
          status['permission'] == 'notDetermined' &&
          prefs != null &&
          prefs.getBool('cu.checkIn.$owner') != false &&
          prefs.getBool('cu.checkIn.$owner.notify') != false;
      if (mounted && ask != askNotifications)
        update(() => askNotifications = ask);
      if ((remote || status['enabled'] == true) &&
          status['permission'] == 'authorized') {
        final before = b.revision;
        await b.syncNotifications(checkInsOnly: remote);
        if (mounted &&
            b.isReminderSession(generation, owner) &&
            b.revision != before) {
          update(() {});
        }
        if (remote &&
            verifyDevice &&
            !_renewingPush &&
            _canVerifyPush &&
            b.isReminderSession(generation, owner)) {
          _renewingPush = true;
          try {
            await b.changeRemoteSource(
              true,
              renew: true,
              inForeground: pushGuard(),
            );
          } catch (e) {
            if (e is SessionApiError && e.status == 401) rethrow;
            if (_canVerifyPush && b.isReminderSession(generation, owner)) {
              update(
                () =>
                    error =
                        'Chưa xác minh được lịch từ máy chủ. Mở Thông báo iPhone để kiểm tra nguồn nhắc.',
              );
            }
          } finally {
            _renewingPush = false;
          }
        }
      }
    } on SessionApiError catch (e) {
      if (b.isReminderSession(generation, owner)) {
        if (e.status == 401) {
          Object cause = e;
          try {
            if (!await clearAndExit(
              notificationOwner: owner,
              notificationLease: lease,
            ))
              return;
          } catch (cleanupError) {
            cause = cleanupError;
          }
          update(
            () => error = cause is SessionApiError ? cause.message : '$cause',
          );
        } else {
          update(
            () =>
                error =
                    'Chưa thể đồng bộ thông báo. Hãy kết nối mạng và thử lại.',
          );
        }
      }
    } catch (_) {
      if (b.isReminderSession(generation, owner)) {
        update(
          () =>
              error =
                  'Chưa thể đồng bộ thông báo. Hãy kết nối mạng và thử lại.',
        );
      }
    }
  }

  Future<void> unlockDevice() async {
    if (authenticating || !deviceLocked || obscured) return;
    final generation = b.sessionGeneration, owner = b.userId;
    update(() => authenticating = true);
    final ok = await b.device.authenticate();
    if (!mounted || !b.isReminderSession(generation, owner)) return;
    update(() {
      authenticating = false;
      // Face ID can finish before iOS resumes. Keep the privacy overlay until then.
      if (ok &&
          (lifecycle == AppLifecycleState.resumed ||
              lifecycle == AppLifecycleState.inactive)) {
        deviceLocked = false;
        error = '';
      } else {
        error =
            'Chưa mở khóa. Thử lại bằng sinh trắc học hoặc mã khóa thiết bị.';
      }
    });
    resumeFile();
    if (!deviceLocked) {
      trackActivity();
      unawaited(resumeCheckIn());
    }
    if (!deviceLocked && !obscured) {
      unawaited(refreshNotifications(verifyDevice: true));
      unawaited(scanPhotos());
    }
  }

  Widget privacyScreen() => ColoredBox(
    color: bg,
    child: Center(
      child: Padding(
        padding: const EdgeInsets.all(24),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            Icon(LucideIcons.lock, color: green, size: 42),
            gap(),
            title('Quản gia được bảo vệ'),
            if (!obscured && error.isNotEmpty) txt(error, 13, red),
            if (!obscured) button('Mở khóa thiết bị', unlockDevice),
            if (!obscured)
              TextButton(
                onPressed:
                    () => run(() async {
                      await b.api('auth/logout', method: 'POST');
                      await clearAndExit();
                    }),
                child: Text(tr('Đăng xuất', 'Sign out', '退出登录', 'Выйти')),
              ),
          ],
        ),
      ),
    ),
  );

  StewardDesign get design => StewardDesign(dark);
  Color get card => design.surface;
  Color get green => design.accent;
  Color get incomeColor =>
      dark ? const Color(0xff65e5bc) : const Color(0xff08795c);
  Color get red => design.danger;
  Color get ink => design.ink;
  Color get muted => design.muted;
  Color get bg => design.canvas;
  Color get line => design.outline;
  String cash(int? n) =>
      hide
          ? '••••'
          : n == null
          ? 'Chưa thiết lập'
          : money(n);
  String signed(int n) => hide ? '••••' : '${n > 0 ? "+" : ""}${money(n)}';
  Object? _calendarKey;
  late List<Event> month;
  final _byDay = <String, List<Event>>{};
  final _indexedMonths = <String>{};

  void _refreshCalendar() {
    // Reloads replace data; local photo imports append rows and advance revision.
    final key = (
      b.sessionGeneration,
      b.userId,
      b.data,
      b.revision,
      iso(b.today),
      day.year,
      day.month,
    );
    if (_calendarKey == key) return;
    events = b.events(day);
    _byDay.clear();
    _indexedMonths.clear();
    month = _indexMonth(iso(day).substring(0, 7), events);
    _calendarKey = key;
  }

  List<Event> _indexMonth(String prefix, List<Event> rows) {
    final selected = rows.where((e) => e.day.startsWith(prefix)).toList();
    for (final e in selected) {
      (_byDay[e.day] ??= []).add(e);
    }
    _indexedMonths.add(prefix);
    return selected;
  }

  List<Event> on(DateTime t) {
    final date = iso(t), prefix = date.substring(0, 7);
    // A week may include debt and phường projections generated for another month.
    if (!_indexedMonths.contains(prefix)) _indexMonth(prefix, b.events(t));
    return _byDay[date] ?? const [];
  }

  int sum(Iterable<Event> a, [int s = 0]) {
    var result = 0;
    for (final e in a) {
      if (e.kind == 'transactions' && e.raw['refundOf'] != null) {
        if (s <= 0) result += e.value;
        continue;
      }
      final value = e.ledgerValue;
      if (s == 0 || value * s > 0) result += value;
    }
    return result;
  }

  String? paymentSource(J row) {
    if (row['cardId'] == null) return row['wallet'];
    final card =
        b.items('debts').where((d) => d['id'] == row['cardId']).firstOrNull;
    return 'Thẻ · ${card?['name'] ?? 'Tín dụng'}';
  }

  Widget txt(
    String x, [
    double size = 14,
    Color? c,
    FontWeight w = FontWeight.w500,
  ]) => Text(
    x,
    style: TextStyle(
      fontSize: size,
      color: c ?? ink,
      fontWeight: w,
      height: 1.34,
      letterSpacing: -.18,
    ),
  );
  Widget fit(
    String x, [
    double size = 14,
    Color? c,
    FontWeight weight = FontWeight.w700,
  ]) => FittedBox(
    fit: BoxFit.scaleDown,
    alignment: Alignment.centerLeft,
    child: txt(x, size, c, weight),
  );
  Widget box(Widget child, {double pad = 14, Color? color}) => Container(
    padding: EdgeInsets.all(pad),
    decoration: BoxDecoration(
      color: color ?? card,
      borderRadius: BorderRadius.circular(StewardDesign.radius),
      border: Border.all(color: color == null ? line : Colors.transparent),
    ),
    child: child,
  );
  Widget row(Widget a, Widget z) => Row(
    mainAxisAlignment: MainAxisAlignment.spaceBetween,
    children: [
      Flexible(child: a),
      const SizedBox(width: 8),
      Flexible(child: Align(alignment: Alignment.centerRight, child: z)),
    ],
  );
  Widget tap(Widget x, VoidCallback action) => Semantics(
    button: true,
    child: Material(
      type: MaterialType.transparency,
      child: InkWell(
        borderRadius: BorderRadius.circular(14),
        onTap: action,
        child: x,
      ),
    ),
  );
  Widget gap([double n = 12]) => SizedBox(height: n);
  Widget title(String name) => Padding(
    padding: const EdgeInsets.symmetric(vertical: 10),
    child: txt(name, 22, ink, FontWeight.w700),
  );
  Widget button(String label, VoidCallback fn) => SizedBox(
    width: double.infinity,
    child: FilledButton(onPressed: fn, child: Text(label)),
  );
  void update(VoidCallback fn) {
    if (!mounted) return;
    setState(() {
      fn();
      if (checkInPrompt != null && chat.lastOrNull == checkInPrompt) {
        final card = reportCards[chat.length - 1];
        if (card != null &&
            card['type'] == 'debtWindow' &&
            card['revision'] != b.revision) {
          refreshDebtPrompt(card);
        }
      }
    });
  }

  J debtWindowFunds(DateTime now) => {
    'cash': b.cash(now, b.events(now, asOf: now)),
    'protected':
        numOf(b.data['preferences']?['reserve']) +
        total(b.items('savingsGoals').map((g) => numOf(g['saved']))),
    'afterMinimum': total(b.statementRisks(now).map((e) => e.remaining)),
  };

  void refreshDebtPrompt(J card) {
    final date = card['date'] as String;
    final now = DateTime.parse(date);
    final old =
        card['focus'] as Event? ??
        b.debtFocus(card['dues'] as List<Event>, date)!;
    final dues = b.dueWindow(now);
    final same = dues.where(
      (e) =>
          e.kind == old.kind &&
          e.raw['id'] == old.raw['id'] &&
          e.day == old.day &&
          e.name == old.name,
    );
    // Never redirect a short answer to the next debt when the selected one disappears.
    if (same.length != 1) {
      reportCards.remove(chat.length - 1);
      checkInPrompt = null;
      chat.last = 'Lịch trả đã thay đổi. Cú đã bỏ nhắc khoản cũ.';
      noteChat(chat.last);
      return;
    }
    card['dues'] = dues;
    card['focus'] = same.single;
    card['revision'] = b.revision;
    card.addAll(debtWindowFunds(now));
    final shown = chat.last;
    chat.last = checkInPrompt = b.debtPrompt(same.single, now);
    if (chat.last != shown) noteChat(chat.last);
  }

  Future<void> openLegacy() async {
    if (!kIsWeb) return;
    try {
      if (await launchUrl(
        Uri.base.resolve('/legacy/'),
        webOnlyWindowName: '_self',
      ))
        return;
    } catch (_) {
      // Keep the failure visible rather than silently ignoring navigation.
    }
    update(
      () =>
          error =
              'Không thể mở bản tương thích. Truy cập /legacy/ trên trình duyệt.',
    );
  }

  void go(int i, [int f = 0]) => update(() {
    if (tab != i) {
      chime("tap");
      HapticFeedback.selectionClick();
    }
    if (i != 2) resolveSharing(false);
    if (i != 2) stopVoice();
    FocusManager.instance.primaryFocus?.unfocus();
    if (i == 2 && tab != 2) {
      followChat.value = true;
      unreadCu = false;
      beforeChat = tab;
      unawaited(offerCheckIn());
      checkChatDay();
    }
    tab = i;
    filter = f;
    query = '';
  });
  void select(DateTime d) {
    if (tab == 2) {
      stopVoice();
      composerFocus.unfocus();
    }
    update(() {
      day = d;
      tab = 0;
    });
    openDay();
  }

  Future<bool> clearAndExit({
    String? notificationOwner,
    String? notificationLease,
  }) async {
    final owner = notificationOwner ?? b.userId;
    final lease =
        notificationLease ??
        (b.supportsNotifications ? b.notificationLease : null);
    update(() => active = false);
    final exit = exitAccount();
    final generation = b.sessionGeneration;
    var notificationFailed = false;
    Object? sessionFailure;
    try {
      await exit;
    } catch (error) {
      sessionFailure = error;
    }
    if (b.sessionGeneration != generation) return false;
    try {
      await b.clearNotifications(owner, lease: lease);
    } catch (_) {
      notificationFailed = true;
    }
    if (b.sessionGeneration != generation) return false;
    try {
      await b.clearDeviceSession();
    } catch (error) {
      sessionFailure ??= error;
    }
    if (b.sessionGeneration != generation) return false;
    if (notificationFailed && sessionFailure != null) {
      throw 'Không thể xóa lịch thông báo và phiên đăng nhập trên thiết bị.';
    }
    if (notificationFailed) throw 'Không thể xóa lịch thông báo trên thiết bị.';
    if (sessionFailure != null) throw sessionFailure;
    return true;
  }

  /// Saves something. Only another save has to wait; the app stays usable.
  Future<void> run(Future<void> Function() fn) async {
    if (busy) {
      if (active) {
        ScaffoldMessenger.maybeOf(page)?.showSnackBar(
          const SnackBar(
            content: Text(
              'Cú đang lưu việc trước. Bạn thử lại sau giây lát nhé.',
            ),
          ),
        );
      }
      return;
    }
    update(() => busy = true);
    try {
      await _guard(fn);
    } finally {
      update(() => busy = false);
    }
  }

  /// Fetches something to show. Never blocks a touch; a second tap is ignored.
  Future<void> load(Future<void> Function() fn) async {
    if (loading) return;
    update(() => loading = true);
    try {
      await _guard(fn);
    } finally {
      update(() => loading = false);
    }
  }

  Future<void> openLatest() async {
    openingLatest = true;
    try {
      await _guard(() => openChat('latest'));
    } finally {
      openingLatest = false;
    }
  }

  Future<void> _guard(Future<void> Function() fn) async {
    final owner = b.userId, generation = b.sessionGeneration;
    final startedSignedIn = active && !b.demo;
    update(() => error = '');
    try {
      await fn();
    } catch (e) {
      if (e is SessionApiError &&
          e.status == 401 &&
          startedSignedIn &&
          !b.isReminderSession(generation, owner)) {
        return;
      }
      Object cause = e;
      if (e is SessionApiError && e.status == 401 && active && !b.demo) {
        try {
          if (!await clearAndExit()) return;
        } catch (cleanupError) {
          cause = cleanupError;
        }
      }
      error =
          cause is SessionApiError
              ? cause.message
              : cause is String
              ? cause
              : 'Không thể kết nối. Kiểm tra mạng và đồng bộ trước khi thử lại.';
      update(() {});
    }
  }

  @override
  Widget build(BuildContext context) {
    if (active && b.lockEnabled && !deviceLocked && !obscured && lockAt == null)
      trackActivity();
    _refreshCalendar();
    if (active && readyPatch != null && !patchModalShown) {
      WidgetsBinding.instance.addPostFrameCallback((_) {
        if (mounted && !deviceLocked && !obscured) showPatchRestartModal();
      });
    }
    return MaterialApp(
      debugShowCheckedModeBanner: false,
      title: 'Cú Quản Gia Thu Chi',
      locale: chosenLanguage == null ? null : Locale(chosenLanguage!),
      supportedLocales: supportedLanguages,
      localeListResolutionCallback: resolveLanguage,
      localizationsDelegates: GlobalMaterialLocalizations.delegates,
      theme: design.theme(),
      builder:
          (context, child) => AnnotatedRegion<SystemUiOverlayStyle>(
            value:
                (!active && !restoring && !restoreFailed || dark)
                    ? SystemUiOverlayStyle.light
                    : SystemUiOverlayStyle.dark,
            child: Stack(
              children: [
                if (child != null)
                  ExcludeSemantics(
                    excluding: obscured || deviceLocked,
                    child: AbsorbPointer(
                      absorbing: obscured || deviceLocked,
                      child: Listener(
                        onPointerDown: (_) => trackActivity(),
                        child: child,
                      ),
                    ),
                  ),
                if (spark > 0 && active) savedCoin(),
                if (obscured || deviceLocked)
                  Positioned.fill(child: Material(child: privacyScreen())),
              ],
            ),
          ),
      home: Builder(
        builder: (ctx) {
          page = ctx;
          Localizations.localeOf(
            ctx,
          ); // Rebuild the home contents on system language changes.
          final chatting = active && tab == 2;
          return PopScope(
            canPop: !chatting,
            onPopInvokedWithResult: (popped, _) {
              if (!popped && chatting) go(beforeChat);
            },
            child: Scaffold(
              backgroundColor:
                  !active && !restoring && !restoreFailed
                      ? const Color(0xff091d43)
                      : chatting
                      ? chatPaper
                      : bg,
              body: SafeArea(
                child: Center(
                  child: ConstrainedBox(
                    constraints: BoxConstraints(
                      maxWidth:
                          !active
                              ? 1000
                              : tab == 0
                              ? 1120
                              : 760,
                    ),
                    child: AbsorbPointer(
                      // Only sign-in waits; everything else stays usable.
                      absorbing: busy && !active,
                      child: Stack(
                        children: [
                          Column(
                            children: [
                              if (showPatch &&
                                  (!active || readyPatch == null) &&
                                  !deviceLocked &&
                                  !obscured)
                                patchNotice(),
                              if (error.isNotEmpty)
                                box(
                                  row(
                                    txt(error, 13, red),
                                    IconButton(
                                      onPressed: () => update(() => error = ''),
                                      icon: const Icon(LucideIcons.x),
                                    ),
                                  ),
                                ),
                              Expanded(
                                child:
                                    restoring
                                        ? const Center(
                                          child: CircularProgressIndicator(),
                                        )
                                        : restoreFailed
                                        ? Center(
                                          child: Padding(
                                            padding: const EdgeInsets.all(24),
                                            child: Column(
                                              mainAxisSize: MainAxisSize.min,
                                              children: [
                                                txt(
                                                  'Chưa thể khôi phục phiên đăng nhập',
                                                  16,
                                                ),
                                                gap(),
                                                button(
                                                  'Thử lại',
                                                  restoreSession,
                                                ),
                                                if (b.nativeSession)
                                                  TextButton(
                                                    onPressed:
                                                        () => run(() async {
                                                          await clearAndExit();
                                                        }),
                                                    child: const Text(
                                                      'Quên phiên trên thiết bị và đăng nhập lại',
                                                    ),
                                                  ),
                                              ],
                                            ),
                                          ),
                                        )
                                        : !active
                                        ? login()
                                        : AnimatedSwitcher(
                                          duration: Duration.zero,
                                          reverseDuration: Duration.zero,
                                          transitionBuilder:
                                              (child, _) => child,
                                          switchInCurve: Curves.easeOutCubic,
                                          switchOutCurve: Curves.easeIn,
                                          child: KeyedSubtree(
                                            key: ValueKey(tab),
                                            child:
                                                [
                                                  calendar,
                                                  ledger,
                                                  assistant,
                                                ][tab](),
                                          ),
                                        ),
                              ),
                              if (active &&
                                  MediaQuery.viewInsetsOf(ctx).bottom == 0)
                                menu(ctx),
                            ],
                          ),
                          if ((busy || loading) &&
                              (ModalRoute.of(ctx)?.isCurrent ?? true))
                            waitingNote(busy ? 'Đang lưu…' : 'Đang tải…'),
                        ],
                      ),
                    ),
                  ),
                ),
              ),
            ),
          );
        },
      ),
    );
  }

  Widget menu(BuildContext context) {
    const duration = Duration.zero;
    Widget menuIcon(int index, {bool raised = false}) {
      if (index == 1) {
        final size = raised ? 42.0 : 32.0;
        return Image.asset(
          'assets/cu-fly.png',
          width: size,
          height: size,
          fit: BoxFit.cover,
          excludeFromSemantics: true,
        );
      }
      return Icon(
        index == 0 ? LucideIcons.calendarDays : LucideIcons.wallet,
        color: raised ? Colors.white : null,
        size: raised ? 23 : null,
      );
    }

    final labels = [
      tr('Lịch tài chính', 'Calendar', '日历', 'Календарь'),
      tr('Trợ lý', 'Assistant', '助手', 'Помощник'),
      tr('Thu chi', 'Finances', '收支', 'Финансы'),
    ];
    const tabs = [0, 2, 1];
    final selected = tabs.indexOf(tab);
    return Padding(
      padding: EdgeInsets.fromLTRB(
        14,
        0,
        14,
        MediaQuery.paddingOf(context).bottom > 0 ? 5 : 2,
      ),
      child: ConstrainedBox(
        constraints: const BoxConstraints(maxWidth: 520),
        child: TweenAnimationBuilder<double>(
          duration: duration,
          curve: Curves.easeInOutCubic,
          tween: Tween(end: selected.toDouble()),
          builder:
              (context, position, child) => LayoutBuilder(
                builder: (_, size) {
                  final center = size.maxWidth * (position + .5) / 3;
                  return SizedBox(
                    height: 68,
                    child: Stack(
                      children: [
                        Positioned.fill(
                          top: 12,
                          child: PhysicalShape(
                            clipper: _MenuCurve(center),
                            color: card,
                            elevation: 3,
                            shadowColor: const Color(0x29253b75),
                            child: const SizedBox.expand(),
                          ),
                        ),
                        Positioned.fill(top: 12, child: child!),
                        Positioned(
                          left: center - 23,
                          top: 0,
                          child: IgnorePointer(
                            child: ExcludeSemantics(
                              child: Container(
                                width: 46,
                                height: 46,
                                decoration: const BoxDecoration(
                                  shape: BoxShape.circle,
                                  gradient: StewardDesign.blue,
                                  boxShadow: [
                                    BoxShadow(
                                      color: Color(0x483855e5),
                                      offset: Offset(0, 5),
                                      blurRadius: 12,
                                    ),
                                  ],
                                ),
                                child: Center(
                                  child: menuIcon(
                                    position.round(),
                                    raised: true,
                                  ),
                                ),
                              ),
                            ),
                          ),
                        ),
                        Positioned(
                          left: size.maxWidth / 2 - 30,
                          width: 60,
                          top: 0,
                          height: 52,
                          child: ExcludeSemantics(
                            child: holdOwl(
                              const SizedBox.expand(key: ValueKey('owl-hold')),
                              () {
                                if (tab != 2) go(2);
                              },
                            ),
                          ),
                        ),
                      ],
                    ),
                  );
                },
              ),
          child: NavigationBar(
            height: 56,
            backgroundColor: Colors.transparent,
            indicatorColor: Colors.transparent,
            surfaceTintColor: Colors.transparent,
            elevation: 0,
            animationDuration: Duration.zero,
            selectedIndex: selected,
            onDestinationSelected: (i) {
              if (i != selected) go(tabs[i]);
            },
            destinations: [
              for (final (i, label) in labels.indexed)
                NavigationDestination(
                  icon: Badge(
                    isLabelVisible:
                        tabs[i] == 2 && (unreadCu || pendingPhotos.isNotEmpty),
                    label: Text(
                      (pendingPhotos.length + (unreadCu ? 1 : 0)).toString(),
                    ),
                    child: menuIcon(i),
                  ),
                  selectedIcon: const SizedBox.square(dimension: 23),
                  label: label,
                ),
            ],
          ),
        ),
      ),
    );
  }

  Widget circle(IconData icon, VoidCallback fn, {bool primary = false}) =>
      IconButton.filled(
        tooltip:
            primary
                ? tr(
                  'Thêm giao dịch',
                  'Add transaction',
                  '添加交易',
                  'Добавить операцию',
                )
                : tr('Nhắc hạn', 'Reminders', '提醒', 'Напоминания'),
        onPressed: fn,
        style: IconButton.styleFrom(
          backgroundColor:
              primary ? const Color(0xff6342da) : card.withAlpha(180),
          foregroundColor: primary ? Colors.white : ink,
        ),
        icon: Icon(icon, size: 22),
      );
  void numberListSheet(
    String label,
    String period,
    int amount,
    List<({String name, String detail, int? value})> rows, {
    Color? color,
    String? action,
    VoidCallback? onAction,
    String? hint,
  }) {
    showModalBottomSheet<void>(
      context: page,
      showDragHandle: true,
      useSafeArea: true,
      isScrollControlled: true,
      backgroundColor: card,
      constraints: const BoxConstraints(maxWidth: 640),
      builder:
          (c) => SafeArea(
            child: ConstrainedBox(
              constraints: BoxConstraints(
                maxHeight: MediaQuery.sizeOf(c).height * .66,
              ),
              child: Padding(
                padding: const EdgeInsets.fromLTRB(20, 0, 20, 16),
                child: Column(
                  mainAxisSize: MainAxisSize.min,
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  children: [
                    Row(
                      children: [
                        Expanded(child: txt(label, 20, ink, FontWeight.w700)),
                        IconButton(
                          tooltip: tr('Đóng', 'Close', '关闭', 'Закрыть'),
                          onPressed: () => Navigator.pop(c),
                          icon: const Icon(LucideIcons.x),
                        ),
                      ],
                    ),
                    txt(period, 13, muted),
                    fit(
                      rows.isNotEmpty && rows.every((r) => r.value == null)
                          ? tr('Chưa rõ', 'Unknown', '未知', 'Неизвестно')
                          : cash(amount),
                      26,
                      color ?? ink,
                    ),
                    if (hint != null) txt(hint, 13, muted),
                    gap(10),
                    if (rows.isEmpty)
                      txt(
                        tr(
                          'Chưa có khoản nào trong kỳ này.',
                          'No entries in this period.',
                          '本期暂无记录。',
                          'За этот период записей нет.',
                        ),
                        14,
                        muted,
                      )
                    else
                      Flexible(
                        child: ListView.separated(
                          shrinkWrap: true,
                          itemCount: rows.length,
                          separatorBuilder:
                              (_, _) => Divider(height: 1, color: line),
                          itemBuilder: (_, i) {
                            final row = rows[i];
                            return Padding(
                              padding: const EdgeInsets.symmetric(vertical: 12),
                              child: Row(
                                children: [
                                  Expanded(
                                    child: Column(
                                      crossAxisAlignment:
                                          CrossAxisAlignment.start,
                                      children: [
                                        txt(row.name, 15, ink, FontWeight.w600),
                                        txt(row.detail, 12, muted),
                                      ],
                                    ),
                                  ),
                                  const SizedBox(width: 8),
                                  Flexible(
                                    child: fit(
                                      row.value == null
                                          ? tr(
                                            'Chưa rõ',
                                            'Unknown',
                                            '未知',
                                            'Неизвестно',
                                          )
                                          : cash(row.value),
                                      15,
                                      row.value == null ? muted : color ?? ink,
                                    ),
                                  ),
                                ],
                              ),
                            );
                          },
                        ),
                      ),
                    if (action != null && onAction != null)
                      TextButton(
                        onPressed: () {
                          Navigator.pop(c);
                          onAction();
                        },
                        child: Text(action),
                      ),
                  ],
                ),
              ),
            ),
          ),
    );
  }

  Widget hero(bool compact) {
    final due = month.where((e) => !e.done);
    final end = DateTime(day.year, day.month + 1, 0);
    final balance = b.cash(b.today, events);
    final forecast = b.cash(end, events, forecast: true);
    final balances = b.paymentsThrough(iso(b.today)).balances;
    final debt = total(balances.values);
    final overdrawn = (balance ?? 0) < 0;
    final checkDue = due.any((x) => x.marker && x.reference! > 0);
    final period =
        appLanguage == 'vi'
            ? 'Tháng ${day.month}/${day.year}'
            : MaterialLocalizations.of(page).formatMonthYear(day);
    final until = localDate(iso(b.today));
    final today = tr('Đến $until', 'As of $until', '截至 $until', 'На $until');
    final edit = b.demo ? openingBalance : () => chatBalance();
    void cashDetails() {
      if (hide) return update(() => hide = false);
      if (balance == null) return edit();
      final opening = b.data['cashOpening'];
      final start = opening['date'] as String;
      numberListSheet(
        tr('Tiền còn', 'Cash left', '剩余现金', 'Остаток денег'),
        today,
        balance,
        [
          (
            name: tr(
              'Số dư ban đầu',
              'Opening balance',
              '初始余额',
              'Начальный баланс',
            ),
            detail: localDate(start),
            value: numOf(opening['amount']),
          ),
          for (final e in events.reversed)
            if (e.done &&
                e.cashValue != 0 &&
                e.day.compareTo(start) >= 0 &&
                e.day.compareTo(iso(b.today)) <= 0)
              (name: e.name, detail: localDate(e.day), value: e.cashValue),
        ],
        hint: tr(
          'Số dư ban đầu cộng tiền vào, trừ tiền ra đã ghi.',
          'Opening balance plus recorded money in, minus money out.',
          '初始余额加已记收入，减已记支出。',
          'Начальный баланс плюс учтённые поступления минус расходы.',
        ),
        action: tr(
          'Cập nhật số dư',
          'Update balance',
          '更新余额',
          'Обновить баланс',
        ),
        onAction: edit,
      );
    }

    Widget metric(
      String label,
      Iterable<Event> entries,
      int? Function(Event) value,
      Color color, {
      String? hint,
      VoidCallback? more,
      bool small = false,
    }) {
      final rows = entries.toList();
      final amounts = rows.map(value).whereType<int>();
      final amount = total(amounts);
      final partial = amounts.length != rows.length;
      final unknown = partial && amounts.isEmpty;
      return Expanded(
        child: tap(
          Padding(
            padding: const EdgeInsets.symmetric(vertical: 7),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Row(
                  children: [
                    Flexible(
                      child:
                          small
                              ? fit(label, 12, muted, FontWeight.w400)
                              : txt(label, 13, muted),
                    ),
                    if (!small)
                      Icon(LucideIcons.chevronRight, size: 14, color: muted),
                  ],
                ),
                gap(2),
                // Color is for money that needs attention; nothing or unknown stays quiet.
                fit(
                  unknown
                      ? tr('Chưa rõ', 'Unknown', '未知', 'Неизвестно')
                      : cash(amount),
                  small ? 14 : 17,
                  unknown || amount == 0 ? muted : color,
                ),
                if (partial && amounts.isNotEmpty)
                  txt(
                    tr(
                      'Chưa đủ lịch',
                      'Incomplete schedule',
                      '计划不完整',
                      'График неполный',
                    ),
                    11,
                    muted,
                  ),
              ],
            ),
          ),
          () => numberListSheet(
            label,
            period,
            amount,
            [
              for (final e in rows)
                (
                  name:
                      (e.loan?['borrower'] ?? e.debt?['name'] ?? e.name)
                          .toString(),
                  detail: localDate(e.day),
                  value: value(e),
                ),
            ],
            color: color,
            hint:
                partial
                    ? tr(
                      'Chưa cộng các kỳ chưa tách được tiền lãi.',
                      'Excludes payments whose interest is not yet known.',
                      '未计入尚无法拆分利息的期数。',
                      'Без платежей, где проценты ещё не выделены.',
                    )
                    : hint,
            action: tr(
              'Xem thu chi',
              'View finances',
              '查看收支',
              'Открыть финансы',
            ),
            onAction: more,
          ),
        ),
      );
    }

    Widget pair(Widget left, Widget right) => Row(
      children: [
        left,
        Container(
          width: 1,
          height: 32,
          color: line,
          margin: const EdgeInsets.symmetric(horizontal: 12),
        ),
        right,
      ],
    );
    int? interest(Event e) => e.done ? numOf(e.raw['interest']) : e.interestDue;
    final paid = month.where(
      (e) => e.done && e.kind == 'payments' && interest(e)! > 0,
    );
    final received = month.where(
      (e) => e.done && e.kind == 'receipts' && interest(e)! > 0,
    );
    final unpaid = due.where(
      (e) => e.kind == 'debts' && !e.marker && interest(e) != 0,
    );
    final short = MediaQuery.sizeOf(page).height < 620;
    final hasDebts =
        balances.isNotEmpty ||
        b.items('receivables').isNotEmpty ||
        paid.isNotEmpty;
    final hasMore = short || hasDebts;
    final title = ConstrainedBox(
      constraints: const BoxConstraints(minHeight: 44),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          txt(period, 14, ink, FontWeight.w700),
          if (hasMore) ...[
            const SizedBox(width: 4),
            Icon(
              moreTotals ? LucideIcons.chevronUp : LucideIcons.chevronDown,
              size: 18,
              color: green,
            ),
          ],
        ],
      ),
    );
    final monthlyDetails = Column(
      children: [
        Row(
          children: [
            // Interest and total debt stay folded so the whole month fits below.
            if (hasMore)
              Tooltip(
                message:
                    moreTotals
                        ? tr(
                          'Thu gọn số liệu',
                          'Show fewer figures',
                          '收起数据',
                          'Скрыть детали',
                        )
                        : tr(
                          'Xem thêm số liệu',
                          'Show more figures',
                          '显示更多数据',
                          'Показать больше',
                        ),
                child: tap(title, () => update(() => moreTotals = !moreTotals)),
              )
            else
              title,
            const SizedBox(width: 12),
            if (!hide && !checkDue && !overdrawn && (forecast ?? 0) < 0)
              Expanded(
                child: tap(
                  Align(
                    alignment: Alignment.centerRight,
                    child: fit(
                      tr(
                        'Thiếu hụt đến cuối tháng: ${cash(-forecast!)}',
                        'Short by month end: ${cash(-forecast)}',
                        '月底缺口：${cash(-forecast)}',
                        'Не хватит к концу месяца: ${cash(-forecast)}',
                      ),
                      12,
                      red,
                    ),
                  ),
                  () => go(1, 2),
                ),
              )
            else if (!hide &&
                balance != null &&
                !overdrawn &&
                (checkDue || forecast != null && forecast >= 0))
              Expanded(
                child: Align(
                  alignment: Alignment.centerRight,
                  child: fit(
                    checkDue
                        ? tr(
                          'Cần đối soát',
                          'Check balance',
                          '待核对',
                          'Нужна сверка',
                        )
                        : tr(
                          'Cuối tháng ${cash(forecast)}',
                          'Month end ${cash(forecast)}',
                          '月末 ${cash(forecast)}',
                          'Конец месяца ${cash(forecast)}',
                        ),
                    12,
                    muted,
                  ),
                ),
              ),
          ],
        ),
        if (moreTotals || !short)
          pair(
            metric(
              tr('Còn phải thu', 'To receive', '待收', 'К получению'),
              due.where((e) => e.ledgerValue > 0),
              (e) => e.ledgerValue,
              incomeColor,
              more: () => go(1, 1),
            ),
            metric(
              tr('Còn phải trả', 'To pay', '待付', 'К оплате'),
              due.where((e) => e.ledgerValue < 0),
              (e) => -e.ledgerValue,
              red,
              more: () => go(1, 2),
            ),
          ),
        if (moreTotals && hasDebts) ...[
          Divider(height: 1, color: line),
          Row(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              metric(
                tr('Lãi phải trả', 'Interest due', '应付利息', 'Проценты к оплате'),
                unpaid,
                interest,
                red,
                small: true,
                hint: tr(
                  'Phần lãi còn thiếu theo lịch tháng này, không gồm gốc và phí.',
                  'Interest still due this month, without principal or fees.',
                  '本月计划中未付的利息，不含本金和费用。',
                  'Неуплаченные проценты за месяц, без основного долга и комиссий.',
                ),
              ),
              const SizedBox(width: 10),
              metric(
                tr('Lãi đã trả', 'Interest paid', '已付利息', 'Проценты уплачены'),
                paid,
                interest,
                ink,
                small: true,
                hint: tr(
                  'Chỉ tính tiền lãi đã thanh toán trong tháng.',
                  'Only interest paid this month.',
                  '仅计本月已付的利息。',
                  'Только проценты, уплаченные в этом месяце.',
                ),
              ),
              const SizedBox(width: 10),
              metric(
                tr(
                  'Lãi đã thu',
                  'Interest earned',
                  '已收利息',
                  'Проценты получены',
                ),
                received,
                interest,
                incomeColor,
                small: true,
                hint: tr(
                  'Tiền lãi thực nhận từ các khoản cho vay.',
                  'Interest actually received on money you lent.',
                  '借出款项实际收到的利息。',
                  'Фактически полученные проценты по выданным займам.',
                ),
              ),
            ],
          ),
        ],
        if (moreTotals && balances.isNotEmpty) ...[
          Divider(height: 1, color: line),
          tap(
            ConstrainedBox(
              constraints: const BoxConstraints(minHeight: 44),
              child: Row(
                children: [
                  txt(
                    tr(
                      'Dư nợ hiện tại',
                      'Current debt',
                      '当前欠款',
                      'Текущий долг',
                    ),
                    13,
                    muted,
                  ),
                  const SizedBox(width: 12),
                  Expanded(
                    child: Align(
                      alignment: Alignment.centerRight,
                      child: fit(cash(debt), 16, debt > 0 ? red : ink),
                    ),
                  ),
                  Icon(LucideIcons.chevronRight, size: 18, color: muted),
                ],
              ),
            ),
            () => numberListSheet(
              tr('Dư nợ hiện tại', 'Current debt', '当前欠款', 'Текущий долг'),
              today,
              debt,
              [
                for (final d in b.items('debts'))
                  if (balances[d['id']] != 0)
                    (
                      name: d['name'].toString(),
                      detail:
                          d['lender']?.toString() ??
                          tr('Dư nợ', 'Debt', '欠款', 'Долг'),
                      value: balances[d['id']],
                    ),
              ],
              hint: tr(
                'Dư nợ tất cả các khoản, chưa cộng lãi tương lai.',
                'All debts, without future interest.',
                '所有欠款，不含未来利息。',
                'Все долги без будущих процентов.',
              ),
              action: tr(
                'Xem khoản nợ và lãi toàn kỳ',
                'View debts and full-term interest',
                '查看欠款及全期利息',
                'Долги и проценты за весь срок',
              ),
              onAction: () => module('debts'),
            ),
          ),
        ],
      ],
    );
    return Container(
      margin: EdgeInsets.fromLTRB(12, 4, 12, compact ? 6 : 12),
      padding: const EdgeInsets.fromLTRB(16, 4, 16, 4),
      decoration: BoxDecoration(
        color: card,
        borderRadius: BorderRadius.circular(22),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              Semantics(
                label: tr(
                  'Trò chuyện với Cú',
                  'Chat with Cú',
                  '与 Cú 聊天',
                  'Чат с Cú',
                ),
                button: true,
                child: holdOwl(
                  SizedBox(width: 44, child: owlFlight(40)),
                  () => go(2),
                ),
              ),
              Expanded(
                child: TextButton(
                  onPressed: settings,
                  style: TextButton.styleFrom(
                    alignment: Alignment.centerLeft,
                    padding: EdgeInsets.zero,
                  ),
                  child: Row(
                    children: [
                      Flexible(child: fit('Cú Quản Gia', 15, ink)),
                      Icon(LucideIcons.chevronDown, size: 16, color: ink),
                    ],
                  ),
                ),
              ),
              IconButton(
                tooltip:
                    hide
                        ? tr(
                          'Hiện số dư',
                          'Show balance',
                          '显示余额',
                          'Показать баланс',
                        )
                        : tr(
                          'Ẩn số dư',
                          'Hide balance',
                          '隐藏余额',
                          'Скрыть баланс',
                        ),
                onPressed: () => update(() => hide = !hide),
                icon: Icon(
                  hide ? LucideIcons.eyeOff : LucideIcons.eye,
                  size: 19,
                ),
              ),
              circle(LucideIcons.bell, reminders),
              circle(LucideIcons.plus, () => startEntry(day), primary: true),
            ],
          ),
          tap(
            Container(
              width: double.infinity,
              padding: EdgeInsets.symmetric(
                horizontal: 14,
                vertical: compact ? 8 : 12,
              ),
              decoration: BoxDecoration(
                color: green.withAlpha(dark ? 25 : 15),
                borderRadius: BorderRadius.circular(16),
              ),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Row(
                    children: [
                      Expanded(
                        child: txt(
                          tr('Tiền còn', 'Cash left', '剩余现金', 'Остаток денег'),
                          14,
                          muted,
                        ),
                      ),
                      Icon(LucideIcons.chevronRight, size: 18, color: green),
                    ],
                  ),
                  fit(
                    balance == null && !hide
                        ? tr(
                          'Thiết lập số dư',
                          'Set balance',
                          '设置余额',
                          'Указать баланс',
                        )
                        : cash(balance),
                    compact ? 24 : 29,
                    overdrawn && !hide ? red : ink,
                  ),
                  if (!hide && balance != null)
                    txt(
                      overdrawn
                          ? tr(
                            'Sổ đang âm · Chạm để đối chiếu',
                            'Balance is negative · Tap to review',
                            '账面为负 · 点按核对',
                            'Баланс отрицательный · Нажмите для сверки',
                          )
                          : tr(
                            'Tiền đang có · Không tính phải thu/phải trả',
                            'Money currently held · Excludes receivables/payables',
                            '账上现有资金 · 不含应收应付',
                            'Деньги сейчас · Без дебиторки и долгов',
                          ),
                      12,
                      green,
                    ),
                ],
              ),
            ),
            cashDetails,
          ),
          monthlyDetails,
        ],
      ),
    );
  }

  Widget calendar() => LayoutBuilder(
    builder: (c, size) {
      final compact = !week && size.maxHeight < 660;
      final first = week ? day : DateTime(day.year, day.month);
      final start = DateTime(
        first.year,
        first.month,
        first.day - first.weekday + 1,
      );
      final cells =
          week
              ? 7
              : ((first.weekday -
                              1 +
                              DateTime(day.year, day.month + 1, 0).day) /
                          7)
                      .ceil() *
                  7;
      // Six-week months use shorter rows so the last week stays on screen.
      final tight = compact || cells > 35 && size.maxHeight < 780;
      final height = tight ? 50.0 : 62.0;
      final panel = Column(
        children: [
          hero(compact),
          Container(
            margin: const EdgeInsets.fromLTRB(12, 0, 12, 12),
            padding: EdgeInsets.fromLTRB(8, compact ? 2 : 8, 8, 4),
            decoration: BoxDecoration(
              color: card,
              borderRadius: BorderRadius.circular(24),
            ),
            child: Column(
              children: [
                Row(
                  children: [
                    Expanded(child: monthButton()),
                    IconButton(
                      tooltip: tr(
                        'Kỳ trước',
                        'Previous period',
                        '上一期',
                        'Назад',
                      ),
                      onPressed: () => movePeriod(-1),
                      icon: const Icon(LucideIcons.chevronLeft),
                    ),
                    IconButton(
                      tooltip: tr('Kỳ sau', 'Next period', '下一期', 'Вперёд'),
                      onPressed: () => movePeriod(1),
                      icon: const Icon(LucideIcons.chevronRight),
                    ),
                    IconButton(
                      tooltip:
                          week
                              ? tr('Cả tháng', 'Full month', '整月', 'За месяц')
                              : tr(
                                'Xem tuần',
                                'Week view',
                                '按周查看',
                                'За неделю',
                              ),
                      icon: Icon(
                        week ? LucideIcons.calendarDays : LucideIcons.columns3,
                        color: green,
                        size: 21,
                      ),
                      onPressed: () => update(() => week = !week),
                    ),
                  ],
                ),
                gap(compact ? 0 : 8),
                Row(
                  children: [
                    for (final (index, wd)
                        in tr(
                          'T2 T3 T4 T5 T6 T7 CN',
                          'Mo Tu We Th Fr Sa Su',
                          '一 二 三 四 五 六 日',
                          'Пн Вт Ср Чт Пт Сб Вс',
                        ).split(' ').indexed)
                      Expanded(
                        child: Center(
                          child: txt(wd, 12, index == 6 ? red : muted),
                        ),
                      ),
                  ],
                ),
                gap(6),
                GestureDetector(
                  onHorizontalDragEnd: (e) {
                    final v = e.primaryVelocity ?? 0;
                    if (v.abs() < 80) return;
                    movePeriod(v < 0 ? 1 : -1);
                  },
                  child: Column(
                    children: [
                      for (int r = 0; r < cells; r += 7)
                        Container(
                          height: height,
                          decoration:
                              r == 0
                                  ? null
                                  : BoxDecoration(
                                    border: Border(
                                      top: BorderSide(
                                        color: line.withAlpha(90),
                                        width: .5,
                                      ),
                                    ),
                                  ),
                          padding: EdgeInsets.symmetric(
                            vertical: tight ? 1 : 2,
                          ),
                          child: Row(
                            children: [
                              for (int i = 0; i < 7; i++)
                                Expanded(
                                  child: tile(
                                    DateTime(
                                      start.year,
                                      start.month,
                                      start.day + r + i,
                                    ),
                                    tight,
                                  ),
                                ),
                            ],
                          ),
                        ),
                    ],
                  ),
                ),
                Wrap(
                  alignment: WrapAlignment.spaceBetween,
                  crossAxisAlignment: WrapCrossAlignment.center,
                  children: [
                    Padding(
                      padding: const EdgeInsets.only(left: 8),
                      child: Wrap(
                        spacing: 12,
                        crossAxisAlignment: WrapCrossAlignment.center,
                        children: [
                          Container(
                            padding: const EdgeInsets.symmetric(
                              horizontal: 5,
                              vertical: 1,
                            ),
                            decoration: BoxDecoration(
                              color: dueTone.withAlpha(28),
                              borderRadius: BorderRadius.circular(5),
                            ),
                            child: txt(
                              tr('Cần trả', 'Due', '待付', 'К оплате'),
                              12,
                              dueTone,
                              FontWeight.w600,
                            ),
                          ),
                          txt(
                            tr('− Chi', '− Expenses', '− 支出', '− Расходы'),
                            12,
                            red,
                          ),
                          txt(
                            tr('+ Thu', '+ Income', '+ 收入', '+ Доходы'),
                            12,
                            incomeColor,
                          ),
                        ],
                      ),
                    ),
                    TextButton(
                      onPressed: () => update(() => day = b.today),
                      child: Text(
                        "${tr('Hôm nay', 'Today', '今天', 'Сегодня')} · ${dm(b.today)}",
                      ),
                    ),
                  ],
                ),
              ],
            ),
          ),
        ],
      );
      return ListView(children: [panel]);
    },
  );

  void openDay() {
    _refreshCalendar();
    final a = on(day);
    final recorded = a.where((e) => e.done);
    final pending = a.where((e) => !e.done && !e.marker);
    final due = -sum(pending, -1), expected = sum(pending, 1);
    final income = sum(recorded, 1);
    final spent = total(recorded.map((e) => e.spent));
    Widget stat(String label, int v, Color col) => Expanded(
      child: Column(
        children: [txt(label, 11, muted), gap(4), fit(cash(v), 13, col)],
      ),
    );
    Widget item(Event e) => transaction(
      e,
      onTap: () {
        close();
        showEvent(e);
      },
    );
    sheet(
      '${day == b.today ? tr("Hôm nay, ", "Today, ", "今天 ", "Сегодня, ") : ""}${dm(day)}  ·  ${tr("${a.length} khoản", "Items: ${a.length}", "${a.length} 笔", "Операций: ${a.length}")}',
      [
        Row(
          children: [
            stat(tr('Đã thu', 'Received', '已收', 'Получено'), income, green),
            stat(tr('Đã chi', 'Spent', '已支', 'Потрачено'), spent, red),
            stat(tr('Chênh lệch', 'Net', '结余', 'Итог'), income - spent, ink),
          ],
        ),
        if (due > 0 || expected > 0) ...[
          gap(8),
          Wrap(
            spacing: 12,
            children: [
              if (due > 0)
                txt(
                  '${pending.any((e) => e.estimated) ? tr("Dự kiến trả", "Projected", "预计付款", "План") : tr("Cần trả", "Due", "待付", "К оплате")} · ${cash(due)}',
                  14,
                  dueTone,
                  FontWeight.w600,
                ),
              if (expected > 0)
                txt(
                  '${tr("Chờ thu", "Expected", "待收", "К получению")} · ${cash(expected)}',
                  13,
                  muted,
                ),
            ],
          ),
        ],
        gap(7),
        if (a.isEmpty)
          button(
            tr(
              'Thêm giao dịch',
              'Add transaction',
              '添加交易',
              'Добавить операцию',
            ),
            () {
              close();
              startEntry(day);
            },
          ),
        ...a.where(needsPaying).map(item),
        ...a.where((e) => !needsPaying(e)).map(item),
        gap(6),
        row(
          txt(
            pending.isEmpty
                ? tr(
                  'Dòng tiền trong ngày',
                  'Daily cash flow',
                  '当日现金流',
                  'Денежный поток за день',
                )
                : tr(
                  'Dự kiến trong ngày',
                  'Projected daily cash flow',
                  '当日预计现金流',
                  'Прогноз потока за день',
                ),
            12,
            muted,
          ),
          fit(cash(total(a.where((e) => !e.marker).map((e) => e.cashValue)))),
        ),
      ],
    );
  }

  Color get dueTone => dark ? const Color(0xffffc474) : const Color(0xff954000);
  bool needsPaying(Event e) =>
      !e.done && !e.marker && !e.estimated && e.value < 0;

  Widget tile(DateTime d, bool compact) {
    final selected = DateUtils.isSameDay(day, d);
    final today = DateUtils.isSameDay(b.today, d);
    final past = DateUtils.dateOnly(d).isBefore(DateUtils.dateOnly(b.today));
    final ghost = !week && d.month != day.month;
    final a = ghost ? const <Event>[] : on(d);
    final marker = a.any((e) => e.marker || (!e.done && (past || today)));
    final dateColor =
        selected
            ? Colors.white
            : ghost
            ? muted.withAlpha(135)
            : today
            ? green
            : past
            ? muted
            : ink;
    final status =
        today
            ? tr('Hôm nay', 'Today', '今天', 'Сегодня')
            : past
            ? 'Đã qua'
            : 'Sắp tới';
    final recorded = a.where((e) => e.done);
    final pending = a.where((e) => !e.done && !e.marker);
    final received = sum(recorded, 1);
    final spent = total(recorded.map((e) => e.spent));
    final income = received != 0 ? received : sum(pending, 1);
    final expense = -spent;
    final due = sum(pending, -1);
    final overdue = past && a.any(needsPaying);
    final dueColor =
        selected
            ? const Color(0xffffd08a)
            : overdue
            ? red
            : dueTone;
    // Days with all three amounts use slightly shorter lines so none is dropped.
    final full = due != 0 && expense != 0 && income != 0;
    // Money still owed has not left yet, so it carries no minus.
    Widget amount(int n, Color color, {bool sign = true}) => SizedBox(
      height:
          full
              ? (compact ? 8.5 : 11)
              : compact
              ? 13
              : 15,
      child: FittedBox(
        fit: BoxFit.scaleDown,
        child: Text(
          hide
              ? '•••'
              : sign
              ? short(n)
              : short(n).substring(1),
          style: TextStyle(
            fontSize: compact ? 11.5 : 12,
            height: 1.1,
            fontWeight: FontWeight.w600,
            color: color,
          ),
        ),
      ),
    );
    return Semantics(
      label:
          '${dm(d)}, $status${marker ? ', có mốc cần kiểm tra' : ''}${income != 0 ? ', ${received == 0 ? 'dự thu' : 'thu'} ${cash(income)}' : ''}${due != 0 ? ', ${overdue ? 'quá hạn' : 'cần trả'} ${cash(-due)}' : ''}${expense != 0 ? ', chi ${cash(-expense)}' : ''}',
      selected: selected,
      child: tap(
        AnimatedContainer(
          duration:
              MediaQuery.disableAnimationsOf(page)
                  ? Duration.zero
                  : const Duration(milliseconds: 180),
          curve: Curves.easeOutCubic,
          margin: const EdgeInsets.symmetric(horizontal: 1),
          key: ValueKey('day-${iso(d)}'),
          decoration: BoxDecoration(
            boxShadow:
                selected
                    ? [
                      BoxShadow(
                        color: green.withAlpha(48),
                        offset: const Offset(0, 4),
                        blurRadius: 10,
                      ),
                    ]
                    : null,
            borderRadius: BorderRadius.circular(12),
            color:
                selected
                    ? const Color(0xff2055ce)
                    : !ghost && past
                    ? Colors.transparent
                    : !ghost && today
                    ? green.withAlpha(22)
                    : null,
            border:
                !ghost && today
                    ? Border.all(
                      color: selected ? const Color(0xffb2ffdf) : incomeColor,
                      width: 1.5,
                    )
                    : null,
          ),
          padding: const EdgeInsets.symmetric(horizontal: 2),
          child: Column(
            mainAxisAlignment: MainAxisAlignment.center,
            children: [
              SizedBox(
                height: compact ? 18 : 21,
                child: Row(
                  mainAxisAlignment: MainAxisAlignment.center,
                  children: [
                    Flexible(child: fit('${d.day}', 15, dateColor)),
                    // The unpaid amount below already explains itself; only checks without one need a dot.
                    if (marker && due == 0)
                      Container(
                        width: 6,
                        height: 6,
                        margin: const EdgeInsets.only(left: 3),
                        decoration: BoxDecoration(
                          color: selected ? Colors.white : dueTone,
                          shape: BoxShape.circle,
                        ),
                      ),
                  ],
                ),
              ),
              SizedBox(
                height:
                    full
                        ? (compact ? 26 : 33)
                        : compact
                        ? 26
                        : 30,
                child: Column(
                  mainAxisAlignment: MainAxisAlignment.center,
                  children: [
                    if (due != 0)
                      Container(
                        padding: const EdgeInsets.symmetric(horizontal: 3),
                        decoration: BoxDecoration(
                          color: dueColor.withAlpha(selected ? 40 : 28),
                          borderRadius: BorderRadius.circular(5),
                        ),
                        child: amount(due, dueColor, sign: false),
                      ),
                    if (expense != 0)
                      amount(expense, selected ? const Color(0xffffe2d0) : red),
                    if (income != 0)
                      amount(
                        income,
                        selected ? const Color(0xffb2ffdf) : incomeColor,
                      ),
                  ],
                ),
              ),
            ],
          ),
        ),
        () => select(d),
      ),
    );
  }

  void movePeriod(int n) => update(() {
    HapticFeedback.selectionClick();
    chime("tap");
    day =
        week
            ? DateTime(day.year, day.month, day.day + 7 * n)
            : DateTime(day.year, day.month + n, 1);
  });

  Future<void> chooseMonth() async {
    final d = await pick(day);
    if (d != null) update(() => day = d);
  }

  Widget monthButton() => TextButton(
    style: TextButton.styleFrom(
      padding: const EdgeInsets.only(left: 8),
      alignment: Alignment.centerLeft,
    ),
    onPressed: chooseMonth,
    child: AnimatedSwitcher(
      duration:
          MediaQuery.disableAnimationsOf(page)
              ? Duration.zero
              : const Duration(milliseconds: 220),
      transitionBuilder: StewardDesign.transition,
      child: KeyedSubtree(
        key: ValueKey((day.month, day.year)),
        child: fit(
          appLanguage == 'vi'
              ? 'Tháng ${day.month} · ${day.year}'
              : MaterialLocalizations.of(page).formatMonthYear(day),
          18,
        ),
      ),
    ),
  );
  Widget transactionIcon(Event e) {
    final color =
        e.estimated || e.marker
            ? green
            : e.transfer
            ? muted
            : e.value > 0
            ? incomeColor
            : red;
    if (!e.marker && e.kind == 'transactions' && e.spendingCategory != null) {
      return categoryBadge(e.spendingCategory!, size: 40);
    }
    final name = e.name.toLowerCase();
    final icon = switch (name) {
      _ when e.estimated || e.marker => LucideIcons.calendarClock,
      _ when e.transfer => LucideIcons.arrowLeftRight,
      _ when name.contains('ăn') || name.contains('chợ') =>
        LucideIcons.utensils,
      _ when name.contains('cà phê') => LucideIcons.coffee,
      _ when name.contains('lương') => LucideIcons.briefcaseBusiness,
      _ when name.contains('thẻ') => LucideIcons.creditCard,
      _ when name.contains('điện') => LucideIcons.zap,
      _ when name.contains('internet') => LucideIcons.wifi,
      _ when name.contains('xe') => LucideIcons.car,
      _ => e.value > 0 ? LucideIcons.arrowDownLeft : LucideIcons.arrowUpRight,
    };
    return Container(
      width: 40,
      height: 40,
      decoration: BoxDecoration(
        color: color.withAlpha(23),
        borderRadius: BorderRadius.circular(14),
      ),
      child: Icon(icon, color: color, size: 21),
    );
  }

  Widget transaction(Event e, {VoidCallback? onTap}) {
    final estimate = e.estimated;
    final positive = e.value > 0;
    final late =
        needsPaying(e)
            ? DateUtils.dateOnly(
              b.today,
            ).difference(DateTime.parse(e.day)).inDays
            : 0;
    final color =
        estimate
            ? design.accent
            : e.marker || e.transfer
            ? ink
            : positive
            ? incomeColor
            : red;
    return tap(
      Container(
        padding: const EdgeInsets.symmetric(vertical: 10),
        decoration: BoxDecoration(border: Border(top: BorderSide(color: line))),
        child: Row(
          children: [
            transactionIcon(e),
            const SizedBox(width: 9),
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(
                    paymentName(e.name),
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: const TextStyle(fontWeight: FontWeight.w600),
                  ),
                  txt(
                    e.marker
                        ? e.reference == 0
                            ? 'Chưa rõ tiền lĩnh'
                            : 'Đối soát · Không cộng vào chi'
                        : e.transfer
                        ? e.value == 0
                            ? 'Chuyển nội bộ'
                            : 'Phí ${cash(-e.value)}'
                        : e.done
                        ? e.cardPayment
                            ? e.raw['cardMethod'] == 'rollover'
                                ? 'Không giảm dư nợ'
                                : 'Không tính lại gốc vào chi'
                            : paymentSource(e.raw) ??
                                tr('Đã xong', 'Done', '已完成', 'Готово')
                        : estimate
                        ? tr('Tạm tính', 'Estimate', '估算', 'Оценка')
                        : positive
                        ? tr('Chờ thu', 'Expected', '待收', 'К получению')
                        : late > 0
                        ? tr(
                          'Quá hạn $late ngày',
                          '$late days overdue',
                          '逾期 $late 天',
                          'Просрочено: $late дн.',
                        )
                        : tr('Cần trả', 'Due', '待付', 'К оплате'),
                    11,
                    late > 0 ? red : muted,
                  ),
                  if (e.raw['cardMethod'] != 'rollover')
                    if ((e.kind == 'debts' ? e.raw : e.debt) case final debt?)
                      txt(
                        annualLabel(debt),
                        11,
                        expensive(debt) ? red : muted,
                        FontWeight.w600,
                      ),
                ],
              ),
            ),
            Flexible(
              child: Align(
                alignment: Alignment.centerRight,
                child: fit(
                  e.marker
                      ? e.reference == 0
                          ? 'Chờ cập nhật'
                          : cash(e.reference)
                      : estimate
                      ? cash(e.value.abs())
                      : e.transfer
                      ? cash(e.displayAmount)
                      : signed(e.value),
                  14,
                  color,
                ),
              ),
            ),
            Icon(LucideIcons.chevronRight, size: 16, color: muted),
          ],
        ),
      ),
      onTap ?? () => showEvent(e),
    );
  }

  Widget ledgerMetric(String label, int value, IconData icon, Color color) =>
      Expanded(
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(
              children: [
                Icon(icon, size: 16, color: color),
                const SizedBox(width: 5),
                Flexible(child: txt(label, 13, Colors.white70)),
              ],
            ),
            gap(4),
            fit(cash(value), 18, Colors.white),
          ],
        ),
      );

  Widget ledgerOverview(int income, int expense) {
    const mint = Color(0xff87f4d3), peach = Color(0xffffab90);
    final net = income - expense;
    return Container(
      decoration: BoxDecoration(
        borderRadius: BorderRadius.circular(26),
        gradient: const LinearGradient(
          begin: Alignment.topLeft,
          end: Alignment.bottomRight,
          colors: [Color(0xff142550), Color(0xff233990), Color(0xff5252ca)],
        ),
        boxShadow: const [
          BoxShadow(
            color: Color(0x24213991),
            blurRadius: 18,
            offset: Offset(0, 8),
          ),
        ],
      ),
      padding: const EdgeInsets.fromLTRB(19, 9, 19, 18),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              Expanded(
                child: TextButton(
                  style: TextButton.styleFrom(
                    alignment: Alignment.centerLeft,
                    padding: EdgeInsets.zero,
                  ),
                  onPressed: chooseMonth,
                  child: Row(
                    mainAxisSize: MainAxisSize.min,
                    children: [
                      Flexible(
                        child: fit(
                          appLanguage == 'vi'
                              ? 'Tháng ${day.month} · ${day.year}'
                              : MaterialLocalizations.of(
                                page,
                              ).formatMonthYear(day),
                          15,
                          Colors.white,
                        ),
                      ),
                      const Icon(
                        LucideIcons.chevronDown,
                        color: Colors.white,
                        size: 19,
                      ),
                    ],
                  ),
                ),
              ),
              IconButton(
                tooltip: tr(
                  'Ẩn hoặc hiện số tiền',
                  'Toggle amounts',
                  '显示或隐藏金额',
                  'Скрыть или показать суммы',
                ),
                onPressed: () => update(() => hide = !hide),
                icon: Icon(
                  hide ? LucideIcons.eyeOff : LucideIcons.eye,
                  color: Colors.white70,
                  size: 21,
                ),
              ),
            ],
          ),
          Row(
            children: [
              Expanded(
                flex: 2,
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    txt(
                      tr(
                        'Thu − chi đã ghi nhận',
                        'Recorded net income',
                        '已记录收支净额',
                        'Доходы минус расходы',
                      ),
                      13,
                      Colors.white70,
                    ),
                    fit(signed(net), 30, Colors.white),
                  ],
                ),
              ),
              if (!hide && income + expense > 0)
                Expanded(
                  child: Padding(
                    padding: const EdgeInsets.only(left: 10),
                    child: TweenAnimationBuilder<double>(
                      tween: Tween(begin: 0, end: income / (income + expense)),
                      duration:
                          MediaQuery.disableAnimationsOf(page)
                              ? Duration.zero
                              : const Duration(milliseconds: 650),
                      curve: Curves.easeOutCubic,
                      builder:
                          (_, ratio, _) => Center(
                            child: SizedBox.square(
                              dimension: 70,
                              child: Stack(
                                alignment: Alignment.center,
                                children: [
                                  Positioned.fill(
                                    child: CircularProgressIndicator(
                                      value: ratio,
                                      strokeWidth: 7,
                                      strokeAlign: -1,
                                      backgroundColor: peach,
                                      color: mint,
                                      semanticsLabel:
                                          'Tỷ trọng thu trong tổng thu và chi',
                                    ),
                                  ),
                                  Column(
                                    mainAxisSize: MainAxisSize.min,
                                    children: [
                                      txt(
                                        tr('Thu', 'Income', '收入', 'Доход'),
                                        11,
                                        Colors.white70,
                                      ),
                                      fit(
                                        '${(ratio * 100).round()}%',
                                        15,
                                        Colors.white,
                                      ),
                                    ],
                                  ),
                                ],
                              ),
                            ),
                          ),
                    ),
                  ),
                ),
            ],
          ),
          gap(15),
          const Divider(height: 1, color: Colors.white24),
          gap(13),
          Row(
            children: [
              ledgerMetric(
                tr('Đã thu', 'Received', '已收', 'Получено'),
                income,
                LucideIcons.arrowDownLeft,
                mint,
              ),
              const SizedBox(width: 12),
              ledgerMetric(
                tr('Đã chi', 'Spent', '已支出', 'Потрачено'),
                expense,
                LucideIcons.arrowUpRight,
                peach,
              ),
            ],
          ),
        ],
      ),
    );
  }

  Widget ledgerDay(String date, List<Event> entries) {
    final d = DateTime.parse(date);
    final weekday =
        date == iso(b.today)
            ? tr('Hôm nay', 'Today', '今天', 'Сегодня')
            : [
              tr('Thứ Hai', 'Monday', '星期一', 'Понедельник'),
              tr('Thứ Ba', 'Tuesday', '星期二', 'Вторник'),
              tr('Thứ Tư', 'Wednesday', '星期三', 'Среда'),
              tr('Thứ Năm', 'Thursday', '星期四', 'Четверг'),
              tr('Thứ Sáu', 'Friday', '星期五', 'Пятница'),
              tr('Thứ Bảy', 'Saturday', '星期六', 'Суббота'),
              tr('Chủ nhật', 'Sunday', '星期日', 'Воскресенье'),
            ][d.weekday - 1];
    final net = sum(entries);
    return Padding(
      key: ValueKey('ledger-$date'),
      padding: const EdgeInsets.only(top: 12),
      child: box(
        Column(
          children: [
            row(
              txt('$weekday, ${dm(d)}', 14, muted, FontWeight.w600),
              fit(
                signed(net),
                14,
                net == 0 || hide
                    ? ink
                    : net > 0
                    ? incomeColor
                    : red,
              ),
            ),
            gap(9),
            ...entries.map(transaction),
          ],
        ),
      ),
    );
  }

  void wallets() {
    final balances = b.walletBalances(b.today, events);
    final preferred =
        (b.data['preferences']?['defaultWallet'] as String?)?.toLowerCase();
    void askWallet([String? name]) {
      Navigator.pop(page);
      if (aiBusy ||
          message.text.isNotEmpty ||
          chatFiles.isNotEmpty ||
          entryPhoto != null) {
        go(2);
        return;
      }
      startTool('set_wallet_balance');
      if (name != null) {
        final prompt = 'Số dư $name hiện tại là ';
        message.value = TextEditingValue(
          text: prompt,
          selection: TextSelection.collapsed(offset: prompt.length),
        );
      }
    }

    sheet(tr('Ví của tôi', 'My wallets', '我的钱包', 'Мои кошельки'), [
      txt(
        'Số dư theo giao dịch đã gán ví. Cập nhật từng ví không thay đổi số dư tổng.',
        13,
        muted,
      ),
      gap(8),
      txt(
        'Ví mặc định dùng khi bạn ghi một khoản hôm nay mà không nêu ví.',
        13,
        muted,
      ),
      for (final w in balances.entries)
        ListTile(
          contentPadding: EdgeInsets.zero,
          title: Text(w.key, maxLines: 2, overflow: TextOverflow.ellipsis),
          subtitle: txt(
            w.value == null ? 'Chưa có số dư' : cash(w.value),
            16,
            (w.value ?? 0) < 0 && !hide ? red : ink,
            FontWeight.w700,
          ),
          trailing: TextButton(
            onPressed: () {
              Navigator.pop(page);
              chatBalance(
                preferred == w.key.toLowerCase()
                    ? 'Bỏ ví mặc định'
                    : 'Đặt ' + w.key + ' làm ví mặc định',
              );
            },
            child: Text(
              preferred == w.key.toLowerCase() ? 'Bỏ mặc định' : 'Đặt mặc định',
            ),
          ),
          onTap: () => askWallet(w.key),
        ),
      gap(10),
      FilledButton.icon(
        onPressed: () => askWallet(),
        icon: const Icon(LucideIcons.plus),
        label: const Text('Cập nhật ví với Cú'),
      ),
      if (!b.demo)
        TextButton(
          onPressed: () {
            Navigator.pop(page);
            chatBalance('Tài sản ròng của tôi là bao nhiêu?');
          },
          child: const Text('Tính tài sản ròng với Cú'),
        ),
      gap(8),
      txt(
        'Ví dụ: “VCB còn 5 triệu” hoặc “Ăn sáng 40k từ tiền mặt”.',
        13,
        muted,
      ),
    ]);
  }

  Widget ledger() {
    final term = query.toLowerCase();
    final cutoff = iso(b.today), prefix = iso(day).substring(0, 7);
    bool future(J t) =>
        t['date'].startsWith(prefix) && t['date'].compareTo(cutoff) > 0;
    final pending =
        filter != 0 || prefix.compareTo(cutoff.substring(0, 7)) < 0
            ? <Event>[]
            : [
              for (final t in b.items('transactions').where(future))
                Event(
                  t['date'],
                  transactionTitle(t),
                  numOf(t['amount']) * (t['type'] == 'income' ? 1 : -1),
                  true,
                  'transactions',
                  t,
                ),
              for (final t in b.items('transfers').where(future))
                transferEvent(t),
            ].where((e) => e.name.toLowerCase().contains(term)).toList();
    final a =
        month.where((x) {
          final matches = switch (filter) {
            1 => !x.done && x.value > 0,
            2 => !x.done && x.value < 0,
            3 => x.done,
            _ => true,
          };
          return matches &&
              (term.isEmpty ||
                  '${x.name} ${x.raw['wallet'] ?? ''}'.toLowerCase().contains(
                    term,
                  ));
        }).toList();
    final groups = <String, List<Event>>{};
    for (final event in a) {
      (groups[event.day] ??= []).add(event);
    }
    final paid = month.where((e) => e.done);
    final income = sum(paid, 1), expense = -sum(paid, -1);
    return ListView(
      padding: const EdgeInsets.all(16),
      children: [
        Row(
          children: [
            Expanded(
              child: txt(
                tr('Thu chi', 'Finances', '收支', 'Финансы'),
                25,
                ink,
                FontWeight.w700,
              ),
            ),
            IconButton(
              tooltip: tr('Cài đặt', 'Settings', '设置', 'Настройки'),
              onPressed: settings,
              icon: const Icon(LucideIcons.slidersHorizontal),
            ),
            IconButton.filled(
              tooltip: tr(
                'Thêm giao dịch',
                'Add transaction',
                '添加交易',
                'Добавить операцию',
              ),
              onPressed: () => startEntry(b.today),
              icon: const Icon(LucideIcons.plus),
            ),
          ],
        ),
        gap(10),
        ledgerOverview(income, expense),
        if (!hide && paid.any((e) => e.spent != 0)) ...[
          gap(),
          categoryOverview(paid),
        ],
        if (!b.demo)
          ListTile(
            contentPadding: EdgeInsets.zero,
            leading: const Icon(LucideIcons.wallet),
            title: Text(tr('Ví của tôi', 'My wallets', '我的钱包', 'Мои кошельки')),
            trailing: const Icon(LucideIcons.chevronRight),
            onTap: wallets,
          ),
        if (!b.demo)
          ListTile(
            contentPadding: EdgeInsets.zero,
            leading: const Icon(LucideIcons.chartColumn),
            title: Text(tr('Đầu tư', 'Investments', '投资', 'Инвестиции')),
            trailing: const Icon(LucideIcons.chevronRight),
            onTap: investments,
          ),
        if (!b.demo)
          ListTile(
            contentPadding: EdgeInsets.zero,
            leading: const Icon(LucideIcons.piggyBank),
            title: Text(
              tr(
                'Mục tiêu tiết kiệm',
                'Savings goals',
                '储蓄目标',
                'Цели накоплений',
              ),
            ),
            trailing: const Icon(LucideIcons.chevronRight),
            onTap: savingsGoals,
          ),
        gap(18),
        modules(),
        gap(20),
        Row(
          children: [
            txt(
              tr('Giao dịch', 'Transactions', '交易', 'Операции'),
              20,
              ink,
              FontWeight.w700,
            ),
            const SizedBox(width: 14),
            Expanded(
              child: TextField(
                onChanged: (v) => update(() => query = v),
                decoration: InputDecoration(
                  isDense: true,
                  contentPadding: EdgeInsets.symmetric(
                    vertical: 10,
                    horizontal: 8,
                  ),
                  prefixIconConstraints: BoxConstraints(minWidth: 36),
                  prefixIcon: Icon(LucideIcons.search, size: 19),
                  hintText: tr(
                    'Tìm giao dịch',
                    'Search transactions',
                    '搜索交易',
                    'Поиск операций',
                  ),
                  hintStyle: TextStyle(fontSize: 13),
                ),
              ),
            ),
          ],
        ),
        gap(6),
        SingleChildScrollView(
          scrollDirection: Axis.horizontal,
          child: Row(
            children: [
              for (int i = 0; i < 4; i++)
                Padding(
                  padding: const EdgeInsets.only(right: 5),
                  child: ChoiceChip(
                    showCheckmark: false,
                    shape: const StadiumBorder(),
                    selectedColor: const Color(0xff2749bd),
                    backgroundColor: card,
                    side: BorderSide.none,
                    labelStyle: TextStyle(
                      fontFamily: 'Roboto',
                      fontSize: 13,
                      color: filter == i ? Colors.white : ink,
                    ),
                    label: Text(
                      [
                        tr('Tất cả', 'All', '全部', 'Все'),
                        tr('Chờ thu', 'Expected', '待收', 'К получению'),
                        tr('Cần trả', 'Due', '待付', 'К оплате'),
                        tr('Đã xong', 'Done', '已完成', 'Готово'),
                      ][i],
                    ),
                    selected: filter == i,
                    onSelected: (_) {
                      if (i != filter) {
                        HapticFeedback.selectionClick();
                        chime('tap');
                        update(() => filter = i);
                      }
                    },
                  ),
                ),
            ],
          ),
        ),
        gap(),
        for (final e in pending)
          ListTile(
            title: txt(e.name, 14),
            subtitle: txt(
              '${localDate(e.day)} · Chưa đến ngày, chưa tính',
              12,
              muted,
            ),
            trailing: txt(cash(e.displayAmount), 14),
            onTap: () => showEvent(e),
          ),
        if (a.isEmpty && pending.isEmpty)
          box(
            Padding(
              padding: const EdgeInsets.symmetric(vertical: 22),
              child: Column(
                children: [
                  Icon(LucideIcons.receiptText, size: 34, color: muted),
                  gap(8),
                  txt(
                    tr(
                      'Không có giao dịch phù hợp',
                      'No matching transactions',
                      '没有匹配的交易',
                      'Операции не найдены',
                    ),
                    14,
                    muted,
                  ),
                ],
              ),
            ),
          )
        else if (a.isNotEmpty) ...[
          row(
            txt('${a.length} giao dịch · ${groups.length} ngày', 13, muted),
            Column(
              crossAxisAlignment: CrossAxisAlignment.end,
              children: [
                txt(
                  filter == 0 && a.any((e) => !e.done)
                      ? tr(
                        'Gồm cả dự kiến',
                        'Includes planned',
                        '含计划交易',
                        'С учётом планов',
                      )
                      : tr(
                        'Tổng đã lọc',
                        'Filtered total',
                        '筛选合计',
                        'Итого по фильтру',
                      ),
                  11,
                  muted,
                ),
                fit(signed(sum(a))),
              ],
            ),
          ),
          for (final group in groups.entries)
            Builder(builder: (_) => ledgerDay(group.key, group.value)),
        ],
      ],
    );
  }

  Widget assistantAvatar({double size = 38}) => Container(
    width: size,
    height: size,
    decoration: BoxDecoration(
      shape: BoxShape.circle,
      border: Border.all(color: const Color(0xffffda72), width: 2),
      image: const DecorationImage(
        image: AssetImage('assets/cu-wallet.webp'),
        fit: BoxFit.cover,
      ),
    ),
  );

  Color get chatPaper => dark ? const Color(0xff101c39) : Colors.white;
  Color get chatInk => dark ? Colors.white : const Color(0xff172239);
  Color get chatMuted =>
      dark ? const Color(0xffb5b5b5) : const Color(0xff606d82);
  Color get chatLine => dark ? Colors.white24 : const Color(0xffdfe6f6);

  int flight = 0;
  Widget owlFlight(double height) {
    final still = MediaQuery.disableAnimationsOf(page);
    return SizedBox(
      height: height,
      child: Center(
        child: AspectRatio(
          aspectRatio: 1.72,
          child: TweenAnimationBuilder<double>(
            key: ValueKey(flight),
            duration:
                still ? Duration.zero : const Duration(milliseconds: 1450),
            tween: Tween(begin: 0, end: 1),
            curve: Curves.linear,
            child: Image.asset(
              'assets/cu-fly.png',
              height: height * .85,
              excludeFromSemantics: true,
            ),
            builder: (_, t, owl) {
              final land = Curves.easeOutBack.transform((t * 1.45).clamp(0, 1));
              final bob = math.sin(t * math.pi * 2);
              final shine = Curves.easeOutQuad.transform(t);
              Widget coin(double x, double y, double scale, double angle) =>
                  Align(
                    alignment: Alignment(x * shine, y + .16 * bob),
                    child: Transform(
                      alignment: Alignment.center,
                      transform:
                          Matrix4.identity()
                            ..rotateZ(angle - .6 * bob)
                            ..rotateY((1 - shine) * math.pi * 2 + angle),
                      child: Image.asset(
                        'assets/dong.png',
                        width: height * scale,
                        excludeFromSemantics: true,
                      ),
                    ),
                  );
              return Stack(
                alignment: Alignment.center,
                children: [
                  Positioned(
                    bottom: height * .02,
                    child: Container(
                      width: height * .56,
                      height: height * .05,
                      decoration: BoxDecoration(
                        borderRadius: BorderRadius.circular(100),
                        boxShadow: [
                          BoxShadow(
                            color: const Color(0xff6350d3).withAlpha(60),
                            blurRadius: 13,
                          ),
                        ],
                      ),
                    ),
                  ),
                  coin(-.78, .23, .21, -.45),
                  coin(.82, -.32, .26, .56),
                  Transform.translate(
                    offset: Offset(0, height * ((land - 1) * .19 - .04 * bob)),
                    child: Transform.rotate(
                      angle: .11 * bob,
                      child: Transform.scale(
                        scale: .68 + .32 * land,
                        child: owl,
                      ),
                    ),
                  ),
                ],
              );
            },
          ),
        ),
      ),
    );
  }

  Widget assistantWelcome() {
    final today = b.today;
    final daily = on(
      today,
    ).where((e) => e.value < 0 || e.raw['refundOf'] != null);
    final due = daily.where((e) => !e.done);
    final spent = -sum(daily.where((e) => e.done));
    final amount = due.isNotEmpty ? -sum(due) : spent;
    final still = MediaQuery.disableAnimationsOf(page);
    const tones = [
      Color(0xff6c47e9),
      Color(0xffcf4676),
      Color(0xffc16708),
      Color(0xff008774),
    ];
    return LayoutBuilder(
      builder: (context, size) {
        final compact = size.maxHeight < 390;
        final showOwl = size.maxHeight >= 232;
        return DecoratedBox(
          decoration: BoxDecoration(
            gradient: RadialGradient(
              center: const Alignment(0, -.55),
              radius: .48,
              colors: [
                dark ? const Color(0xff473682) : const Color(0xffeae2ff),
                dark ? const Color(0xff252854) : const Color(0xfffff5ed),
                chatPaper,
              ],
            ),
          ),
          child: SingleChildScrollView(
            keyboardDismissBehavior: ScrollViewKeyboardDismissBehavior.onDrag,
            child: ConstrainedBox(
              constraints: BoxConstraints(minHeight: size.maxHeight),
              child: Column(
                mainAxisAlignment: MainAxisAlignment.center,
                children: [
                  if (showOwl)
                    Semantics(
                      button: true,
                      label: tr('Chào Cú', 'Say hi', '打招呼', 'Поздороваться'),
                      child: holdOwl(
                        owlFlight(
                          compact ? 76 : (size.maxHeight * .24).clamp(96, 146),
                        ),
                        () {
                          chime("hello");
                          HapticFeedback.selectionClick();
                          if (!still) update(() => flight++);
                        },
                      ),
                    ),
                  gap(10),
                  if (amount > 0) ...[
                    if (!compact) ...[
                      txt(
                        tr(
                          'Cú đây!',
                          'Hi, it’s Cú!',
                          '你好，我是 Cú！',
                          'Привет, это Cú!',
                        ),
                        23,
                        chatInk,
                        FontWeight.w700,
                      ),
                      gap(10),
                    ],
                    txt(
                      due.isNotEmpty
                          ? due.any((e) => e.estimated)
                              ? 'Hôm nay có ${due.length} khoản dự kiến trả'
                              : 'Hôm nay có ${due.length} khoản cần trả'
                          : tr(
                            'Hôm nay bạn đã chi',
                            'Spent today',
                            '今日支出',
                            'Расходы сегодня',
                          ),
                      16,
                      chatMuted,
                    ),
                    TextButton(
                      onPressed: () => select(today),
                      child: TweenAnimationBuilder<double>(
                        duration:
                            still
                                ? Duration.zero
                                : const Duration(milliseconds: 650),
                        tween: Tween(begin: 0, end: 1),
                        curve: Curves.easeOutCubic,
                        builder:
                            (_, v, child) => Opacity(
                              opacity: v,
                              child: Transform.translate(
                                offset: Offset(0, 12 * (1 - v)),
                                child: child,
                              ),
                            ),
                        child: Row(
                          mainAxisSize: MainAxisSize.min,
                          children: [
                            Flexible(
                              child: fit(
                                cash(amount),
                                34,
                                dark
                                    ? const Color(0xffc8b9ff)
                                    : const Color(0xff603be0),
                              ),
                            ),
                            Icon(LucideIcons.chevronRight, color: chatMuted),
                          ],
                        ),
                      ),
                    ),
                  ] else
                    Text(
                      tr(
                        'Hôm nay mình tính gì?',
                        'What’s on your mind?',
                        '今天想算点什么？',
                        'Что посчитаем?',
                      ),
                      textAlign: TextAlign.center,
                      style: TextStyle(
                        fontSize: 25,
                        fontWeight: FontWeight.w700,
                        color: chatInk,
                        letterSpacing: -.8,
                      ),
                    ),
                  if (showOwl) ...[
                    gap(6),
                    Padding(
                      padding: const EdgeInsets.symmetric(horizontal: 18),
                      child: Text(
                        tr(
                          'Giữ Cú để nói, thả tay để gửi.',
                          'Hold Cú to talk, release to send.',
                          '按住 Cú 说话，松开发送。',
                          'Удерживайте Cú для записи, отпустите для отправки.',
                        ),
                        textAlign: TextAlign.center,
                        style: TextStyle(color: chatMuted, fontSize: 14),
                      ),
                    ),
                    gap(compact ? 14 : 30),
                    Padding(
                      padding: const EdgeInsets.symmetric(horizontal: 14),
                      child: ConstrainedBox(
                        constraints: const BoxConstraints(maxWidth: 436),
                        child: Wrap(
                          alignment: WrapAlignment.center,
                          spacing: 8,
                          runSpacing: 10,
                          children: [
                            for (final (i, (icon, label, prompt))
                                in [
                                  (
                                    LucideIcons.receiptText,
                                    tr(
                                      'Chi hôm nay',
                                      'Spent today',
                                      '今日支出',
                                      'Расходы',
                                    ),
                                    tr(
                                      'Hôm nay tôi tiêu gì rồi?',
                                      'What did I spend today?',
                                      '今天我花了哪些钱？',
                                      'На что я сегодня потратил деньги?',
                                    ),
                                  ),
                                  (
                                    LucideIcons.creditCard,
                                    tr(
                                      'Thẻ đến hạn',
                                      'Cards due',
                                      '信用卡还款',
                                      'Платежи',
                                    ),
                                    tr(
                                      'Thẻ nào sắp đến hạn?',
                                      'Which cards are due soon?',
                                      '哪些信用卡快到还款日了？',
                                      'По каким картам скоро платить?',
                                    ),
                                  ),
                                  (
                                    LucideIcons.piggyBank,
                                    tr(
                                      'Cuối tháng',
                                      'Month end',
                                      '月末',
                                      'Конец месяца',
                                    ),
                                    tr(
                                      'Cuối tháng còn bao nhiêu?',
                                      'How much will be left at month end?',
                                      '月底还剩多少钱？',
                                      'Сколько останется к концу месяца?',
                                    ),
                                  ),
                                  (
                                    b.demo
                                        ? LucideIcons.arrowDownLeft
                                        : LucideIcons.landmark,
                                    b.demo
                                        ? tr(
                                          'Sắp thu',
                                          'Expected',
                                          '待收',
                                          'Поступления',
                                        )
                                        : tr(
                                          'Có thể chi',
                                          'Available',
                                          '可用金额',
                                          'Доступно',
                                        ),
                                    b.demo
                                        ? tr(
                                          'Mình sắp thu về bao nhiêu?',
                                          'How much income is expected?',
                                          '预计收入多少？',
                                          'Сколько денег поступит?',
                                        )
                                        : tr(
                                          'Còn bao nhiêu tiền tiêu được?',
                                          'How much can I spend?',
                                          '还能花多少钱？',
                                          'Сколько можно потратить?',
                                        ),
                                  ),
                                ].take(compact ? 2 : 4).indexed)
                              TweenAnimationBuilder<double>(
                                tween: Tween(begin: 0, end: 1),
                                duration:
                                    still
                                        ? Duration.zero
                                        : Duration(milliseconds: 480 + 100 * i),
                                curve: Interval(
                                  .18 + .1 * i,
                                  1,
                                  curve: Curves.easeOutCubic,
                                ),
                                builder:
                                    (_, v, child) => Opacity(
                                      opacity: v,
                                      child: Transform.translate(
                                        offset: Offset(16 * (1 - v), 0),
                                        child: child,
                                      ),
                                    ),
                                child: SizedBox(
                                  width: math.min(
                                    214,
                                    (size.maxWidth - 36) / 2,
                                  ),
                                  child: OutlinedButton.icon(
                                    icon: Icon(
                                      icon,
                                      size: 20,
                                      color:
                                          dark
                                              ? Color.lerp(
                                                tones[i],
                                                Colors.white,
                                                .55,
                                              )
                                              : tones[i],
                                    ),
                                    style: OutlinedButton.styleFrom(
                                      minimumSize: Size(0, compact ? 46 : 58),
                                      alignment: Alignment.centerLeft,
                                      padding: const EdgeInsets.symmetric(
                                        horizontal: 12,
                                      ),
                                      side: BorderSide.none,
                                      backgroundColor: Color.alphaBlend(
                                        tones[i].withAlpha(dark ? 58 : 21),
                                        chatPaper,
                                      ),
                                      shape: RoundedRectangleBorder(
                                        borderRadius: BorderRadius.circular(21),
                                      ),
                                    ),
                                    label: Text(
                                      label,
                                      style: TextStyle(
                                        fontWeight: FontWeight.w600,
                                        color: chatInk,
                                        fontSize: 14,
                                      ),
                                    ),
                                    onPressed:
                                        dictating
                                            ? null
                                            : () => draftPrompt(prompt),
                                  ),
                                ),
                              ),
                          ],
                        ),
                      ),
                    ),
                  ],
                  if (b.currencyOpen)
                    TextButton.icon(
                      onPressed: currencySettings,
                      icon: const Icon(LucideIcons.coins, size: 18),
                      label: Text(
                        tr(
                          'Loại tiền: $ledgerCurrency',
                          'Currency: $ledgerCurrency',
                          '货币：$ledgerCurrency',
                          'Валюта: $ledgerCurrency',
                        ),
                      ),
                    ),
                  gap(12),
                ],
              ),
            ),
          ),
        );
      },
    );
  }

  String toolSummary() => activeTools
      .map(
        (tool) => switch (tool) {
          'set_wallet_balance' => 'Cập nhật ví',
          'set_cash_opening' => 'Cập nhật số dư',
          'list_upcoming_payments' => 'Lịch thanh toán',
          'query_savings_goals' => 'Tiến độ tiết kiệm',
          'query_net_worth' => 'Tài sản ròng',
          'get_financial_summary' => 'Tổng hợp tài chính',
          'suggest_spending_budget' => 'Ngân sách',
          'reconcile_ledger' => 'Đối soát sổ',
          'analyze_spending_behavior' => 'Phân tích chi tiêu',
          _ => toolLabels[tool] ?? 'Kiểm tra thông tin',
        },
      )
      .toSet()
      .join(' · ');

  Widget toolLine(String label, {bool running = false}) {
    final color = chatMuted;
    return Align(
      alignment: Alignment.centerLeft,
      child: Container(
        margin: const EdgeInsets.only(bottom: 6),
        child: Row(
          mainAxisSize: MainAxisSize.min,
          children: [
            Icon(
              running ? LucideIcons.refreshCw : LucideIcons.circleCheck,
              size: 14,
              color: color,
            ),
            const SizedBox(width: 6),
            Flexible(child: txt(label, 12, color, FontWeight.w600)),
          ],
        ),
      ),
    );
  }

  Widget pendingReply(String value) {
    final tool = activeTools.lastOrNull;
    if (value.isNotEmpty) {
      return Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          if (tool != null) toolLine(toolSummary(), running: true),
          assistantBubble(value, markdown: true),
        ],
      );
    }
    final prompt = chat.lastOrNull ?? '';
    final label =
        tool != null
            ? switch (tool) {
              'list_upcoming_payments' => 'Đang xem lịch thanh toán…',
              'list_financial_records' => 'Đang xem lại sổ thu chi…',
              'query_savings_goals' => 'Đang tính tiến độ tiết kiệm…',
              'query_net_worth' => 'Đang tính tài sản ròng…',
              'get_financial_summary' => 'Đang tổng hợp thu chi…',
              'suggest_spending_budget' => 'Đang tính ngân sách…',
              'reconcile_ledger' => 'Đang đối soát sổ…',
              'analyze_spending_behavior' => 'Đang xem cách bạn chi tiêu…',
              'query_spending' => 'Đang đối chiếu chi tiêu…',
              'value_asset' => 'Đang tính giá trị…',
              'query_balance' ||
              'set_current_balance' ||
              'set_wallet_balance' ||
              'set_cash_opening' => 'Đang kiểm tra số dư…',
              'record_card_purchase' => 'Đang kiểm tra thẻ…',
              'record_transaction' ||
              'record_transactions' => 'Đang kiểm tra giao dịch…',
              'estimate_installment_interest' => 'Đang tính lãi trả góp…',
              'estimate_debt_payoff' => 'Đang tính số tiền tất toán…',
              'get_phuong_projection' => 'Đang tính các kỳ phường…',
              _ =>
                'Đang kiểm tra: ${toolLabels[tool] ?? 'Thông tin tài chính'}…',
            }
            : prompt.startsWith('Bạn · [Ảnh] ')
            ? 'Đang đọc ảnh…'
            : prompt.startsWith('Bạn · [Tài liệu] ')
            ? 'Đang phân tích tài liệu…'
            : prompt.toLowerCase().contains('số dư')
            ? 'Đang kiểm tra số dư…'
            : 'Đang suy nghĩ…';
    return Align(
      alignment: Alignment.centerLeft,
      child: Semantics(liveRegion: true, child: owlPulse(label)),
    );
  }

  int? expandedReply;

  Widget assistantBubble(String value, {bool markdown = false, int? index}) {
    if (markdown || !value.startsWith('Bạn · ')) {
      value = value.replaceFirst(
        RegExp(
          r'^\s*(?:\[(?:positive|detail|plan|caution)\](?!\()\s*)+',
          caseSensitive: false,
        ),
        '',
      );
    }
    if (hide && value.startsWith('Trong 7 ngày tới, '))
      value = 'Cảnh báo thanh toán · ••••';
    if (hide && proactiveReplies.contains(index))
      value = 'Cú vừa nhắn bạn · ••••';
    if (hide && value.startsWith('Đã đặt ngân sách tháng'))
      value = 'Đã đặt ngân sách tháng · ••••';
    const prefix = 'Bạn · ';
    final mine = !markdown && value.startsWith(prefix);
    final photo = mine && value.startsWith('${prefix}[Ảnh] ');
    final images = sentPhotos[index];
    final style = TextStyle(
      fontSize: 16,
      height: mine ? 1.4 : 1.5,
      color: chatInk,
    );
    final text =
        markdown
            ? MarkdownBody(
              data: value,
              softLineBreak: true,
              selectable: index != null,
              imageBuilder: (_, _, alt) => Text(alt ?? ''),
              styleSheet: MarkdownStyleSheet(
                p: style,
                listBullet: style,
                h1: style.copyWith(fontSize: 22, fontWeight: FontWeight.w700),
                h2: style.copyWith(fontSize: 20, fontWeight: FontWeight.w700),
                h3: style.copyWith(fontSize: 18, fontWeight: FontWeight.w700),
                tableHead: style.copyWith(
                  fontSize: 14,
                  fontWeight: FontWeight.w700,
                ),
                tableBody: style.copyWith(fontSize: 14),
                tableCellsPadding: const EdgeInsets.symmetric(
                  horizontal: 8,
                  vertical: 7,
                ),
                tableBorder: TableBorder.all(color: chatLine, width: .7),
                blockquoteDecoration: BoxDecoration(
                  color: green.withAlpha(14),
                  border: Border(left: BorderSide(color: green, width: 3)),
                ),

                strong: style.copyWith(
                  fontWeight: FontWeight.w700,
                  color:
                      dark ? const Color(0xffcfc3ff) : const Color(0xff5836bc),
                ),
                blockSpacing: 12,
              ),
            )
            : SelectableText(
              mine
                  ? value
                      .substring(prefix.length + (photo ? '[Ảnh] '.length : 0))
                      .replaceFirst(
                        RegExp(
                          r'^Ghi giao dịch ngày \d{4}-\d{2}-\d{2}(?:, \d+ ₫)?: ',
                        ),
                        '',
                      )
                  : value,
              style: style,
            );
    return Padding(
      padding: EdgeInsets.only(bottom: mine ? 12 : 10),
      child: Align(
        alignment: mine ? Alignment.centerRight : Alignment.centerLeft,
        child:
            mine
                ? Padding(
                  padding: const EdgeInsets.only(left: 44),
                  child: DecoratedBox(
                    decoration: BoxDecoration(
                      color:
                          dark
                              ? const Color(0xff343164)
                              : const Color(0xfff0edff),
                      borderRadius: const BorderRadius.all(
                        Radius.circular(20),
                      ).copyWith(bottomRight: const Radius.circular(7)),
                    ),
                    child: Padding(
                      padding: const EdgeInsets.symmetric(
                        horizontal: 15,
                        vertical: 11,
                      ),
                      child:
                          images != null
                              ? Column(
                                mainAxisSize: MainAxisSize.min,
                                crossAxisAlignment: CrossAxisAlignment.end,
                                children: [sentPhotoGrid(images), gap(8), text],
                              )
                              : photo
                              ? Column(
                                mainAxisSize: MainAxisSize.min,
                                crossAxisAlignment: CrossAxisAlignment.end,
                                children: [
                                  Row(
                                    mainAxisSize: MainAxisSize.min,
                                    children: [
                                      Icon(
                                        LucideIcons.image,
                                        size: 16,
                                        color: chatInk,
                                      ),
                                      const SizedBox(width: 6),
                                      Flexible(
                                        child: Text(
                                          tr(
                                            'Ảnh không khả dụng trong cuộc trò chuyện này',
                                            'Photo unavailable in this conversation',
                                            '此对话中的图片不可用',
                                            'Фото недоступно в этом диалоге',
                                          ),
                                          style: style.copyWith(fontSize: 12),
                                        ),
                                      ),
                                    ],
                                  ),
                                  gap(6),
                                  text,
                                ],
                              )
                              : text,
                    ),
                  ),
                )
                : Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    if (index != null && index != chat.length - 1)
                      GestureDetector(
                        onTap:
                            () => update(
                              () =>
                                  expandedReply =
                                      expandedReply == index ? null : index,
                            ),
                        child: text,
                      )
                    else
                      text,
                    if (index == null) ...[
                      // A question waits for the person; Cú is not writing.
                      if (decision == null)
                        Padding(
                          padding: const EdgeInsets.only(top: 10),
                          child: owlPulse('Đang viết…', writing: true),
                        ),
                    ] else if (index == chat.length - 1 ||
                        reading == index ||
                        expandedReply == index)
                      Wrap(
                        crossAxisAlignment: WrapCrossAlignment.center,
                        children: [
                          if (index == chat.length - 1 &&
                              !aiBusy &&
                              chatFiles.isEmpty &&
                              RegExp(
                                r'(xóa|xoá)',
                                caseSensitive: false,
                              ).hasMatch(value) &&
                              RegExp(
                                r'khoản|giao dịch|[₫$€¥₽]|\d\s*đ',
                                caseSensitive: false,
                              ).hasMatch(value))
                            TextButton.icon(
                              onPressed: () {
                                composerFocus.unfocus();
                                chooseDeletion(
                                  value.toLowerCase().replaceAll('**', ''),
                                );
                              },
                              icon: const Icon(
                                LucideIcons.receiptText,
                                size: 17,
                              ),
                              label: const Text('Xem khoản cần xóa'),
                            ),
                          IconButton(
                            tooltip:
                                reading == index
                                    ? 'Dừng đọc'
                                    : 'Đọc câu trả lời',
                            icon: Icon(
                              reading == index
                                  ? LucideIcons.circleStop
                                  : LucideIcons.volume2,
                              size: 19,
                              color: chatMuted,
                            ),
                            onPressed:
                                dictating ? null : () => readReply(index),
                          ),
                          IconButton(
                            tooltip: 'Sao chép',
                            icon: Icon(
                              LucideIcons.copy,
                              size: 17,
                              color: chatMuted,
                            ),
                            onPressed: () async {
                              await Clipboard.setData(
                                ClipboardData(text: value),
                              );
                              if (mounted)
                                ScaffoldMessenger.of(page).showSnackBar(
                                  const SnackBar(
                                    content: Text('Đã sao chép'),
                                    duration: Duration(seconds: 1),
                                  ),
                                );
                            },
                          ),
                          if (!b.demo && !hide)
                            TextButton.icon(
                              onPressed:
                                  () => sendProductFeedback(through: index),
                              icon: const Icon(
                                LucideIcons.messageSquareText,
                                size: 16,
                              ),
                              label: Text(
                                tr(
                                  'Gửi góp ý',
                                  'Send feedback',
                                  '发送反馈',
                                  'Отправить отзыв',
                                ),
                              ),
                            ),
                        ],
                      ),
                  ],
                ),
      ),
    );
  }

  static const toolLabels = {
    'record_transactions': 'Ghi nhiều giao dịch',
    'record_card_purchase': 'Chi bằng thẻ tín dụng',
    'record_transaction': 'Ghi thu chi',
    'record_transfer': 'Chuyển nội bộ',
    'record_refund': 'Ghi hoàn tiền',
    'create_cash_plan': 'Lập kế hoạch',
    'list_financial_records': 'Tra cứu sổ',
    'query_balance': 'Xem số dư',
    'set_current_balance': 'Cập nhật số dư',
    'query_spending': 'Tra cứu chi tiêu',
    'value_asset': 'Định giá tài sản',
    'estimate_installment_interest': 'Tính lãi trả góp',
    'estimate_debt_payoff': 'Ước tính tất toán',
    'get_phuong_projection': 'Dự tính kỳ phường',
    'update_debt': 'Sửa khoản nợ',
    'reconcile_debt_balance': 'Đối soát dư nợ',
    'set_wallet_balance': 'Số dư từng ví',
    'set_cash_opening': 'Số dư đầu ngày',
    'set_debt_installments': 'Lịch trả góp',
    'set_debt_payoff_terms': 'Phí tất toán',
    'activate_phuong_group': 'Kích hoạt dây phường',
    'set_phuong_payout_plan': 'Kế hoạch lĩnh phường',
    'link_phuong_cash_plan': 'Liên kết kỳ phường',
    'update_rollover_status': 'Cập nhật đáo hạn',
    'settle_cash_plan': 'Hoàn tất kế hoạch',
    'cancel_cash_plan': 'Hủy kế hoạch',
    'set_loan_due_date': 'Hạn thu hồi nợ',
    'create_category': 'Tạo hạng mục',
    'manage_category': 'Quản lý danh mục',
    'update_financial_preferences': 'Thiết lập tài chính',
    'correct_transaction': 'Sửa giao dịch',
    'remove_duplicate_debt': 'Xóa khoản nợ trùng',
    'void_financial_record': 'Xóa bản ghi',
    'restore_transaction': 'Khôi phục giao dịch',
    'spending_alert': 'Nhắc hạn mức chi',
    'record_debt': 'Thêm khoản nợ',
    'record_shared_expense': 'Chia hóa đơn',
    'record_loan_given': 'Cho vay',
    'create_rollover': 'Lịch đáo hạn',
    'create_phuong_group': 'Tạo dây phường',
    'manage_investment': 'Đầu tư',
    'manage_savings_goal': 'Mục tiêu tiết kiệm',
    'set_budget': 'Đặt ngân sách tháng',
    'set_card_statement': 'Sao kê thẻ',
    'record_debt_payment': 'Trả nợ',
    'record_loan_repayment': 'Thu hồi khoản vay',
    'record_phuong_entry': 'Ghi kỳ phường',
    'reminder': 'Tạo lời nhắc',
  };
  ({String tool, String? id, String? name, int? paymentRevision})? entryScope;
  void startTool(String tool, [J? target]) {
    if (aiBusy) {
      go(2);
      return;
    }
    if (tab != 2) go(2);
    update(() {
      if (entryPhoto == null) {
        clearEntry();
        entryScope = (
          tool: tool,
          paymentRevision:
              tool == 'record_debt_payment' || tool == 'record_loan_repayment'
                  ? b.revision
                  : null,
          id: target?['id'] as String?,
          name: (target?['name'] ?? target?['borrower']) as String?,
        );
      }
    });
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (mounted && tab == 2) composerFocus.requestFocus();
    });
  }

  DateTime? entryDay;
  J? entryPhoto;

  void chatBalance([String prompt = 'Số dư hiện tại là ']) {
    go(2);
    if (aiBusy ||
        loadingFile ||
        message.text.isNotEmpty ||
        chatFiles.isNotEmpty ||
        entryPhoto != null ||
        entryDay != null ||
        entryScope != null) {
      ScaffoldMessenger.of(page).showSnackBar(
        SnackBar(
          content: Text(
            'Hoàn tất tin đang soạn rồi nhắn Cú: “' + prompt + '”.',
          ),
        ),
      );
      return;
    }
    message.value = TextEditingValue(
      text: prompt,
      selection: TextSelection.collapsed(offset: prompt.length),
    );
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (mounted && tab == 2) composerFocus.requestFocus();
    });
  }

  void startEntry(DateTime date, {J? photo}) {
    if (b.demo) return entry(date: date);
    if (aiBusy) return;
    if (tab != 2) go(2);
    update(() {
      if (entryPhoto == null) {
        clearEntry();
        entryDay = date;
        entryPhoto = photo;
        if (photo != null && message.text.isEmpty) {
          final hint = photoHint(photo);
          if (hint['confidence'] == 0.9 && !possibleDuplicate(photo))
            message.text = hint['suggestedCategory'];
        }
      }
    });
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (mounted && tab == 2) composerFocus.requestFocus();
    });
  }

  void clearEntry() {
    chatFiles.clear();
    fileMessages.clear();
    entryScope = null;
    entryDay = null;
    entryPhoto = null;
  }

  void newChat() => update(() {
    chat.clear();
    message.clear();
    clearEntry();
    resetAiConversation();
  });

  Future<void> openChat(String id) async {
    if (aiGeneration != null && aiGeneration != b.sessionGeneration) {
      update(() {
        chat.clear();
        message.clear();
        clearEntry();
        resetAiConversation();
      });
    }
    final owner = b.userId, generation = b.sessionGeneration, epoch = aiEpoch;
    final data = await b.api('ai/chats/$id?owner=$owner');
    if (!mounted ||
        epoch != aiEpoch ||
        !b.isReminderSession(generation, owner) ||
        data.isEmpty ||
        // The person already started talking while this was loading.
        id == 'latest' && (aiBusy || chat.isNotEmpty))
      return;
    final messages = (data['messages'] as List).cast<J>();
    final events = <String, List<Uint8List>>{};
    if (b.supportsChatPhotos) {
      for (final item in messages) {
        final key = item['messageId'];
        if (item['deviceEvent'] != true || key is! String) continue;
        try {
          final images = await b.chatPhotos.read(
            owner,
            data['conversationId'] as String,
            key,
          );
          if (images.isNotEmpty) events[key] = images;
        } catch (_) {
          /* Recorded on another device or no longer kept. */
        }
        if (!mounted ||
            epoch != aiEpoch ||
            !b.isReminderSession(generation, owner))
          return;
      }
    }
    final cached = <({int index, String id})>[];
    update(() {
      final pending = List<_QueuedMessage>.of(queuedMessages._items);
      final pendingDraft = uncertainDraft;
      chat.clear();
      resetAiConversation();
      for (final item in pending) {
        item.bubble = null;
      }
      queuedMessages._items.addAll(pending);
      uncertainDraft = pendingDraft;
      if (pending.isNotEmpty) {
        queuePaused = true;
        queueNeedsReview = true;
      }
      viewingHistory = id != 'latest';
      conversationId = data['conversationId'] as String;
      aiGeneration = generation;
      for (final item in messages) {
        if (item['role'] == 'assistant' && item['pendingKey'] is String) {
          item.remove('suggestions');
          item['content'] =
              'Đề xuất chưa có xác nhận lưu. Kiểm tra sổ trước khi ghi lại.';
        }
        final content = item['content'] as String;
        if (item['note'] == true && content == '…') continue;
        if (item['role'] == 'user') {
          if (item['deviceEvent'] != true) {
            if (item['messageId'] is String)
              cached.add((index: chat.length, id: item['messageId'] as String));
            chat.add('Bạn · $content');
          } else if (events[item['messageId']] case final images?) {
            sentPhotos[chat.length] = images;
            chat.add(transferBubble);
          }
        } else {
          if (item['proactive'] case final String key) {
            seenProactive.add(key);
            proactiveReplies.add(chat.length);
          }
          linkTransactions(item);
          linkReport(item);
          markdownReplies.add(chat.length);
          chat.add(content);
        }
      }
      if (id == 'latest') restoreDueQuestion();
      final spoken = messages.where((item) => item['note'] != true).toList();
      for (final item in spoken.skip(
        spoken.length > 10 ? spoken.length - 10 : 0,
      )) {
        aiMessages.add({
          'role': item['role'],
          'content': String.fromCharCodes(
            (item['content'] as String).runes.take(5000),
          ),
        });
      }
      if (pendingDraft || pending.any((item) => item.uncertain)) {
        chat.add(
          'Có tin chưa rõ kết quả. Hãy kiểm tra lịch sử và sổ trước khi gửi lại để tránh ghi trùng.',
        );
      }
    });
    final selected = conversationId, loadEpoch = aiEpoch;
    final loadedChat = List<String>.of(chat);
    if (b.supportsChatPhotos) {
      for (final entry in cached) {
        try {
          final images = await b.chatPhotos.read(owner, selected, entry.id);
          if (!mounted ||
              !b.isReminderSession(generation, owner) ||
              aiEpoch != loadEpoch ||
              conversationId != selected ||
              !listEquals(chat, loadedChat))
            return;
          if (images.isNotEmpty) update(() => sentPhotos[entry.index] = images);
        } catch (_) {
          /* Missing, legacy, or unavailable cache is shown as unavailable. */
        }
      }
    }
  }

  void history() => load(() async {
    final owner = b.userId, generation = b.sessionGeneration;
    bool current() => mounted && b.isReminderSession(generation, owner);
    if (b.supportsChatPhotos)
      await b.reconcileChatPhotoDeletes(owner, generation);
    if (!current()) return;
    final result = await b.api('ai/chats?owner=$owner');
    if (!current()) return;
    final chats = (result['chats'] as List).cast<J>();
    if (tab != 2) return; // The person moved on while it was loading.
    final choice = await showModalBottomSheet<({String id, bool delete})>(
      context: page,
      showDragHandle: true,
      useSafeArea: true,
      backgroundColor: chatPaper,
      builder:
          (context) => SafeArea(
            child: Column(
              mainAxisSize: MainAxisSize.min,
              children: [
                Text(
                  tr(
                    'Lịch sử trò chuyện',
                    'Chat history',
                    '聊天记录',
                    'История чатов',
                  ),
                  style: TextStyle(
                    fontSize: 18,
                    fontWeight: FontWeight.w600,
                    color: chatInk,
                  ),
                ),
                if (chats.isEmpty)
                  const Padding(
                    padding: EdgeInsets.all(32),
                    child: Text('Chưa có cuộc trò chuyện nào.'),
                  ),
                Flexible(
                  child: ListView.builder(
                    shrinkWrap: true,
                    padding: const EdgeInsets.symmetric(vertical: 12),
                    itemCount: chats.length,
                    itemBuilder: (context, index) {
                      final item = chats[index], id = item['id'] as String;
                      final date =
                          DateTime.parse(item['updatedAt'] as String).toLocal();
                      return ListTile(
                        leading: Icon(
                          id == conversationId
                              ? LucideIcons.messageCircle
                              : LucideIcons.messageCircle,
                          color: chatInk,
                          size: 20,
                        ),
                        title: Text(
                          item['title'] as String,
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: TextStyle(color: chatInk),
                        ),
                        subtitle: Text(
                          MaterialLocalizations.of(
                            context,
                          ).formatMediumDate(date),
                        ),
                        trailing: IconButton(
                          tooltip: 'Xóa cuộc trò chuyện',
                          icon: const Icon(LucideIcons.trash2),
                          onPressed:
                              () => Navigator.pop(context, (
                                id: id,
                                delete: true,
                              )),
                        ),
                        onTap:
                            () =>
                                Navigator.pop(context, (id: id, delete: false)),
                      );
                    },
                  ),
                ),
              ],
            ),
          ),
    );
    if (!current() || choice == null) return;
    if (!choice.delete) {
      if (choice.id != conversationId) await openChat(choice.id);
      return;
    }
    final confirmed = await showDialog<bool>(
      context: page,
      builder:
          (context) => AlertDialog(
            title: const Text('Xóa cuộc trò chuyện?'),
            content: const Text('Bạn sẽ không thể khôi phục các tin nhắn này.'),
            actions: [
              TextButton(
                onPressed: () => Navigator.pop(context, false),
                child: const Text('Hủy'),
              ),
              TextButton(
                onPressed: () => Navigator.pop(context, true),
                child: const Text('Xóa'),
              ),
            ],
          ),
    );
    if (confirmed != true || !current()) return;
    if (b.supportsChatPhotos)
      await b.chatPhotos.prepareDeleteThread(owner, choice.id);
    if (!current()) return;
    await b.api('ai/chats/${choice.id}?owner=$owner', method: 'DELETE');
    try {
      if (b.supportsChatPhotos)
        await b.chatPhotos.deleteThread(owner, choice.id);
    } finally {
      if (current() && conversationId == choice.id) newChat();
    }
  });

  Widget savedBatch(List<String> ids) {
    if (ids.length == 1) return savedTransaction(ids.single);
    final keys = ids.toSet();
    final rows =
        b
            .items('transactions')
            .where((row) => keys.contains(row['id']))
            .toList();
    final count = rows.length;
    int amount(String type) => total(
      rows.where((r) => r['type'] == type).map((r) => numOf(r['amount'])),
    );
    final income = amount('income'), expense = amount('expense');
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        if (count == ids.length)
          Padding(
            padding: const EdgeInsets.only(bottom: 8),
            child: txt(
              [
                tr(
                  'Đã ghi $count khoản',
                  'Recorded $count entries',
                  '已记 $count 笔',
                  'Записано операций: $count',
                ),
                if (income > 0) signed(income),
                if (expense > 0) income > 0 ? signed(-expense) : cash(expense),
              ].join(' · '),
              14,
              chatInk,
              FontWeight.w600,
            ),
          ),
        for (final id in ids) savedTransaction(id),
      ],
    );
  }

  Widget financeReplies(int index, Widget child) {
    if (index != chat.length - 1 ||
        hide ||
        viewingHistory ||
        aiBusy ||
        streaming != null ||
        decision != null ||
        showPendingPhotos ||
        dictating ||
        loadingFile ||
        chatFiles.isNotEmpty ||
        (entryScope != null && !suggestions.containsKey(index)) ||
        chat[index].startsWith('Bạn · '))
      return child;
    final report = reportCards[index];
    if (report?['syncing'] != null) return child;
    final schedule =
        report?['type'] == 'deadlines' && report?['status'] == 'Theo hạn trả';
    final month = report?['title'] == 'Ngân sách linh hoạt cả tháng';
    final reference =
        const {
              'Thu nhập tham khảo',
              'Sinh hoạt thiết yếu tham khảo',
            }.contains(report?['title'])
            ? numOf(report?['amount'])
            : 0;
    final recommended = suggestions[index] ?? const <String, String>{};
    final tryIncome = hasCents ? money(reference) : '$reference đồng';
    final choices = {
      if (reference > 0)
        tryIncome: tr(
          'Thử ${cash(reference)}',
          'Try ${cash(reference)}',
          '试算 ${cash(reference)}',
          'Рассчитать ${cash(reference)}',
        ),
      if (currentMonthlyPlan(report))
        'Áp dụng kế hoạch này cho các tháng': tr(
          'Dùng hằng tháng',
          'Use monthly',
          '每月使用',
          'Применять ежемесячно',
        ),
      if ((schedule && numOf(report?['more']) > 0) ||
          numOf(report?['dueNext']) > 0 ||
          numOf(report?['spendNext']) > 1)
        'Xem tiếp': tr('Xem tiếp', 'See more', '查看更多', 'Ещё'),
      if (numOf(report?['spendNext']) > 1 && numOf(report?['dueNext']) > 0)
        'Xem tiếp chi tiêu': tr(
          'Xem tiếp chi tiêu',
          'More expenses',
          '更多支出',
          'Ещё расходы',
        ),
      '': tr('Khác', 'Other', '其他', 'Другое'),
    };
    final drafts = recommended.keys.where(
      (text) =>
          !choices.entries.any(
            (choice) =>
                choice.key.toLowerCase() == text.toLowerCase() ||
                choice.value.toLowerCase() == text.toLowerCase(),
          ),
    );
    if (!month && choices.length == 1 && drafts.isEmpty) return child;
    final success = dark ? const Color(0xff74e4bd) : const Color(0xff006447);
    final pending = dark ? const Color(0xffffc474) : const Color(0xff954000);
    final planning = dark ? const Color(0xffc9afff) : const Color(0xff6435b2);
    Widget reply(String key, String label, {bool generated = false}) {
      final (tone, icon) = switch (key) {
        _ when generated => switch (recommended[key]) {
          'positive' => (success, LucideIcons.circleCheck),
          'caution' => (pending, LucideIcons.triangleAlert),
          'plan' => (planning, LucideIcons.calculator),
          'detail' => (design.accent, LucideIcons.chartColumn),
          _ => (planning, LucideIcons.messageCircle),
        },
        _ when reference > 0 && key == tryIncome => (
          planning,
          LucideIcons.calculator,
        ),
        'Áp dụng kế hoạch này cho các tháng' => (
          success,
          LucideIcons.calendarSync,
        ),
        'Xem tiếp' ||
        'Xem tiếp chi tiêu' => (design.accent, LucideIcons.chevronDown),
        '' => (muted, LucideIcons.pencil),
        _ => (design.accent, LucideIcons.chartColumn),
      };
      return OutlinedButton.icon(
        style: OutlinedButton.styleFrom(
          foregroundColor: tone,
          iconColor: tone,
          backgroundColor: tone.withAlpha(dark ? 24 : 15),
          side: BorderSide(color: tone.withAlpha(dark ? 70 : 43)),
          textStyle: const TextStyle(
            fontFamily: 'Roboto',
            fontSize: 13,
            fontWeight: FontWeight.w600,
          ),
          padding: const EdgeInsets.symmetric(horizontal: 10),
        ),
        onPressed: () {
          if (key.isEmpty || message.text.isNotEmpty || chatFiles.isNotEmpty) {
            composerFocus.requestFocus();
          } else if (!aiBusy && index == chat.length - 1) {
            if (month && !generated && !currentMonthlyPlan(report)) {
              update(() {});
              return;
            }
            if (generated || reference > 0 && key == tryIncome) {
              draftPrompt(generated ? label : key);
            } else {
              submitText(key);
            }
          }
        },
        icon: Icon(icon, size: 17),
        label: Text(label),
      );
    }

    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        child,
        if (month)
          Padding(
            padding: const EdgeInsets.only(bottom: 6),
            child: txt(
              currentMonthlyPlan(report)
                  ? tr(
                    'Chỉ lưu thu nhập, sinh hoạt và dự phòng hằng tháng.',
                    'Only monthly income, living costs and reserve will be saved.',
                    '仅保存每月收入、生活费和预留金。',
                    'Сохраняются только доход, расходы на жизнь и резерв за месяц.',
                  )
                  : tr(
                    'Kế hoạch cũ. Hãy nhờ Cú tính lại theo sổ hôm nay.',
                    'Ask Cú to refresh this plan using today’s records.',
                    '请让 Cú 根据今天的账本重新计算。',
                    'Попросите Cú пересчитать план по текущим данным.',
                  ),
              13,
              muted,
            ),
          ),
        Wrap(
          spacing: 6,
          children: [
            for (final text in drafts) reply(text, text, generated: true),
            for (final choice in choices.entries)
              reply(choice.key, choice.value),
          ],
        ),
      ],
    );
  }

  Widget chatFeed({required bool showPhoto, required bool hasReply}) {
    final count =
        chat.length +
        (hasReply ? 1 : 0) +
        (showPhoto ? pendingPhotos.length : 0);
    final still = MediaQuery.disableAnimationsOf(page);
    return Stack(
      children: [
        Positioned.fill(
          child: NotificationListener<ScrollMetricsNotification>(
            onNotification: (n) {
              if (n.depth == 0 &&
                  followChat.value &&
                  chatScroll.positions.length == 1) {
                final pos = chatScroll.position;
                if (!pos.isScrollingNotifier.value && pos.extentAfter > 0) {
                  pos.jumpTo(pos.maxScrollExtent);
                }
              }
              return false;
            },
            child: NotificationListener<ScrollUpdateNotification>(
              onNotification: (n) {
                if (n.depth == 0 &&
                    n.metrics.axis == Axis.vertical &&
                    (n.dragDetails != null ||
                        n.metrics.extentAfter < 2 ||
                        (n.scrollDelta ?? 0) < 0)) {
                  followChat.value = n.metrics.extentAfter < 12;
                }
                return false;
              },
              child: ListView.builder(
                controller: chatScroll,
                key: const ValueKey('assistant-conversation'),
                keyboardDismissBehavior:
                    ScrollViewKeyboardDismissBehavior.onDrag,
                padding: const EdgeInsets.fromLTRB(18, 18, 18, 6),
                itemCount: count,
                itemBuilder: (context, i) {
                  if (showPhoto && i >= chat.length) {
                    return AbsorbPointer(
                      absorbing: aiBusy || scanning,
                      child: photoQuestion(i - chat.length),
                    );
                  }
                  if (reportCards[i] case final report?) {
                    if (report['type'] == 'purchase' ||
                        report['showAdvice'] == true) {
                      if (hide)
                        return txt('Đang ẩn chi tiết tài chính', 13, muted);
                      return financeReplies(
                        i,
                        Column(
                          crossAxisAlignment: CrossAxisAlignment.start,
                          children: [
                            assistantBubble(chat[i], markdown: true, index: i),
                            reportView(report, latest: i == chat.length - 1),
                          ],
                        ),
                      );
                    }
                    return financeReplies(
                      i,
                      reportView(report, latest: i == chat.length - 1),
                    );
                  }
                  if (receiptCards[i] case final card?) {
                    return financeReplies(
                      i,
                      withSpendWarnings(i, receiptView(card)),
                    );
                  }
                  if (transactionCards[i] case final ids?) {
                    return financeReplies(
                      i,
                      withSpendWarnings(i, savedBatch(ids)),
                    );
                  }
                  if (financeCards.containsKey(i))
                    return financeReplies(i, financeCard(i));
                  if (i == chat.length) {
                    if (decision != null)
                      return assistantBubble(maskMoney(decisionQuestion));
                    return ValueListenableBuilder<String>(
                      valueListenable: streaming!,
                      builder: (_, value, _) => pendingReply(value),
                    );
                  }
                  final answer = financeReplies(
                    i,
                    assistantBubble(
                      maskMoney(chat[i]),
                      markdown: markdownReplies.contains(i),
                      index: i,
                    ),
                  );
                  final tool = usedTools[i];
                  if (tool != null)
                    return Column(children: [toolLine(tool), answer]);
                  if (still ||
                      i != chat.length - 1 ||
                      markdownReplies.contains(i))
                    return answer;
                  return TweenAnimationBuilder<double>(
                    key: ValueKey(i),
                    tween: Tween(begin: 0, end: 1),
                    duration: const Duration(milliseconds: 190),
                    curve: Curves.easeOutCubic,
                    child: answer,
                    builder:
                        (_, v, child) => Transform.translate(
                          offset: Offset(0, 9 * (1 - v)),
                          child: Opacity(opacity: v, child: child),
                        ),
                  );
                },
              ),
            ),
          ),
        ),
        Positioned(
          bottom: 6,
          left: 0,
          right: 0,
          child: Center(
            child: ValueListenableBuilder<bool>(
              valueListenable: followChat,
              builder:
                  (_, follow, _) =>
                      follow
                          ? const SizedBox.shrink()
                          : IconButton.filled(
                            tooltip: 'Về tin mới nhất',
                            onPressed: () {
                              followChat.value = true;
                              if (chatScroll.positions.length == 1)
                                chatScroll.jumpTo(
                                  chatScroll.position.maxScrollExtent,
                                );
                            },
                            icon: const Icon(LucideIcons.arrowDown, size: 20),
                          ),
            ),
          ),
        ),
      ],
    );
  }

  bool get showPendingPhotos =>
      reportCards[chat.length - 1]?['type'] != 'photo_draft' &&
      pendingPhotos.isNotEmpty &&
      !hide &&
      !viewingHistory &&
      decision == null &&
      streaming == null &&
      pendingExpenses == null &&
      entryDay == null &&
      entryScope == null &&
      chatFiles.isEmpty;

  Widget assistant() => LayoutBuilder(
    builder: (context, constraints) {
      final keyboard = MediaQuery.viewInsetsOf(context).bottom > 0;
      final compact = constraints.maxHeight < 420 || keyboard;
      final hasReply = streaming != null || decision != null;
      final showPhoto = showPendingPhotos;
      return Column(
        children: [
          Padding(
            padding: EdgeInsets.symmetric(
              horizontal: 6,
              vertical: compact ? 0 : 5,
            ),
            child: Row(
              children: [
                IconButton(
                  tooltip: tr('Quay lại', 'Back', '返回', 'Назад'),
                  onPressed: () => go(beforeChat),
                  icon: Icon(LucideIcons.chevronLeft, size: 20, color: chatInk),
                ),
                if (constraints.maxWidth >= 370 || chat.isEmpty) ...[
                  const CircleAvatar(
                    radius: 18,
                    backgroundColor: Color(0xffffefda),
                    foregroundImage: AssetImage('assets/cu-fly.png'),
                  ),
                  const SizedBox(width: 9),
                ],
                Expanded(
                  child: Text(
                    'Cú Quản Gia',
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: TextStyle(
                      fontSize: 17,
                      color: chatInk,
                      fontWeight: FontWeight.w600,
                      letterSpacing: -.4,
                    ),
                  ),
                ),
                if (!b.demo)
                  IconButton(
                    tooltip: tr(
                      'Lịch sử trò chuyện',
                      'Chat history',
                      '聊天记录',
                      'История чатов',
                    ),
                    onPressed:
                        aiBusy
                            ? null
                            : () {
                              update(stopVoice);
                              history();
                            },
                    icon: const Icon(LucideIcons.history, size: 22),
                    color: chatInk,
                  ),
                if (!b.demo && b.supportsPhotoScan)
                  IconButton(
                    tooltip: tr(
                      'Dọn ảnh chụp màn hình',
                      'Clean up screenshots',
                      '清理截图',
                      'Очистить скриншоты',
                    ),
                    onPressed:
                        busy
                            ? null
                            : () {
                              update(stopVoice);
                              if (b.androidPhotos && receipts['tree'] == null)
                                return photoSettings();
                              cleanPhotos();
                            },
                    icon: const Icon(LucideIcons.brushCleaning, size: 22),
                    color: chatInk,
                  ),
                if (chat.isNotEmpty)
                  IconButton(
                    tooltip: tr(
                      'Cuộc trò chuyện mới',
                      'New chat',
                      '新对话',
                      'Новый чат',
                    ),
                    onPressed: newChat,
                    icon: const Icon(LucideIcons.notebookPen, size: 26),
                    color: chatInk,
                  ),
                IconButton(
                  tooltip: tr('Cài đặt', 'Settings', '设置', 'Настройки'),
                  onPressed: () {
                    update(stopVoice);
                    settings();
                  },
                  icon: Icon(LucideIcons.ellipsis, color: chatInk),
                ),
              ],
            ),
          ),
          Divider(height: 1, thickness: .6, color: chatLine),
          if (!b.demo &&
              b.supportsPhotoScan &&
              !compact &&
              !dictating &&
              !viewingHistory &&
              !hasReply &&
              pendingExpenses == null &&
              entryScope == null &&
              entryDay == null &&
              chatFiles.isEmpty &&
              !aiBusy)
            photoBar(),
          if (askNotifications &&
              !compact &&
              !dictating &&
              !aiBusy &&
              !viewingHistory &&
              chatFiles.isEmpty)
            notificationOffer(),
          Expanded(
            child:
                chat.isEmpty && photosOnly
                    ? Center(
                      child: Text(
                        tr(
                          "Gửi ảnh cho Cú · Thêm mô tả nếu cần",
                          "Send photos to Cú · Caption optional",
                          "发送图片给 Cú，可添加说明",
                          "Отправьте фото Cú · Подпись необязательна",
                        ),
                        style: TextStyle(color: chatMuted),
                      ),
                    )
                    : chat.isEmpty && chatFiles.isNotEmpty
                    ? documentWelcome()
                    : chat.isEmpty && !showPhoto && !hasReply
                    ? assistantWelcome()
                    : chatFeed(showPhoto: showPhoto, hasReply: hasReply),
          ),
          if (dictating)
            voiceStrip(context)
          else if (!b.demo &&
              chat.isEmpty &&
              chatFiles.isEmpty &&
              pendingPhotos.isEmpty &&
              !aiBusy &&
              constraints.maxHeight > 240)
            Padding(
              padding: const EdgeInsets.symmetric(horizontal: 24, vertical: 4),
              child: Text(
                'Quản lý quyền chia sẻ với AI trong Cài đặt.',
                textAlign: TextAlign.center,
                style: TextStyle(color: chatMuted, fontSize: 12, height: 1.4),
              ),
            ),
          if (queuedMessages.isNotEmpty)
            SizedBox(
              height: 46,
              child: ListView.builder(
                scrollDirection: Axis.horizontal,
                itemCount: queuedMessages.length,
                itemBuilder:
                    (_, i) => Padding(
                      padding: const EdgeInsets.only(left: 8),
                      child: InputChip(
                        avatar: Icon(
                          aiBusy ? LucideIcons.history : LucideIcons.arrowUp,
                          size: 16,
                        ),
                        label: ConstrainedBox(
                          constraints: BoxConstraints(
                            maxWidth: constraints.maxWidth * .55,
                          ),
                          child: Text(
                            queueLabel(i),
                            maxLines: 1,
                            overflow: TextOverflow.ellipsis,
                          ),
                        ),
                        onPressed: !aiBusy && i == 0 ? sendNextText : null,
                        onDeleted:
                            () => update(() {
                              queuedMessages.removeAt(i);
                              if (queuedMessages.isEmpty)
                                queueNeedsReview = false;
                            }),
                      ),
                    ),
              ),
            ),
          fileStrip(compact),
          if (entryScope case final scope?)
            InputChip(
              label: Text(
                [
                  toolLabels[scope.tool]!,
                  if (scope.name != null) scope.name!,
                ].join(' · '),
                overflow: TextOverflow.ellipsis,
              ),
              onDeleted: () => update(clearEntry),
            ),
          if (entryDay != null && entryPhoto == null)
            Wrap(
              alignment: WrapAlignment.center,
              children: [
                InputChip(
                  label: Text('Ghi thu chi · ${dm(entryDay!)}'),
                  onDeleted: () => update(clearEntry),
                ),
                TextButton(
                  onPressed: () {
                    final date = entryDay;
                    update(clearEntry);
                    composerFocus.unfocus();
                    entry(date: date);
                  },
                  child: Text(
                    tr(
                      'Nhập thủ công',
                      'Manual entry',
                      '手动输入',
                      'Ввести вручную',
                    ),
                  ),
                ),
              ],
            )
          else if (entryPhoto != null)
            InputChip(
              label: Text(
                '${cash(entryPhoto!['amount'])} · ${dm(entryDay!)} ${entryPhoto!['time'] ?? ''} · Đã chọn',
                overflow: TextOverflow.ellipsis,
              ),
              onDeleted: () => update(clearEntry),
            ),
          if (sharingRequest != null)
            ConstrainedBox(
              constraints: BoxConstraints(
                maxHeight: constraints.maxHeight * .48,
              ),
              child: SingleChildScrollView(
                padding: const EdgeInsets.fromLTRB(18, 6, 18, 10),
                child: Column(
                  children: [
                    Text(
                      'Để trả lời, $_aiProvider sẽ nhận tin nhắn, lịch sử liên quan, dữ liệu tài chính cần thiết và ảnh, nội dung tệp bạn gửi. Có thể tắt trong Cài đặt.',
                      style: TextStyle(
                        color: chatInk,
                        fontSize: 13,
                        height: 1.35,
                      ),
                    ),
                    Wrap(
                      spacing: 10,
                      children: [
                        TextButton(
                          onPressed: () => resolveSharing(false),
                          child: const Text('Để sau'),
                        ),
                        FilledButton(
                          onPressed: () => resolveSharing(true),
                          child: const Text('Đồng ý và gửi'),
                        ),
                      ],
                    ),
                  ],
                ),
              ),
            )
          else
            Padding(
              key: const ValueKey('chat-composer'),
              padding: EdgeInsets.fromLTRB(14, 6, 14, compact ? 8 : 14),
              child: ListenableBuilder(
                listenable: composerFocus,
                builder:
                    (_, child) => AnimatedContainer(
                      duration:
                          MediaQuery.disableAnimationsOf(context)
                              ? Duration.zero
                              : const Duration(milliseconds: 140),
                      padding: const EdgeInsets.all(3),
                      decoration: BoxDecoration(
                        color: dark ? const Color(0xff192a4b) : Colors.white,
                        borderRadius: BorderRadius.circular(28),
                        border: Border.all(
                          color:
                              composerFocus.hasFocus
                                  ? const Color(0xff9376ed)
                                  : dark
                                  ? chatLine
                                  : const Color(0xffdfd8f9),
                        ),
                        boxShadow: [
                          BoxShadow(
                            color: const Color(0xff6236cb).withAlpha(26),
                            blurRadius: 18,
                            offset: const Offset(0, 3),
                          ),
                        ],
                      ),
                      child: Listener(
                        onPointerDown: (_) => trackActivity(),
                        child: child,
                      ),
                    ),
                child: Row(
                  crossAxisAlignment: CrossAxisAlignment.end,
                  children: [
                    IconButton(
                      tooltip:
                          dictating
                              ? tr(
                                'Hủy nhập giọng nói',
                                'Cancel dictation',
                                '取消语音输入',
                                'Отменить диктовку',
                              )
                              : tr(
                                'Thêm giao dịch hoặc đính kèm',
                                'Add transaction or attachment',
                                '添加交易或附件',
                                'Добавить операцию или файл',
                              ),
                      onPressed:
                          dictating
                              ? () {
                                update(stopVoice);
                                message.clear();
                              }
                              : replyBlocked
                              ? () => readFile(null, true)
                              : () {
                                update(stopVoice);
                                composerFocus.unfocus();
                                fileMenu();
                              },
                      icon: CircleAvatar(
                        radius: 18,
                        backgroundColor:
                            dark
                                ? const Color(0xff332c58)
                                : const Color(0xfff1ecff),
                        child: Icon(
                          dictating ? LucideIcons.x : LucideIcons.plus,
                          color: dark ? Colors.white : const Color(0xff6140bd),
                        ),
                      ),
                    ),
                    Expanded(
                      child: TextField(
                        key: const ValueKey('assistant-input'),
                        contentInsertionConfiguration:
                            !kIsWeb &&
                                    defaultTargetPlatform ==
                                        TargetPlatform.android
                                ? ContentInsertionConfiguration(
                                  allowedMimeTypes: const [
                                    'image/png',
                                    'image/jpeg',
                                    'image/webp',
                                  ],
                                  onContentInserted:
                                      (item) => readFile(() async => item.data),
                                )
                                : null,
                        contextMenuBuilder:
                            (ctx, state) =>
                                AdaptiveTextSelectionToolbar.buttonItems(
                                  anchors: state.contextMenuAnchors,
                                  buttonItems: [
                                    ...state.contextMenuButtonItems,
                                    if (!dictating)
                                      ContextMenuButtonItem(
                                        label: tr(
                                          'Dán ảnh',
                                          'Paste image',
                                          '粘贴图片',
                                          'Вставить фото',
                                        ),
                                        onPressed: () {
                                          state.hideToolbar();
                                          readFile(clipboardImage);
                                        },
                                      ),
                                  ],
                                ),
                        readOnly: dictating,
                        focusNode: composerFocus,
                        controller: message,
                        style: TextStyle(
                          color: chatInk,
                          fontSize: 16,
                          height: 1.38,
                        ),
                        minLines: 1,
                        maxLines:
                            constraints.maxHeight < 280
                                ? 1
                                : compact
                                ? 3
                                : 5,
                        keyboardType: TextInputType.multiline,
                        textInputAction: TextInputAction.send,
                        onEditingComplete: () {},
                        onSubmitted: sendFromComposer,
                        onTapOutside: (_) => composerFocus.unfocus(),
                        decoration: InputDecoration(
                          hintText:
                              dictating
                                  ? tr(
                                    'Đang nghe…',
                                    'Listening…',
                                    '正在听…',
                                    'Слушаю…',
                                  )
                                  : photosOnly
                                  ? tr(
                                    'Nhắn Cú về ảnh…',
                                    'Ask about the photo…',
                                    '询问图片内容…',
                                    'Спросить о фото…',
                                  )
                                  : chatFiles.isNotEmpty
                                  ? (fileMessages.isEmpty
                                      ? tr(
                                        'Bạn muốn Cú làm gì?',
                                        'How can Cú help?',
                                        '需要 Cú 做什么？',
                                        'Чем помочь?',
                                      )
                                      : tr(
                                        'Hỏi tiếp về tệp…',
                                        'Ask about the file…',
                                        '询问文件内容…',
                                        'Спросить о файле…',
                                      ))
                                  : entryPhoto != null
                                  ? tr(
                                    'Thu hay chi, cho việc gì?',
                                    'Income or expense? What for?',
                                    '收入还是支出？用途是什么？',
                                    'Доход или расход? За что?',
                                  )
                                  : entryDay != null
                                  ? tr(
                                    'Ví dụ: Ăn trưa 85k',
                                    'Example: Lunch 85k',
                                    '例如：午餐 85k',
                                    'Например: обед 85k',
                                  )
                                  : entryScope != null
                                  ? tr(
                                    'Nhập hoặc giữ Cú để nói…',
                                    'Type or hold Cú to talk…',
                                    '输入或按住 Cú 说话…',
                                    'Введите текст или удерживайте Cú…',
                                  )
                                  : tr(
                                    'Nhắn Cú…',
                                    'Message Cú…',
                                    '给 Cú 发消息…',
                                    'Написать Cú…',
                                  ),
                          hintStyle: TextStyle(
                            color: chatMuted,
                            fontSize: 16,
                            fontWeight: FontWeight.w400,
                          ),
                          filled: false,
                          border: InputBorder.none,
                          enabledBorder: InputBorder.none,
                          focusedBorder: InputBorder.none,
                          contentPadding: const EdgeInsets.symmetric(
                            vertical: 13,
                          ),
                        ),
                      ),
                    ),
                    TextFieldTapRegion(
                      child: ValueListenableBuilder<TextEditingValue>(
                        valueListenable: message,
                        builder: (context, value, child) {
                          final mic =
                              !loadingFile &&
                              !replyBlocked &&
                              (dictating ||
                                  ((chatFiles.isEmpty ||
                                          fileMessages.isNotEmpty) &&
                                      value.text.trim().isEmpty));
                          if (mic) return voiceButton();
                          return IconButton.filled(
                            tooltip:
                                photosOnly && value.text.trim().isEmpty
                                    ? tr(
                                      'Ghi sổ từ ảnh',
                                      'Record from photo',
                                      '从图片记账',
                                      'Записать по фото',
                                    )
                                    : tr(
                                      'Gửi tin nhắn',
                                      'Send message',
                                      '发送消息',
                                      'Отправить сообщение',
                                    ),
                            onPressed:
                                loadingFile ||
                                        (aiBusy &&
                                            (!canQueue ||
                                                value.text.trim().isEmpty &&
                                                    !photosOnly))
                                    ? null
                                    : () => sendFromComposer(value.text),
                            style: IconButton.styleFrom(
                              minimumSize: const Size.square(48),
                              backgroundColor: const Color(0xff673ee3),
                              foregroundColor: Colors.white,
                              disabledBackgroundColor: chatLine,
                              disabledForegroundColor: chatMuted,
                            ),
                            icon: const Icon(LucideIcons.arrowUp),
                          );
                        },
                      ),
                    ),
                  ],
                ),
              ),
            ),
        ],
      );
    },
  );
  void linkSuggestions(Map proposal) {
    final options = proposal['suggestions'];
    final tones = proposal['suggestionTones'];
    if (options is List) {
      final items =
          options
              .whereType<String>()
              .map((s) => s.trim())
              .where(
                (s) =>
                    s.isNotEmpty && s.runes.length <= 48 && !s.contains('\n'),
              )
              .toSet()
              .take(3)
              .toList();
      if (items.isNotEmpty) {
        suggestions[chat.length] = {
          for (final text in items)
            text:
                tones is Map && tones[text] is String
                    ? tones[text] as String
                    : '',
        };
      }
    }
  }

  void linkReport(J result) {
    linkSuggestions(
      result['suggestions'] == null && result['proposal'] is Map
          ? result['proposal']
          : result,
    );
    if (result['report'] case final J report) {
      if (report['version'] == 1 &&
          report['currency'] == ledgerCurrency &&
          const {
            'deadlines',
            'spending_limit',
            'spending',
            'spendable',
            'purchase',
            'net_worth',
            'savings',
            'budgets',
            'photo_draft',
            'transaction_choice',
          }.contains(report['type'])) {
        reportCards[chat.length] = report;
      }
    }
  }

  void linkTransactions(J result) {
    if (result['importSummary'] case final String summary) {
      importSummaries[chat.length] = summary;
    }
    final card = result['card'];
    if (card is J && card['type'] == 'savings') {
      linkReport({'report': card});
      return;
    }
    final warnings =
        result['spendingAlerts'] ?? (card is J ? card['rows'] : null);
    if (warnings is List) {
      spendWarnings[chat.length] =
          warnings
              .whereType<J>()
              .where((w) => w['label'] is String && w['amount'] is num)
              .toList();
    }
    if (card is J &&
        const {'transaction', 'debt', 'transfer'}.contains(card['type']) &&
        card['version'] == 1 &&
        card['currency'] == ledgerCurrency &&
        card['id'] is String &&
        card['title'] is String &&
        card['amount'] is num &&
        card['date'] is String &&
        card['status'] is String) {
      receiptCards[chat.length] = card;
    }
    final ids =
        (result['transactionIds'] as List?)?.whereType<String>().toList();
    if (ids != null && ids.isNotEmpty) transactionCards[chat.length] = ids;
  }

  Widget refundAction(Event e) {
    final left =
        e.value.abs() -
        total(
          b
              .items('transactions')
              .where((t) => t['refundOf'] == e.raw['id'])
              .map((t) => numOf(t['amount'])),
        );
    if (left <= 0) return txt('Đã hoàn đủ', 14, muted);
    return action(
      'Ghi hoàn tiền',
      LucideIcons.arrowDownLeft,
      () {
        if (aiBusy ||
            busy ||
            entryPhoto != null ||
            loadingFile ||
            chatFiles.isNotEmpty) {
          ScaffoldMessenger.of(page).showSnackBar(
            const SnackBar(
              content: Text('Hoàn tất tin nhắn hiện tại trước nhé.'),
            ),
          );
          return;
        }
        startTool('record_refund', {
          'id': e.raw['id'],
          'name': '${e.name} · ${dm(DateTime.parse(e.day))}',
        });
      },
      'Tối đa ${cash(left)} · Chỉ ghi khi đã nhận lại tiền',
    );
  }

  Widget savedTransaction(String id, {J? receipt, int? choice}) {
    final row = b.items('transactions').where((x) => x['id'] == id).firstOrNull;
    if (row == null) {
      return Align(
        alignment: Alignment.centerLeft,
        child: txt('Giao dịch không còn trong sổ', 13, muted),
      );
    }
    final e = transactionEvent(row);
    final linked = b
        .items('cashPlans')
        .any((p) => p['linkedTransactionId'] == id);
    final generation = b.sessionGeneration, revision = b.revision;
    bool current() =>
        mounted &&
        !busy &&
        !aiBusy &&
        !deviceLocked &&
        !obscured &&
        generation == b.sessionGeneration &&
        revision == b.revision;
    void options() {
      if (!current()) return;
      composerFocus.unfocus();
      sheet('${e.name} · ${signed(e.value)}', [
        if (row['type'] == 'expense' && !b.demo) refundAction(e),
        action('Sửa bằng AI', LucideIcons.messageCircle, () {
          if (!current()) return;
          if (entryPhoto != null || loadingFile || chatFiles.isNotEmpty) {
            ScaffoldMessenger.of(page).showSnackBar(
              const SnackBar(
                content: Text('Hoàn tất ảnh hoặc tệp đang chọn trước khi sửa.'),
              ),
            );
            return;
          }
          startTool('correct_transaction', {
            'id': id,
            'name': '${e.name} · ${signed(e.value)}',
          });
        }, 'Ví dụ: “Đổi thành 65k”'),
        ListTile(
          contentPadding: EdgeInsets.zero,
          leading: Icon(LucideIcons.trash2, color: red),
          title: Text('Xóa giao dịch', style: TextStyle(color: red)),
          onTap: () {
            close();
            if (current()) confirmDeletion(e);
          },
        ),
      ]);
    }

    final status =
        choice != null
            ? 'Khoản $choice'
            : receipt != null && receipt['revision'] == b.revision
            ? receipt['status'] as String
            : 'Đã ghi';
    final source = paymentSource(row);
    final subtitle = [
      status,
      if (source != null) source,
      if (choice != null &&
          !hide &&
          row['note'] is String &&
          row['note'].trim().isNotEmpty)
        row['note'],
      if (!hide && row['originalAmount'] != null) originalLabel(row),
    ].join(' · ');
    return compactReceipt(
      e.name,
      e.value,
      e.day,
      subtitle,
      linked || aiBusy || busy ? null : options,
    );
  }

  Widget financeCard(int index) {
    final item = financeCards[index]!;
    return Padding(
      padding: const EdgeInsets.only(bottom: 8),
      child: Row(
        children: [
          Icon(LucideIcons.circleCheck, size: 19, color: incomeColor),
          const SizedBox(width: 8),
          Expanded(
            child: Text(
              [
                item.label,
                if (item.title.isNotEmpty) item.title,
                item.date,
              ].where((part) => part.isNotEmpty).join(' · '),
              maxLines: 2,
              overflow: TextOverflow.ellipsis,
            ),
          ),
          if (item.amount >= 0)
            Flexible(child: fit(cash(item.amount), 15, chatInk)),
        ],
      ),
    );
  }

  // Reopened chats retain text, not the image. Never cross a receipt or topic change.
  bool matchesImageSummary(String text, List<J> rows) {
    final save = RegExp(
      r'^(?:(?:thì|đúng rồi|oke?|vậy) )?(?:lưu|ghi sổ)(?: lại)?(?: đi| nhé| nha)?[.!]*$',
    );
    final group = RegExp(
      r'^(?:ghi |lưu )?(?:tổng tất cả|gộp tất cả|ghi tổng|gộp lại|tổng hết) (?:là|vào|thành) ([\p{L} >-]+)[.!]*$',
      unicode: true,
    ).firstMatch(text);
    if (rows.isEmpty || (group == null && !save.hasMatch(text))) return false;
    if (group != null &&
        (rows.length != 1 ||
            rows.single['type'] != 'expense' ||
            (rows.single['category'] as String?)
                    ?.toLowerCase()
                    .split(' > ')
                    .last !=
                group[1]!.trim()))
      return false;
    for (var i = chat.length - 2; i >= 1; i -= 2) {
      final question = chat[i - 1], answer = chat[i];
      if (group != null &&
          i == chat.length - 2 &&
          (answer.startsWith('Cú chưa đối chiếu được từng khoản.') ||
              answer.startsWith('Đề xuất chưa có xác nhận lưu.')) &&
          question.toLowerCase().endsWith('ghi vào'))
        continue;
      if ((answer.startsWith('Cú chưa ghi thêm khoản nào.') ||
              answer.startsWith('Đề xuất chưa có xác nhận lưu.')) &&
          save.hasMatch(question.replaceFirst('Bạn · ', '').toLowerCase()))
        continue;
      if (!question.startsWith('Bạn · [Ảnh] ') ||
          transactionCards.containsKey(i) ||
          receiptCards.containsKey(i) ||
          RegExp(
            r'đã (?:ghi|lưu)|trùng|hoàn tiền|thu nhập|dự kiến|\?',
            caseSensitive: false,
          ).hasMatch(answer))
        return false;
      final dates = RegExp(r'(\d{1,2})/(\d{1,2})/(\d{4})').allMatches(answer);
      if (dates.length != 1) return false;
      final date = dates.single;
      final day = [
        date[3]!,
        date[2]!.padLeft(2, '0'),
        date[1]!.padLeft(2, '0'),
      ].join('-');
      if (rows.any((row) => row['date'] != day)) return false;
      final amounts = mentionedAmounts(
        answer.toLowerCase().replaceFirst(date[0]!, ''),
      );
      if (group != null) {
        if (!RegExp(
              r'(?:^| )(?:ghi vào|ghi sổ|lưu đi|lưu vào)[.!]*$',
            ).hasMatch(question.toLowerCase()) ||
            RegExp(
              r'không|đừng|chưa|nếu|[?？]',
            ).hasMatch(question.toLowerCase()) ||
            amounts.length < 3 ||
            amounts.length > 13)
          return false;
        final sum = numOf(rows.single['amount']);
        if (!amounts.remove(sum) || total(amounts) != sum) return false;
        final existing = photoMatches(rows);
        return !amounts.any((amount) => existing.contains((day, amount)));
      }
      if (amounts.length > 1 && answer.toLowerCase().contains('tổng')) {
        final sum = amounts.removeLast();
        if (sum != total(amounts)) return false;
      }
      return amounts.length == rows.length &&
          rows.every((row) => amounts.remove(row['amount']));
    }
    return false;
  }

  // "không cần đối chiếu" waives a check; it does not cancel the entry.
  static final _skipCheck = RegExp(
    r'(?:không|ko) cần(?: phải)? (?:đối chiếu|kiểm tra|phân tích|xác nhận|hỏi)(?: (?:lại|gì|thêm|nữa|đâu))*',
  );

  // A save command, or the purpose Cú just asked for. Amounts are not in the
  // message; they come from Cú's proposal and the user corrects any mistake.
  bool trustsProposal(String text, List<J> rows) {
    if (text.contains(RegExp(r'[?？]'))) return false;
    if (RegExp(
      r'(?:^|[\s,.])(?:ghi|lưu)(?! chú| nhớ| ý)(?=[\s,.!]|$)',
    ).hasMatch(text)) {
      return !RegExp(
        r'(?:^|[\s,.])(?:không|ko|k|kh|đừng|chớ|khoan|chưa|nếu)(?=[\s,.!]|$)',
      ).hasMatch(text);
    }
    final previous = chat.length < 2 ? '' : chat[chat.length - 2].toLowerCase();
    return rows.length == 1 &&
        previous.startsWith('chưa ghi sổ.') &&
        previous.contains('việc gì') &&
        mentionedAmounts(previous).contains(rows.single['amount']);
  }

  Future<void> confirmFinance(
    J action,
    int generation,
    String owner,
    int epoch,
    J? photo,
    String? targetName,
    String raw, {
    required bool fromFile,
    Map? nextSuggestions,
    bool uploaded = false,
    List<J>? previousExpenses,
  }) async {
    bool current() =>
        mounted && epoch == aiEpoch && b.isReminderSession(generation, owner);
    final args = action['arguments'] as J;
    final payment = action['name'] == 'record_debt_payment' ? args : null;
    final label = switch (action['name']) {
      'record_debt_payment' when payment?['cardMethod'] == 'rollover' =>
        'Phí đáo thẻ',
      'record_transaction' =>
        args['type'] == 'income' ? 'Khoản thu' : 'Khoản chi',
      'update_financial_preferences' when args['expenseAlias'] != null =>
        args['forgetAlias'] == true
            ? 'Xóa quy tắc phân loại'
            : 'Phân loại chi tiêu',
      'update_financial_preferences'
          when args['monthlyIncome'] != null &&
              args['essentials'] != null &&
              (args['reserve'] != null || args['reservePercent'] != null) =>
        'Ngân sách hằng tháng',
      'record_loan_given' => 'Cho vay',
      'manage_savings_goal' => switch (args['operation']) {
        'delete' => 'Xóa mục tiêu',
        'create' => 'Tạo mục tiêu',
        'add' => 'Góp thêm vào mục tiêu',
        'withdraw' => 'Rút khỏi mục tiêu',
        _ => 'Sửa mục tiêu',
      },
      'set_budget' => switch (args['period']) {
        'day' => 'Đặt ngân sách ngày',
        'week' => 'Đặt ngân sách tuần',
        _ => 'Đặt ngân sách tháng',
      },
      'create_cash_plan' =>
        args['direction'] == 'in' ? 'Dự kiến thu' : 'Dự kiến chi',
      _ => toolLabels[action['name']] ?? (throw 'Đề xuất không hợp lệ.'),
    };
    final when = DateTime.tryParse(
      args['date'] ?? args['dueDate'] ?? args['startDate'] ?? '',
    );
    final date = when == null ? '' : '${dm(when)}/${when.year}';
    const fields = {
      'wallet': 'Ví',
      'reason': 'Lý do',
      'strategy': 'Chiến lược',
      'source': 'Nguồn xác minh',
      'verified': 'Đã xác minh',
      'percent': 'Phí (%)',
      'lender': 'Bên cho vay',
      'kind': 'Loại',
      'dueDay': 'Hạn ngày',
      'origin': 'Nguồn',
      'repaymentType': 'Trả nợ',
      'organizer': 'Chủ phường',
      'role': 'Vai trò',
      'cycle': 'Chu kỳ',
      'intervalDays': 'Cách ngày',
      'intervalMonths': 'Cách tháng',
      'monthlyDays': 'Ngày trong tháng',
      'status': 'Trạng thái',
      'rounds': 'Số kỳ',
      'round': 'Kỳ',
      'anchorRound': 'Kỳ mốc',
      'payoutRound': 'Kỳ lĩnh',
      'shareCount': 'Số phần',
      'shareIndex': 'Phần',
      'coversRound': 'Đã góp đủ kỳ',
      'period': 'Kỳ',
      'method': 'Cách trả',
      'cardMethod': 'Cách trả',
      'overdueDate': 'Quá hạn',
      'funding': 'Nguồn tiền',
    };
    const values = {
      'shared_bill': 'Hóa đơn đã chia',
      'bank': 'Ngân hàng',
      'card': 'Thẻ',
      'personal': 'Cá nhân',
      'installment': 'Trả góp',
      'other': 'Khác',
      'loan': 'Khoản vay',
      'interest_only': 'Chỉ lãi',
      'flexible': 'Linh hoạt',
      'new_cash': 'Vay mới nhận tiền',
      'opening_spent': 'Nợ cũ đã chi',
      'opening_remaining': 'Nợ cũ còn tiền',
      'non_cash': 'Không nhận tiền',
      'member': 'Thành viên',
      'organizer': 'Chủ phường',
      'daily': 'Ngày',
      'weekly': 'Tuần',
      'monthly': 'Tháng',
      'draft': 'Nháp',
      'active': 'Đang chạy',
      'contribution': 'Góp',
      'payout': 'Lĩnh',
      'fee': 'Phí',
      'minimum': 'Tối thiểu',
      'rollover': 'Đáo hạn',
      'own': 'Tiền tự có',
      'bank_transfer': 'Chuyển khoản',
      'refinance': 'Vay lại',
      true: 'Có',
      false: 'Không',
    };
    const sums = {
      'expectedNet': 'Dự lĩnh ròng',
      'expectedIncrement': 'Dự tăng',
      'expectedWithheld': 'Dự khấu trừ',
      'monthlyIncome': 'Thu nhập tháng',
      'essentials': 'Thiết yếu',
      'reserve': 'Dự phòng',
      'minimum': 'Tối thiểu',
      'interestExpected': 'Lãi mỗi tháng',
      'cashReceived': 'Thực nhận',
      'minimumDue': 'Tối thiểu',
      'rolloverFee': 'Phí đáo',
      'principal': 'Gốc',
      'interest': 'Lãi',
      'fee': 'Phí',
      'payoutExpected': 'Dự lĩnh',
      'postPayoutIncrement': 'Tăng sau lĩnh',
      'withheldContribution': 'Đã khấu trừ',
    };
    final budgets =
        action['name'] == 'set_budget'
            ? (args['budgets'] as List?)?.cast<J>() ?? <J>[args]
            : <J>[];
    final title =
        payment != null
            ? targetName ??
                (b
                        .items('debts')
                        .where((d) => d['id'] == args['debtId'])
                        .firstOrNull?['name']
                    as String?) ??
                (action['preview'] as List?)
                    ?.cast<String>()
                    .where((line) => !line.startsWith('Phí đáo thẻ ·'))
                    .firstOrNull ??
                ''
            : [
              ...?(action['preview'] as List?)?.cast<String>().skip(
                budgets.length > 1 ? budgets.length : 0,
              ),
              if (action['name'] == 'record_transfer')
                '${args["from"]} → ${args["to"]} · ${numOf(args["fee"]) > 0 ? "Chỉ tính phí vào chi tiêu" : "Tổng số dư không đổi"}',
              if (budgets.isEmpty &&
                  (targetName != null ||
                      args['category'] != null ||
                      args['borrower'] != null ||
                      args['title'] != null ||
                      args['name'] != null))
                (targetName ??
                        args['category'] ??
                        args['borrower'] ??
                        args['title'] ??
                        args['name'])
                    as String,
              if (targetName != null && args['category'] != null)
                action['name'] == 'record_shared_expense'
                    ? 'Danh mục: ${args["category"]}'
                    : 'Danh mục mới: ${args["category"]}',
              for (final row in (args['items'] as List? ?? []))
                "${(row['date'] as String).split('-').reversed.join('/')} · ${row['wallet'] == null ? '' : "${row['wallet']} · "}${row['type'] == 'income' ? 'Thu' : 'Chi'} ${row['category']}: ${money(numOf(row['amount']))}",
              for (final income in [false, true])
                if ((args['items'] as List? ?? [])
                        .where((row) => (row['type'] == 'income') == income)
                        .toList()
                    case final rows when rows.isNotEmpty)
                  'Tổng ${income ? 'thu' : 'chi'}: ${money(rows.fold(0, (sum, row) => sum + numOf(row['amount'])))}',
              for (final row in (args['installments'] as List? ?? []))
                "${row['date']} · Gốc ${money(numOf(row['principal']))} · Lãi ${money(numOf(row['interest']))} · Phí ${money(numOf(row['fee']))}",
              if (args['date'] != null && args['dueDate'] != null)
                'Hạn ${args["dueDate"]}',
              for (final e in fields.entries)
                if (args[e.key] != null &&
                    !(e.key == 'period' && action['name'] == 'set_budget'))
                  '${e.value}: ${values[args[e.key]] ?? args[e.key]}',
              if (action['name'] == 'record_loan_repayment')
                'Gốc: ${cash(numOf(args["amount"]))}',
              if (label == 'Ngân sách hằng tháng')
                'Lưu số tiền cố định đến khi bạn đổi. Không thay đổi số dư hay hạn mức từng nhóm.',
              for (final e in sums.entries)
                if (args[e.key] != null)
                  '${e.value}: ${money(numOf(args[e.key]))}',
            ].join(
              args['items'] != null ||
                      action['name'] == 'update_debt' ||
                      action['name'] == 'reconcile_debt_balance' ||
                      label == 'Ngân sách hằng tháng'
                  ? '\n'
                  : ' · ',
            );
    final amount =
        action['name'] == 'record_loan_repayment'
            ? numOf(args['amount']) + numOf(args['interest'])
            : action['name'] == 'record_debt_payment'
            ? numOf(args['principal']) +
                numOf(args['interest']) +
                numOf(args['fee'])
            : numOf(
              args['amount'] ??
                  args['statementBalance'] ??
                  args['contribution'] ??
                  args['limit'] ??
                  -1,
            );
    final debt =
        action['name'] == 'record_debt' ? args['name'] as String? : null;
    final monthly =
        args['repaymentType'] == 'interest_only' ? 0 : numOf(args['minimum']);
    final fixed = args['fixedPayment'] != null;
    final summary =
        action['name'] == 'manage_investment'
            ? (hide
                ? args['name'] as String
                : (action['preview'] as List).join('\n'))
            : action['name'] == 'record_shared_expense' && hide
            ? args['category'] as String
            : action['name'] == 'manage_savings_goal' && hide
            ? args['name'] as String
            : debt == null
            ? title
            : [
              [
                if (args['lender'] != null &&
                    args['lender'].toString().trim().toLowerCase() !=
                        debt.trim().toLowerCase())
                  args['lender'],
                if (args['kind'] != null &&
                    args['kind'] != args['repaymentType'])
                  values[args['kind']],
                if (args['repaymentType'] != null)
                  values[args['repaymentType']],
                if (args['origin'] != null) values[args['origin']],
                if (args['wallet'] != null) 'Ví: ${args['wallet']}',
              ].join(' · '),
              [
                if (monthly > 0)
                  '${fixed ? 'Cố định' : 'Tối thiểu'} ${cash(monthly)}/tháng',
                if (args['dueDate'] == null && numOf(args['dueDay']) > 0)
                  monthly > 0
                      ? 'Ngày ${args['dueDay']}'
                      : 'Ngày ${args['dueDay']} hằng tháng',
              ].join(' · '),
              if (!fixed || !hide)
                ...?(action['preview'] as List?)?.cast<String>()
              else if ((args['apr'] as num? ?? 0) == 0 &&
                  args['interestExpected'] != 0)
                for (final line
                    in (action['preview'] as List? ?? []).cast<String>())
                  if (_annualLine.firstMatch(line) case final match?)
                    'Lãi suất ≈ ${match[1]}%/năm',
              if (args['interestExpected'] == 0) 'Không tính lãi · 0%/năm',
              if (!fixed &&
                  args['kind'] != 'card' &&
                  args['interestExpected'] == null &&
                  (args['apr'] as num? ?? 0) == 0)
                args['repaymentType'] == 'installment'
                    ? 'Để tính lãi suất (%/năm), bạn trả cố định bao nhiêu mỗi kỳ, còn mấy kỳ và có phí không?'
                    : 'Chưa rõ lãi suất (%/năm)',
              if (numOf(args['interestExpected']) > 0)
                'Lãi ${cash(numOf(args['interestExpected']))}/tháng',
              if ((args['apr'] as num? ?? 0) > 0)
                'Lãi suất ${args['apr'].toString().replaceAll('.', ',')}%/năm'
              else if (args['repaymentType'] == 'interest_only' &&
                  amount > 0 &&
                  numOf(args['interestExpected']) > 0)
                'Lãi suất ≈ ${(numOf(args['interestExpected']) * 1200 / amount).toStringAsFixed(2).replaceAll('.', ',')}%/năm trên gốc ban đầu',
              if (args['cashReceived'] != null)
                'Thực nhận ${cash(numOf(args['cashReceived']))}',
              if (args['minimumDue'] != null)
                'Tối thiểu ${cash(numOf(args['minimumDue']))}',
              if (args['date'] != null && args['dueDate'] != null)
                'Hạn ${args['dueDate']}',
            ].where((line) => line.isNotEmpty).join('\n');
    final item = (
      label: label,
      title: summary,
      payment:
          payment == null
              ? null
              : {
                ...payment,
                'preview':
                    (action['preview'] as List? ?? [])
                        .where((line) => line != title)
                        .toList(),
              },
      date: date,
      amount: budgets.isEmpty ? amount : -1,
      budgets: budgets,
      debt: debt == null ? null : 'Thêm khoản nợ · $debt',
    );
    final detail = [
      label,
      if (amount >= 0) money(amount),
      title,
      if (date.isNotEmpty) date,
    ].join(' · ');
    final matchesPhoto =
        photo != null &&
        const {
          'record_transaction',
          'record_transfer',
          'record_shared_expense',
        }.contains(action['name']) &&
        args['amount'] == photo['amount'] &&
        args['date'] == photo['date'];
    final single = action['name'] == 'record_transaction';
    final batch = action['name'] == 'record_transactions';
    final expenseRows =
        action['name'] == 'record_card_purchase'
            ? <J>[
              {...args, 'type': 'expense'},
            ]
            : single
            ? [args]
            : batch
            ? (args['items'] as List).cast<J>()
            : <J>[];
    final onlyExpenses =
        expenseRows.isNotEmpty &&
        expenseRows.every((row) => row['type'] == 'expense');
    final text = raw.trim().toLowerCase().replaceAll(_skipCheck, '').trim();
    final correction = RegExp(
      r'(^|[\s,.])(sửa(?! xe| nhà| máy| điện| đồ| chữa)|chỉnh|đổi|sai|xóa|xoá|hủy|huỷ|không|nếu|dự kiến|ví dụ|giả sử|bao nhiêu|chưa ghi|tổng cộng|thống kê|nhắc)([\s,.!]|$)',
    ).hasMatch(text);
    if (photo != null &&
        (!matchesPhoto ||
            (!uploaded &&
                !pendingPhotos.any(
                  (p) =>
                      p['id'] == photo['id'] &&
                      p['date'] == photo['date'] &&
                      p['amount'] == photo['amount'],
                )) ||
            mentionedAmounts(
              text,
            ).any((amount) => amount != photo['amount']))) {
      update(
        () => tell(
          'Thông tin chưa khớp với ảnh. Mình chưa ghi sổ. ${receiptQuestion(photo)}',
        ),
      );
      return;
    }
    if (onlyExpenses && (correction || text.contains('?'))) {
      update(
        () => tell(
          'Mình chưa thêm khoản chi mới. Bạn muốn xem hay sửa khoản nào?',
        ),
      );
      return;
    }
    if (onlyExpenses &&
        expenseRows.any(
          (row) => const {
            '',
            'khác',
            'chưa rõ',
            'chưa phân loại',
            'chi tiêu',
            'chuyển khoản',
            'other',
            'unknown',
          }.contains((row['category'] as String? ?? '').trim().toLowerCase()),
        )) {
      update(() {
        if (uploaded) {
          reportCards[chat.length] = photo!;
        } else if (photo != null) {
          entryPhoto = photo;
          entryDay = DateTime.parse(photo['date']);
        }
        tell('Mình chưa ghi sổ. Bạn đã chi khoản này cho việc gì?');
      });
      return;
    }
    // Never interpret the original currency quantity as another VND expense.
    final original = args['originalAmount'], code = args['originalCurrency'];
    final vndText =
        original is String &&
                code is String &&
                RegExp(r'^[A-Z]{3,5}$').hasMatch(code)
            ? text.replaceFirst(
              RegExp(r'\d+(?:[.,]\d+)?\s*' + code.toLowerCase() + r'\b'),
              '',
            )
            : text;
    final amounts = mentionedAmounts(vndText);
    if (previousExpenses != null) {
      final remaining = [...expenseRows];
      for (final old in previousExpenses) {
        final index = remaining.indexWhere(
          (row) =>
              row['category'] == old['category'] &&
              row['amount'] == old['amount'] &&
              row['date'] == old['date'] &&
              row['type'] == old['type'] &&
              row['wallet'] == old['wallet'],
        );
        if (index < 0) break;
        remaining.removeAt(index);
      }
      if (remaining.isNotEmpty ||
          expenseRows.length != previousExpenses.length) {
        update(
          () => tell(
            'Các khoản chưa khớp với câu trả lời của bạn. Cú chưa ghi sổ.',
          ),
        );
        return;
      }
      amounts.clear();
      amounts.addAll(previousExpenses.map((row) => numOf(row['amount'])));
    }
    if (onlyExpenses &&
        !fromFile &&
        photo == null &&
        (single || batch) &&
        amounts.isEmpty &&
        matchesImageSummary(text, expenseRows)) {
      final existing = photoMatches(expenseRows);
      if (expenseRows.any(
        (row) => existing.contains((row['date'], row['amount'])),
      )) {
        update(
          () => tell(
            'Có khoản cùng ngày và số tiền trong sổ. Cú chưa ghi thêm để tránh trùng.',
          ),
        );
        return;
      }
      amounts.addAll(expenseRows.map((row) => numOf(row['amount'])));
    }
    final supplied = [...amounts];
    final unmatched =
        expenseRows.where((row) => !amounts.remove(row['amount'])).toList();
    final explicit = amounts.isEmpty && unmatched.isEmpty;
    final trusted =
        onlyExpenses &&
        !fromFile &&
        photo == null &&
        previousExpenses == null &&
        (single || batch) &&
        supplied.isEmpty &&
        trustsProposal(text, expenseRows);
    if (trusted) {
      final existing = photoMatches(expenseRows);
      if (expenseRows.any(
        (row) => existing.contains((row['date'], row['amount'])),
      )) {
        update(
          () => tell(
            'Có khoản cùng ngày và số tiền trong sổ. Cú chưa ghi thêm để tránh trùng.',
          ),
        );
        return;
      }
    }
    if (onlyExpenses && !fromFile && !matchesPhoto && !explicit && !trusted) {
      if (batch && amounts.isEmpty && unmatched.length == 1) {
        final known =
            expenseRows.where((row) => row != unmatched.single).toList();
        final inferred = expenseAmounts(text);
        final suggest =
            inferred.length == supplied.length + 1 &&
            inferred.last == unmatched.single['amount'];
        pendingExpenses = (
          known: known,
          missing: unmatched.single,
          inferred: suggest,
        );
        if (suggest) {
          final summary = known
              .map((row) => "${row['category']} ${cash(numOf(row['amount']))}")
              .join(', ');
          update(
            () => tell(
              '$summary. Khoản ${unmatched.single["category"]} là ${cash(inferred.last)} đúng không?',
            ),
          );
          return;
        }
      } else {
        pendingExpenses = null;
      }
      final missing = unmatched.map((row) => row['category']).join(', ');
      update(
        () => tell(
          supplied.isEmpty && batch
              ? 'Cú chưa đối chiếu được từng khoản. Bạn gửi lại ảnh hoặc nhắn ngày và số tiền từng khoản nhé.'
              : amounts.isNotEmpty
              ? 'Cú chưa ghép được ${amounts.map(money).join(", ")} với khoản chi tương ứng. Khoản đó dùng cho việc gì?'
              : 'Cú chưa ghi sổ. ${unmatched.length == 1 ? "Khoản" : "Các khoản"} $missing hết bao nhiêu tiền vậy?',
        ),
      );
      return;
    }
    pendingExpenses = null;
    if (matchesPhoto &&
        possibleDuplicate(photo) &&
        (!RegExp(r'^khoản mới,\s+\S').hasMatch(text) ||
            text.contains(RegExp(r'[?？]|^khoản mới,\s+(?:không|đừng) ghi')))) {
      update(() {
        if (uploaded) {
          reportCards[chat.length] = {
            ...photo,
            'detail': receiptQuestion(photo),
          };
        } else {
          entryDay = DateTime.parse(photo['date']);
          entryPhoto = photo;
        }
        tell(receiptQuestion(photo));
      });
      return;
    }
    final cents = centAmounts(text);
    // The wording check below knows đồng units, so put a plain one in place.
    final incomeText =
        cents.length == 1
            ? text.replaceRange(cents.single.start, cents.single.end, '1k')
            : text;
    final clearIncome =
        single &&
        args['type'] == 'income' &&
        explicit &&
        !fromFile &&
        photo == null &&
        !correction &&
        RegExp(
          r'^(?:(?:nay|hôm nay) )?(?:đã )?(?:nhận (?:lương|thưởng)|thu nhập|lương về) [0-9]+(?:[.,][0-9]+)? *(?:tr|triệu|k|nghìn|ngàn|đ|đồng|₫|vnd)[.!]*$',
        ).hasMatch(incomeText);
    final autoRecord = onlyExpenses || clearIncome;
    if (autoRecord && (deviceLocked || obscured)) {
      update(
        () => tell(
          'Chưa ghi sổ vì ứng dụng đã khóa. Bạn gửi lại khi mở khóa nhé.',
        ),
      );
      return;
    }
    var confirmed = autoRecord;
    if (!autoRecord) {
      final deletes = label.startsWith('Xóa');
      final rollover = payment?['cardMethod'] == 'rollover';
      final answer = await askInChat(
        [
          [item.debt ?? label, if (date.isNotEmpty) date].join(' · '),
          if (item.amount >= 0) money(item.amount),
          for (final row in budgets)
            '${row['category']}: ${money(numOf(row['amount']))}',
          if (item.title.isNotEmpty) item.title,
          if (payment != null) ...[
            if (payment['period'] case final String period
                when period.isNotEmpty)
              'Kỳ ${period.split('-').reversed.join('/')}',
            if (payment['wallet'] case final String wallet
                when wallet.isNotEmpty)
              'Ví: $wallet',
            if (rollover)
              'Không giảm dư nợ hay mức trả tối thiểu.'
            else ...[
              for (final part
                  in const {
                    'principal': 'Gốc',
                    'interest': 'Lãi',
                    'fee': 'Phí',
                  }.entries)
                if (numOf(payment[part.key]) > 0)
                  '${part.value} ${money(numOf(payment[part.key]))}',
              ...(item.payment!['preview'] as List).cast<String>(),
            ],
          ],
          '',
          deletes
              ? 'Cú xóa nhé? Nhắn “ừ” để xóa, hoặc nói chỗ cần sửa.'
              : 'Cú ghi vậy nhé? Nhắn “ừ” là xong, hoặc nói chỗ cần sửa.',
        ].join('\n'),
        deletes: deletes,
      );
      if (!current() || answer == null) return;
      confirmed = answer;
    }
    if (!current()) return;
    if (confirmed != true) {
      update(() => tell('Đã hủy. Chưa ghi sổ.'));
      return;
    }
    var saved = false;
    try {
      final result = await b.chatWrite('ai/confirm', {
        'confirmed': true,
        'action': action,
      }, () => current() && !deviceLocked && !obscured);
      if (!current()) return;
      if (result['saved'] != true) throw 'Chưa xác nhận';
      saved = true;
      celebrate();
      await b.reload();
      if (!current()) return;
      if (const {
        'record_debt',
        'update_debt',
        'reconcile_debt_balance',
        'record_debt_payment',
        'set_card_statement',
      }.contains(action['name'])) {
        unawaited(refreshNotifications());
      }
      if (matchesPhoto && !uploaded) {
        try {
          await dismissPhoto(photo, result: result);
        } catch (_) {
          if (current()) {
            update(
              () => error = 'Đã ghi sổ. Hãy bỏ qua ảnh này để tránh ghi trùng.',
            );
          }
        }
        if (!current()) return;
      }
      if (current())
        update(() {
          linkTransactions(result);
          if (nextSuggestions != null) linkSuggestions(nextSuggestions);
          if (result["debtReceipt"] == null &&
              !transactionCards.containsKey(chat.length)) {
            financeCards[chat.length] = item;
          }
          chat.add(
            result['importSummary'] ??
                result['debtReceipt'] ??
                'Đã ghi sổ.\n$detail',
          );
          if (matchesPhoto && !uploaded && photo['asset'] != null) {
            tell(
              'Bạn kiểm tra xong thì có thể xóa ảnh giao dịch đã ghi sổ nhé.',
            );
          }
        });
    } catch (e) {
      if (e is SessionApiError && e.status == 401) rethrow;
      if (current()) {
        update(
          () => tell(
            saved
                ? 'Đã ghi sổ. Hãy tải lại để cập nhật số liệu.'
                : e is SessionApiError &&
                    (e.status == 400 || e.status == 409) &&
                    e.message.isNotEmpty
                ? e.message
                : 'Chưa xác nhận được kết quả. Kiểm tra sổ trước khi thử lại.',
          ),
        );
      }
    }
  }

  String? _aiProvider;
  Completer<bool>? sharingRequest;

  void resolveSharing(bool accepted) {
    sharingRequest?.complete(accepted);
    sharingRequest = null;
  }

  Future<String?> aiSharing({bool settings = false}) async {
    final owner = b.userId, generation = b.sessionGeneration, epoch = aiEpoch;
    final key = 'cu.aiSharing.v1.${b.apiUrl}.$owner';
    final initialTab = tab;
    bool current() =>
        mounted &&
        active &&
        !deviceLocked &&
        !obscured &&
        lifecycle == AppLifecycleState.resumed &&
        tab == initialTab &&
        aiEpoch == epoch &&
        b.isReminderSession(generation, owner);
    if (!current() || owner.isEmpty) return null;
    final prefs = await SharedPreferences.getInstance();
    if (b.web) await prefs.reload();
    if (!current()) return null;
    final saved = prefs.getString(key);
    final revoke = settings && saved != null;
    final provider =
        revoke
            ? saved
            : _aiProvider ?? (await b.api('ai/provider'))['provider'];
    if (!current() || provider is! String || provider.trim().isEmpty)
      return null;
    if (!settings) {
      _aiProvider = provider;
      if (saved == provider) return provider;
    }
    final bool? ok;
    if (!settings) {
      if (tab != 2 || sharingRequest != null) return null;
      composerFocus.unfocus();
      final request = Completer<bool>();
      update(() => sharingRequest = request);
      ok = await request.future;
    } else {
      ok = await showDialog<bool>(
        context: page,
        builder:
            (context) => AlertDialog(
              scrollable: true,
              title: Text(
                revoke ? 'Ngừng chia sẻ với AI?' : 'Cho phép Cú dùng AI?',
              ),
              content: Text(
                revoke
                    ? 'Bạn đã cho phép gửi dữ liệu đến $provider. Khi tắt, Cú sẽ hỏi lại trước lần gửi sau trên thiết bị này. Lịch sử đã lưu không bị xóa.'
                    : 'Cú gửi tin nhắn, lịch sử liên quan và dữ liệu tài chính cần thiết đến $provider để trả lời và đề xuất ghi sổ.\n\nẢnh bạn đính kèm và nội dung tệp đã chọn cũng được gửi. Ảnh quét tự động chỉ được đọc trên máy.\n\nLịch sử lưu theo tài khoản. Bạn có thể thu hồi quyền trên thiết bị này trong Cài đặt.',
              ),
              actions: [
                TextButton(
                  onPressed: () => Navigator.pop(context, false),
                  child: Text(revoke ? 'Giữ nguyên' : 'Để sau'),
                ),
                FilledButton(
                  onPressed: () => Navigator.pop(context, true),
                  child: Text(revoke ? 'Ngừng chia sẻ' : 'Cho phép'),
                ),
              ],
            ),
      );
    }
    if (!current() || ok != true) return null;
    if (revoke) {
      if (!await prefs.remove(key)) throw 'Chưa tắt được quyền chia sẻ.';
      return null;
    }
    if (!await prefs.setString(key, provider))
      throw 'Chưa lưu được quyền chia sẻ.';
    return current() ? provider : null;
  }

  void ask(
    String raw, {
    bool queued = false,
    bool voice = false,
    String? bankEmail,
  }) async {
    if (dictating || reading != null) update(stopVoice);
    checkChatDay();
    if (aiGeneration != b.sessionGeneration) resetAiConversation();
    if (loadingFile && !queued) return;
    if (bankEmail != null && !canSendBankEmail) return;
    final queuedItem =
        queued && queuedMessages.isNotEmpty
            ? queuedMessages._items.first
            : null;
    if (queued && (queuedItem == null || queuedItem.text != raw)) return;
    final sending = queuedItem?.files.toList() ?? chatFiles.toList();
    final onlyPhotos =
        sending.isNotEmpty && sending.every((f) => f.image != null);
    final file = bankEmail ?? (sending.isEmpty ? null : documentText(sending));
    // ponytail: Keep at most one failed attachment set in memory; a durable
    // encrypted draft store would allow multiple recoverable attachment sets.
    if (file != null &&
        !queued &&
        queueNeedsReview &&
        queuedMessages._items.any((item) => item.files.isNotEmpty)) {
      ScaffoldMessenger.of(page).showSnackBar(
        const SnackBar(
          content: Text(
            'Hãy xem lại hoặc bỏ tệp đang chờ trước khi gửi thêm tệp.',
          ),
        ),
      );
      return;
    }
    final turns =
        bankEmail != null
            ? <J>[]
            : file == null
            ? aiMessages
            : queuedItem == null ||
                !onlyPhotos && listEquals(sending, chatFiles)
            ? fileMessages
            : queuedItem.fileHistory;
    if (file != null && b.demo) {
      ScaffoldMessenger.of(page).showSnackBar(
        const SnackBar(content: Text('Đăng nhập để phân tích tệp với Cú.')),
      );
      return;
    }
    final scope = entryScope;
    bool paymentChanged() =>
        scope?.paymentRevision != null && scope!.paymentRevision != b.revision;
    void warnPaymentChanged() {
      ScaffoldMessenger.of(page).showSnackBar(
        const SnackBar(
          content: Text(
            'Sổ đã thay đổi. Hãy kiểm tra khoản nợ và chọn lại trước khi gửi; nội dung vẫn được giữ.',
          ),
        ),
      );
    }

    if (paymentChanged()) {
      warnPaymentChanged();
      return;
    }
    final typed = !queued && (voice || raw == message.text);
    voice = voice || (typed && raw == dictatedText);
    if (!queued &&
        file == null &&
        scope == null &&
        !aiBusy &&
        RegExp(
          r'^(?:cú ơi[, ]+)?(?:hãy )?quét(?: lại)?(?: giúp (?:mình|tôi))? ảnh(?: chụp màn hình| thanh toán| chuyển khoản)?(?: hôm nay)?(?: giúp (?:mình|tôi))?(?: nhé| nha)?[.!]*$',
          caseSensitive: false,
        ).hasMatch(raw.trim())) {
      if (typed) message.clear();
      aiGeneration = b.sessionGeneration;
      var shouldScan = false;
      update(() {
        tell('Bạn · ${raw.trim()}');
        if (hasCents || !b.supportsPhotoScan || b.demo) {
          tell(
            'Cú chỉ quét tự động trên điện thoại với sổ VND đã đăng nhập. Bạn có thể gửi ảnh trực tiếp vào đây.',
          );
        } else if (receipts['cursor'] == null) {
          tell(
            'Bạn bật “Nhận diện ảnh thanh toán” trong mục đính kèm và cấp quyền đọc ảnh nhé. Cú sẽ quét ảnh hôm nay ngay khi bật.',
          );
        } else {
          shouldScan = true;
        }
      });
      if (shouldScan) reviewToday();
      return;
    }
    final canReply =
        showPendingPhotos &&
        !scanning &&
        typed &&
        file == null &&
        !busy &&
        !aiBusy;
    final numbered =
        typed && file == null && pendingPhotos.isNotEmpty
            ? RegExp(
              r'^(?:ảnh\s*(?:số\s*|thứ\s*)?|khoản\s+(?:số|thứ)\s*)(\d{1,2}|nhất|hai|ba|bốn|năm|sáu|bảy|tám|chín|mười)(?:\s*[:,.\-]?\s+|[:,\-]|$)(.*)$',
              caseSensitive: false,
              dotAll: true,
            ).firstMatch(raw.trim())
            : null;
    const ordinal = [
      'nhất',
      'hai',
      'ba',
      'bốn',
      'năm',
      'sáu',
      'bảy',
      'tám',
      'chín',
      'mười',
    ];
    var index =
        numbered == null
            ? 0
            : (int.tryParse(numbered[1]!) ??
                    ordinal.indexOf(numbered[1]!.toLowerCase()) + 1) -
                1;
    final purpose = numbered?[2]?.trim() ?? raw.trim();
    if (canReply &&
        numbered == null &&
        RegExp(r'^(ảnh|khoản)\s+', caseSensitive: false).hasMatch(purpose)) {
      final amounts = mentionedAmounts(purpose.toLowerCase());
      final matches = <int>[];
      for (final (i, item) in pendingPhotos.indexed) {
        if (amounts.isNotEmpty) {
          if (amounts.contains(item['amount'])) matches.add(i);
        } else {
          final category = photoHint(item)['suggestedCategory'];
          if (category is String &&
              _unaccented(purpose).contains(_unaccented(category)))
            matches.add(i);
        }
      }
      if (matches.length > 1 || amounts.isNotEmpty && matches.isEmpty) {
        message.clear();
        update(
          () => tellAll([
            'Bạn · $purpose',
            matches.isEmpty
                ? 'Không có ảnh đang chờ khớp số tiền này. Bạn muốn xem lại khoản nào trong sổ?'
                : 'Có nhiều ảnh cùng khớp. Bạn nói rõ số ảnh giúp Cú nhé: ${matches.map((i) => "ảnh ${i + 1}").join(", ")}.',
          ]),
        );
        return;
      }
      if (matches.length == 1) index = matches.single;
    }
    if (numbered != null) {
      if (!canReply ||
          index < 0 ||
          index >= pendingPhotos.length ||
          RegExp(
            r'^(?:[&/+,\-]|\d|(?:và|với)\s+(?:ảnh|\d))',
            caseSensitive: false,
          ).hasMatch(purpose)) {
        ScaffoldMessenger.of(page).showSnackBar(
          const SnackBar(
            content: Text(
              'Chưa ghi sổ. Chọn một ảnh đang chờ rồi cho Cú biết khoản đó dùng vào việc gì.',
            ),
          ),
        );
        return;
      }
      if (purpose.isEmpty) {
        final J selected = pendingPhotos[index];
        message.clear();
        startEntry(DateTime.parse(selected['date']), photo: selected);
        return;
      }
    }
    final J? photo =
        canReply
            ? pendingPhotos[index]
            : typed && file == null
            ? entryPhoto
            : null;
    if (photo != null &&
        !busy &&
        !aiBusy &&
        !scanning &&
        !deviceLocked &&
        !obscured &&
        RegExp(
          r'^(?:ảnh trùng|ảnh này trùng rồi|trùng rồi|không phải khoản mới|đừng ghi ảnh này)[.!]*$',
          caseSensitive: false,
        ).hasMatch(purpose) &&
        photo['id'] != null &&
        pendingPhotos.any((item) => item['id'] == photo['id'])) {
      final owner = b.userId, generation = b.sessionGeneration;
      await run(() async {
        await dismissPhoto(photo);
        if (!mounted || !b.isReminderSession(generation, owner)) return;
        update(() {
          if (entryPhoto?['id'] == photo['id']) clearEntry();
          if (message.text == raw) message.clear();
          tell(
            'Cú đã bỏ qua ảnh này. Không ghi thêm giao dịch, ảnh gốc vẫn ở trên máy.',
          );
        });
      });
      return;
    }
    final selectedPhoto = photo == null ? null : entryPhoto;
    final date = typed && photo == null ? entryDay : null;
    if (raw.trim().isEmpty && (file == null || turns.isNotEmpty)) return;
    final pending =
        scope == null && file == null && date == null && photo == null
            ? pendingExpenses
            : null;
    J draft(J row, {bool includeAmount = true}) => {
      'category': row['category'],
      'date': row['date'],
      if (includeAmount) 'amount': row['amount'],
      if (row['wallet'] != null) 'wallet': row['wallet'],
    };
    final input =
        onlyPhotos && bankEmail == null && raw.trim().isEmpty
            ? '[Ảnh] $recordPhoto'
            : bankEmail != null
            ? '[Tài liệu] Chỉ ghi dòng mới từ email ngân hàng'
            : file != null
            ? '[${onlyPhotos ? "Ảnh" : "Tài liệu"}] ${raw.trim().isEmpty ? "Phân tích nội dung. Nếu là biên lai hoặc bảng chi tiêu, nêu ngày, số tiền, mục đích và tổng thu chi. Hỏi lại phần chưa rõ, chưa ghi sổ." : raw.trim()}'
            : scope != null
            ? '${toolLabels[scope.tool]}: ${raw.trim()}'
            : date == null
            ? purpose
            : 'Ghi giao dịch ngày ${iso(date)}: ${raw.trim()}';
    // ponytail: Legacy servers may reject a full-length message with UI metadata;
    // keep the combined text so they never silently lose the selected date.
    final J? messageContext =
        input.trim().runes.length <= 5000 ||
                raw.trim().isEmpty ||
                bankEmail != null
            ? null
            : file != null &&
                input == '[${onlyPhotos ? "Ảnh" : "Tài liệu"}] ${raw.trim()}'
            ? {'kind': onlyPhotos ? 'image' : 'document'}
            : scope != null &&
                input == '${toolLabels[scope.tool]}: ${raw.trim()}'
            ? {'kind': scope.tool == 'reminder' ? 'reminder' : 'tool'}
            : date != null &&
                input == 'Ghi giao dịch ngày ${iso(date)}: ${raw.trim()}'
            ? {'kind': 'date', 'date': iso(date)}
            : null;
    final requestInput = messageContext == null ? input.trim() : raw.trim();
    // ponytail: Client-only fallback is capped at 5000; when saved, the server
    // retains the full turn. Mark truncation so Cú doesn't invent missing details.
    const shortened = ' [nội dung đã rút gọn; không suy đoán phần thiếu]';
    final historyInput =
        input.trim().runes.length > 5000
            ? '${String.fromCharCodes(input.trim().runes.take(5000 - shortened.runes.length))}$shortened'
            : input.trim();
    final s = input.trim().toLowerCase();
    if (s.isEmpty || aiBusy) return;
    aiGeneration = b.sessionGeneration;

    void consume() {
      pendingExpenses = null;
      if (scope != null) entryScope = null;
      if (typed && (voice || message.text == raw)) {
        dictatedText = null;
        message.clear();
        if (file == null) clearEntry();
      }
    }

    void replyLocally(String answer) {
      consume();
      update(() => tellAll(['Bạn · ${input.trim()}', answer]));
    }

    if (scope != null &&
        file == null &&
        const {
          'hủy',
          'huỷ',
          'hủy đi',
          'huỷ đi',
          'thôi',
          'bỏ qua',
          'không ghi',
          'dừng lại',
        }.contains(
          raw.toLowerCase().trim().replaceFirst(RegExp(r'[.!]+$'), ''),
        )) {
      consume();
      update(() => tellAll(['Bạn · ${raw.trim()}', 'Đã hủy. Chưa ghi sổ.']));
      return;
    }
    if (requestInput.runes.length > 5000) {
      update(() => tell('Tin nhắn dài quá. Bạn rút gọn còn 5.000 ký tự nhé.'));
      return;
    }
    if (b.demo &&
        file == null &&
        scope == null &&
        photo == null &&
        date == null &&
        !s.contains('mục tiêu') &&
        RegExp(
          r'^(?:(?:tôi|mình|em|anh|chị|bạn|cú)\s+)?(?:(?:đồng ý|cho phép|xác nhận|muốn|hãy|giúp tôi)\s+)?(?:xóa|xoá|xoa)(?:[\s,.!?:]|$)',
        ).hasMatch(s)) {
      consume();
      composerFocus.unfocus();
      chooseDeletion(s);
      return;
    }
    followChat.value = true;
    chime('send');
    final query = s.replaceAll(RegExp(r'[?!. ,]+'), ' ').trim();
    if (b.demo &&
        file == null &&
        scope == null &&
        photo == null &&
        date == null &&
        const {
          'số dư',
          'số dư hiện tại',
          'số dư bao nhiêu',
          'tôi còn bao nhiêu tiền',
          'còn bao nhiêu tiền',
          'mình còn bao nhiêu tiền',
        }.contains(query)) {
      final today = b.today;
      final value = b.cash(today, b.events(today));
      lastWasSpending = false;
      reportCards[chat.length + 1] = {
        'type': 'balance',
        'title': 'Số dư theo sổ',
        'date': iso(today),
        'status': value == null ? 'Chưa có số dư đầu kỳ' : 'Theo sổ',
        'amount': value,
      };
      const prompt =
          'Chưa có số dư đầu kỳ. Bạn muốn lưu tổng số dư hiện tại là bao nhiêu?';
      replyLocally(value == null ? prompt : 'Số dư theo sổ · ${cash(value)}');
      return;
    }
    final period =
        RegExp(
          r'(?:^| )(hôm nay|nay|hôm qua|tháng này|tháng trước)(?: |$)',
        ).firstMatch(query)?[1];
    final followUp =
        lastWasSpending &&
        RegExp(
          r'^(còn |thế )?(hôm nay|nay|hôm qua|tháng này|tháng trước)( thì sao)?$',
        ).hasMatch(query);
    final spendingQuery =
        RegExp(r'(^| )(chi|tiêu|mua|xài)( |$)').hasMatch(query) &&
        RegExp(
          r'(^| )(gì|bao nhiêu|mấy|những khoản|hết nhiêu|liệt kê|xem|tổng)( |$)',
        ).hasMatch(query) &&
        !RegExp(
          r'\d|(^| )(nếu|giả sử|mai|tuần|năm|nhắc|thêm|nên|có thể|ghi giúp|dự kiến|so với|thu|ngân sách|còn lại)( |$)',
        ).hasMatch(query);
    lastWasSpending =
        b.demo &&
        file == null &&
        scope == null &&
        (followUp || (period != null && spendingQuery));
    if (lastWasSpending) {
      final today = b.today;
      final monthly = period!.startsWith('tháng');
      final start =
          monthly
              ? DateTime(
                today.year,
                today.month - (period == 'tháng trước' ? 1 : 0),
              )
              : DateTime(
                today.year,
                today.month,
                today.day - (period == 'hôm qua' ? 1 : 0),
              );
      final end =
          period == 'tháng trước'
              ? DateTime(today.year, today.month, 0)
              : monthly
              ? today
              : start;
      final from = iso(start), to = iso(end);
      final sums = <String, int>{};
      for (final e in b.events(today)) {
        if (e.spent == 0 ||
            e.day.compareTo(from) < 0 ||
            e.day.compareTo(to) > 0)
          continue;
        final label = e.spendingCategory!;
        sums[label] = (sums[label] ?? 0) + e.spent;
      }
      final when = switch (period) {
        'hôm qua' => 'Hôm qua',
        'tháng này' => 'Tháng này',
        'tháng trước' => 'Tháng trước',
        _ => 'Hôm nay',
      };
      final details =
          sums.entries.toList()..sort((a, b) => b.value.compareTo(a.value));
      if (details.isNotEmpty) {
        final limit =
            query.contains('liệt kê') || query.contains('chi tiết')
                ? details.length
                : 4;
        reportCards[chat.length + 1] = {
          'type': 'spending',
          'title': 'Chi theo danh mục',
          'from': from,
          'date': to,
          'status': when,
          'amount': total(sums.values),
          'rows': [
            for (final row in details.take(limit))
              {'label': row.key, 'amount': row.value},
          ],
          'more': math.max(0, details.length - limit),
        };
      }
      replyLocally(
        sums.isEmpty
            ? '$when bạn chưa ghi khoản chi nào.'
            : [
              total(sums.values) < 0
                  ? '$when tiền hoàn vượt chi ${cash(-total(sums.values))}.'
                  : '$when bạn đã chi ${cash(total(sums.values))}.',
              if (!query.contains('bao nhiêu') || query.contains('gì')) ...[
                '',
                for (final row in details.take(10))
                  '• ${row.key}: ${cash(row.value)}',
                if (details.length > 10)
                  '• Các mục khác: ${cash(total(details.skip(10).map((row) => row.value)))}',
              ],
            ].join('\n'),
      );
      return;
    }
    if (b.demo &&
        RegExp(
          r'^(alo+|alô|chào( bạn)?|xin chào|hi|hello|bạn ơi)[!.? ]*$',
        ).hasMatch(s)) {
      replyLocally(
        chat.isEmpty
            ? 'Chào bạn, mình nghe đây!'
            : 'Mình vẫn ở đây. Bạn muốn hỏi gì nào?',
      );
      return;
    }
    if (b.demo &&
        RegExp(r'^(cảm ơn( bạn)?|cám ơn|thanks?)[!. ]*$').hasMatch(s)) {
      replyLocally('Không có gì, khi nào cần cứ gọi mình nhé.');
      return;
    }
    final reminderIntent =
        s.contains('nhắc') || s.contains('nhac') || s.contains('remind');
    if (!b.demo || reminderIntent || aiMessages.isNotEmpty) {
      if (!b.demo) {
        final generation = b.sessionGeneration,
            owner = b.userId,
            epoch = aiEpoch;
        final partial = ValueNotifier('');
        final buffer = StringBuffer();
        Timer? flush;
        void publish() {
          flush = null;
          if (mounted &&
              streaming == partial &&
              b.isReminderSession(generation, owner))
            partial.value = buffer.toString();
        }

        final receipt = receiptCards[chat.length - 1];
        final dueChoice = reportCards[chat.length - 1]?['dueChoice'];
        final prompt = checkInPrompt;
        final replying = prompt != null && chat.lastOrNull == prompt;
        final prior = reportCards[chat.length - 1];
        if (replying && prior?['type'] == 'debtWindow')
          _dueRevision = b.revision;
        if (replying &&
            prior?['syncing'] != null &&
            file == null &&
            scope == null &&
            photo == null) {
          if (voice && message.text.isEmpty) message.text = raw;
          ScaffoldMessenger.of(page).showSnackBar(
            const SnackBar(
              content: Text('Hãy đồng bộ lại hoặc bỏ nhắc trước khi gửi.'),
            ),
          );
          return;
        }
        final upload =
            !queued &&
                    !viewingHistory &&
                    file == null &&
                    scope == null &&
                    photo == null &&
                    date == null &&
                    pending == null &&
                    !replying &&
                    prior?['type'] == 'photo_draft'
                ? prior
                : null;
        final draftPhoto = photo ?? upload;
        update(() {
          aiBusy = true;
          error = '';
        });
        final files = sending;
        final photoAsset = photo?['asset'];
        final fileHistory =
            (queuedItem == null ? fileMessages : turns)
                .map((row) => Map<String, dynamic>.of(row))
                .toList();
        final images =
            bankEmail == null
                ? files.map((f) => f.image).whereType<Uint8List>().toList()
                : <Uint8List>[];
        var awaitingPhotos = false;
        var answered = false;
        var dequeued = false;
        var consumed = false;
        List<ChatFile>? composerFiles;
        var composerScope = entryScope;
        var composerDay = entryDay;
        var composerPhoto = entryPhoto;
        var composerPending = pendingExpenses;
        int? submittedBubble;
        try {
          final provider = await aiSharing();
          if (mounted && paymentChanged()) {
            warnPaymentChanged();
            return;
          }
          if (replying && prompt != checkInPrompt) return;
          if (provider == null ||
              !queued && !listEquals(files, chatFiles) ||
              !mounted ||
              epoch != aiEpoch ||
              deviceLocked ||
              obscured ||
              !b.isReminderSession(generation, owner))
            return;
          if (queued) {
            if (queuedMessages.isEmpty ||
                !identical(queuedMessages._items.first, queuedItem) ||
                entryPhoto != null ||
                entryDay != null ||
                entryScope != null ||
                viewingHistory)
              return;
            queuedMessages._items.removeAt(0);
            dequeued = true;
          }
          consume();
          consumed = true;
          update(() {
            activeTools.clear();
            streaming = partial;
            if (images.isNotEmpty) {
              awaitingPhotos = true;
              if (!queued) chatFiles.clear();
              // Keep only recent attachments in memory, never in synced chat history.
              if (sentPhotos.length >= 40)
                sentPhotos.remove(sentPhotos.keys.first);
            }
            final line = 'Bạn · ${file == null ? raw.trim() : input}';
            final bubble = queuedItem?.bubble;
            if (bubble == null ||
                bubble >= chat.length ||
                chat[bubble] != line) {
              if (queuedItem != null) queuedItem.bubble = chat.length;
              submittedBubble = chat.length;
              chat.add(line);
            } else {
              submittedBubble = bubble;
            }
            if (images.isNotEmpty) sentPhotos[submittedBubble!] = images;
          });
          composerFiles = chatFiles.toList();
          composerScope = entryScope;
          composerDay = entryDay;
          composerPhoto = entryPhoto;
          composerPending = pendingExpenses;
          while (turns.length > 10 ||
              (turns.isNotEmpty &&
                  turns.fold<int>(
                        requestInput.runes.length,
                        (total, item) =>
                            total + (item['content'] as String).runes.length,
                      ) >
                      10000)) {
            turns.removeRange(0, 2);
          }
          if (!queued &&
              file == null &&
              scope == null &&
              date == null &&
              draftPhoto == null &&
              pending == null &&
              !replying &&
              dueChoice == null) {
            interruptibleTurn = Completer<void>();
          }
          final result = await b.api(
            'ai/chat?turn=long',
            abortTrigger: interruptibleTurn?.future,
            onTool: (tool) {
              if (mounted &&
                  streaming == partial &&
                  b.isReminderSession(generation, owner)) {
                update(() {
                  activeTools.remove(tool);
                  activeTools.add(tool);
                });
              }
            },
            onDelta: (chunk) {
              if (mounted &&
                  streaming == partial &&
                  b.isReminderSession(generation, owner)) {
                buffer.write(chunk);
                if (partial.value.isEmpty) {
                  publish();
                }
                flush ??= Timer(const Duration(milliseconds: 32), publish);
              }
            },
            method: 'POST',
            body: {
              'consent': true,
              'provider': provider,
              'mode': 'chat',
              'conversationId': conversationId,
              if (file == null && scope == null && photo == null && replying)
                'checkIn': checkInPrompt,
              if (!replying &&
                  file == null &&
                  scope == null &&
                  photo == null &&
                  dueChoice != null)
                'dueChoice': dueChoice,
              if (file == null &&
                  scope == null &&
                  !replying &&
                  !viewingHistory &&
                  conversationId.isNotEmpty &&
                  receipt?['type'] == 'transaction' &&
                  receipt?['revision'] == b.revision)
                'lastReceiptId': receipt!['id'],
              'toolEvents': true,
              'recommendations': true,
              if (b.canRestore) 'monthlyReminders': true,
              if (scope == null) 'agent': true,
              if (draftPhoto != null)
                'pendingPhoto': {
                  'amount': draftPhoto['amount'],
                  'date': draftPhoto['date'],
                  'outgoing': upload != null || draftPhoto['outgoing'] == true,
                  if (draftPhoto['id'] case final String id
                      when id.startsWith('photo-'))
                    'draftId': id,
                  ...photoHint(draftPhoto),
                  if (draftPhoto['id'] case final String id
                      when id.startsWith('photo-'))
                    'position':
                        pendingPhotos.indexWhere((p) => p['id'] == id) + 1,
                },
              if (photo != null &&
                  photo['id'] is String &&
                  photo['id'].startsWith('photo-') &&
                  pendingPhotos.length > 1)
                'otherPhotos': [
                  for (final (i, row) in pendingPhotos.indexed.take(12))
                    if (row['id'] != photo['id'] &&
                        row['id'] is String &&
                        row['id'].startsWith('photo-'))
                      {
                        'draftId': row['id'],
                        'position': i + 1,
                        'date': row['date'],
                        'amount': row['amount'],
                        'outgoing': row['outgoing'] == true,
                        ...photoHint(row),
                      },
                ],
              if (pending != null)
                'pendingBatch': {
                  'known': [for (final row in pending.known) draft(row)],
                  'missing': draft(
                    pending.missing,
                    includeAmount: pending.inferred,
                  ),
                },
              if (file != null) 'document': file,
              if (images.isNotEmpty)
                'images': images.map(base64Encode).toList(),
              if (scope != null && scope.tool != 'reminder')
                'entryTool': scope.tool,
              if (scope?.id != null) 'targetId': scope!.id,
              if (messageContext != null) 'messageContext': messageContext,
              'revision': scope?.paymentRevision ?? b.revision,
              'owner': owner,
              'messages': [
                ...turns,
                {'role': 'user', 'content': input.trim()},
              ],
            },
          );
          if (epoch == aiEpoch) interruptibleTurn = null;
          if (result['balanceSaved'] == true &&
              mounted &&
              b.isReminderSession(generation, owner)) {
            try {
              await b.reload();
              if (mounted && b.isReminderSession(generation, owner))
                update(() {});
            } catch (_) {
              if (mounted && b.isReminderSession(generation, owner)) {
                update(
                  () => error = 'Đã lưu số dư. Tải lại trang để cập nhật lịch.',
                );
              }
            }
          }
          if (photoAsset is String) {
            unawaited(
              keepTransferPhoto(
                photoAsset,
                submittedBubble,
                owner,
                result['historySaved'] == false
                    ? null
                    : result['conversationId'],
                result['messageId'],
              ),
            );
          }
          var photoSaveFailed =
              images.isNotEmpty &&
              (!b.supportsChatPhotos ||
                  result['messageId'] is! String ||
                  result['conversationId'] is! String);
          if (b.supportsChatPhotos &&
              images.isNotEmpty &&
              result['historySaved'] != false &&
              result['conversationId'] is String &&
              result['messageId'] is String &&
              b.isReminderSession(generation, owner)) {
            try {
              final saved = await b.chatPhotos.save(
                owner,
                result['conversationId'] as String,
                result['messageId'] as String,
                images,
                current: () => b.isReminderSession(generation, owner),
              );
              photoSaveFailed = !saved;
            } catch (_) {
              photoSaveFailed = true;
            }
          }
          if (!mounted ||
              !b.isReminderSession(generation, owner) ||
              epoch != aiEpoch)
            return;
          update(() => streaming = null);
          final proposal = result['proposal'];
          if (proposal is! Map ||
              proposal['message'] is! String ||
              proposal['title'] is! String ||
              proposal['dueAt'] is! String ||
              proposal['timeZone'] is! String)
            throw 'Phản hồi AI không hợp lệ.';
          if (awaitingPhotos) {
            awaitingPhotos = false;
            if (!queued) fileMessages.clear();
          }
          answered = true;
          if (result['historySaved'] == false) {
            update(() => error = 'Chưa lưu được tin nhắn vào lịch sử.');
          } else if (photoSaveFailed) {
            update(
              () =>
                  error =
                      'Ảnh đã gửi nhưng chưa lưu được trên thiết bị; ảnh có thể không hiện khi mở lại chat.',
            );
          }
          if (result['historySaved'] != false &&
              result['conversationId'] is String) {
            if (conversationId.isNotEmpty &&
                conversationId != result['conversationId']) {
              // Yesterday's conversation stays in history. Only today's turn belongs to this thread.
              for (final item in queuedMessages._items) {
                item.bubble = null;
              }
              queuedItem?.bubble = null;
              chat
                ..clear()
                ..add('Bạn · ${file == null ? raw.trim() : input}');
              clearChatCards();
              sentPhotos.clear();
              if (images.isNotEmpty) sentPhotos[0] = images;
              markdownReplies.clear();
              usedTools.clear();
              expandedReply = null;
              aiMessages.clear();
              viewingHistory = false;
            }
            conversationId = result['conversationId'] as String;
          }
          if (result['balanceSaved'] == true) {
            activeTools.add('set_cash_opening');
            celebrate();
          }
          checkInPrompt = null;
          final action = proposal['action'];
          if (action == null && activeTools.isNotEmpty) {
            usedTools[chat.length] = toolSummary();
          }
          if (action != null) {
            final resolved = result['resolvedPending'];
            if (resolved == 'photo' &&
                result['draftId'] != null &&
                result['draftId'] != draftPhoto?['id']) {
              update(
                () => tell(
                  'Ảnh đã thay đổi. Bạn chọn lại ảnh nhé, Cú chưa ghi sổ.',
                ),
              );
              return;
            }
            List<J>? previousExpenses;
            if (resolved == 'batch' && pending != null) {
              final amounts = mentionedAmounts(raw.toLowerCase());
              if (amounts.length > 1 ||
                  (amounts.isEmpty && !pending.inferred)) {
                update(() {
                  pendingExpenses = pending;
                  tell(
                    'Cú chưa ghi sổ. Bạn cho biết số tiền của khoản ${pending.missing["category"]} nhé.',
                  );
                });
                return;
              }
              previousExpenses = [
                ...pending.known,
                {
                  ...pending.missing,
                  if (amounts.isNotEmpty) 'amount': amounts.single,
                },
              ];
            }
            await confirmFinance(
              action as J,
              generation,
              owner,
              epoch,
              resolved == 'photo' ? draftPhoto : null,
              scope?.name,
              purpose,
              fromFile: file != null,
              nextSuggestions: proposal,
              uploaded: resolved == 'photo' && upload != null,
              previousExpenses: previousExpenses,
            );
            if (mounted &&
                epoch == aiEpoch &&
                b.isReminderSession(generation, owner)) {
              if (file != null && (images.isNotEmpty || chatFiles.isEmpty))
                return;
              turns.addAll([
                {'role': 'user', 'content': historyInput},
                {
                  'role': 'assistant',
                  'content': String.fromCharCodes(chat.last.runes.take(5000)),
                },
              ]);
            }
            return;
          }
          if (tab == 2 && result['balanceSaved'] != true) chime('reply');
          final reply = proposal['message'] as String;
          final title = proposal['title'] as String;
          final monthly = proposal['monthly'] == true;
          if (title.isEmpty) {
            if (scope != null &&
                (result['continueEntry'] ?? reply.contains('?')) == true) {
              entryScope = scope;
            } else if (scope == null &&
                file == null &&
                photo == null &&
                result['continueEntry'] == true) {
              final incoming = result['loanChoice'] != null;
              if (result[incoming ? 'loanChoice' : 'paymentChoice'] case {
                'id': String id,
                'label': String label,
                'revision': int revision,
              } when id.isNotEmpty && label.isNotEmpty && revision >= 0) {
                entryScope = (
                  tool:
                      incoming
                          ? 'record_loan_repayment'
                          : 'record_debt_payment',
                  id: id,
                  name: label,
                  paymentRevision: revision,
                );
              }
            }
            if (photo != null &&
                (selectedPhoto != null || numbered != null || index != 0)) {
              entryDay = DateTime.parse(photo['date']);
              entryPhoto = photo;
            }
            if (pending != null &&
                result['report'] == null &&
                reply.contains('?')) {
              pendingExpenses = pending;
            }
            linkReport(result);
            markdownReplies.add(chat.length);
            aiGeneration = generation;
            (images.isEmpty ? turns : aiMessages).addAll([
              {'role': 'user', 'content': historyInput},
              {
                'role': 'assistant',
                'content': String.fromCharCodes(reply.runes.take(5000)),
              },
            ]);
          } else {
            aiMessages.clear();
          }
          update(
            () => chat.add(
              title.isEmpty
                  ? reply
                  : '$reply\n$title · ${proposal['dueAt']} (${proposal['timeZone']})\nChưa lưu.',
            ),
          );
          if (title.isNotEmpty) {
            final due = DateTime.tryParse(proposal['dueAt'] as String);
            if (proposal['timeZone'] != 'Asia/Ho_Chi_Minh' ||
                due == null ||
                due.second != 0 ||
                due.millisecond != 0 ||
                due.microsecond != 0 ||
                !due.isAfter(DateTime.now())) {
              update(
                () => tell(
                  'Không thể lưu thời gian này. Hãy tạo lời nhắc trong Nhắc hạn theo giờ Việt Nam.',
                ),
              );
              return;
            }
            // ponytail: existing reminder storage supports Vietnam time only; add zone-aware storage for other regions.
            final wall = due.toUtc().add(const Duration(hours: 7));
            final time =
                '${wall.hour.toString().padLeft(2, '0')}:${wall.minute.toString().padLeft(2, '0')}';
            final confirmed = await askInChat(
              monthly
                  ? '$title\nNgày ${wall.day} hằng tháng lúc $time (giờ Việt Nam), từ ${wall.day}/${wall.month}/${wall.year}.${wall.day > 28 ? " Tháng thiếu ngày sẽ nhắc vào ngày cuối tháng." : ""}\n\nCú đặt lịch nhắc nhé? Nhắn “ừ” là xong, hoặc nói chỗ cần sửa.'
                  : '$title\n${wall.day}/${wall.month}/${wall.year} lúc $time (giờ Việt Nam)\n\nCú đặt lời nhắc nhé? Nhắn “ừ” là xong, hoặc nói chỗ cần sửa.',
            );
            if (confirmed == false && mounted && epoch == aiEpoch) {
              update(() => tell('Đã hủy. Chưa lưu lời nhắc.'));
            }
            if (confirmed != true ||
                !mounted ||
                !b.isReminderSession(generation, owner) ||
                epoch != aiEpoch)
              return;
            var saved = false, saveFailed = false;
            await run(() async {
              if (!b.isReminderSession(generation, owner) || epoch != aiEpoch)
                return;
              if (!due.isAfter(DateTime.now()))
                throw 'Lời nhắc đã quá hạn. Hãy chọn thời gian khác.';
              try {
                await b.createReminder(title, wall, monthly: monthly);
              } catch (_) {
                saveFailed = true;
                rethrow;
              }
              saved = true;
            });
            if (saved &&
                mounted &&
                b.isReminderSession(generation, owner) &&
                epoch == aiEpoch) {
              celebrate();
              update(() {
                linkSuggestions(proposal);
                tell(
                  monthly
                      ? 'Đã lưu lịch nhắc ngày ${wall.day} hằng tháng lúc $time: $title.'
                      : 'Đã lưu lời nhắc.',
                );
              });
              unawaited(refreshNotifications());
            } else if (saveFailed &&
                mounted &&
                b.isReminderSession(generation, owner) &&
                epoch == aiEpoch) {
              update(
                () => tell(
                  'Chưa xác nhận được kết quả. Lời nhắc có thể đã được lưu; mở Nhắc hạn để kiểm tra yêu cầu chờ và danh sách trước khi tạo lại.',
                ),
              );
            }
          }
        } catch (e) {
          answered = false;
          if (mounted &&
              b.isReminderSession(generation, owner) &&
              epoch == aiEpoch) {
            if (dequeued && queuedItem != null) {
              queuedItem.uncertain =
                  queuedItem.uncertain ||
                  e is! SessionApiError ||
                  !const {400, 401, 403, 413, 422, 428, 429}.contains(e.status);
              queuedMessages._items.insert(0, queuedItem);
            }
            if (e is SessionApiError && e.status == 401) {
              Object cause = e;
              try {
                if (!await clearAndExit()) return;
              } catch (cleanupError) {
                cause = cleanupError;
              }
              if (mounted)
                update(
                  () =>
                      error =
                          cause is SessionApiError ? cause.message : '$cause',
                );
            } else {
              if (!consumed) {
                ScaffoldMessenger.of(page).showSnackBar(
                  const SnackBar(
                    content: Text(
                      'Chưa gửi được tin vì không kết nối được dịch vụ AI. Nội dung và tệp vẫn được giữ.',
                    ),
                  ),
                );
                return;
              }
              if (typed &&
                  (e is! SessionApiError ||
                      !const {
                        400,
                        401,
                        403,
                        413,
                        422,
                        428,
                        429,
                      }.contains(e.status)))
                uncertainDraft = true;
              final changedComposer =
                  message.text.isNotEmpty ||
                  (composerFiles != null &&
                      !listEquals(composerFiles, chatFiles)) ||
                  entryScope != composerScope ||
                  entryDay != composerDay ||
                  entryPhoto != composerPhoto ||
                  pendingExpenses != composerPending;
              final preserveSeparate =
                  typed && changedComposer && bankEmail == null;
              if (preserveSeparate) {
                final old =
                    _QueuedMessage(raw)
                      ..bubble = submittedBubble
                      ..uncertain = true
                      ..files = List.of(files)
                      ..fileHistory = fileHistory
                      ..scope = scope
                      ..day = date
                      ..photo = selectedPhoto
                      ..pending = pending;
                queuedMessages._items.insert(0, old);
                queueNeedsReview = true;
              }
              if (awaitingPhotos &&
                  !queued &&
                  chatFiles.isEmpty &&
                  !preserveSeparate) {
                chatFiles.addAll(files);
                sentPhotos.remove(submittedBubble);
              }
              if (preserveSeparate &&
                  files.isNotEmpty &&
                  listEquals(files, chatFiles))
                chatFiles.clear();
              if (typed && message.text.isEmpty && !preserveSeparate) {
                entryScope = scope;
                entryDay =
                    selectedPhoto == null
                        ? date
                        : DateTime.parse(selectedPhoto['date']);
                entryPhoto = selectedPhoto;
                pendingExpenses = pending;
                message.value = TextEditingValue(
                  text: raw,
                  selection: TextSelection.collapsed(offset: raw.length),
                );
              }
              if (e is SessionApiError && e.status == 429) {
                if (!queued &&
                    (!typed || message.text.isEmpty || message.text == raw) &&
                    chat.isNotEmpty &&
                    chat.last == 'Bạn · ${file == null ? raw.trim() : input}') {
                  update(() => chat.removeLast());
                } else if (typed &&
                    message.text.isNotEmpty &&
                    message.text != raw) {
                  update(
                    () => tell(
                      'Tin nhắn trên chưa được gửi. Bạn có thể sao chép và gửi lại sau.',
                    ),
                  );
                }
                ScaffoldMessenger.of(page)
                  ..hideCurrentSnackBar()
                  ..showSnackBar(
                    SnackBar(
                      content: Text(e.message),
                      duration: const Duration(seconds: 8),
                      action: SnackBarAction(
                        label: tr('Xem sổ', 'Finances', '查看账本', 'Финансы'),
                        onPressed: () {
                          if (mounted && active && epoch == aiEpoch) go(1);
                        },
                      ),
                    ),
                  );
                return;
              }
              final status = e is SessionApiError ? e.status : null;
              if (status == 428) _aiProvider = null;
              final uncertainReply = tr(
                'Chưa rõ Cú đã xử lý yêu cầu đến đâu. Hãy kiểm tra lịch sử trò chuyện và sổ trước khi gửi lại để tránh ghi trùng.',
                'It is unclear how far Cú processed your request. Check the conversation history and your records before sending again to avoid duplicates.',
                '无法确定 Cú 已处理到哪一步。重新发送前，请检查聊天记录和账本，避免重复记账。',
                'Неясно, насколько Cú обработал запрос. Проверьте историю чата и записи перед повторной отправкой, чтобы избежать дублирования.',
              );
              // Refused before it was stored, so keep the person's line as well.
              if (const {400, 409, 413, 422, 428}.contains(status) &&
                  (chat.lastOrNull?.startsWith('Bạn · ') ?? false))
                noteChat(chat.last);
              update(
                () => tell(switch (status) {
                  428 =>
                    'Dịch vụ AI đã thay đổi. Hãy gửi lại để xem quyền chia sẻ mới.',
                  413 =>
                    'Tệp quá lớn. Hãy gửi ít ảnh hơn hoặc chia nhỏ tài liệu.',
                  422
                      when e is SessionApiError &&
                          e.message == 'context_length_exceeded' =>
                    tr(
                      'Cuộc trò chuyện quá dài để Cú xử lý. Hãy bắt đầu cuộc trò chuyện mới và nêu lại thông tin cần thiết. Nếu vừa yêu cầu ghi sổ, hãy kiểm tra sổ trước khi thử lại.',
                      'This conversation is too long for Cú. Start a new chat and restate the necessary details. If you just requested a transaction, check your records before trying again.',
                      '对话太长，Cú 无法处理。请开始新对话并重新说明必要信息。如果刚要求记账，请先检查账本再重试。',
                      'Диалог слишком длинный для Cú. Начните новый и повторите необходимые сведения. Если вы только что просили записать операцию, проверьте записи перед повтором.',
                    ),
                  400 when file != null =>
                    'Không đọc được dữ liệu đính kèm. Hãy kiểm tra tệp hoặc gửi lại từng ảnh.',
                  409 =>
                    'Sổ có thể đã thay đổi. Hãy tải lại và kiểm tra trước khi gửi lại.',

                  503 => uncertainReply,
                  502 || 504 => uncertainReply,
                  _ when e is TimeoutException => uncertainReply,
                  _ when e is FormatException => uncertainReply,
                  _ => uncertainReply,
                }),
              );
            }
          }
        } finally {
          if (mounted && epoch == aiEpoch)
            update(() {
              interruptibleTurn = null;
              streaming = null;
              aiBusy = false;
            });
          flush?.cancel();
          partial.dispose();
          if (mounted && epoch == aiEpoch) {
            checkChatDay();
            if (!answered && queuedMessages.isNotEmpty) queuePaused = true;
            if (answered && !queuePaused) sendNextText();
            if (!aiBusy && scanAfterChat) unawaited(scanPhotos());
            unawaited(saveNotes());
            if (!aiBusy && _dueRevision != null && _dueRevision != b.revision) {
              _dueRevision = null;
              unawaited(offerCheckIn(at: _checkInClock, next: true));
            }
          }
        }
        return;
      }
      consume();
      update(
        () => tellAll([
          'Bạn · $input',
          'Chưa kết nối AI để tạo lời nhắc qua chat. Hãy đăng nhập, mở Nhắc hạn và chọn Lời nhắc cá nhân để tạo thủ công.',
        ]),
      );
      return;
    }
    final first = RegExp(
      r'^(\d+(?:[.,]\d+)?)\s*(k|tr|triệu|đ|₫)\s+([^?]+)$',
    ).firstMatch(s);
    final m = RegExp(
      r'^(.+?)\s+(\d+(?:[.,]\d+)?)\s*(k|tr|triệu|đ|₫)?$',
    ).firstMatch(first == null ? s : '${first[3]} ${first[1]}${first[2]}');
    consume();
    if (hasCents) {
      final named = centAmounts(s);
      if (named.length == 1 && named.single.value > 0) {
        final label = s
            .replaceRange(named.single.start, named.single.end, '')
            .trim()
            .replaceAll(RegExp(r'\s+'), ' ');
        if (label.isNotEmpty && !label.contains(RegExp('[?？]'))) {
          entry(
            name: label.replaceFirst(RegExp(r'^(thu|chi|tiền)\s+'), ''),
            value: named.single.value,
            income: label.startsWith('thu '),
            date: b.today,
          );
          return;
        }
      }
    } else if (m != null) {
      final amount =
          double.parse(m[2]!.replaceAll(',', '.')) *
          ({'k': 1000, 'tr': 1000000, 'triệu': 1000000}[m[3]] ?? 1);
      if (!amount.isFinite || amount < 1 || amount > 999999999999) {
        replyLocally('Bạn kiểm tra lại số tiền giúp mình nhé.');
        return;
      }
      final label = m[1]!;
      entry(
        name: label.replaceFirst(RegExp(r'^(thu|chi|tiền)\s+'), ''),
        value: amount.round(),
        income: label.startsWith('thu '),
        date: b.today,
      );
      return;
    }
    if (!s.contains('thẻ') &&
        !s.contains('thu') &&
        !s.contains('trả') &&
        !s.contains('nợ') &&
        !s.contains('cuối tháng') &&
        !s.contains('lịch')) {
      update(
        () => tellAll([
          'Bạn · $input',
          hasCents
              ? 'Chưa rõ yêu cầu. Để ghi chi, thử “Ăn trưa ${money(1250)}”.'
              : 'Chưa rõ yêu cầu. Để ghi chi, thử “40k tiền cacao” hoặc “Ăn trưa 85k”.',
        ]),
      );
      return;
    }
    final a = month.where(
      (x) =>
          !x.done &&
          (s.contains('thẻ')
              ? x.name.contains('thẻ')
              : s.contains('thu')
              ? x.value > 0
              : x.value < 0),
    );
    update(
      () => tellAll([
        'Bạn · $input',
        s.contains('cuối tháng')
            ? 'Dự kiến cuối tháng ${day.month} còn ${cash(b.cash(DateTime(day.year, day.month + 1, 0), events, forecast: true))}'
            : a.isEmpty
            ? 'Không có khoản phù hợp.'
            : a
                .map(
                  (x) =>
                      '${dm(DateTime.parse(x.day))}  ${x.name}  ${signed(x.value)}',
                )
                .join('\n'),
      ]),
    );
  }
}

class _MenuCurve extends CustomClipper<Path> {
  const _MenuCurve(this.x);
  final double x;
  @override
  Path getClip(Size size) {
    final bar =
        Path()..addRRect(
          RRect.fromRectAndRadius(
            Offset.zero & size,
            const Radius.circular(30),
          ),
        );
    final notch =
        Path()
          ..moveTo(x - 44, 0)
          ..cubicTo(x - 23, 0, x - 32, 35, x, 35)
          ..cubicTo(x + 32, 35, x + 23, 0, x + 44, 0)
          ..close();
    return Path.combine(PathOperation.difference, bar, notch);
  }

  @override
  bool shouldReclip(_MenuCurve old) => old.x != x;
}
