package cloud.financialsteward.app

import android.content.Context
import io.flutter.plugin.common.MethodCall
import java.io.File
import java.io.RandomAccessFile
import java.util.UUID

// Calls run on one MethodChannel task queue. The Dart caller invalidates queued
// writes on logout or deletion before issuing the corresponding delete.
class ChatPhotos(context: Context) {
    private val root = File(context.noBackupFilesDir, "chat-photos")
    private val lockFile = File(context.noBackupFilesDir, ".chat-photos.lock")
    companion object { private val processLock = Any() }
    private val limit = 80L * 1024 * 1024
    private fun id(value: String?): String {
        require(value != null && UUID.fromString(value).toString() == value)
        return value
    }
    private fun size(file: File): Long = if (!file.exists()) 0 else if (file.isDirectory) file.listFiles()?.sumOf { size(it) } ?: 0 else file.length()
    private fun recover() {
        val journal = File(root, ".cleanup")
        if (!journal.exists()) return
        for (marker in requireNotNull(journal.listFiles())) {
            val parts = marker.name.split("_")
            require(parts.size in 1..2)
            val base = File(root, id(parts[0]))
            val target = if (parts.size == 2) File(base, id(parts[1])) else base
            check(!target.exists() || target.deleteRecursively())
            check(marker.delete())
        }
    }
    private fun marker(owner: String, thread: String? = null): File =
        File(File(root, ".pending"), if (thread == null) owner else "${owner}_${thread}")
    private fun prepare(owner: String, thread: String? = null) {
        val file = marker(owner, thread)
        check(file.parentFile!!.mkdirs() || file.parentFile!!.isDirectory)
        file.outputStream().use { it.write(1); it.fd.sync() }
    }
    private fun cancel(owner: String, thread: String? = null) {
        val file = marker(owner, thread)
        check(!file.exists() || file.delete())
    }
    private fun clearOwnerMarkers(owner: String) {
        val pending = File(root, ".pending")
        if (pending.exists()) for (file in requireNotNull(pending.listFiles())) {
            if (file.name == owner || file.name.startsWith(owner + "_")) check(file.delete())
        }
    }
    private fun recoverOwners() {
        val pending = File(root, ".pending")
        if (!pending.exists()) return
        // Owner markers mean logout is committed to cleanup. Thread markers
        // are intentionally left for the caller to reconcile with the server.
        for (file in requireNotNull(pending.listFiles()).filter { !it.name.contains("_") }) {
            val owner = id(file.name)
            remove(owner)
            for (entry in requireNotNull(pending.listFiles())) {
                if (entry.name == owner || entry.name.startsWith(owner + "_")) check(entry.delete())
            }
        }
    }
    private fun clearTemps() {
        if (!root.exists()) return
        for (owner in requireNotNull(root.listFiles()).filter { !it.name.startsWith(".") && it.isDirectory }) {
            for (thread in requireNotNull(owner.listFiles()).filter { it.isDirectory }) {
                for (temp in requireNotNull(thread.listFiles()).filter { it.name.startsWith(".") && it.isDirectory }) {
                    val suffix = temp.name.drop(1)
                    if (runCatching { UUID.fromString(suffix).toString().equals(suffix, ignoreCase = true) }.getOrDefault(false))
                        check(temp.deleteRecursively())
                }
            }
        }
    }
    private fun remove(owner: String, thread: String? = null) {
        val journal = File(root, ".cleanup")
        check(journal.mkdirs() || journal.isDirectory)
        val marker = File(journal, if (thread == null) owner else "${owner}_${thread}")
        // ponytail: fsync protects a pending cleanup after process death; device
        // power-loss guarantees require filesystem-level directory sync support.
        marker.outputStream().use { it.write(1); it.fd.sync() }
        recover()
    }
    fun handle(call: MethodCall): Any? = synchronized(processLock) {
        RandomAccessFile(lockFile, "rw").use { file ->
            file.channel.lock().use { handleLocked(call) }
        }
    }
    private fun handleLocked(call: MethodCall): Any? {
        recover()
        recoverOwners()
        clearTemps()
        val owner = id(call.argument("owner"))
        val base = File(root, owner)
        if (call.method == "pendingDeletes") {
            val entries = File(root, ".pending")
            return if (!entries.exists()) emptyList<String>() else requireNotNull(entries.listFiles()).mapNotNull {
                when {
                    it.name == owner -> "owner"
                    it.name == owner + "_account" -> "account"
                    it.name.startsWith(owner + "_") -> id(it.name.removePrefix(owner + "_"))
                    else -> null
                }
            }
        }
        if (call.method == "prepareDeleteOwner") { prepare(owner); return null }
        if (call.method == "cancelDeleteOwner") { cancel(owner); return null }
        // Account deletion is uncertain until the server confirms it. Unlike
        // logout, this marker must never trigger automatic deletion.
        if (call.method == "prepareDeleteAccount") { prepare(owner, "account"); return null }
        if (call.method == "cancelDeleteAccount") { cancel(owner, "account"); return null }
        if (call.method == "commitDeleteAccount") { remove(owner); clearOwnerMarkers(owner); return null }
        if (call.method == "deleteOwner" || call.method == "commitDeleteOwner") {
            remove(owner)
            clearOwnerMarkers(owner)
            return null
        }
        val threadId = id(call.argument("thread"))
        val thread = File(base, threadId)
        if (call.method == "prepareDeleteThread") { prepare(owner, threadId); return null }
        if (call.method == "cancelDeleteThread") { cancel(owner, threadId); return null }
        if (call.method == "deleteThread" || call.method == "commitDeleteThread") { remove(owner, threadId); cancel(owner, threadId); return null }
        check(!marker(owner).exists() && !marker(owner, "account").exists() && !marker(owner, threadId).exists())
        val message = File(thread, id(call.argument("message")))
        when (call.method) {
            "read" -> return if (!message.isDirectory) emptyList<ByteArray>() else
                (message.listFiles() ?: emptyArray()).sortedBy { it.name }.map { it.readBytes() }
            "save" -> {
                val images = requireNotNull(call.argument<List<ByteArray>>("images"))
                require(images.isNotEmpty() && images.size <= 8 && images.all { it.isNotEmpty() && it.size <= 10 * 1024 * 1024 })
                require(!message.exists() && size(root) + images.sumOf { it.size.toLong() } <= limit)
                check(thread.mkdirs() || thread.isDirectory)
                val temp = File(thread, ".${UUID.randomUUID()}")
                check(temp.mkdir())
                try {
                    images.forEachIndexed { index, bytes -> File(temp, "%02d".format(index)).writeBytes(bytes) }
                    check(temp.renameTo(message))
                } finally { if (temp.exists()) temp.deleteRecursively() }
                return null
            }
            else -> throw IllegalArgumentException("method")
        }
    }
}
