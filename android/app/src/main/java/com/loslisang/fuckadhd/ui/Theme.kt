package com.loslisang.fuckadhd.ui

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.RectangleShape
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.TextUnit
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp

val NbPaper = Color(0xFFFFFFFF)
val NbSlab = Color(0xFFF5F4EF)
val NbInk = Color(0xFF161614)
val NbMuted = Color(0xFF6E6D66)
val NbAcidLime = Color(0xFFCCFF00)
val NbElectricCyan = Color(0xFF00D9FF)
val NbHotPink = Color(0xFFFF006E)
val NbTangerine = Color(0xFFFF9500)
val NbWhite = Color(0xFFFFFFFF)

@Composable
fun NbCard(
    modifier: Modifier = Modifier,
    bg: Color = NbPaper,
    borderColor: Color = NbInk,
    borderWidth: Dp = 2.dp,
    padding: PaddingValues = PaddingValues(12.dp),
    content: @Composable ColumnScope.() -> Unit,
) {
    Column(
        modifier = modifier
            .background(bg, RectangleShape)
            .border(BorderStroke(borderWidth, borderColor), RectangleShape)
            .padding(padding),
        content = content,
    )
}

@Composable
fun NbButton(
    text: String,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    bg: Color = NbPaper,
    fg: Color = NbInk,
    borderColor: Color = NbInk,
    fontSize: TextUnit = 12.sp,
    paddingHorizontal: Dp = 10.dp,
    paddingVertical: Dp = 8.dp,
) {
    Box(
        contentAlignment = Alignment.Center,
        modifier = modifier
            .background(bg, RectangleShape)
            .border(BorderStroke(2.dp, borderColor), RectangleShape)
            .clickable(onClick = onClick)
            .padding(horizontal = paddingHorizontal, vertical = paddingVertical),
    ) {
        Text(
            text = text,
            color = fg,
            fontSize = fontSize,
            fontWeight = FontWeight.Black,
            fontFamily = FontFamily.Monospace,
            maxLines = 1,
        )
    }
}

@Composable
fun NbBadge(
    text: String,
    bg: Color = NbSlab,
    fg: Color = NbInk,
    modifier: Modifier = Modifier,
) {
    Box(
        modifier = modifier
            .background(bg, RectangleShape)
            .border(1.5.dp, NbInk, RectangleShape)
            .padding(horizontal = 6.dp, vertical = 2.dp),
    ) {
        Text(
            text = text,
            color = fg,
            fontSize = 11.sp,
            fontWeight = FontWeight.Bold,
            fontFamily = FontFamily.Monospace,
        )
    }
}
