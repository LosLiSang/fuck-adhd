package com.loslisang.fuckadhd.notify

import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import androidx.core.app.NotificationManagerCompat
import com.loslisang.fuckadhd.data.ApiClient
import com.loslisang.fuckadhd.data.AppPrefs
import com.loslisang.fuckadhd.widget.TodoWidgetProvider
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch

class ReminderActionReceiver : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) {
        val todoId = intent.getLongExtra(EXTRA_TODO_ID, -1L)
        val notifId = intent.getIntExtra(EXTRA_NOTIF_ID, todoId.toInt())
        val action = intent.action ?: return
        if (todoId <= 0L) return

        val pendingResult = goAsync()
        CoroutineScope(Dispatchers.IO).launch {
            try {
                val prefs = AppPrefs(context)
                val api = ApiClient({ prefs.serverUrl }, { prefs.authToken })
                when (action) {
                    ACTION_DONE -> api.completeTodo(todoId)
                    ACTION_SNOOZE -> api.snoozeTodo(todoId, 15)
                }
                val updated = api.fetchTodos(includeDone = false)
                prefs.saveCachedTodos(updated)
                TodoWidgetProvider.refreshAll(context)
            } catch (_: Exception) {
                // ignore background network errors
            } finally {
                NotificationManagerCompat.from(context).cancel(notifId)
                pendingResult.finish()
            }
        }
    }

    companion object {
        const val ACTION_DONE = "com.loslisang.fuckadhd.ACTION_DONE"
        const val ACTION_SNOOZE = "com.loslisang.fuckadhd.ACTION_SNOOZE"
        const val EXTRA_TODO_ID = "extra_todo_id"
        const val EXTRA_NOTIF_ID = "extra_notif_id"
    }
}
