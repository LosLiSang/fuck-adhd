package com.loslisang.fuckadhd.widget

import android.app.PendingIntent
import android.appwidget.AppWidgetManager
import android.appwidget.AppWidgetProvider
import android.content.ComponentName
import android.content.Context
import android.content.Intent
import android.view.View
import android.widget.RemoteViews
import com.loslisang.fuckadhd.MainActivity
import com.loslisang.fuckadhd.R
import com.loslisang.fuckadhd.data.AppPrefs
import com.loslisang.fuckadhd.notify.TodoReminderWorker
import com.loslisang.fuckadhd.util.TimeFormat

class TodoWidgetProvider : AppWidgetProvider() {

    override fun onUpdate(
        context: Context,
        appWidgetManager: AppWidgetManager,
        appWidgetIds: IntArray,
    ) {
        for (id in appWidgetIds) {
            updateWidget(context, appWidgetManager, id)
        }
        TodoReminderWorker.runOnceNow(context)
    }

    companion object {
        fun refreshAll(context: Context) {
            val mgr = AppWidgetManager.getInstance(context)
            val ids = mgr.getAppWidgetIds(ComponentName(context, TodoWidgetProvider::class.java))
            for (id in ids) {
                updateWidget(context, mgr, id)
            }
        }

        private fun updateWidget(context: Context, mgr: AppWidgetManager, widgetId: Int) {
            val prefs = AppPrefs(context)
            val open = prefs.loadCachedTodos().filter { it.status == "open" }
            val views = RemoteViews(context.packageName, R.layout.widget_todo)
            val now = System.currentTimeMillis()

            views.setTextViewText(R.id.widget_header, "FUCK-ADHD · 眼前的事 (${open.size})")

            val openAppIntent = PendingIntent.getActivity(
                context,
                10,
                Intent(context, MainActivity::class.java).apply {
                    flags = Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_CLEAR_TOP
                },
                PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
            )
            views.setOnClickPendingIntent(R.id.widget_root, openAppIntent)

            val refreshIntent = PendingIntent.getBroadcast(
                context,
                11,
                Intent(context, TodoWidgetProvider::class.java).apply {
                    action = AppWidgetManager.ACTION_APPWIDGET_UPDATE
                    putExtra(AppWidgetManager.EXTRA_APPWIDGET_IDS, intArrayOf(widgetId))
                },
                PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
            )
            views.setOnClickPendingIntent(R.id.widget_refresh_btn, refreshIntent)

            val slots = listOf(R.id.widget_item_1, R.id.widget_item_2, R.id.widget_item_3)
            if (open.isEmpty()) {
                views.setViewVisibility(R.id.widget_item_1, View.VISIBLE)
                views.setTextViewText(R.id.widget_item_1, context.getString(R.string.widget_empty))
                views.setViewVisibility(R.id.widget_item_2, View.GONE)
                views.setViewVisibility(R.id.widget_item_3, View.GONE)
            } else {
                for (idx in slots.indices) {
                    val viewId = slots[idx]
                    val item = open.getOrNull(idx)
                    if (item == null) {
                        views.setViewVisibility(viewId, View.GONE)
                    } else {
                        val cd = TimeFormat.formatCountdown(item.nextRemindAt, item.remindIntervalMin, now)
                        val fire = if (item.remindCount > 0) "🔥×${item.remindCount} " else ""
                        views.setViewVisibility(viewId, View.VISIBLE)
                        views.setTextViewText(viewId, "$fire${item.title} [${cd.label}]")
                    }
                }
            }

            mgr.updateAppWidget(widgetId, views)
        }
    }
}
