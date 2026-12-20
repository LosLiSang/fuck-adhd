package com.loslisang.fuckadhd.data

import com.loslisang.fuckadhd.model.ChannelsSummary
import com.loslisang.fuckadhd.model.MemoItem
import com.loslisang.fuckadhd.model.SyndicationItem
import com.loslisang.fuckadhd.model.TodoItem
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody.Companion.toRequestBody
import org.json.JSONArray
import org.json.JSONObject
import java.io.IOException
import java.util.concurrent.TimeUnit

class ApiClient(
    private val baseUrlProvider: () -> String,
    private val tokenProvider: () -> String,
) {
    private val client = OkHttpClient.Builder()
        .connectTimeout(6, TimeUnit.SECONDS)
        .readTimeout(15, TimeUnit.SECONDS)
        .build()

    private val jsonMedia = "application/json; charset=utf-8".toMediaType()

    private fun buildReq(path: String, builder: Request.Builder.() -> Unit = {}): Request {
        val base = baseUrlProvider().trim().trimEnd('/')
        val b = Request.Builder().url("$base$path")
        val tok = tokenProvider().trim()
        if (tok.isNotEmpty()) {
            b.header("Authorization", "Bearer $tok")
        }
        b.builder()
        return b.build()
    }

    private fun execJson(req: Request): JSONObject {
        client.newCall(req).execute().use { resp ->
            val raw = resp.body?.string().orEmpty()
            val obj = if (raw.isNotBlank()) JSONObject(raw) else JSONObject()
            if (!resp.isSuccessful) {
                val msg = obj.optString("error").ifBlank { "HTTP ${resp.code}" }
                throw IOException(msg)
            }
            return obj
        }
    }

    fun checkHealth(): Boolean {
        val req = buildReq("/api/health") { get() }
        val obj = execJson(req)
        return obj.optBoolean("ok", false)
    }

    fun fetchTodos(includeDone: Boolean = false): List<TodoItem> {
        val suffix = if (includeDone) "?includeDone=1" else ""
        val obj = execJson(buildReq("/api/todos$suffix") { get() })
        val arr = obj.optJSONArray("todos") ?: JSONArray()
        return buildList {
            for (i in 0 until arr.length()) {
                val t = arr.getJSONObject(i)
                add(
                    TodoItem(
                        id = t.getLong("id"),
                        title = t.getString("title"),
                        status = t.optString("status", "open"),
                        remindIntervalMin = t.optInt("remind_interval_min", 0),
                        backoffEnabled = t.optBoolean("backoff_enabled", false),
                        isImportant = t.optBoolean("is_important", false),
                        isUrgent = t.optBoolean("is_urgent", true),
                        dueAt = if (t.has("due_at") && !t.isNull("due_at")) {
                            t.getLong("due_at").takeIf { it > 0L }
                        } else {
                            null
                        },
                        remindCount = t.optInt("remind_count", 0),
                        round = t.optInt("round", 1).coerceAtLeast(1),
                        stageNote = t.optString("stage_note", ""),
                        nextRemindAt = if (t.has("next_remind_at") && !t.isNull("next_remind_at")) {
                            t.getLong("next_remind_at")
                        } else {
                            null
                        },
                        createdAt = t.optLong("created_at", 0L),
                    )
                )
            }
        }
    }

    fun createTodo(
        title: String,
        isImportant: Boolean = false,
        isUrgent: Boolean = true,
        dueAt: Long? = null,
    ) {
        val body = JSONObject().apply {
            put("title", title)
            put("isImportant", isImportant)
            put("isUrgent", if (dueAt != null && dueAt > 0L) true else isUrgent)
            if (dueAt != null && dueAt > 0L) put("dueAt", dueAt)
        }.toString().toRequestBody(jsonMedia)
        execJson(buildReq("/api/todos") { post(body) })
    }

    fun updateTodo(
        id: Long,
        title: String,
        isImportant: Boolean,
        isUrgent: Boolean,
        dueAt: Long? = null,
        clearDueAt: Boolean = false,
    ) {
        val body = JSONObject().apply {
            put("title", title)
            put("isImportant", isImportant)
            put("isUrgent", if (dueAt != null && dueAt > 0L) true else isUrgent)
            if (clearDueAt) {
                put("clearDueAt", true)
            } else if (dueAt != null && dueAt > 0L) {
                put("dueAt", dueAt)
            }
        }.toString().toRequestBody(jsonMedia)
        execJson(buildReq("/api/todos/$id") { patch(body) })
    }

    fun updateTodoSchedule(
        id: Long,
        remindIntervalMin: Int? = null,
        backoffEnabled: Boolean? = null,
        isImportant: Boolean? = null,
        isUrgent: Boolean? = null,
    ) {
        val body = JSONObject().apply {
            if (remindIntervalMin != null) put("remindIntervalMin", remindIntervalMin)
            if (backoffEnabled != null) put("backoffEnabled", backoffEnabled)
            if (isImportant != null) put("isImportant", isImportant)
            if (isUrgent != null) put("isUrgent", isUrgent)
        }.toString().toRequestBody(jsonMedia)
        execJson(buildReq("/api/todos/$id") { patch(body) })
    }

    fun completeTodo(id: Long) {
        execJson(buildReq("/api/todos/$id/done") { post("{}".toRequestBody(jsonMedia)) })
    }

    fun snoozeTodo(id: Long, minutes: Int = 15) {
        val body = JSONObject().put("minutes", minutes).toString().toRequestBody(jsonMedia)
        execJson(buildReq("/api/todos/$id/snooze") { post(body) })
    }

    fun nextRoundTodo(id: Long, note: String, afterMinutes: Int) {
        val body = JSONObject().apply {
            put("note", note)
            put("afterMinutes", afterMinutes)
        }.toString().toRequestBody(jsonMedia)
        execJson(buildReq("/api/todos/$id/next-round") { post(body) })
    }

    fun bombTodo(id: Long) {
        val body = JSONObject().put("forceBomb", true).toString().toRequestBody(jsonMedia)
        execJson(buildReq("/api/todos/$id/remind-now") { post(body) })
    }

    fun deleteTodo(id: Long) {
        execJson(buildReq("/api/todos/$id") { delete() })
    }

    fun fetchMemos(query: String = ""): List<MemoItem> {
        val q = if (query.isNotBlank()) "?q=${java.net.URLEncoder.encode(query, "UTF-8")}" else ""
        val obj = execJson(buildReq("/api/memos$q") { get() })
        val arr = obj.optJSONArray("memos") ?: JSONArray()
        return buildList {
            for (i in 0 until arr.length()) {
                val m = arr.getJSONObject(i)
                val synArr = m.optJSONArray("syndications") ?: JSONArray()
                val syns = buildList {
                    for (j in 0 until synArr.length()) {
                        val s = synArr.getJSONObject(j)
                        add(
                            SyndicationItem(
                                id = s.getLong("id"),
                                memoId = s.getLong("memo_id"),
                                platform = s.optString("platform"),
                                status = s.optString("status"),
                                remoteUrl = s.optString("remote_url"),
                                error = s.optString("error"),
                            )
                        )
                    }
                }
                add(
                    MemoItem(
                        id = m.getLong("id"),
                        content = m.getString("content"),
                        createdAt = m.optLong("created_at", 0L),
                        updatedAt = m.optLong("updated_at", 0L),
                        syndications = syns,
                    )
                )
            }
        }
    }

    fun createMemo(content: String) {
        val body = JSONObject().put("content", content).toString().toRequestBody(jsonMedia)
        execJson(buildReq("/api/memos") { post(body) })
    }

    fun syndicateMemo(id: Long, platform: String) {
        val body = JSONObject().put("platforms", JSONArray(listOf(platform))).toString().toRequestBody(jsonMedia)
        execJson(buildReq("/api/memos/$id/syndicate") { post(body) })
    }

    fun deleteMemo(id: Long) {
        execJson(buildReq("/api/memos/$id") { delete() })
    }

    fun fetchChannelsSummary(): ChannelsSummary {
        val obj = execJson(buildReq("/api/settings/channels") { get() })
        val ch = obj.optJSONObject("channels") ?: obj
        return ChannelsSummary(
            dingtalkEnabled = ch.optJSONObject("dingtalk")?.optBoolean("enabled", false) ?: false,
            emailEnabled = ch.optJSONObject("email")?.optBoolean("enabled", false) ?: false,
            wechatEnabled = ch.optJSONObject("wechat")?.optBoolean("enabled", false) ?: false,
            escalationEnabled = ch.optJSONObject("escalation")?.optBoolean("enabled", true) ?: true,
        )
    }
}
