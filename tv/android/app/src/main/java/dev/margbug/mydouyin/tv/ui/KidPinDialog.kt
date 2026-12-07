package dev.margbug.mydouyin.tv.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.unit.dp
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import androidx.tv.material3.MaterialTheme
import androidx.tv.material3.Text
import dev.margbug.mydouyin.tv.ui.theme.LocalAccent
import dev.margbug.mydouyin.tv.ui.theme.TvColors

/** 家长锁 PIN 弹窗：退出儿童模式或进入设置时验证。 */
@Composable
fun KidPinDialog(vm: AppViewModel) {
    val purpose = vm.kidPinDialog ?: return
    val title = if (purpose == "setpin") "设置家长 PIN" else "家长验证"
    val tip = when (purpose) {
        "exit" -> "退出儿童模式需要 PIN"
        "setpin" -> "输入 4-6 位数字，只在本机保存摘要"
        else -> "进入设置需要 PIN"
    }
    Dialog(onDismissRequest = vm::kidCancelPin, properties = DialogProperties(usePlatformDefaultWidth = false)) {
        Column(
            Modifier.widthIn(max = 560.dp).background(TvColors.surface, RoundedCornerShape(20.dp)).padding(28.dp),
            horizontalAlignment = Alignment.CenterHorizontally,
            verticalArrangement = Arrangement.spacedBy(16.dp),
        ) {
            Text(title, style = MaterialTheme.typography.headlineSmall, color = TvColors.text)
            Text(tip, style = MaterialTheme.typography.bodySmall, color = TvColors.textDim)
            BasicTextField(
                value = vm.kidPinInput,
                onValueChange = { vm.kidPinInput = it.filter { c -> c.isDigit() }.take(6) },
                modifier = Modifier.width(280.dp).background(TvColors.surfaceHigh, RoundedCornerShape(10.dp)).padding(12.dp),
                singleLine = true,
                visualTransformation = PasswordVisualTransformation(),
                textStyle = MaterialTheme.typography.bodyLarge.copy(color = TvColors.text),
                cursorBrush = SolidColor(LocalAccent.current),
                keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.NumberPassword, imeAction = ImeAction.Done),
                keyboardActions = KeyboardActions(onDone = { vm.kidSubmitPin() }),
                decorationBox = { field ->
                    Box(contentAlignment = Alignment.CenterStart) {
                        if (vm.kidPinInput.isEmpty()) Text("输入 4-6 位 PIN", color = TvColors.textDim, style = MaterialTheme.typography.bodyLarge)
                        field()
                    }
                },
            )
            if (vm.kidPinError.isNotEmpty()) Text(vm.kidPinError, color = Color(0xFFFF6B6B), style = MaterialTheme.typography.bodySmall)
            Row(horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                PillButton("取消", vm::kidCancelPin)
                PillButton("确定", vm::kidSubmitPin, selected = true)
            }
        }
    }
}
