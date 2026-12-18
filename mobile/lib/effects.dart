part of 'main.dart';

extension OwlEffects on Home {
  Widget owlPulse(bool working, Widget status, {bool writing = false}) {
    final still = MediaQuery.disableAnimationsOf(page);
    return RepaintBoundary(
      child: TweenAnimationBuilder<double>(
        duration: still ? Duration.zero : const Duration(seconds: 96),
        tween: Tween(begin: 0, end: still ? 0 : math.pi * 80),
        child: status,
        builder: (_, phase, label) {
          final wave = math.sin(phase);
          return DecoratedBox(
            decoration: BoxDecoration(
              borderRadius: BorderRadius.circular(24),
              boxShadow: [
                BoxShadow(
                  color:
                      Color.lerp(
                        const Color(0x426f39fe),
                        const Color(0x422cbbff),
                        .5 + .5 * wave,
                      )!,
                  blurRadius: writing ? 8 : 16,
                  offset: const Offset(0, 5),
                ),
              ],
            ),
            child: ClipRRect(
              borderRadius: BorderRadius.circular(24),
              child: CustomPaint(
                painter: _OwlSky(phase, working),
                child: Padding(
                  padding:
                      writing
                          ? const EdgeInsets.fromLTRB(6, 3, 8, 9)
                          : const EdgeInsets.fromLTRB(10, 10, 14, 18),
                  child: Row(
                    children: [
                      ExcludeSemantics(
                        child: SizedBox.square(
                          dimension: writing ? 36 : 62,
                          child: FittedBox(
                            child: SizedBox.square(
                              dimension: 62,
                              child: Stack(
                                alignment: Alignment.center,
                                children: [
                                  Container(
                                    width: 52,
                                    height: 52,
                                    decoration: BoxDecoration(
                                      shape: BoxShape.circle,
                                      gradient: SweepGradient(
                                        colors: _OwlSky.colors,
                                        transform: GradientRotation(phase),
                                      ),
                                      boxShadow: [
                                        BoxShadow(
                                          color: const Color(0xff9f76ff),
                                          blurRadius: 10 + 3 * wave,
                                        ),
                                      ],
                                    ),
                                  ),
                                  const CircleAvatar(
                                    radius: 24,
                                    backgroundColor: Color(0xfff1f5ff),
                                  ),
                                  Transform.translate(
                                    offset: Offset(0, 2.5 * wave),
                                    child: Transform.rotate(
                                      angle: .08 * wave,
                                      child: Image.asset(
                                        'assets/cu-fly.png',
                                        width: 46,
                                      ),
                                    ),
                                  ),
                                ],
                              ),
                            ),
                          ),
                        ),
                      ),
                      const SizedBox(width: 8),
                      Expanded(child: label!),
                    ],
                  ),
                ),
              ),
            ),
          );
        },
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

class _OwlSky extends CustomPainter {
  final double phase;
  final bool working;
  const _OwlSky(this.phase, this.working);
  static const colors = [
    Color(0xff57faff),
    Color(0xffae85ff),
    Color(0xffff77c9),
    Color(0xffffcf59),
    Color(0xff57faff),
  ];

  @override
  void paint(Canvas canvas, Size size) {
    final bounds = Offset.zero & size;
    final paint =
        Paint()
          ..shader = LinearGradient(
            begin: Alignment.topLeft,
            end: Alignment.bottomRight,
            colors:
                working
                    ? const [
                      Color(0xff312187),
                      Color(0xff183d80),
                      Color(0xff006376),
                    ]
                    : const [
                      Color(0xff252067),
                      Color(0xff5527a8),
                      Color(0xff942664),
                    ],
            stops: [0, .52 + .13 * math.sin(phase), 1],
          ).createShader(bounds);
    canvas.drawRect(bounds, paint);
    paint.shader = null;
    final small = size.height < 65;
    // Keep the aurora behind the text; the brighter pulse travels along the waves.
    for (var i = 0; i < 3; i++) {
      final t = phase + i * 2.1;
      final center = Offset(
        size.width * (.5 + .45 * math.cos(t)),
        size.height * (.5 + .46 * math.sin(t)),
      );
      final radius = size.height * 1.35;
      final color = colors[(i + (working ? 3 : 0)) % 4];
      paint.shader = RadialGradient(
        colors: [color.withAlpha(75), color.withAlpha(0)],
      ).createShader(Rect.fromCircle(center: center, radius: radius));
      canvas.drawCircle(center, radius, paint);
    }
    paint.shader = null;
    for (var i = 0; i < (small ? 4 : 10); i++) {
      final t = phase + i * 2.4;
      final x =
          small
              ? (i < 2 ? 7.0 : size.width - 10 - i * 4)
              : i < 2
              ? 13.0 + i * 55
              : size.width * (i - 1) / 9;
      final y = (i.isEven ? 8.0 : size.height - 15) + math.sin(t) * 2;
      final r = (i % 3 == 0 ? 3.5 : 1.6) + math.cos(t);
      paint.color = colors[i % 4];
      canvas.drawPath(
        Path()
          ..moveTo(x, y - r * 1.5)
          ..lineTo(x + r * .28, y - r * .25)
          ..lineTo(x + r, y)
          ..lineTo(x + r * .28, y + r * .25)
          ..lineTo(x, y + r * 1.5)
          ..lineTo(x - r * .28, y + r * .25)
          ..lineTo(x - r, y)
          ..lineTo(x - r * .28, y - r * .25)
          ..close(),
        paint,
      );
    }
    paint.shader = const LinearGradient(colors: colors).createShader(bounds);
    for (var i = 0; i < 3; i++) {
      final path = Path();
      for (double x = 0; x <= size.width + 4; x += 4) {
        final y =
            size.height -
            (small ? 4 : 6) +
            (small ? 3 : 6) *
                math.sin(
                  x * (small ? .06 : .032) +
                      phase * (working ? 2 : 1) +
                      i * 1.3,
                );
        if (x == 0) {
          path.moveTo(x, y);
        } else {
          path.lineTo(x, y);
        }
      }
      paint
        ..style = PaintingStyle.stroke
        ..strokeWidth = i == 0 ? 2 : 1
        ..color = Colors.white.withAlpha(235 - i * 65);
      canvas.drawPath(path, paint);
      if (i == 0) {
        final metric = path.computeMetrics().first;
        final distance = metric.length * ((phase / (2 * math.pi)) % 1);
        final point = metric.getTangentForOffset(distance)?.position;
        if (point != null) {
          canvas.drawCircle(point, 6, Paint()..color = const Color(0x66ffffff));
          canvas.drawCircle(point, 2.5, Paint()..color = Colors.white);
        }
      }
    }
  }

  @override
  bool shouldRepaint(_OwlSky old) =>
      phase != old.phase || working != old.working;
}
