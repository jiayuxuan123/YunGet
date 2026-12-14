/*
 * YunGet - 网盘分享链接解析与高速下载的 Android 应用
 * 本文件取自上游 YunX (https://github.com/CYQawa/YunX)
 * Copyright (C) 2026 CYQawa
 *
 * This program is free software: you can redistribute it and/or modify
 * it under the terms of the GNU Affero General Public License as published by
 * the Free Software Foundation, either version 3 of the License, or
 * (at your option) any later version.
 *
 * This program is distributed in the hope that it will be useful,
 * but WITHOUT ANY WARRANTY; without even the implied warranty of
 * MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
 * GNU Affero General Public License for more details.
 *
 * You should have received a copy of the GNU Affero General Public License
 * along with this program.  If not, see <https://www.gnu.org/licenses/>.
 */

package com.yunget.app.ui.components

import androidx.compose.foundation.basicMarquee
import androidx.compose.foundation.MarqueeAnimationMode
import androidx.compose.foundation.focusable
import androidx.compose.material3.LocalTextStyle
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import com.yunget.app.ui.theme.ThemeController

/** 多行模式下文件名最多显示的行数（再多会把行撑得很高，反而更难扫读） */
private const val FILE_NAME_MAX_LINES = 3

/**
 * 文件名文本：跟随「主题与外观 → 文件名显示」设置。
 * - 跑马灯模式（默认）：单行，获得焦点时滚动；静止列表不持续重绘；
 * - 多行模式：最多 [maxLines] 行折行显示，仍放不下才用省略号截断。
 *
 * 展示文件名的地方统一用它（解析页 / 七个网盘页 / 转存另存弹窗 / 下载列表 / 主页快捷方式），
 * 这样设置一处生效全局；调用处不要再自己写 maxLines / overflow。
 *
 * @param maxLines 多行模式下的最大行数（跑马灯模式恒为 1 行）
 * @param textAlign 文本对齐；跑马灯模式也生效（如主页快捷方式网格要求居中）
 */
@Composable
fun FileNameText(
    text: String,
    modifier: Modifier = Modifier,
    style: TextStyle = LocalTextStyle.current,
    color: Color = Color.Unspecified,
    fontWeight: FontWeight? = null,
    maxLines: Int = FILE_NAME_MAX_LINES,
    textAlign: TextAlign? = null
) {
    if (ThemeController.fileNameMultiLine) {
        Text(
            text = text,
            modifier = modifier,
            style = style,
            color = color,
            fontWeight = fontWeight,
            maxLines = maxLines,
            overflow = TextOverflow.Ellipsis,
            textAlign = textAlign
        )
    } else {
        // 仅在获焦且允许动效时开启跑马灯，静止/未聚焦状态使用省略号避免半字硬裁剪
        var focused by remember { mutableStateOf(false) }
        val marqueeActive = focused && ThemeController.motionLevel != 2
        Text(
            text = text,
            modifier = if (ThemeController.motionLevel == 2) modifier else modifier
                .onFocusChanged { focused = it.isFocused }
                .then(
                    if (marqueeActive) Modifier.basicMarquee(animationMode = MarqueeAnimationMode.WhileFocused)
                    else Modifier
                )
                .focusable(),
            style = style,
            color = color,
            fontWeight = fontWeight,
            maxLines = 1,
            overflow = if (marqueeActive) TextOverflow.Clip else TextOverflow.Ellipsis,
            textAlign = textAlign
        )
    }
}
