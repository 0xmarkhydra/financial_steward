part of 'main.dart';

extension OwlEffects on Home {
  Widget owlPulse(bool working) {
    final still = MediaQuery.disableAnimationsOf(page);
    const shades = [
      Color(0xff8254ff),
      Color(0xff19c5dd),
      Color(0xffffb632),
      Color(0xffff72ab),
      Color(0xff8254ff),
    ];
    return ExcludeSemantics(
      child: RepaintBoundary(
        child: TweenAnimationBuilder<double>(
          // The streaming request times out at 48 seconds.
          duration: still ? Duration.zero : const Duration(seconds: 48),
          tween: Tween(begin: 0, end: still ? 0 : math.pi * 32),
          child: Image.asset('assets/cu-fly.png', width: 36, height: 36),
          builder: (_, phase, owl) {
            final wave = math.sin(phase);
            return SizedBox.square(
              dimension: 54,
              child: Stack(
                alignment: Alignment.center,
                children: [
                  Transform.rotate(
                    angle: phase * (working ? 1.5 : 1),
                    child: Container(
                      width: 46,
                      height: 46,
                      decoration: BoxDecoration(
                        shape: BoxShape.circle,
                        gradient: const SweepGradient(colors: shades),
                        boxShadow: [
                          BoxShadow(
                            color: shades[working ? 1 : 0].withAlpha(64),
                            blurRadius: 8 + 3 * wave,
                          ),
                        ],
                      ),
                      child: Center(
                        child: Container(
                          width: 41,
                          height: 41,
                          decoration: BoxDecoration(
                            shape: BoxShape.circle,
                            color: chatPaper,
                          ),
                        ),
                      ),
                    ),
                  ),
                  Transform.translate(offset: Offset(0, 2 * wave), child: owl),
                  Positioned(
                    top: 0,
                    right: 0,
                    child: Transform.scale(
                      scale: 1 + .2 * wave,
                      child: const Icon(
                        Icons.auto_awesome_rounded,
                        size: 15,
                        color: Color(0xffffa627),
                      ),
                    ),
                  ),
                ],
              ),
            );
          },
        ),
      ),
    );
  }

  Future<void> loadSounds() async {
    try {
      final prefs = await SharedPreferences.getInstance();
      if (mounted && !soundChanged) {
        update(() => soundOn = prefs.getBool('owlSounds') ?? true);
      }
    } catch (_) {
      // Storage may be disabled in private browsing.
    }
  }

  Future<void> toggleSounds(bool value) async {
    soundChanged = true;
    soundOn = value;
    if (value) {
      chime('hello');
    } else {
      await hush();
    }
    try {
      final prefs = await SharedPreferences.getInstance();
      if (!await prefs.setBool('owlSounds', soundOn)) {
        throw StateError('storage');
      }
    } catch (_) {
      if (mounted) {
        update(() => error = 'Tùy chọn âm thanh chỉ áp dụng trong phiên này.');
      }
    }
  }

  Future<void> hush() async {
    soundEpoch++;
    try {
      if (player != null) {
        await player!.stop().timeout(const Duration(milliseconds: 250));
      }
    } catch (_) {}
  }

  Future<void> chime(String cue) async {
    if (!mounted ||
        !soundOn ||
        dictating ||
        reading != null ||
        obscured ||
        deviceLocked ||
        lifecycle != AppLifecycleState.resumed) {
      return;
    }
    final epoch = ++soundEpoch;
    try {
      final audio = player ??= AudioPlayer();
      if (!kIsWeb) {
        await audio.setAudioContext(
          AudioContext(
            iOS: AudioContextIOS(category: AVAudioSessionCategory.ambient),
            android: const AudioContextAndroid(
              audioFocus: AndroidAudioFocus.none,
              contentType: AndroidContentType.sonification,
              usageType: AndroidUsageType.assistanceSonification,
            ),
          ),
        );
      }
      if (!mounted || epoch != soundEpoch) return;
      await audio.setSource(AssetSource('$cue.wav'));
      if (mounted && epoch == soundEpoch) await audio.resume();
    } catch (_) {
      // Browsers may block playback until the next user gesture.
    }
  }

  void celebrate() {
    if (!mounted ||
        !active ||
        deviceLocked ||
        obscured ||
        lifecycle != AppLifecycleState.resumed) {
      return;
    }
    chime('saved');
    HapticFeedback.lightImpact();
    if (!MediaQuery.disableAnimationsOf(page)) update(() => spark++);
  }

  Widget sparkle() => Positioned.fill(
    child: IgnorePointer(
      child: ExcludeSemantics(
        child: SafeArea(
          child: Align(
            alignment: const Alignment(0, -.67),
            child: TweenAnimationBuilder<double>(
              key: ValueKey(spark),
              tween: Tween(begin: 0, end: 1),
              duration: const Duration(milliseconds: 980),
              child: Image.asset('assets/dong.png', width: 52),
              builder: (_, v, coin) {
                if (v >= 1) return const SizedBox.shrink();
                final progress = Curves.easeOutCubic.transform(v);
                return Opacity(
                  opacity: math.min(1, (1 - v) * 4),
                  child: Transform.translate(
                    offset: Offset(0, 32 - 58 * progress),
                    child: Stack(
                      alignment: Alignment.center,
                      children: [
                        for (var i = 0; i < 8; i++)
                          Transform.translate(
                            offset: Offset.fromDirection(
                              i * math.pi / 4,
                              64 * progress,
                            ),
                            child: Transform.scale(
                              scale: math.sin(v * math.pi),
                              child: Icon(
                                Icons.auto_awesome_rounded,
                                size: i.isEven ? 19 : 12,
                                color:
                                    i.isEven
                                        ? const Color(0xffffba24)
                                        : const Color(0xff7975ff),
                              ),
                            ),
                          ),
                        Transform(
                          alignment: Alignment.center,
                          transform:
                              Matrix4.identity()
                                ..rotateY(2 * math.pi * progress),
                          child: Transform.scale(
                            scale: Curves.easeOutBack.transform(
                              math.min(1, v * 3),
                            ),
                            child: coin,
                          ),
                        ),
                      ],
                    ),
                  ),
                );
              },
            ),
          ),
        ),
      ),
    ),
  );
}
