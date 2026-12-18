# 轻贴 QuickClip

Windows 10 / 11 的便携工具。用快捷键框选屏幕，直接复制图片、识别文字、贴到桌面，或从同一个选区开始录屏。

**[下载 Windows x64](https://github.com/ibi6/QuickClip/releases/download/v2.1.0/QuickClip-2.1.0-win-x64.zip)** · [下载 Windows ARM64](https://github.com/ibi6/QuickClip/releases/download/v2.1.0/QuickClip-2.1.0-win-arm64.zip) · [所有版本与校验值](https://github.com/ibi6/QuickClip/releases)

多数 Intel 和 AMD 电脑选择 x64，搭载骁龙等 ARM 处理器的 Windows 电脑选择 ARM64。完整解压 ZIP，双击 `QuickClip.exe` 即可。请保留同目录的 `QuickClipOCR.exe`。升级前先保存需要的历史记录，再从托盘退出旧版。

## 截图

按 **Win + Shift + S** 或 **PrtSc**，整个桌面变暗。拖动鼠标框选，选区内恢复原亮度。松开鼠标使用工具栏，按 **Enter** 复制或 **Esc** 取消。

![截图工具栏示意](preview/浅色截图工具栏.png)

| 操作 | 快捷键 |
| --- | --- |
| 恢复上次选区 | 空格 |
| 提取文字、贴图、长截图 | T、F、L |
| 切换到区域录屏 | R |
| 保存截图 | Ctrl + S |

## 剪贴板、录屏和语音

- **Win + V** 打开历史，按住 Ctrl 点选多条文本，再按 Enter 合并粘贴。
- **Ctrl + Alt + R** 选择录屏区域或停止录制，**Ctrl + Alt + P** 暂停或继续。教学录屏可标记重点、剪去长停顿并保留原片。
- 中英文图片识别使用随包提供的 OCR 模型。实时语音转文字调用 Windows PowerShell 和 System.Speech，需要麦克风权限及对应语言的识别引擎。

## 隐私与兼容性

轻贴历史保存在内存中，退出后清空，包括置顶项。系统剪贴板独立保留。复制密码或验证码前请暂停记录。设置保存在 `%APPDATA%\QuickClip\hotkeys.ini`。

程序未数字签名。v2.1.0 在 Windows x64 单屏环境验证了截图流程。ARM64 已交叉编译，尚未在 ARM64 设备上实测。

## 从源码构建

在 Windows 安装 Go 1.23 或更高版本，进入仓库目录后运行以下 PowerShell 命令。源码包含依赖和 OCR 模型。

```powershell
Set-Location src
go test ./...
.\build.cmd amd64
Set-Location ocr
go test ./...
```

输出位于 `src/dist/amd64`。构建 ARM64 时将参数改为 `arm64`。

[使用说明](使用说明.txt) · [开发与测试](src/README.md) · [第三方组件](licenses/NOTICE.txt) · [反馈问题](https://github.com/ibi6/QuickClip/issues)
