package dev.iyazerski.clipsync

import android.app.Activity
import android.app.PendingIntent
import android.content.ClipboardManager
import android.content.Context
import android.content.Intent
import android.os.Bundle

class SendActivity : Activity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        val text = when (intent.action) {
            Intent.ACTION_PROCESS_TEXT -> intent.getCharSequenceExtra(Intent.EXTRA_PROCESS_TEXT)?.toString()
            Intent.ACTION_SEND -> intent.getCharSequenceExtra(Intent.EXTRA_TEXT)?.toString()
            else -> return finish()
        }
        Sender.send(this, text)
        finish()
    }
}

// Android only lets a focused activity read the clipboard. Only our tile and notification launch this one.
class ClipboardActivity : Activity() {
    override fun onWindowFocusChanged(hasFocus: Boolean) {
        super.onWindowFocusChanged(hasFocus)
        if (!hasFocus || isFinishing) return
        sendClipboard()
        finish()
    }

    companion object {
        fun clipboardIntent(context: Context): PendingIntent = PendingIntent.getActivity(
            context,
            1,
            Intent(context, ClipboardActivity::class.java)
                .addFlags(Intent.FLAG_ACTIVITY_NEW_TASK),
            PendingIntent.FLAG_IMMUTABLE,
        )
    }
}

internal fun Activity.sendClipboard() {
    val clip = getSystemService(ClipboardManager::class.java).primaryClip
    Sender.send(this, clip?.takeIf { it.itemCount > 0 }?.getItemAt(0)?.coerceToText(this)?.toString())
}
