package cloud.financialsteward.app

import android.content.ClipboardManager
import android.graphics.pdf.PdfRenderer
import android.os.Build
import android.os.ParcelFileDescriptor
import io.flutter.embedding.android.FlutterFragmentActivity
import io.flutter.embedding.engine.FlutterEngine
import io.flutter.plugin.common.MethodChannel
import io.flutter.plugin.common.StandardMethodCodec
import java.io.File

class MainActivity : FlutterFragmentActivity() {
    override fun configureFlutterEngine(flutterEngine: FlutterEngine) {
        super.configureFlutterEngine(flutterEngine)
        val messenger = flutterEngine.dartExecutor.binaryMessenger
        MethodChannel(
            messenger, "cloud.financialsteward.app/receipts",
            StandardMethodCodec.INSTANCE, messenger.makeBackgroundTaskQueue()
        )
            .setMethodCallHandler { call, result ->
                try {
                    when (call.method) {
                        "pasteImage" -> result.success(pasteImage())
                        "pdf" -> result.success(pdfText(call.arguments as ByteArray))
                        else -> result.notImplemented()
                    }
                } catch (_: Exception) {
                    result.error("document", "Không đọc được tệp.", null)
                }
            }
    }

    private fun pasteImage(): ByteArray? {
        val clip = getSystemService(ClipboardManager::class.java).primaryClip ?: return null
        if (clip.itemCount == 0 || !clip.description.hasMimeType("image/*")) return null
        val uri = clip.getItemAt(0).uri ?: return null
        if (uri.scheme != "content" || contentResolver.getType(uri)?.startsWith("image/") != true) return null
        return contentResolver.openInputStream(uri)?.use { input ->
            val out = java.io.ByteArrayOutputStream()
            val buffer = ByteArray(8192)
            while (true) {
                val n = input.read(buffer)
                if (n < 0) break
                require(out.size() + n <= 10 * 1024 * 1024)
                out.write(buffer, 0, n)
            }
            out.toByteArray()
        }
    }

    private fun pdfText(bytes: ByteArray): String {
        if (Build.VERSION.SDK_INT < 35) return ""
        require(bytes.size in 1..(10 * 1024 * 1024))
        val file = File.createTempFile("chat-", ".pdf", cacheDir)
        try {
            file.writeBytes(bytes)
            ParcelFileDescriptor.open(file, ParcelFileDescriptor.MODE_READ_ONLY).use { fd ->
                file.delete()
                PdfRenderer(fd).use { pdf ->
                    require(pdf.pageCount <= 100)
                    return buildString {
                        for (index in 0 until pdf.pageCount) {
                            pdf.openPage(index).use { page ->
                                for (part in page.textContents) {
                                    appendLine(part.text.take(50000))
                                    if (length > 50000) return@buildString
                                }
                            }
                        }
                    }
                }
            }
        } finally {
            file.delete()
        }
    }
}
