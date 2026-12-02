package com.yunget.app.ui.login

import android.content.Intent
import android.net.Uri
import androidx.activity.compose.BackHandler
import com.yunget.app.ui.SnackbarController
import com.yunget.app.ui.rememberGlobalSnackbarHostState
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.outlined.Lock
import androidx.compose.material.icons.outlined.Phone
import androidx.compose.material.icons.outlined.Shield
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.unit.dp
import com.yunget.app.data.network.XunleiLoginStep
import com.yunget.app.ui.viewmodel.XunleiAccountViewModel
import androidx.compose.material3.Button
import androidx.compose.material3.IconButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.TextButton
import androidx.compose.material3.TopAppBar

/**
 * 迅雷网盘登录页：账号+密码登录，触发风控时切换短信验证码流程。
 * 步骤：账号密码 →（需要时）发送短信 → 输入验证码 → 完成。
 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun XunleiLoginScreen(
    viewModel: XunleiAccountViewModel,
    onBack: () -> Unit,
    onSaved: () -> Unit,
    onVerify: (url: String, deviceId: String) -> Unit = { _, _ -> },
    addNew: Boolean = false,
) {
    val context = LocalContext.current
    val step = viewModel.loginStep
    val error = viewModel.loginError
    val smsSent = viewModel.smsSent
    LaunchedEffect(addNew) { viewModel.changeLoginMode(addNew) }
    val allAccounts by viewModel.allAccounts.collectAsState()
    var existingCount by remember { mutableStateOf(allAccounts.size) }
    LaunchedEffect(Unit) {
        if (existingCount == 0) existingCount = allAccounts.size
    }
    val initialSuccessTick = remember { viewModel.loginSuccessTick }

    var username by rememberSaveable { mutableStateOf("") }
    var password by rememberSaveable { mutableStateOf("") }
    var smsCode by rememberSaveable { mutableStateOf("") }
    var isLoggingIn by remember { mutableStateOf(false) }
    var isSendingSms by remember { mutableStateOf(false) }
    var pendingSmsFeedback by remember { mutableStateOf(false) }
    var wasSmsSentBeforeRequest by remember { mutableStateOf(false) }
    var stepBeforeSmsRequest by remember { mutableStateOf<XunleiLoginStep?>(null) }

    // 登录错误提示
    LaunchedEffect(error) {
        error?.let {
            isLoggingIn = false
            isSendingSms = false
            pendingSmsFeedback = false
            SnackbarController.show(it)
            viewModel.consumeLoginError()
        }
    }
    // 登录成功后自动关闭登录页（仅当本次页面内触发新的登录成功事件时关闭）
    LaunchedEffect(viewModel.loginSuccessTick) {
        if (viewModel.loginSuccessTick > initialSuccessTick) {
            isLoggingIn = false
            isSendingSms = false
            pendingSmsFeedback = false
            onSaved()
        }
    }
    LaunchedEffect(step, viewModel.loginSuccessTick, error) {
        if (isLoggingIn && (viewModel.loginSuccessTick > initialSuccessTick || error != null || (step != null && step.needSms))) {
            isLoggingIn = false
        }
    }
    LaunchedEffect(smsSent, step, error) {
        if (isSendingSms) {
            if (error != null) {
                isSendingSms = false
                pendingSmsFeedback = false
            } else if ((!wasSmsSentBeforeRequest && smsSent) || (smsSent && step != stepBeforeSmsRequest)) {
                isSendingSms = false
                if (pendingSmsFeedback) {
                    pendingSmsFeedback = false
                    SnackbarController.show("验证码已发送")
                }
            }
        }
    }
    LaunchedEffect(isLoggingIn) {
        if (isLoggingIn) {
            kotlinx.coroutines.delay(20_000)
            isLoggingIn = false
        }
    }
    LaunchedEffect(isSendingSms) {
        if (isSendingSms) {
            kotlinx.coroutines.delay(15_000)
            isSendingSms = false
            pendingSmsFeedback = false
        }
    }

    BackHandler { onBack() }

    // 全局 Snackbar 宿主
    val snackbarHostState = rememberGlobalSnackbarHostState()

    Scaffold(
        snackbarHost = { SnackbarHost(snackbarHostState) },
        topBar = {
            TopAppBar(
                title = { Text("迅雷网盘登录", style = MaterialTheme.typography.titleLarge) },
                navigationIcon = {
                    IconButton(onClick = onBack) {
                        Icon(Icons.AutoMirrored.Filled.ArrowBack, contentDescription = "返回")
                    }
                },
                colors = TopAppBarDefaults.topAppBarColors(containerColor = MaterialTheme.colorScheme.surface)
            )
        }
    ) { innerPadding ->
        Column(
            modifier = Modifier
                .fillMaxSize()
                .padding(innerPadding)
        ) {
            Column(
                modifier = Modifier
                    .weight(1f)
                    .fillMaxWidth()
                    .verticalScroll(rememberScrollState())
                    .padding(24.dp),
                verticalArrangement = Arrangement.spacedBy(16.dp)
            ) {
            Text(
                text = if (step?.needSms == true) "短信验证" else "登录迅雷网盘",
                style = MaterialTheme.typography.headlineSmall,
                fontWeight = androidx.compose.ui.text.font.FontWeight.SemiBold
            )
            Text(
                text = if (step?.needSms == true) {
                    if (smsSent) "账号密码登录触发安全验证，验证码已发送至 ${username}"
                    else "账号密码登录触发安全验证，请点击下方「发送验证码」"
                } else {
                    "使用迅雷账号登录，支持解析与下载分享文件"
                },
                style = MaterialTheme.typography.bodyMedium,
                color = MaterialTheme.colorScheme.onSurfaceVariant
            )

            if (step == null || !step.needSms) {
                OutlinedTextField(
                    value = username,
                    onValueChange = { username = it },
                    modifier = Modifier.fillMaxWidth(),
                    label = { Text("手机号 / 邮箱") },
                    leadingIcon = { Icon(Icons.Outlined.Phone, contentDescription = null) },
                    singleLine = true,
                    shape = MaterialTheme.shapes.large
                )
                OutlinedTextField(
                    value = password,
                    onValueChange = { password = it },
                    modifier = Modifier.fillMaxWidth(),
                    label = { Text("密码") },
                    leadingIcon = { Icon(Icons.Outlined.Lock, contentDescription = null) },
                    visualTransformation = PasswordVisualTransformation(),
                    keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Password),
                    singleLine = true,
                    shape = MaterialTheme.shapes.large
                )
                Button(
                    onClick = {
                        if (!isLoggingIn) {
                            isLoggingIn = true
                            viewModel.login(username, password)
                        }
                    },
                    modifier = Modifier.fillMaxWidth().height(48.dp),
                    enabled = username.isNotBlank() && password.isNotBlank() && !isLoggingIn
                ) { Text(if (isLoggingIn) "登录中…" else "登录") }
            } else {
                OutlinedTextField(
                    value = smsCode,
                    onValueChange = { smsCode = it },
                    modifier = Modifier.fillMaxWidth(),
                    label = { Text("短信验证码") },
                    leadingIcon = { Icon(Icons.Outlined.Shield, contentDescription = null) },
                    keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number),
                    singleLine = true,
                    shape = MaterialTheme.shapes.large
                )
                Button(
                    onClick = {
                        if (!isLoggingIn) {
                            isLoggingIn = true
                            viewModel.loginWithSms(
                                username, smsCode,
                                step.smsCreditKey, step.smsToken
                            )
                        }
                    },
                    modifier = Modifier.fillMaxWidth().height(48.dp),
                    enabled = smsCode.isNotBlank() && !isLoggingIn && !isSendingSms
                ) { Text(if (isLoggingIn) "验证中…" else "验证并登录") }
                if (!smsSent) {
                    // 进入界面不会自动发送验证码：主按钮「发送验证码」提示用户主动获取
                    FilledTonalButton(
                        onClick = {
                            if (!isSendingSms) {
                                wasSmsSentBeforeRequest = smsSent
                                stepBeforeSmsRequest = step
                                isSendingSms = true
                                pendingSmsFeedback = true
                                viewModel.sendSms(username)
                            }
                        },
                        enabled = !isSendingSms && !isLoggingIn,
                        modifier = Modifier.fillMaxWidth().height(48.dp)
                    ) { Text(if (isSendingSms) "发送中…" else "发送验证码") }
                } else {
                    TextButton(
                        onClick = {
                            if (!isSendingSms) {
                                wasSmsSentBeforeRequest = smsSent
                                stepBeforeSmsRequest = step
                                isSendingSms = true
                                pendingSmsFeedback = true
                                viewModel.sendSms(username)
                            }
                        },
                        enabled = !isSendingSms && !isLoggingIn,
                        modifier = Modifier.align(Alignment.CenterHorizontally)
                    ) { Text(if (isSendingSms) "发送中…" else "重新发送验证码") }
                }
                Text(
                    text = "若始终收不到短信，请确认手机号正确，或稍后重试 / 切换网络",
                    style = MaterialTheme.typography.labelSmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    modifier = Modifier.align(Alignment.CenterHorizontally)
                )

                // 短信发不出时的应用内验证兜底（应用内 WebView 承载验证页；核心验证仍走自有短信流）
                if (step.reviewUrl.isNotBlank()) {
                    TextButton(
                        onClick = {
                            // 用与登录请求一致的设备签名（deviceSign = div101.xxx）：
                            // 验证页会把 URL 里的 deviceid 原样当 devicesign 用，
                            // 必须与 v3/login 的 devicesign 字段一致，否则报"登录信息已过期"
                            onVerify(step.reviewUrl, com.yunget.app.data.network.XunleiDeviceFingerprint.deviceSign())
                        },
                        modifier = Modifier.align(Alignment.CenterHorizontally)
                    ) {
                        Text(
                            text = "短信收不到？应用内验证",
                            style = MaterialTheme.typography.bodyMedium,
                            color = MaterialTheme.colorScheme.primary
                        )
                    }
                    Text(
                        text = "应用内完成验证后，将自动重新登录",
                        style = MaterialTheme.typography.labelSmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        modifier = Modifier.align(Alignment.CenterHorizontally)
                    )
                }
            }

            // 未设置密码：跳转迅雷官网设置（浏览器打开）
            Spacer(modifier = Modifier.height(8.dp))
            TextButton(
                onClick = {
                    runCatching {
                        context.startActivity(
                            Intent(
                                Intent.ACTION_VIEW,
                                Uri.parse("https://i.xunlei.com/xluser/validate/findpwd_acc.html")
                            )
                        )
                    }
                },
                modifier = Modifier.align(Alignment.CenterHorizontally)
            ) {
                Text(
                    text = "未设置密码，点我前往设置",
                    style = MaterialTheme.typography.bodyMedium,
                    color = MaterialTheme.colorScheme.primary
                )
            }
        }
            if (existingCount > 0) {
                SaveAsNewAccountBar(
                    addAsNew = viewModel.addAsNewAccount,
                    onCheckedChange = { viewModel.changeLoginMode(it) },
                )
            }
        }
    }
}