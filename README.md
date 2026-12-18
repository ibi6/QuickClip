# QuickClip 轻贴

**一次框选，截取画面、提取文字，或录下整个操作过程。**

轻贴是一款为 Windows 10 / 11 设计的原生桌面工具。写文档时，把参考图贴在手边，离线提取图中的中英文，再将多段摘录按顺序合并粘贴。制作教程时，从同一选区直接开始录屏，标记关键步骤，自动剪去长停顿，同时保留原片。

**[下载 Windows x64](https://github.com/ibi6/QuickClip/releases/download/v2.1.0/QuickClip-2.1.0-win-x64.zip)** · [下载 Windows ARM64](https://github.com/ibi6/QuickClip/releases/download/v2.1.0/QuickClip-2.1.0-win-arm64.zip) · [所有版本与校验值](https://github.com/ibi6/QuickClip/releases)

免安装，解压后双击 `QuickClip.exe` 即可使用。大多数 Intel 和 AMD 电脑选择 **x64**，搭载骁龙等 ARM 处理器的 Windows 电脑选择 **ARM64**。

## 从一块选区开始

按 **Win + Shift + S** 或 **PrtSc**，桌面随即暗下。拖动鼠标，只有选区恢复原亮度。松开后，可在浮动工具栏上标注、识别文字或切换到录屏。按 **Enter** 复制，按 **Esc** 取消。

![截图工具栏示意](preview/浅色截图工具栏.png)

| 操作 | 快捷键 |
| --- | --- |
| 恢复上次选区 | 空格 |
| 提取文字、贴图、长截图 | T、F、L |
| 切换到区域录屏 | R |
| 保存截图 | Ctrl + S |

## 整理摘录与录制讲解

- **合并粘贴**　按 Win + V 打开历史，按住 Ctrl 依次点选多段文字，再按 Enter 一次粘贴。
- **区域录屏**　按 Ctrl + Alt + R 选择录制区域或停止录制，按 Ctrl + Alt + P 暂停或继续。
- **实时语音转文字**　通过麦克风口述，随说随记。此功能调用 Windows PowerShell 和 System.Speech，需要麦克风权限及对应语言的识别引擎。

## 使用与隐私

中英文 OCR 模型随包提供，可离线使用。请将 `QuickClipOCR.exe` 与主程序保留在同一目录。升级前先保存需要的历史记录，再从托盘退出旧版。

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
