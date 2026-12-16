package com.loslisang.fuckadhd.data

import android.content.Context
import com.loslisang.fuckadhd.model.TodoItem
import org.json.JSONArray
import org.json.JSONObject

class AppPrefs(context: Context) {
    private val prefs = context.getSharedPreferences("fuck_adhd_prefs", Context.MODE_PRIVATE)

    var serverUrl: String
        get() = prefs.getString("server_url", "http://10.0.2.2:3456")?.trim().orEmpty()
            .ifEmpty { "http://10.0.2.2:3456" }
        set(value) {
            prefs.edit().putString("server_url", value.trim().trimEnd('/')).apply()
        }

    var authToken: String
        get() = prefs.getString("auth_token", "") ?: ""
        set(value) {
            prefs.edit().putString("auth_token", value.trim()).apply()
        }

    var draftMemo: String
        get() = prefs.getString("draft_memo", "") ?: ""
        set(value) {
            prefs.edit().putString("draft_memo", value).apply()
        }

    var bgNotifyEnabled: Boolean
        get() = prefs.getBoolean("bg_notify_enabled", true)
        set(value) {
            prefs.edit().putBoolean("bg_notify_enabled", value).apply()
        }

    fun saveCachedTodos(todos: List<TodoItem>) {
        val arr = JSONArray()
        todos.take(10).forEach { t ->
            arr.put(
                JSONObject().apply {
                    put("id", t.id)
                    put("title", t.title)
                    put("status", t.status)
                    put("remind_interval_min", t.remindIntervalMin)
                    put("backoff_enabled", t.backoffEnabled)
                    put("remind_count", t.remindCount)
                    put("round", t.round)
                    put("stage_note", t.stageNote)
                    if (t.nextRemindAt != null) put("next_remind_at", t.nextRemindAt)
                    put("created_at", t.createdAt)
                }
            )
        }
        prefs.edit().putString("cached_todos", arr.toString()).apply()
    }

    fun loadCachedTodos(): List<TodoItem> {
        val raw = prefs.getString("cached_todos", null) ?: return emptyList()
        return try {
            val arr = JSONArray(raw)
            buildList {
                for (i in 0 until arr.length()) {
                    val o = arr.getJSONObject(i)
                    add(
                        TodoItem(
                            id = o.getLong("id"),
                            title = o.getString("title"),
                            status = o.optString("status", "open"),
                            remindIntervalMin = o.optInt("remind_interval_min", 0),
                            backoffEnabled = o.optBoolean("backoff_enabled", false),
                            remindCount = o.optInt("remind_count", 0),
                            round = o.optInt("round", 1).coerceAtLeast(1),
                            stageNote = o.optString("stage_note", ""),
                            nextRemindAt = if (o.has("next_remind_at") && !o.isNull("next_remind_at")) {
                                o.getLong("next_remind_at")
                            } else {
                                null
                            },
                            createdAt = o.optLong("created_at", 0L),
                        )
                    )
                }
            }
        } catch (_: Exception) {
            emptyList()
        }
    }
}
