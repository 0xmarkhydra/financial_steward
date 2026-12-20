part of 'main.dart';

String spokenReply(String text) =>
    text
        .replaceAllMapped(RegExp(r'\[([^\]]+)\]\([^)]+\)'), (m) => m[1]!)
        .replaceAll(RegExp(r'[*#_`|~]'), '')
        .replaceAllMapped(RegExp(r'(\d)\.(?=\d{3}(?:\D|$))'), (m) => m[1]!)
        .replaceAll('₫', ' đồng')
        .trim();

class _VoiceHighlight extends StatefulWidget {
  const _VoiceHighlight({required this.child, this.enabled = true});

  final Widget child;
  final bool enabled;

  @override
  State<_VoiceHighlight> createState() => _VoiceHighlightState();
}

class _VoiceHighlightState extends State<_VoiceHighlight> {
  int? pointer;

  void release(PointerEvent event) {
    if (pointer == event.pointer) setState(() => pointer = null);
  }

  @override
  Widget build(BuildContext context) {
    final pressed = widget.enabled && pointer != null;
    return Listener(
      behavior: HitTestBehavior.opaque,
      onPointerDown: (event) {
        if (widget.enabled && pointer == null) {
          setState(() => pointer = event.pointer);
        }
      },
      onPointerUp: release,
      onPointerCancel: release,
      child: AnimatedContainer(
        duration: pressed || MediaQuery.disableAnimationsOf(context)
            ? Duration.zero
            : const Duration(milliseconds: 150),
        curve: Curves.easeOut,
        foregroundDecoration: BoxDecoration(
          shape: BoxShape.circle,
          color: pressed ? const Color(0x304eaaff) : Colors.transparent,
          border: Border.all(
            width: 2,
            color: pressed ? const Color(0xff73e5ff) : Colors.transparent,
          ),
          boxShadow: [
            BoxShadow(
              blurStyle: BlurStyle.outer,
              blurRadius: 12,
              spreadRadius: 2,
              color: pressed ? const Color(0x996c63ff) : Colors.transparent,
            ),
          ],
        ),
        child: widget.child,
      ),
    );
  }
}

extension ChatVoice on Home {
  Widget voiceButton() {
    final recording = dictating && micReady;
    final label = dictating ? tr('Dừng nghe', 'Stop listening', '停止收听', 'Остановить запись') : tr('Cú lắng nghe', 'Talk to Cú', '和 Cú 说话', 'Говорить с Cú');
    return holdOwl(
      Tooltip(
        triggerMode: TooltipTriggerMode.manual,
        message: label,
        child: Semantics(
          hint: dictating ? 'Dừng để xem lại' : 'Chạm để đọc chính tả. Giữ để nói, thả để gửi.',
          child: AnimatedContainer(
            duration: MediaQuery.disableAnimationsOf(page)
                ? Duration.zero
                : const Duration(milliseconds: 160),
            decoration: BoxDecoration(
              shape: BoxShape.circle,
              gradient: LinearGradient(
                begin: Alignment.topLeft,
                end: Alignment.bottomRight,
                colors: recording
                    ? const [Color(0xffff6681), Color(0xffc82255)]
                    : const [Color(0xff45dafa), Color(0xff6451ed), Color(0xffab49ed)],
              ),
              boxShadow: [
                BoxShadow(
                  color: (recording ? red : const Color(0xff6540ea)).withAlpha(65),
                  blurRadius: 12,
                  offset: const Offset(0, 3),
                ),
              ],
            ),
            child: IconButton(
              onPressed: dictate,
              padding: EdgeInsets.zero,
              constraints: const BoxConstraints.tightFor(width: 52, height: 52),
              color: Colors.white,
              icon: dictating
                  ? const Icon(Icons.stop_rounded, size: 32)
                  : Stack(
                      alignment: Alignment.center,
                      children: [
                        const CircleAvatar(radius: 23, backgroundColor: Color(0xfff6f3ff)),
                        Image.asset('assets/cu-listen.png', width: 43, height: 43, excludeFromSemantics: true),
                        const Positioned(
                          bottom: 0, right: 0,
                          child: CircleAvatar(
                            radius: 10, backgroundColor: Color(0xff4e30c9),
                            child: Icon(Icons.mic_rounded, size: 15, color: Colors.white),
                          ),
                        ),
                      ],
                    ),
            ),
          ),
        ),
      ),
      dictate,
    );
  }

  Widget holdOwl(Widget child, VoidCallback tap) => Listener(
    onPointerCancel: (e) {
      if (holdResult != null) update(stopVoice);
    },
    child: GestureDetector(
      behavior: HitTestBehavior.opaque,
      onTap: tap,
      onLongPressStart: (_) {
        if (dictating || aiBusy || busy) return;
        if (tab != 2) go(2);
        dictate(hold: true);
      },
      onLongPressMoveUpdate: (d) {
        final cancel = d.offsetFromOrigin.dy < -64;
        if (holdResult != null && cancel != cancelHold) {
          update(() => cancelHold = cancel);
          HapticFeedback.selectionClick();
        }
      },
      onLongPressEnd: (_) => releaseOwl(),
      child: ValueListenableBuilder<double>(
        valueListenable: voiceLevel,
        child: _VoiceHighlight(enabled: !aiBusy && !busy && !cancelHold, child: child),
        builder:
            (_, level, owl) => AnimatedScale(
              duration:
                  MediaQuery.disableAnimationsOf(page)
                      ? Duration.zero
                      : const Duration(milliseconds: 110),
              scale:
                  dictating && !cancelHold && !released ? 1 + level * .07 : 1,
              child: owl,
            ),
      ),
    ),
  );

  Future<void> releaseOwl() async {
    final pending = holdResult;
    if (pending == null || released) return;
    if (cancelHold || !micReady) {
      final tooSoon = !cancelHold;
      if (tooSoon) {
        voiceError('Mic chưa sẵn sàng. Giữ Cú đến khi nút chuyển đỏ rồi nói.');
      } else {
        update(stopVoice);
      }
      return;
    }
    update(() => released = true);
    try {
      if (!pending.isCompleted || speech.isListening) {
        await speech.stop().timeout(const Duration(seconds: 2));
      }
      final words = await pending.future.timeout(const Duration(seconds: 2));
      if (!mounted || holdResult != pending) return;
      update(() {
        holdResult = null;
        dictating = false;
        voiceEpoch++;
      });
      if (words.isEmpty) {
        voiceError('Chưa nghe rõ. Giữ Cú để nói lại.');
        return;
      }
      HapticFeedback.lightImpact();
      ask(words, voice: true);
    } catch (_) {
      if (mounted && holdResult == pending) {
        voiceError('Chưa nhận được lời nói. Giữ Cú để thử lại.');
      }
    }
  }

  Widget voiceStrip(BuildContext context) {
    final still = MediaQuery.disableAnimationsOf(context);
    final label =
        cancelHold
            ? 'Thả để hủy'
            : released
            ? 'Đang nhận lời nói…'
            : !micReady
            ? 'Đang mở mic…'
            : holdResult == null
            ? 'Cú đang nghe · Dừng để xem lại'
            : 'Thả để gửi · Vuốt lên để hủy';
    return Semantics(
      liveRegion: true,
      child: AnimatedContainer(
        duration: still ? Duration.zero : const Duration(milliseconds: 160),
        margin: const EdgeInsets.symmetric(horizontal: 16, vertical: 4),
        padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 9),
        decoration: BoxDecoration(
          gradient:
              cancelHold
                  ? const LinearGradient(
                    colors: [Color(0xffb22245), Color(0xffae3321)],
                  )
                  : const LinearGradient(colors: [Color(0xff4823b1), Color(0xff6636d5), Color(0xff12648b)]),
          borderRadius: BorderRadius.circular(24),
        ),
        child: Row(
          children: [
            Icon(
              cancelHold ? Icons.delete_outline : Icons.mic_rounded,
              size: 18,
              color: Colors.white,
            ),
            const SizedBox(width: 7),
            Expanded(child: txt(label, 13, Colors.white)),
            ValueListenableBuilder<double>(
              valueListenable: voiceLevel,
              builder:
                  (_, level, child) => SizedBox(
                    height: 24,
                    child: Row(
                      children: [
                        for (int i = 0; i < 11; i++)
                          AnimatedContainer(
                            duration:
                                still
                                    ? Duration.zero
                                    : const Duration(milliseconds: 100),
                            curve: Curves.easeOut,
                            width: 3,
                            margin: const EdgeInsets.symmetric(horizontal: 1),
                            height:
                                still
                                    ? 9
                                    : 4 +
                                        (1 - (i - 5).abs() / 7) *
                                            (5 + 15 * level) *
                                            (.65 +
                                                .35 *
                                                    math.cos(
                                                      i * 2 + level * 5,
                                                    )),
                            decoration: BoxDecoration(
                              color: Colors.white,
                              borderRadius: BorderRadius.circular(3),
                            ),
                          ),
                      ],
                    ),
                  ),
            ),
          ],
        ),
      ),
    );
  }

  void stopVoice() {
    if (holdResult != null) {
      if (!holdResult!.isCompleted) holdResult!.complete('');
      holdResult = null;
      message.clear();
    }
    voiceEpoch++;
    if (dictating) {
      dictating = false;
      unawaited(speech.cancel());
    }
    if (reading != null) {
      reading = null;
      unawaited(reader.stop());
    }
  }

  void voiceError(String reason) {
    if (!mounted) return;
    update(stopVoice);
    final messenger = ScaffoldMessenger.of(page);
    messenger.hideCurrentSnackBar();
    messenger.showSnackBar(
      SnackBar(
        behavior: SnackBarBehavior.floating,
        margin: const EdgeInsets.fromLTRB(14, 0, 14, 88),
        content: Text(reason),
      ),
    );
  }

  Future<void> dictate({bool hold = false}) async {
    if (holdResult != null) return;
    if (dictating) {
      final epoch = voiceEpoch;
      try {
        await speech.stop();
        await Future<void>.delayed(const Duration(seconds: 2));
        if (mounted && dictating && epoch == voiceEpoch) update(stopVoice);
      } catch (_) {
        if (mounted && dictating && epoch == voiceEpoch) update(stopVoice);
      }
      return;
    }
    if (aiBusy || busy || loadingFile) return;
    composerFocus.unfocus();
    update(() {
      stopVoice();
      message.clear();
      dictatedText = null;
      if (hold) holdResult = Completer<String>();
      cancelHold = released = micReady = false;
      voiceLevel.value = 0;
      dictating = true;
    });
    final epoch = voiceEpoch;
    bool current() => mounted && epoch == voiceEpoch && dictating;
    try {
      await hush();
      if (!current()) return;
      final available = await speech.initialize(
        finalTimeout: const Duration(milliseconds: 900),
        onError: (e) {
          if (!mounted || !dictating) return;
          voiceError(switch (e.errorMsg) {
            'not-allowed' || 'error_permission' || 'service-not-allowed' =>
              'Hãy cho phép dùng mic trong cài đặt rồi thử lại.',
            'no-speech' ||
            'error_no_match' ||
            'error_speech_timeout' => 'Chưa nghe rõ. Chạm mic để nói lại.',
            'network' || 'error_network' =>
              'Không thể nhận giọng nói. Kiểm tra mạng hoặc nhập bằng bàn phím.',
            _ =>
              'Mic chưa sẵn sàng. Bạn có thể dùng tính năng đọc chính tả trên bàn phím.',
          });
        },
        onStatus: (status) {
          if (mounted &&
              dictating &&
              (status == SpeechToText.doneStatus ||
                  (kIsWeb && status == SpeechToText.notListeningStatus))) {
            if (holdResult != null) {
              if (status == SpeechToText.doneStatus &&
                  !holdResult!.isCompleted) {
                holdResult!.complete(message.text.trim());
              }
              return;
            }
            if (message.text.trim().isEmpty) {
              voiceError('Chưa nghe rõ. Chạm mic để nói lại.');
            } else {
              update(() => dictating = false);
            }
          }
        },
      );
      if (!current()) return;
      if (!available) {
        voiceError(
          'Hãy bật quyền mic và nhận dạng giọng nói hoặc dùng bàn phím.',
        );
        return;
      }
      await speech.listen(
        listenOptions: SpeechListenOptions(
          localeId: voiceLanguage,
          listenMode: ListenMode.dictation,
          listenFor: const Duration(seconds: 45),
          pauseFor: Duration(seconds: kIsWeb ? 9 : 4),
        ),
        onSoundLevelChange: (level) {
          if (current() && level.isFinite) {
            voiceLevel.value = (level < 0 ? (level + 55) / 50 : level / 10)
                .clamp(0.0, 1.0);
          }
        },
        onResult: (result) {
          if (!current()) return;
          final words = result.recognizedWords.trim();
          if (words.isNotEmpty) {
            dictatedText = words;
            message.value = TextEditingValue(
              text: words,
              selection: TextSelection.collapsed(offset: words.length),
            );
          }
          if (result.finalResult) {
            if (hold) {
              if (!holdResult!.isCompleted) {
                holdResult!.complete(message.text.trim());
              }
            } else {
              update(() => dictating = false);
            }
          }
        },
      );
      if (current()) {
        update(() => micReady = true);
        HapticFeedback.lightImpact();
      }
    } catch (_) {
      if (current()) {
        voiceError('Không mở được mic. Hãy kiểm tra quyền truy cập.');
      }
    }
  }

  Future<void> readReply(int index) async {
    final same = reading == index;
    update(stopVoice);
    if (same) return;
    final epoch = voiceEpoch;
    final words = spokenReply(chat[index]);
    if (words.isEmpty) return;
    update(() => reading = index);
    bool current() => mounted && epoch == voiceEpoch && reading == index;
    void failed() {
      if (current()) {
        voiceError(
          'Không đọc được tin nhắn. Kiểm tra giọng đọc tiếng Việt trên thiết bị.',
        );
      }
    }

    try {
      await hush();
      if (!current()) return;
      reader.setCompletionHandler(() {
        if (current()) update(() => reading = null);
      });
      reader.setErrorHandler((_) => failed());
      if ((kIsWeb && await reader.isLanguageAvailable(voiceLanguage) != true) ||
          await reader.setLanguage(voiceLanguage) == 0) {
        failed();
        return;
      }
      if (current() && await reader.speak(words) == 0) failed();
    } catch (_) {
      failed();
    }
  }
}
