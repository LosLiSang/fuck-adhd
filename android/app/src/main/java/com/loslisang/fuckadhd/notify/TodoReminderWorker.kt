package com.loslisang.fuckadhd.notify

import android.Manifest
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.os.Build
import androidx.core.app.NotificationCompat
import androidx.core.app.NotificationManagerCompat
import androidx.core.content.ContextCompat
import androidx.work.CoroutineWorker
import androidx.work.ExistingPeriodicWorkPolicy
import androidx.work.ExistingWorkPolicy
import androidx.work.OneTimeWorkRequestBuilder
import androidx.work.PeriodicWorkRequestBuilder
import androidx.work.WorkManager
import androidx.work.WorkerParameters
import com.loslisang.fuckadhd.MainActivity
import com.loslisang.fuckadhd.R
import com.loslisang.fuckadhd.data.ApiClient
import com.loslisang.fuckadhd.data.AppPrefs
import com.loslisang.fuckadhd.model.TodoItem
import com.loslisang.fuckadhd.widget.TodoWidgetProvider
import java.util.concurrent.TimeUnit

class TodoReminderWorker(
    appContext: Context,
    params: WorkerParameters,
) : CoroutineWorker(appContext, params) {

    override suspend fun doWork(): Result {
        val prefs = AppPrefs(applicationContext)
        if (!prefs.bgNotifyEnabled) {
            return Result.success()
        }

        return try {
            val api = ApiClient({ prefs.serverUrl }, { prefs.authToken })
            val todos = api.fetchTodos(includeDone = false)
            prefs.saveCachedTodos(todos)
            TodoWidgetProvider.refreshAll(applicationContext)

            val now = System.currentTimeMillis()
            val due = todos.filter { t ->
                t.status == "open" && t.nextRemindAt != null && t.nextRemindAt <= now
            }
            if (due.isNotEmpty() && hasNotifyPermission(applicationContext)) {
                ensureChannel(applicationContext)
                due.take(3).forEach { todo ->
                    postPersistentNotification(applicationContext, todo)
                }
            }
            Result.success()
        } catch (_: Exception) {
            Result.retry()
        }
    }

    companion object {
        private const val CHANNEL_ID = "fuck_adhd_urgent"
        private const val PERIODIC_WORK_NAME = "fuck_adhd_periodic_sync"
        private const val ONCE_WORK_NAME = "fuck_adhd_once_sync"

        fun schedulePeriodic(context: Context) {
            val req = PeriodicWorkRequestBuilder<TodoReminderWorker>(15, TimeUnit.MINUTES).build()
            WorkManager.getInstance(context).enqueueUniquePeriodicWork(
                PERIODIC_WORK_NAME,
                ExistingPeriodicWorkPolicy.KEEP,
                req,
            )
        }

        fun cancelPeriodic(context: Context) {
            WorkManager.getInstance(context).cancelUniqueWork(PERIODIC_WORK_NAME)
        }

        fun runOnceNow(context: Context) {
            val req = OneTimeWorkRequestBuilder<TodoReminderWorker>().build()
            WorkManager.getInstance(context).enqueueUniqueWork(
                ONCE_WORK_NAME,
                ExistingWorkPolicy.REPLACE,
                req,
            )
        }

        private fun hasNotifyPermission(context: Context): Boolean {
            return Build.VERSION.SDK_INT < Build.VERSION_CODES.TIRAMISU ||
                ContextCompat.checkSelfPermission(
                    context,
                    Manifest.permission.POST_NOTIFICATIONS,
                ) == PackageManager.PERMISSION_GRANTED
        }

        fun ensureChannel(context: Context) {
            val mgr = context.getSystemService(NotificationManager::class.java) ?: return
            if (mgr.getNotificationChannel(CHANNEL_ID) != null) return
            val channel = NotificationChannel(
                CHANNEL_ID,
                "fuck-adhd 强提醒",
                NotificationManager.IMPORTANCE_HIGH,
            ).apply {
                description = "到期 TODO 常驻催办提醒"
                enableVibration(true)
            }
            mgr.createNotificationChannel(channel)
        }

        private fun postPersistentNotification(context: Context, todo: TodoItem) {
            val notifId = (todo.id % 100_000L).toInt() + 1000
            val openIntent = PendingIntent.getActivity(
                context,
                notifId,
                Intent(context, MainActivity::class.java).apply {
                    flags = Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_CLEAR_TOP
                },
                PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
            )

            val doneIntent = PendingIntent.getBroadcast(
                context,
                notifId + 10_000,
                Intent(context, ReminderActionReceiver::class.java).apply {
                    action = ReminderActionReceiver.ACTION_DONE
                    putExtra(ReminderActionReceiver.EXTRA_TODO_ID, todo.id)
                    putExtra(ReminderActionReceiver.EXTRA_NOTIF_ID, notifId)
                },
                PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
            )

            val snoozeIntent = PendingIntent.getBroadcast(
                context,
                notifId + 20_000,
                Intent(context, ReminderActionReceiver::class.java).apply {
                    action = ReminderActionReceiver.ACTION_SNOOZE
                    putExtra(ReminderActionReceiver.EXTRA_TODO_ID, todo.id)
                    putExtra(ReminderActionReceiver.EXTRA_NOTIF_ID, notifId)
                },
                PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
            )

            val prefix = if (todo.remindCount >= 3) "🚨🔥 轰炸" else "⏰ 到期"
            val notif = NotificationCompat.Builder(context, CHANNEL_ID)
                .setSmallIcon(R.mipmap.ic_launcher)
                .setContentTitle("$prefix：${todo.title}")
                .setContentText("只做前 60 秒！做完点「搞定了」才能停火")
                .setPriority(NotificationCompat.PRIORITY_MAX)
                .setCategory(NotificationCompat.CATEGORY_REMINDER)
                .setOngoing(true)
                .setAutoCancel(false)
                .setContentIntent(openIntent)
                .addAction(0, "✓ 搞定了", doneIntent)
                .addAction(0, "+15m 延后", snoozeIntent)
                .build()

            if (hasNotifyPermission(context)) {
                NotificationManagerCompat.from(context).notify(notifId, notif)
            }
        }
    }
}
