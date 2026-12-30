package cloud.financialsteward.app

import android.content.ContentResolver
import android.content.Intent
import android.graphics.Bitmap
import android.graphics.BitmapFactory
import android.graphics.ImageDecoder
import android.net.Uri
import android.os.Build
import android.provider.DocumentsContract as Docs
import android.provider.DocumentsContract.Document as Doc
import com.google.android.gms.tasks.Tasks
import com.google.mlkit.vision.common.InputImage
import com.google.mlkit.vision.text.TextRecognition
import com.google.mlkit.vision.text.latin.TextRecognizerOptions
import java.io.ByteArrayOutputStream
import java.io.DataInputStream
import java.io.IOException
import java.nio.ByteBuffer
import java.text.Normalizer

// Only direct children of a local Screenshots folder. Never accept a cloud provider.
internal class ScreenshotFolder(private val resolver: ContentResolver, private val tree: Uri) {
    private val root = Docs.getTreeDocumentId(tree)
    init {
        require(tree.scheme == "content" && tree.authority == "com.android.externalstorage.documents")
        require(root.startsWith("primary:") && root.substringAfter(':').split('/').none { it in listOf("", ".", "..") })
        require(normalized(root.substringAfterLast('/').substringAfter(':')) in
            setOf("screenshots", "screenshot", "anhchupmanhinh", "chupmanhinh"))
    }

    private fun normalized(name: String) = Normalizer.normalize(name.lowercase(), Normalizer.Form.NFD)
        .replace(Regex("[^a-z0-9]"), "")

    fun grant() = resolver.takePersistableUriPermission(tree, Intent.FLAG_GRANT_READ_URI_PERMISSION)
    fun revoke() {
        if (granted()) resolver.releasePersistableUriPermission(tree, Intent.FLAG_GRANT_READ_URI_PERMISSION)
    }
    fun granted() = resolver.persistedUriPermissions.any { it.uri == tree && it.isReadPermission }

    private data class Photo(val id: String, val name: String, val time: Long, val size: Long) {
        val key get() = "$time:$size:$id"
        val seconds get() = time / 1000.0
    }

    private fun photos(uri: Uri = Docs.buildChildDocumentsUriUsingTree(tree, root)): List<Photo> {
        val columns = arrayOf(Doc.COLUMN_DOCUMENT_ID, Doc.COLUMN_DISPLAY_NAME, Doc.COLUMN_LAST_MODIFIED,
            Doc.COLUMN_SIZE, Doc.COLUMN_MIME_TYPE)
        val rows = mutableListOf<Photo>()
        requireNotNull(resolver.query(uri, columns, null, null, null)).use { cursor ->
            while (cursor.moveToNext()) {
                val id = cursor.getString(0) ?: continue
                val name = cursor.getString(1) ?: continue
                val time = cursor.getLong(2)
                if (time <= 0 || id != "$root/$name" || '/' in name ||
                    cursor.getString(4)?.startsWith("image/") != true) continue
                val key = normalized(name)
                if (!key.startsWith("screen") && !key.startsWith("chupmanhinh") &&
                    !key.startsWith("anhchupmanhinh")) continue
                rows.add(Photo(id, name, time, cursor.getLong(3)))
            }
        }
        return rows
    }

    private fun document(photo: Photo) = Docs.buildDocumentUriUsingTree(tree, photo.id)

    fun cleanup() = photos().sortedByDescending { it.time }.map {
        mapOf("id" to it.key, "name" to it.name, "date" to it.seconds)
    }

    // Photos already removed elsewhere are left out instead of blocking the rest.
    fun selected(keys: Set<String>): Map<String, Uri> {
        require(keys.isNotEmpty() && keys.size <= 2000)
        return photos().filter { it.key in keys }.associate { it.key to document(it) }
    }

    private fun bitmap(photo: Photo, limit: Int): Bitmap {
        require(photo.size in 1L..(24L * 1024 * 1024))
        val uri = document(photo)
        val options = BitmapFactory.Options().apply { inJustDecodeBounds = true }
        requireNotNull(resolver.openInputStream(uri)).use { BitmapFactory.decodeStream(it, null, options) }
        val longest = maxOf(options.outWidth, options.outHeight)
        require(longest in 1..32768)
        options.inJustDecodeBounds = false
        options.inSampleSize = 1
        while (longest / options.inSampleSize > limit) options.inSampleSize *= 2
        return requireNotNull(resolver.openInputStream(uri)).use {
            requireNotNull(BitmapFactory.decodeStream(it, null, options))
        }
    }

    private fun photo(key: String): Photo? {
        val id = key.split(':', limit = 3).getOrNull(2) ?: return null
        if (!id.startsWith("$root/") || '/' in id.removePrefix("$root/")) return null
        val uri = Docs.buildDocumentUriUsingTree(tree, id)
        return photos(uri).singleOrNull { it.key == key }
    }

    fun receiptImage(key: String): ByteArray? {
        if (Build.VERSION.SDK_INT < 30) return null
        val photo = photo(key) ?: return null
        if (photo.size !in 1L..(10L * 1024 * 1024)) return null
        val bytes = ByteArray(photo.size.toInt())
        try {
            DataInputStream(resolver.openInputStream(document(photo)) ?: return null).use {
                it.readFully(bytes)
                if (it.read() != -1) return null
            }
            // Validate a sampled decode, but keep the exact bytes for viewing and deletion checks.
            ImageDecoder.decodeBitmap(ImageDecoder.createSource(ByteBuffer.wrap(bytes))) { decoder, info, _ ->
                val size = info.size
                val longest = maxOf(size.width, size.height)
                if (info.isAnimated || longest > 32768 || size.width.toLong() * size.height !in 1L..16_000_000L)
                    throw IOException("Invalid screenshot")
                decoder.setTargetSampleSize((longest + 959) / 960)
            }.recycle()
        } catch (_: IOException) { return null }
        return bytes
    }

    fun thumbnail(key: String): ByteArray? {
        val image = bitmap(photo(key) ?: return null, 960)
        return try {
            val bytes = ByteArrayOutputStream()
            check(image.compress(Bitmap.CompressFormat.JPEG, 85, bytes))
            bytes.toByteArray()
        } finally { image.recycle() }
    }

    fun scan(since: Double, retry: Set<String>?): Map<String, Any> {
        val end = System.currentTimeMillis() / 1000.0
        val matches = photos().filter {
            if (retry != null) it.key in retry else it.seconds > since && it.seconds <= end
        }.sortedBy { it.time }
        val cutoff = matches.getOrNull(19)?.time ?: Long.MAX_VALUE
        val batch = matches.takeWhile { it.time <= cutoff }
        val texts = mutableListOf<Map<String, Any>>()
        val missing = mutableListOf<String>()
        if (batch.isNotEmpty()) {
            val reader = TextRecognition.getClient(TextRecognizerOptions.DEFAULT_OPTIONS)
            try {
                for (photo in batch) {
                    try {
                        val image = bitmap(photo, 2560)
                        val text = try {
                            Tasks.await(reader.process(InputImage.fromBitmap(image, 0))).text
                        } finally { image.recycle() }
                        // OCR alone cannot establish the purpose of a transfer.
                        texts.add(mapOf("asset" to photo.key, "created" to photo.seconds,
                            "text" to text, "clear" to false))
                    } catch (e: SecurityException) {
                        throw e
                    } catch (_: Exception) {
                        missing.add(photo.key)
                    }
                }
            } finally { reader.close() }
        }
        val more = batch.size < matches.size
        return mapOf("texts" to texts, "scanned" to batch.size, "more" to more,
            "cursor" to if (more) batch.last().seconds else end,
            "unavailable" to missing, "limited" to false)
    }
}
