package com.loslisang.fuckadhd

import android.Manifest
import android.app.DatePickerDialog
import android.content.Intent
import android.content.pm.PackageManager
import android.graphics.Color
import android.net.Uri
import android.os.Build
import android.os.Bundle
import android.os.VibrationEffect
import android.os.Vibrator
import androidx.activity.ComponentActivity
import androidx.activity.SystemBarStyle
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.displayCutout
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBars
import androidx.compose.foundation.layout.union
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.windowInsetsPadding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.OutlinedTextFieldDefaults
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableLongStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.RectangleShape
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.core.content.ContextCompat
import com.loslisang.fuckadhd.data.ApiClient
import com.loslisang.fuckadhd.data.AppPrefs
import com.loslisang.fuckadhd.model.ChannelsSummary
import com.loslisang.fuckadhd.model.MemoItem
import com.loslisang.fuckadhd.model.TodoItem
import com.loslisang.fuckadhd.notify.TodoReminderWorker
import com.loslisang.fuckadhd.ui.NbAcidLime
import com.loslisang.fuckadhd.ui.NbBadge
import com.loslisang.fuckadhd.ui.NbButton
import com.loslisang.fuckadhd.ui.NbCard
import com.loslisang.fuckadhd.ui.NbElectricCyan
import com.loslisang.fuckadhd.ui.NbHotPink
import com.loslisang.fuckadhd.ui.NbInk
import com.loslisang.fuckadhd.ui.NbMuted
import com.loslisang.fuckadhd.ui.NbPaper
import com.loslisang.fuckadhd.ui.NbSlab
import com.loslisang.fuckadhd.ui.NbTangerine
import com.loslisang.fuckadhd.ui.NbWhite
import com.loslisang.fuckadhd.util.TimeFormat
import com.loslisang.fuckadhd.widget.TodoWidgetProvider
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import java.util.Calendar

class MainActivity : ComponentActivity() {
    private val incomingShareState = mutableStateOf<String?>(null)

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        enableEdgeToEdge(
            statusBarStyle = SystemBarStyle.light(Color.TRANSPARENT, Color.TRANSPARENT),
            navigationBarStyle = SystemBarStyle.light(Color.TRANSPARENT, Color.TRANSPARENT),
        )
        handleShareIntent(intent)

        val prefs = AppPrefs(applicationContext)
        if (prefs.bgNotifyEnabled) {
            TodoReminderWorker.schedulePeriodic(applicationContext)
        }

        setContent {
            FuckAdhdMobileApp(
                prefs = prefs,
                incomingShare = incomingShareState.value,
                onConsumeShare = { incomingShareState.value = null },
            )
        }
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        handleShareIntent(intent)
    }

    private fun handleShareIntent(intent: Intent?) {
        if (intent?.action != Intent.ACTION_SEND) return
        val subject = intent.getStringExtra(Intent.EXTRA_SUBJECT)?.trim().orEmpty()
        val text = intent.getStringExtra(Intent.EXTRA_TEXT)?.trim().orEmpty()
        val combined = listOf(subject, text).filter { it.isNotEmpty() }.joinToString("\n")
        if (combined.isNotEmpty()) {
            incomingShareState.value = combined
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun FuckAdhdMobileApp(
    prefs: AppPrefs,
    incomingShare: String?,
    onConsumeShare: () -> Unit,
) {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()

    var serverUrl by remember { mutableStateOf(prefs.serverUrl) }
    var authToken by remember { mutableStateOf(prefs.authToken) }
    var bgNotify by remember { mutableStateOf(prefs.bgNotifyEnabled) }

    val api = remember {
        ApiClient({ prefs.serverUrl }, { prefs.authToken })
    }

    var activeTab by remember { mutableIntStateOf(0) } // 0=TODO, 1=Memo, 2=Settings
    var todos by remember { mutableStateOf(prefs.loadCachedTodos()) }
    var memos by remember { mutableStateOf<List<MemoItem>>(emptyList()) }
    var channelsSummary by remember { mutableStateOf(ChannelsSummary()) }
    var online by remember { mutableStateOf(false) }
    var statusToast by remember { mutableStateOf("") }
    var nowMs by remember { mutableLongStateOf(System.currentTimeMillis()) }

    var todoDraft by remember { mutableStateOf("") }
    var selectedImportant by remember { mutableStateOf(false) }
    var selectedUrgent by remember { mutableStateOf(true) }
    var selectedDueAt by remember { mutableStateOf<Long?>(null) }

    fun formatDueShort(ms: Long): String {
        val cal = Calendar.getInstance().apply { timeInMillis = ms }
        return "${cal.get(Calendar.MONTH) + 1}/${cal.get(Calendar.DAY_OF_MONTH)}"
    }

    var nextRoundTarget by remember { mutableStateOf<TodoItem?>(null) }
    var nextRoundNote by remember { mutableStateOf("") }
    var nextRoundAfterMin by remember { mutableIntStateOf(120) }
    var nextRoundCustom by remember { mutableStateOf("") }

    var editTarget by remember { mutableStateOf<TodoItem?>(null) }
    var editTitle by remember { mutableStateOf("") }
    var editImportant by remember { mutableStateOf(false) }
    var editUrgent by remember { mutableStateOf(true) }
    var editDueAt by remember { mutableStateOf<Long?>(null) }

    var memoDraft by remember { mutableStateOf(prefs.draftMemo) }
    var memoSearch by remember { mutableStateOf("") }

    var expandedMemoId by remember { mutableStateOf<Long?>(null) }

    fun vibrate(ms: Long = 50L) {
        val vib = context.getSystemService(Vibrator::class.java) ?: return
        vib.vibrate(VibrationEffect.createOneShot(ms, VibrationEffect.DEFAULT_AMPLITUDE))
    }

    fun showToast(msg: String) {
        statusToast = msg
    }

    suspend fun syncAll() {
        try {
            val (tList, mList, chSum) = withContext(Dispatchers.IO) {
                Triple(
                    api.fetchTodos(includeDone = false),
                    api.fetchMemos(memoSearch),
                    runCatching { api.fetchChannelsSummary() }.getOrDefault(ChannelsSummary()),
                )
            }
            todos = tList
            memos = mList
            channelsSummary = chSum
            online = true
            prefs.saveCachedTodos(tList)
            TodoWidgetProvider.refreshAll(context)
        } catch (e: Exception) {
            online = false
            showToast("连接失败: ${e.message ?: "检查服务器地址"}")
        }
    }

    fun runAction(doneMsg: String, block: suspend () -> Unit) {
        scope.launch {
            try {
                withContext(Dispatchers.IO) { block() }
                vibrate(35L)
                syncAll()
                showToast(doneMsg)
            } catch (e: Exception) {
                showToast("操作失败: ${e.message}")
            }
        }
    }

    val permLauncher = rememberLauncherForActivityResult(
        ActivityResultContracts.RequestPermission(),
    ) { granted ->
        if (granted) TodoReminderWorker.ensureChannel(context)
    }

    LaunchedEffect(Unit) {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU &&
            ContextCompat.checkSelfPermission(context, Manifest.permission.POST_NOTIFICATIONS) !=
            PackageManager.PERMISSION_GRANTED
        ) {
            permLauncher.launch(Manifest.permission.POST_NOTIFICATIONS)
        } else {
            TodoReminderWorker.ensureChannel(context)
        }
        syncAll()
    }

    LaunchedEffect(incomingShare) {
        if (!incomingShare.isNullOrBlank()) {
            memoDraft = if (memoDraft.isBlank()) incomingShare else "$memoDraft\n$incomingShare"
            prefs.draftMemo = memoDraft
            activeTab = 1
            onConsumeShare()
            showToast("已接收系统分享文本，点击「存下这条」即可入库")
        }
    }

    LaunchedEffect(statusToast) {
        if (statusToast.isNotEmpty()) {
            delay(2500)
            statusToast = ""
        }
    }

    LaunchedEffect(Unit) {
        while (true) {
            delay(1000)
            nowMs = System.currentTimeMillis()
        }
    }

    val fieldColors = OutlinedTextFieldDefaults.colors(
        focusedBorderColor = NbInk,
        unfocusedBorderColor = NbInk,
        focusedContainerColor = NbPaper,
        unfocusedContainerColor = NbPaper,
        focusedTextColor = NbInk,
        unfocusedTextColor = NbInk,
    )

    Column(
        modifier = Modifier
            .fillMaxSize()
            .background(NbSlab),
    ) {
        // Status bar / display cutout safe area spacer
        Box(
            modifier = Modifier
                .fillMaxWidth()
                .background(NbPaper)
                .windowInsetsPadding(WindowInsets.statusBars.union(WindowInsets.displayCutout)),
        )

        // Header
        Row(
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.SpaceBetween,
            modifier = Modifier
                .fillMaxWidth()
                .background(NbPaper)
                .border(BorderStroke(2.dp, NbInk), RectangleShape)
                .padding(horizontal = 14.dp, vertical = 10.dp),
        ) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                Image(
                    painter = painterResource(id = R.drawable.app_icon),
                    contentDescription = "fuck-adhd",
                    contentScale = ContentScale.Crop,
                    modifier = Modifier
                        .size(34.dp)
                        .border(2.dp, NbInk),
                )
                Spacer(Modifier.width(8.dp))
                Box(
                    modifier = Modifier
                        .size(10.dp)
                        .background(if (online) NbAcidLime else NbHotPink)
                        .border(1.5.dp, NbInk),
                )
            }
            NbButton(
                text = "↻ 同步",
                onClick = { scope.launch { syncAll() } },
                bg = NbSlab,
            )
        }

        // Status toast strip
        if (statusToast.isNotEmpty()) {
            Box(
                modifier = Modifier
                    .fillMaxWidth()
                    .background(NbElectricCyan)
                    .border(1.5.dp, NbInk)
                    .padding(horizontal = 12.dp, vertical = 6.dp),
            ) {
                Text(
                    statusToast,
                    color = NbInk,
                    fontWeight = FontWeight.Bold,
                    fontSize = 12.sp,
                )
            }
        }

        // Main Content
        Box(modifier = Modifier.weight(1f)) {
            when (activeTab) {
                0 -> {
                    LazyColumn(
                        contentPadding = PaddingValues(12.dp),
                        verticalArrangement = Arrangement.spacedBy(10.dp),
                        modifier = Modifier.fillMaxSize(),
                    ) {
                        item {
                            val hasDue = selectedDueAt != null && selectedDueAt!! > 0L
                            val effUrgent = hasDue || selectedUrgent
                            NbCard(bg = NbPaper) {
                                Row(
                                    verticalAlignment = Alignment.CenterVertically,
                                    modifier = Modifier.fillMaxWidth(),
                                ) {
                                    OutlinedTextField(
                                        value = todoDraft,
                                        onValueChange = { todoDraft = it },
                                        placeholder = { Text("添加待办…") },
                                        singleLine = true,
                                        shape = RectangleShape,
                                        colors = fieldColors,
                                        modifier = Modifier.weight(1f),
                                    )
                                    Spacer(Modifier.width(8.dp))
                                    NbButton(
                                        text = "添加待办",
                                        onClick = {
                                            val clean = todoDraft.trim()
                                            if (clean.isEmpty()) return@NbButton
                                            val dueToSend = selectedDueAt
                                            val impToSend = selectedImportant
                                            val urgToSend = effUrgent
                                            todoDraft = ""
                                            selectedDueAt = null
                                            runAction("已添加待办") {
                                                api.createTodo(
                                                    clean,
                                                    impToSend,
                                                    urgToSend,
                                                    dueToSend,
                                                )
                                            }
                                        },
                                        bg = NbAcidLime,
                                        paddingVertical = 14.dp,
                                    )
                                }
                                Spacer(Modifier.height(8.dp))
                                FlowRow(
                                    horizontalArrangement = Arrangement.spacedBy(6.dp),
                                    verticalArrangement = Arrangement.spacedBy(6.dp),
                                ) {
                                    NbButton(
                                        text = "重要标记",
                                        onClick = { selectedImportant = !selectedImportant },
                                        bg = if (selectedImportant) NbAcidLime else NbPaper,
                                        fg = NbInk,
                                        paddingHorizontal = 10.dp,
                                        paddingVertical = 6.dp,
                                    )
                                    NbButton(
                                        text = if (hasDue) "紧急(截止)" else "紧急标记",
                                        onClick = {
                                            if (hasDue) {
                                                showToast("带截止日期的待办自动视为紧急")
                                            } else {
                                                selectedUrgent = !selectedUrgent
                                            }
                                        },
                                        bg = if (effUrgent) NbHotPink else NbPaper,
                                        fg = if (effUrgent) NbWhite else NbInk,
                                        paddingHorizontal = 10.dp,
                                        paddingVertical = 6.dp,
                                    )
                                    NbButton(
                                        text = if (hasDue) "⏰ ${formatDueShort(selectedDueAt!!)} ✕" else "📅 截止日期",
                                        onClick = {
                                            if (hasDue) {
                                                selectedDueAt = null
                                            } else {
                                                val cal = Calendar.getInstance()
                                                DatePickerDialog(
                                                    context,
                                                    { _, y, m, d ->
                                                        val picked = Calendar.getInstance().apply {
                                                            set(y, m, d, 23, 59, 59)
                                                            set(Calendar.MILLISECOND, 0)
                                                        }
                                                        selectedDueAt = picked.timeInMillis
                                                        selectedUrgent = true
                                                    },
                                                    cal.get(Calendar.YEAR),
                                                    cal.get(Calendar.MONTH),
                                                    cal.get(Calendar.DAY_OF_MONTH),
                                                ).show()
                                            }
                                        },
                                        bg = if (hasDue) NbTangerine else NbSlab,
                                        fg = NbInk,
                                        paddingHorizontal = 10.dp,
                                        paddingVertical = 6.dp,
                                    )
                                }
                            }
                        }

                        if (todos.isEmpty()) {
                            item {
                                NbCard(bg = NbPaper) {
                                    Text(
                                        "眼下没有挂着的待办 🎉",
                                        fontWeight = FontWeight.Bold,
                                        color = NbMuted,
                                    )
                                }
                            }
                        } else {
                            items(todos, key = { it.id }) { t ->
                                val cd = TimeFormat.formatCountdown(t.nextRemindAt, t.remindIntervalMin, nowMs)
                                val isQ1 = t.isImportant && t.isUrgent
                                NbCard(
                                    bg = NbPaper,
                                    borderColor = if (cd.urgent || isQ1) NbHotPink else NbInk,
                                    borderWidth = if (cd.urgent || isQ1) 3.dp else 2.dp,
                                ) {
                                    Column(
                                        modifier = Modifier
                                            .fillMaxWidth()
                                            .clickable {
                                                vibrate(20L)
                                                editTarget = t
                                                editTitle = t.title
                                                editImportant = t.isImportant
                                                editUrgent = t.isUrgent
                                                editDueAt = t.dueAt?.takeIf { it > 0L }
                                            },
                                    ) {
                                    Text(
                                        t.title,
                                        color = NbInk,
                                        fontWeight = FontWeight.Black,
                                        fontSize = 16.sp,
                                    )
                                    Spacer(Modifier.height(6.dp))
                                    FlowRow(
                                        horizontalArrangement = Arrangement.spacedBy(6.dp),
                                        verticalArrangement = Arrangement.spacedBy(6.dp),
                                    ) {
                                        val (qLabel, qBg, qFg) = when {
                                            t.isImportant && t.isUrgent -> Triple("🔥 立刻干", NbHotPink, NbWhite)
                                            t.isImportant && !t.isUrgent -> Triple("🎯 稳步推", NbAcidLime, NbInk)
                                            !t.isImportant && t.isUrgent -> Triple("⚡ 速清", NbElectricCyan, NbInk)
                                            else -> Triple("🧊 佛系", NbSlab, NbInk)
                                        }
                                        NbBadge(
                                            text = qLabel,
                                            bg = qBg,
                                            fg = qFg,
                                        )
                                        if (t.dueAt != null && t.dueAt > 0L) {
                                            val overdue = t.dueAt < nowMs
                                            NbBadge(
                                                text = "⏰ 截止 ${formatDueShort(t.dueAt)}",
                                                bg = if (overdue) NbHotPink else NbTangerine,
                                                fg = if (overdue) NbWhite else NbInk,
                                            )
                                        }
                                        if (t.round > 1) {
                                            NbBadge(
                                                text = "第${t.round}步",
                                                bg = NbElectricCyan,
                                                fg = NbInk,
                                            )
                                        }
                                        NbBadge(
                                            text = cd.label,
                                            bg = if (cd.urgent) NbHotPink else NbSlab,
                                            fg = if (cd.urgent) NbWhite else NbInk,
                                        )
                                        if (t.backoffEnabled) {
                                            NbBadge(
                                                text = "退避",
                                                bg = NbElectricCyan,
                                                fg = NbInk,
                                            )
                                        }
                                        if (t.remindCount > 0) {
                                            NbBadge(
                                                text = "🔥×${t.remindCount}",
                                                bg = NbHotPink,
                                                fg = NbWhite,
                                            )
                                        }
                                    }
                                    if (t.stageNote.isNotBlank()) {
                                        Spacer(Modifier.height(6.dp))
                                        Text(
                                            "↪ 上一步：${t.stageNote}",
                                            color = NbInk,
                                            fontSize = 12.sp,
                                            fontWeight = FontWeight.Bold,
                                        )
                                    }
                                    }
                                    Spacer(Modifier.height(8.dp))
                                    FlowRow(
                                        horizontalArrangement = Arrangement.spacedBy(6.dp),
                                        verticalArrangement = Arrangement.spacedBy(6.dp),
                                    ) {
                                        NbButton(
                                            text = "✓ 完成",
                                            onClick = {
                                                runAction("✓ 已完成") { api.completeTodo(t.id) }
                                            },
                                            bg = NbAcidLime,
                                        )
                                        NbButton(
                                            text = "下一步",
                                            onClick = {
                                                vibrate(30L)
                                                nextRoundTarget = t
                                                nextRoundNote = ""
                                                nextRoundAfterMin = 120
                                                nextRoundCustom = ""
                                            },
                                            bg = NbPaper,
                                        )
                                    }
                                }
                            }
                        }
                    }
                }

                1 -> {
                    LazyColumn(
                        contentPadding = PaddingValues(12.dp),
                        verticalArrangement = Arrangement.spacedBy(10.dp),
                        modifier = Modifier.fillMaxSize(),
                    ) {
                        item {
                            NbCard(bg = NbPaper) {
                                OutlinedTextField(
                                    value = memoDraft,
                                    onValueChange = {
                                        memoDraft = it
                                        prefs.draftMemo = it
                                    },
                                    placeholder = { Text("想到什么写什么，支持 #标签…") },
                                    minLines = 3,
                                    maxLines = 6,
                                    shape = RectangleShape,
                                    colors = fieldColors,
                                    modifier = Modifier.fillMaxWidth(),
                                )
                                Spacer(Modifier.height(8.dp))
                                Row(
                                    horizontalArrangement = Arrangement.End,
                                    modifier = Modifier.fillMaxWidth(),
                                ) {
                                    NbButton(
                                        text = "存下这条 ↗",
                                        onClick = {
                                            val clean = memoDraft.trim()
                                            if (clean.isEmpty()) return@NbButton
                                            memoDraft = ""
                                            prefs.draftMemo = ""
                                            runAction("已存随手记") { api.createMemo(clean) }
                                        },
                                        bg = NbInk,
                                        fg = NbAcidLime,
                                    )
                                }
                            }
                        }

                        item {
                            OutlinedTextField(
                                value = memoSearch,
                                onValueChange = {
                                    memoSearch = it
                                    scope.launch { syncAll() }
                                },
                                placeholder = { Text("搜正文或 #标签…") },
                                singleLine = true,
                                shape = RectangleShape,
                                colors = fieldColors,
                                modifier = Modifier.fillMaxWidth(),
                            )
                        }

                        items(memos, key = { it.id }) { m ->
                            NbCard(bg = NbPaper) {
                                Text(m.content, color = NbInk, fontSize = 14.sp)
                                if (m.syndications.isNotEmpty()) {
                                    Spacer(Modifier.height(6.dp))
                                    FlowRow(
                                        horizontalArrangement = Arrangement.spacedBy(4.dp),
                                        verticalArrangement = Arrangement.spacedBy(4.dp),
                                    ) {
                                        m.syndications.forEach { s ->
                                            val ok = s.status == "published" || s.status == "mock_published"
                                            NbBadge(
                                                text = "${s.platform}:${s.status}",
                                                bg = if (ok) NbElectricCyan else NbHotPink,
                                                fg = if (ok) NbInk else NbWhite,
                                            )
                                        }
                                    }
                                }
                                Spacer(Modifier.height(8.dp))
                                val isMemoExpanded = expandedMemoId == m.id
                                Row(
                                    horizontalArrangement = Arrangement.End,
                                    modifier = Modifier.fillMaxWidth(),
                                ) {
                                    NbButton(
                                        text = "⋯",
                                        onClick = {
                                            expandedMemoId = if (isMemoExpanded) null else m.id
                                        },
                                        bg = if (isMemoExpanded) NbInk else NbSlab,
                                        fg = if (isMemoExpanded) NbAcidLime else NbInk,
                                    )
                                }
                                if (isMemoExpanded) {
                                    Spacer(Modifier.height(6.dp))
                                    FlowRow(
                                        horizontalArrangement = Arrangement.spacedBy(6.dp),
                                        verticalArrangement = Arrangement.spacedBy(6.dp),
                                    ) {
                                        NbButton(
                                            text = "发到 X",
                                            onClick = {
                                                expandedMemoId = null
                                                runAction("已发 X") { api.syndicateMemo(m.id, "x") }
                                            },
                                            bg = NbAcidLime,
                                        )
                                        NbButton(
                                            text = "发到 B站",
                                            onClick = {
                                                expandedMemoId = null
                                                runAction("已发 B站") { api.syndicateMemo(m.id, "bilibili") }
                                            },
                                            bg = NbAcidLime,
                                        )
                                        NbButton(
                                            text = "发到 网易云",
                                            onClick = {
                                                expandedMemoId = null
                                                runAction("已发 网易云") { api.syndicateMemo(m.id, "netease") }
                                            },
                                            bg = NbAcidLime,
                                        )
                                        NbButton(
                                            text = "删除",
                                            onClick = {
                                                expandedMemoId = null
                                                runAction("已删除") { api.deleteMemo(m.id) }
                                            },
                                            bg = NbSlab,
                                            fg = NbMuted,
                                        )
                                    }
                                }
                            }
                        }
                    }
                }

                else -> {
                    LazyColumn(
                        contentPadding = PaddingValues(12.dp),
                        verticalArrangement = Arrangement.spacedBy(12.dp),
                        modifier = Modifier.fillMaxSize(),
                    ) {
                        item {
                            NbCard(bg = NbPaper) {
                                Text("服务器连接", fontWeight = FontWeight.Black, fontSize = 16.sp, color = NbInk)
                                Spacer(Modifier.height(8.dp))
                                OutlinedTextField(
                                    value = serverUrl,
                                    onValueChange = { serverUrl = it },
                                    label = { Text("后端地址 (如 http://192.168.1.10:3456)") },
                                    singleLine = true,
                                    shape = RectangleShape,
                                    colors = fieldColors,
                                    modifier = Modifier.fillMaxWidth(),
                                )
                                Spacer(Modifier.height(8.dp))
                                OutlinedTextField(
                                    value = authToken,
                                    onValueChange = { authToken = it },
                                    label = { Text("AUTH_TOKEN (可选)") },
                                    singleLine = true,
                                    shape = RectangleShape,
                                    colors = fieldColors,
                                    modifier = Modifier.fillMaxWidth(),
                                )
                                Spacer(Modifier.height(10.dp))
                                Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                                    NbButton(
                                        text = "保存并测试连接",
                                        onClick = {
                                            prefs.serverUrl = serverUrl
                                            prefs.authToken = authToken
                                            scope.launch {
                                                syncAll()
                                                if (online) showToast("✅ 连接成功")
                                            }
                                        },
                                        bg = NbAcidLime,
                                    )
                                    NbButton(
                                        text = "打开 /admin ↗",
                                        onClick = {
                                            val adminUrl = "${prefs.serverUrl.trimEnd('/')}/admin"
                                            context.startActivity(Intent(Intent.ACTION_VIEW, Uri.parse(adminUrl)))
                                        },
                                        bg = NbElectricCyan,
                                    )
                                }
                            }
                        }

                        item {
                            NbCard(bg = NbPaper) {
                                Row(
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.SpaceBetween,
                                    modifier = Modifier.fillMaxWidth(),
                                ) {
                                    Column(modifier = Modifier.weight(1f)) {
                                        Text("后台常驻通知轮询", fontWeight = FontWeight.Black, color = NbInk)
                                        Text(
                                            "每 15 分钟唤醒拉取到期 TODO 并弹出锁屏操作通知",
                                            fontSize = 12.sp,
                                            color = NbMuted,
                                        )
                                    }
                                    Switch(
                                        checked = bgNotify,
                                        onCheckedChange = { enabled ->
                                            bgNotify = enabled
                                            prefs.bgNotifyEnabled = enabled
                                            if (enabled) {
                                                TodoReminderWorker.schedulePeriodic(context)
                                                TodoReminderWorker.runOnceNow(context)
                                            } else {
                                                TodoReminderWorker.cancelPeriodic(context)
                                            }
                                        },
                                    )
                                }
                            }
                        }

                        item {
                            NbCard(bg = NbPaper) {
                                Text("多端提醒通道状态", fontWeight = FontWeight.Black, color = NbInk)
                                Spacer(Modifier.height(8.dp))
                                FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                                    NbBadge(
                                        text = "钉钉: ${if (channelsSummary.dingtalkEnabled) "已开" else "未开"}",
                                        bg = if (channelsSummary.dingtalkEnabled) NbAcidLime else NbSlab,
                                    )
                                    NbBadge(
                                        text = "邮箱: ${if (channelsSummary.emailEnabled) "已开" else "未开"}",
                                        bg = if (channelsSummary.emailEnabled) NbAcidLime else NbSlab,
                                    )
                                    NbBadge(
                                        text = "微信: ${if (channelsSummary.wechatEnabled) "已开" else "未开"}",
                                        bg = if (channelsSummary.wechatEnabled) NbAcidLime else NbSlab,
                                    )
                                }
                            }
                        }
                    }
                }
            }
        }

        // Fixed Thumb-Zone Bottom Bar
        Row(
            horizontalArrangement = Arrangement.spacedBy(8.dp),
            modifier = Modifier
                .fillMaxWidth()
                .background(NbPaper)
                .border(BorderStroke(2.dp, NbInk), RectangleShape)
                .navigationBarsPadding()
                .padding(horizontal = 10.dp, vertical = 8.dp),
        ) {
            NbButton(
                text = "☑ 眼前 (${todos.size})",
                onClick = { activeTab = 0 },
                bg = if (activeTab == 0) NbAcidLime else NbPaper,
                modifier = Modifier.weight(1f),
                paddingVertical = 10.dp,
            )
            NbButton(
                text = "✎ 随手记 (${memos.size})",
                onClick = { activeTab = 1 },
                bg = if (activeTab == 1) NbAcidLime else NbPaper,
                modifier = Modifier.weight(1f),
                paddingVertical = 10.dp,
            )
            NbButton(
                text = "⚙ 设置",
                onClick = { activeTab = 2 },
                bg = if (activeTab == 2) NbElectricCyan else NbPaper,
                modifier = Modifier.weight(0.8f),
                paddingVertical = 10.dp,
            )
        }
    }

    nextRoundTarget?.let { target ->
        val currentRound = if (target.round > 0) target.round else 1
        val parsedCustom = TimeFormat.parseCustomIntervalMin(nextRoundCustom)
        val effectiveMin = parsedCustom ?: nextRoundAfterMin
        val presets = listOf(
            60 to "1H",
            120 to "2H",
            360 to "6H",
            1440 to "1D",
            4320 to "3D",
        )
        AlertDialog(
            onDismissRequest = { nextRoundTarget = null },
            containerColor = NbPaper,
            shape = RectangleShape,
            title = {
                Column {
                    Text(
                        "⏭ 第 $currentRound 步 → 第 ${currentRound + 1} 步",
                        color = NbInk,
                        fontWeight = FontWeight.Black,
                        fontSize = 16.sp,
                    )
                    Spacer(Modifier.height(4.dp))
                    Text(
                        target.title,
                        color = NbInk,
                        fontSize = 13.sp,
                        fontWeight = FontWeight.Bold,
                    )
                }
            },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                    OutlinedTextField(
                        value = nextRoundNote,
                        onValueChange = { nextRoundNote = it },
                        placeholder = { Text("这一步进展/卡点（如：已发消息让同事处理）") },
                        singleLine = true,
                        modifier = Modifier.fillMaxWidth(),
                        colors = OutlinedTextFieldDefaults.colors(
                            focusedBorderColor = NbInk,
                            unfocusedBorderColor = NbInk,
                            focusedContainerColor = NbWhite,
                            unfocusedContainerColor = NbWhite,
                        ),
                    )
                    Text(
                        "多久后再提醒你轮询/跟进？",
                        color = NbInk,
                        fontSize = 12.sp,
                        fontWeight = FontWeight.Bold,
                    )
                    FlowRow(
                        horizontalArrangement = Arrangement.spacedBy(6.dp),
                        verticalArrangement = Arrangement.spacedBy(6.dp),
                    ) {
                        presets.forEach { (mins, label) ->
                            val selected = parsedCustom == null && nextRoundAfterMin == mins
                            NbButton(
                                text = label,
                                onClick = {
                                    nextRoundAfterMin = mins
                                    nextRoundCustom = ""
                                },
                                bg = if (selected) NbElectricCyan else NbWhite,
                            )
                        }
                    }
                    OutlinedTextField(
                        value = nextRoundCustom,
                        onValueChange = { nextRoundCustom = it },
                        placeholder = { Text("自定义时长，如 3h / 90m / 2d") },
                        singleLine = true,
                        modifier = Modifier.fillMaxWidth(),
                        colors = OutlinedTextFieldDefaults.colors(
                            focusedBorderColor = NbInk,
                            unfocusedBorderColor = NbInk,
                            focusedContainerColor = NbWhite,
                            unfocusedContainerColor = NbWhite,
                        ),
                    )
                    Text(
                        "将于 ${TimeFormat.formatIntervalShort(effectiveMin)} 后提醒",
                        color = NbInk,
                        fontSize = 12.sp,
                        fontWeight = FontWeight.Black,
                    )
                }
            },
            confirmButton = {
                NbButton(
                    text = "✓ 进入下一步",
                    onClick = {
                        val noteToSend = nextRoundNote.trim()
                        val minsToSend = effectiveMin
                        nextRoundTarget = null
                        runAction("已进入第 ${currentRound + 1} 步（${TimeFormat.formatIntervalShort(minsToSend)} 后提醒）") {
                            api.nextRoundTodo(target.id, noteToSend, minsToSend)
                        }
                    },
                    bg = NbAcidLime,
                )
            },
            dismissButton = {
                NbButton(
                    text = "取消",
                    onClick = { nextRoundTarget = null },
                    bg = NbWhite,
                )
            },
        )
    }

    editTarget?.let { target ->
        val hasEditDue = editDueAt != null && editDueAt!! > 0L
        val effEditUrgent = hasEditDue || editUrgent
        val qHint = when {
            editImportant && effEditUrgent -> "🔥 立刻干 (Q1)"
            editImportant && !effEditUrgent -> "🎯 稳步推 (Q2)"
            !editImportant && effEditUrgent -> "⚡ 速清 (Q3)"
            else -> "🧊 佛系 (Q4 · 自动退避)"
        }
        AlertDialog(
            onDismissRequest = { editTarget = null },
            containerColor = NbPaper,
            shape = RectangleShape,
            title = {
                Column {
                    Text(
                        "✎ 编辑待办",
                        color = NbInk,
                        fontWeight = FontWeight.Black,
                        fontSize = 16.sp,
                    )
                    Spacer(Modifier.height(2.dp))
                    Text(
                        qHint,
                        color = NbMuted,
                        fontSize = 12.sp,
                        fontWeight = FontWeight.Bold,
                    )
                }
            },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                    OutlinedTextField(
                        value = editTitle,
                        onValueChange = { editTitle = it },
                        placeholder = { Text("待办标题") },
                        singleLine = true,
                        modifier = Modifier.fillMaxWidth(),
                        colors = OutlinedTextFieldDefaults.colors(
                            focusedBorderColor = NbInk,
                            unfocusedBorderColor = NbInk,
                            focusedContainerColor = NbWhite,
                            unfocusedContainerColor = NbWhite,
                        ),
                    )
                    FlowRow(
                        horizontalArrangement = Arrangement.spacedBy(6.dp),
                        verticalArrangement = Arrangement.spacedBy(6.dp),
                    ) {
                        NbButton(
                            text = "重要标记",
                            onClick = { editImportant = !editImportant },
                            bg = if (editImportant) NbAcidLime else NbWhite,
                            fg = NbInk,
                        )
                        NbButton(
                            text = if (hasEditDue) "紧急(截止)" else "紧急标记",
                            onClick = {
                                if (hasEditDue) {
                                    showToast("带截止日期的待办自动视为紧急")
                                } else {
                                    editUrgent = !editUrgent
                                }
                            },
                            bg = if (effEditUrgent) NbHotPink else NbWhite,
                            fg = if (effEditUrgent) NbWhite else NbInk,
                        )
                        NbButton(
                            text = if (hasEditDue) "⏰ ${formatDueShort(editDueAt!!)} ✕" else "📅 截止日期",
                            onClick = {
                                if (hasEditDue) {
                                    editDueAt = null
                                } else {
                                    val cal = Calendar.getInstance()
                                    DatePickerDialog(
                                        context,
                                        { _, y, m, d ->
                                            val picked = Calendar.getInstance().apply {
                                                set(y, m, d, 23, 59, 59)
                                                set(Calendar.MILLISECOND, 0)
                                            }
                                            editDueAt = picked.timeInMillis
                                            editUrgent = true
                                        },
                                        cal.get(Calendar.YEAR),
                                        cal.get(Calendar.MONTH),
                                        cal.get(Calendar.DAY_OF_MONTH),
                                    ).show()
                                }
                            },
                            bg = if (hasEditDue) NbTangerine else NbSlab,
                            fg = NbInk,
                        )
                    }
                }
            },
            confirmButton = {
                NbButton(
                    text = "✓ 保存",
                    onClick = {
                        val clean = editTitle.trim()
                        if (clean.isEmpty()) {
                            showToast("待办标题不能为空")
                            return@NbButton
                        }
                        val imp = editImportant
                        val urg = effEditUrgent
                        val due = editDueAt
                        editTarget = null
                        runAction("已保存修改") {
                            api.updateTodo(
                                id = target.id,
                                title = clean,
                                isImportant = imp,
                                isUrgent = urg,
                                dueAt = due,
                                clearDueAt = due == null,
                            )
                        }
                    },
                    bg = NbAcidLime,
                )
            },
            dismissButton = {
                Row(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                    NbButton(
                        text = "删除",
                        onClick = {
                            editTarget = null
                            runAction("已删除") { api.deleteTodo(target.id) }
                        },
                        bg = NbHotPink,
                        fg = NbWhite,
                    )
                    NbButton(
                        text = "取消",
                        onClick = { editTarget = null },
                        bg = NbWhite,
                    )
                }
            },
        )
    }
}
