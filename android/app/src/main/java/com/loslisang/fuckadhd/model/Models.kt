package com.loslisang.fuckadhd.model

data class SyndicationItem(
    val id: Long,
    val memoId: Long,
    val platform: String,
    val status: String,
    val remoteUrl: String,
    val error: String,
)

data class MemoItem(
    val id: Long,
    val content: String,
    val createdAt: Long,
    val updatedAt: Long,
    val syndications: List<SyndicationItem> = emptyList(),
)

data class TodoItem(
    val id: Long,
    val title: String,
    val status: String,
    val remindIntervalMin: Int,
    val backoffEnabled: Boolean = false,
    val isImportant: Boolean = false,
    val isUrgent: Boolean = true,
    val dueAt: Long? = null,
    val remindCount: Int,
    val round: Int = 1,
    val stageNote: String = "",
    val nextRemindAt: Long?,
    val createdAt: Long,
)

data class ChannelsSummary(
    val dingtalkEnabled: Boolean = false,
    val emailEnabled: Boolean = false,
    val wechatEnabled: Boolean = false,
    val escalationEnabled: Boolean = true,
)
