package cloud.financialsteward.app

import android.content.ClipboardManager
import android.content.Intent
import android.content.ContentUris
import android.net.Uri
import android.provider.MediaStore
import androidx.activity.result.IntentSenderRequest
import androidx.activity.result.contract.ActivityResultContracts
import android.graphics.pdf.PdfRenderer
import android.os.Build
import android.os.ParcelFileDescriptor
import io.flutter.embedding.android.FlutterFragmentActivity
import io.flutter.embedding.engine.FlutterEngine
import io.flutter.plugin.common.MethodChannel
import io.flutter.plugin.common.StandardMethodCodec
import java.io.File

class MainActivity : FlutterFragmentActivity() {
    private var permissionResult: ((Boolean) -> Unit)? = null
    private val requestNotifications = registerForActivityResult(
        androidx.activity.result.contract.ActivityResultContracts.RequestPermission()
    ) { granted ->
        val callback = permissionResult
        permissionResult = null
        callback?.invoke(granted)
    }

    private var photoResult: MethodChannel.Result? = null
    private val chooseFolder = registerForActivityResult(ActivityResultContracts.StartActivityForResult()) {
        val response = photoResult ?: return@registerForActivityResult
        photoResult = null
        response.success(if (it.resultCode == RESULT_OK) it.data?.data?.toString() else null)
    }
    private var trashing = emptyList<String>()
    private val trash = registerForActivityResult(ActivityResultContracts.StartIntentSenderForResult()) {
        val response = photoResult ?: return@registerForActivityResult
        photoResult = null
        response.success(if (it.resultCode == RESULT_OK) trashing else null)
    }

    private fun launchPhotos(result: MethodChannel.Result, launch: () -> Unit) = runOnUiThread {
        if (photoResult != null || isFinishing || isDestroyed) {
            result.error("busy", "Chưa mở được thư viện.", null)
            return@runOnUiThread
        }
        photoResult = result
        try { launch() } catch (_: Exception) {
            photoResult = null
            result.error("photos", "Không mở được thư viện.", null)
        }
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        setIntent(intent)
    }

    override fun configureFlutterEngine(flutterEngine: FlutterEngine) {
        super.configureFlutterEngine(flutterEngine)
        val messenger = flutterEngine.dartExecutor.binaryMessenger
        val chatPhotos = ChatPhotos(applicationContext)
        MethodChannel(messenger, "cloud.financialsteward.app/chat_photos", StandardMethodCodec.INSTANCE, messenger.makeBackgroundTaskQueue())
            .setMethodCallHandler { call, result ->
                try { result.success(chatPhotos.handle(call)) }
                catch (_: Exception) { result.error("chat_photos", "Không thể truy cập ảnh lưu trên máy.", null) }
            }
        val reminders = LocalReminders(applicationContext)
        MethodChannel(messenger, "cloud.financialsteward.app/notifications")
            .setMethodCallHandler { call, result ->
                if (call.method == "opened") {
                    result.success(intent?.getBooleanExtra("cu.opened", false) == true)
                    intent?.removeExtra("cu.opened")
                    return@setMethodCallHandler
                }
                fun handle(granted: Boolean? = null) {
                    try {
                        if (call.method == "enable" && granted == null &&
                            Build.VERSION.SDK_INT >= 33 && reminders.canRequest(call)) {
                            check(permissionResult == null)
                            permissionResult = { handle(it) }
                            requestNotifications.launch(android.Manifest.permission.POST_NOTIFICATIONS)
                            return
                        }
                        result.success(reminders.handle(call, granted))
                    } catch (_: Exception) {
                        result.error("notifications", "Không thể cập nhật thông báo.", null)
                    }
                }
                handle()
            }
        MethodChannel(
            messenger, "cloud.financialsteward.app/receipts",
            StandardMethodCodec.INSTANCE, messenger.makeBackgroundTaskQueue()
        )
            .setMethodCallHandler { call, result ->
                try {
                    when (call.method) {
                        "supported" -> result.success(Build.VERSION.SDK_INT >= 30)
                        "enable" -> launchPhotos(result) {
                            chooseFolder.launch(Intent(Intent.ACTION_OPEN_DOCUMENT_TREE).apply {
                                putExtra(Intent.EXTRA_LOCAL_ONLY, true)
                                addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION or Intent.FLAG_GRANT_PERSISTABLE_URI_PERMISSION)
                            })
                        }
                        "grant", "disable", "scan", "retryScan", "thumbnail", "receiptImage", "cleanup", "delete" -> {
                            val tree = Uri.parse(requireNotNull(call.argument<String>("tree")))
                            val folder = ScreenshotFolder(contentResolver, tree)
                            val value = call.argument<Any>("value")
                            when {
                                call.method == "grant" -> { folder.grant(); result.success(true) }
                                call.method == "disable" -> { folder.revoke(); result.success(null) }
                                !folder.granted() -> result.success(null)
                                call.method == "scan" -> result.success(folder.scan((value as Number).toDouble(), null))
                                call.method == "retryScan" -> result.success(folder.scan(0.0, (value as List<*>).filterIsInstance<String>().toSet()))
                                call.method == "thumbnail" -> result.success(folder.thumbnail(value as String))
                                call.method == "receiptImage" -> result.success(folder.receiptImage(value as String))
                                call.method == "cleanup" -> result.success(folder.cleanup())
                                call.method == "delete" && Build.VERSION.SDK_INT >= 30 -> {
                                    val ids = (value as List<*>).map { it as String }.toSet()
                                    val found = folder.selected(ids)
                                    if (found.isEmpty()) {
                                        result.success(emptyList<String>())
                                        return@setMethodCallHandler
                                    }
                                    val media = found.values.map {
                                        // SAF returns a Files URI; trash requests require the typed collection.
                                        val file = requireNotNull(MediaStore.getMediaUri(this, it))
                                        val images = MediaStore.Images.Media.getContentUri(MediaStore.getVolumeName(file))
                                        ContentUris.withAppendedId(images, ContentUris.parseId(file))
                                    }
                                    val request = MediaStore.createTrashRequest(contentResolver, media, true)
                                    launchPhotos(result) {
                                        trashing = found.keys.toList()
                                        trash.launch(IntentSenderRequest.Builder(request).build())
                                    }
                                }
                                else -> result.notImplemented()
                            }
                        }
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
