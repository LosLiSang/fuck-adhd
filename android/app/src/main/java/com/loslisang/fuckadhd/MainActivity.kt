package com.loslisang.fuckadhd

import android.Manifest
import android.content.Intent
import android.content.pm.PackageManager
import android.net.Uri
import android.os.Build
import android.os.Bundle
import android.os.VibrationEffect
import android.os.Vibrator
import androidx.activity.ComponentActivity
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.compose.setContent
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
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
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontFamily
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

class MainActivity : ComponentActivity() {
    private val incomingShareState = mutableStateOf<String?>(null)

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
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
    var selectedInterval by remember { mutableIntStateOf(15) }
    var customIntervalText by remember { mutableStateOf("") }
    var selectedBackoff by remember { mutableStateOf(false) }

    var sprintTodoId by remember { mutableStateOf<Long?>(null) }
    var sprintTitle by remember { mutableStateOf("") }
    var sprintRemainSec by remember { mutableIntStateOf(0) }

    var nextRoundTarget by remember { mutableStateOf<TodoItem?>(null) }
    var nextRoundNote by remember { mutableStateOf("") }
    var nextRoundAfterMin by remember { mutableIntStateOf(120) }
    var nextRoundCustom by remember { mutableStateOf("") }

    var memoDraft by remember { mutableStateOf(prefs.draftMemo) }
    var memoSearch by remember { mutableStateOf("") }

    var showIntervalPicker by remember { mutableStateOf(false) }
    var expandedTodoId by remember { mutableStateOf<Long?>(null) }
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
            if (sprintTodoId != null) {
                if (sprintRemainSec <= 1) {
                    sprintTodoId = null
                    sprintRemainSec = 0
                    vibrate(250L)
                    showToast("🎉 前 60 秒已突破！顺势做完或点完成")
                } else {
                    sprintRemainSec -= 1
                }
            }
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
                Box(
                    contentAlignment = Alignment.Center,
                    modifier = Modifier
                        .size(32.dp)
                        .background(NbInk)
                        .border(2.dp, NbInk),
                ) {
                    Text(
                        "FA",
                        color = NbAcidLime,
                        fontWeight = FontWeight.Black,
                        fontSize = 14.sp,
                        fontFamily = FontFamily.Monospace,
                    )
                }
                Spacer(Modifier.width(10.dp))
                Text(
                    "FUCK-ADHD",
                    color = NbInk,
                    fontWeight = FontWeight.Black,
                    fontSize = 18.sp,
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

        // 60s Micro-Sprint Banner
        if (sprintTodoId != null) {
            val sId = sprintTodoId!!
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.SpaceBetween,
                modifier = Modifier
                    .fillMaxWidth()
                    .background(NbAcidLime)
                    .border(2.dp, NbInk)
                    .padding(horizontal = 12.dp, vertical = 8.dp),
            ) {
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    modifier = Modifier.weight(1f),
                ) {
                    NbBadge(
                        text = "00:%02d".format(sprintRemainSec),
                        bg = NbInk,
                        fg = NbAcidLime,
                    )
                    Spacer(Modifier.width(8.dp))
                    Text(
                        text = "🚀 $sprintTitle",
                        color = NbInk,
                        fontWeight = FontWeight.Black,
                        fontSize = 13.sp,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                }
                Spacer(Modifier.width(6.dp))
                NbButton(
                    text = "✓ 搞定",
                    onClick = {
                        sprintTodoId = null
                        runAction("✓ 已完成") { api.completeTodo(sId) }
                    },
                    bg = NbPaper,
                )
                Spacer(Modifier.width(4.dp))
                NbButton(
                    text = "✕",
                    onClick = { sprintTodoId = null },
                    bg = NbWhite,
                )
            }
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
                    val presets = listOf(
                        15 to "15M",
                        60 to "1H",
                        360 to "6H",
                        1440 to "1D",
                        4320 to "3D",
                        0 to "不提醒",
                    )
                    LazyColumn(
                        contentPadding = PaddingValues(12.dp),
                        verticalArrangement = Arrangement.spacedBy(10.dp),
                        modifier = Modifier.fillMaxSize(),
                    ) {
                        item {
                            NbCard(bg = NbPaper) {
                                Row(
                                    verticalAlignment = Alignment.CenterVertically,
                                    modifier = Modifier.fillMaxWidth(),
                                ) {
                                    OutlinedTextField(
                                        value = todoDraft,
                                        onValueChange = { todoDraft = it },
                                        placeholder = { Text("眼下只盯 1~3 件…") },
                                        singleLine = true,
                                        shape = RectangleShape,
                                        colors = fieldColors,
                                        modifier = Modifier.weight(1f),
                                    )
                                    Spacer(Modifier.width(8.dp))
                                    NbButton(
                                        text = "添加",
                                        onClick = {
                                            val clean = todoDraft.trim()
                                            if (clean.isEmpty()) return@NbButton
                                            val effective = TimeFormat.parseCustomIntervalMin(customIntervalText)
                                                ?: selectedInterval
                                            todoDraft = ""
                                            runAction("已钉住") { api.createTodo(clean, effective, selectedBackoff) }
                                        },
                                        bg = NbAcidLime,
                                        paddingVertical = 14.dp,
                                    )
                                }
                                Spacer(Modifier.height(8.dp))
                                val backoffTag = if (selectedInterval > 0 && selectedBackoff) " · 退避" else ""
                                NbButton(
                                    text = "${if (selectedInterval == 0) "提醒：不提醒" else "提醒：每 ${TimeFormat.formatIntervalShort(selectedInterval)}$backoffTag"} ${if (showIntervalPicker) "▴" else "▾"}",
                                    onClick = { showIntervalPicker = !showIntervalPicker },
                                    bg = NbSlab,
                                    paddingHorizontal = 10.dp,
                                    paddingVertical = 6.dp,
                                )
                                if (showIntervalPicker) {
                                    Spacer(Modifier.height(8.dp))
                                    FlowRow(
                                        horizontalArrangement = Arrangement.spacedBy(6.dp),
                                        verticalArrangement = Arrangement.spacedBy(6.dp),
                                    ) {
                                        presets.forEach { (mins, label) ->
                                            val active = customIntervalText.isBlank() && selectedInterval == mins
                                            NbButton(
                                                text = label,
                                                onClick = {
                                                    selectedInterval = mins
                                                    customIntervalText = ""
                                                    showIntervalPicker = false
                                                },
                                                bg = if (active) NbInk else NbSlab,
                                                fg = if (active) NbAcidLime else NbInk,
                                                paddingHorizontal = 8.dp,
                                                paddingVertical = 5.dp,
                                            )
                                        }
                                        NbButton(
                                            text = if (selectedBackoff) "指数退避：开" else "指数退避：关",
                                            onClick = { selectedBackoff = !selectedBackoff },
                                            bg = if (selectedBackoff) NbElectricCyan else NbPaper,
                                            fg = NbInk,
                                            paddingHorizontal = 8.dp,
                                            paddingVertical = 5.dp,
                                        )
                                    }
                                    Spacer(Modifier.height(6.dp))
                                    OutlinedTextField(
                                        value = customIntervalText,
                                        onValueChange = {
                                            customIntervalText = it
                                            TimeFormat.parseCustomIntervalMin(it)?.let { parsed ->
                                                selectedInterval = parsed
                                            }
                                        },
                                        placeholder = { Text("自定义: 如 45m / 2h / 2天") },
                                        singleLine = true,
                                        shape = RectangleShape,
                                        colors = fieldColors,
                                        modifier = Modifier.fillMaxWidth(),
                                    )
                                }
                            }
                        }

                        if (todos.isEmpty()) {
                            item {
                                NbCard(bg = NbPaper) {
                                    Text(
                                        "眼下没有挂着的 TODO 🎉",
                                        fontWeight = FontWeight.Bold,
                                        color = NbMuted,
                                    )
                                }
                            }
                        } else {
                            items(todos, key = { it.id }) { t ->
                                val cd = TimeFormat.formatCountdown(t.nextRemindAt, t.remindIntervalMin, nowMs)
                                NbCard(
                                    bg = NbPaper,
                                    borderColor = if (cd.urgent) NbHotPink else NbInk,
                                    borderWidth = if (cd.urgent) 3.dp else 2.dp,
                                ) {
                                    Text(
                                        t.title,
                                        color = NbInk,
                                        fontWeight = FontWeight.Black,
                                        fontSize = 16.sp,
                                    )
                                    Spacer(Modifier.height(6.dp))
                                    Row(
                                        verticalAlignment = Alignment.CenterVertically,
                                        horizontalArrangement = Arrangement.spacedBy(6.dp),
                                    ) {
                                        if (t.round > 1) {
                                            NbBadge(
                                                text = "R${t.round}",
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
                                            "↪ 上回合：${t.stageNote}",
                                            color = NbInk,
                                            fontSize = 12.sp,
                                            fontWeight = FontWeight.Bold,
                                        )
                                    }
                                    Spacer(Modifier.height(8.dp))
                                    val isExpanded = expandedTodoId == t.id
                                    FlowRow(
                                        horizontalArrangement = Arrangement.spacedBy(6.dp),
                                        verticalArrangement = Arrangement.spacedBy(6.dp),
                                    ) {
                                        NbButton(
                                            text = "✓ 完成",
                                            onClick = {
                                                expandedTodoId = null
                                                runAction("✓ 已完成") { api.completeTodo(t.id) }
                                            },
                                            bg = NbAcidLime,
                                        )
                                        NbButton(
                                            text = "下回合",
                                            onClick = {
                                                vibrate(30L)
                                                expandedTodoId = null
                                                nextRoundTarget = t
                                                nextRoundNote = ""
                                                nextRoundAfterMin = 120
                                                nextRoundCustom = ""
                                            },
                                            bg = NbPaper,
                                        )
                                        NbButton(
                                            text = "⋯",
                                            onClick = {
                                                expandedTodoId = if (isExpanded) null else t.id
                                            },
                                            bg = if (isExpanded) NbInk else NbSlab,
                                            fg = if (isExpanded) NbAcidLime else NbInk,
                                        )
                                    }
                                    if (isExpanded) {
                                        Spacer(Modifier.height(6.dp))
                                        FlowRow(
                                            horizontalArrangement = Arrangement.spacedBy(6.dp),
                                            verticalArrangement = Arrangement.spacedBy(6.dp),
                                        ) {
                                            NbButton(
                                                text = "先干 60 秒",
                                                onClick = {
                                                    vibrate(60L)
                                                    expandedTodoId = null
                                                    sprintTodoId = t.id
                                                    sprintTitle = t.title
                                                    sprintRemainSec = 60
                                                },
                                                bg = NbElectricCyan,
                                            )
                                            NbButton(
                                                text = "延后 15m",
                                                onClick = {
                                                    expandedTodoId = null
                                                    runAction("已延后 15m") { api.snoozeTodo(t.id, 15) }
                                                },
                                                bg = NbPaper,
                                            )
                                            NbButton(
                                                text = "立即轰炸",
                                                onClick = {
                                                    expandedTodoId = null
                                                    runAction("🔥 已触发 Lv.3 轰炸") { api.bombTodo(t.id) }
                                                },
                                                bg = NbTangerine,
                                            )
                                            NbButton(
                                                text = "删除",
                                                onClick = {
                                                    expandedTodoId = null
                                                    runAction("已删除") { api.deleteTodo(t.id) }
                                                },
                                                bg = NbSlab,
                                                fg = NbMuted,
                                            )
                                        }
                                        Spacer(Modifier.height(6.dp))
                                        FlowRow(
                                            horizontalArrangement = Arrangement.spacedBy(6.dp),
                                            verticalArrangement = Arrangement.spacedBy(6.dp),
                                        ) {
                                            presets.forEach { (mins, label) ->
                                                val active = t.remindIntervalMin == mins
                                                NbButton(
                                                    text = label,
                                                    onClick = {
                                                        runAction("已更新提醒周期") {
                                                            api.updateTodoSchedule(t.id, remindIntervalMin = mins)
                                                        }
                                                    },
                                                    bg = if (active) NbInk else NbPaper,
                                                    fg = if (active) NbAcidLime else NbInk,
                                                    paddingHorizontal = 7.dp,
                                                    paddingVertical = 4.dp,
                                                )
                                            }
                                            NbButton(
                                                text = if (t.backoffEnabled) "指数退避：开" else "指数退避：关",
                                                onClick = {
                                                    runAction("已切换指数退避") {
                                                        api.updateTodoSchedule(t.id, backoffEnabled = !t.backoffEnabled)
                                                    }
                                                },
                                                bg = if (t.backoffEnabled) NbElectricCyan else NbPaper,
                                                fg = NbInk,
                                                paddingHorizontal = 8.dp,
                                                paddingVertical = 4.dp,
                                            )
                                        }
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
                                Text("多端轰炸通道状态", fontWeight = FontWeight.Black, color = NbInk)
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
                        "⏭ 第 $currentRound 回合 → 第 ${currentRound + 1} 回合",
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
                        placeholder = { Text("本阶段卡点/进展（如：已发消息让同事处理）") },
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
                    text = "✓ 进入第 ${currentRound + 1} 回合",
                    onClick = {
                        val noteToSend = nextRoundNote.trim()
                        val minsToSend = effectiveMin
                        nextRoundTarget = null
                        runAction("已进入第 ${currentRound + 1} 回合（${TimeFormat.formatIntervalShort(minsToSend)} 后提醒）") {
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
}
