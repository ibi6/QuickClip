<h1 align="center">QuickClip 轻贴</h1>

<p align="center"><strong>一次框选，截取画面、提取文字，或录下整个操作过程。</strong></p>

<p align="center">
  <a href="https://github.com/ibi6/QuickClip/releases/download/v2.1.0/QuickClip-2.1.0-win-x64.zip"><strong>下载 Windows x64</strong></a>　·　
  <a href="https://github.com/ibi6/QuickClip/releases/download/v2.1.0/QuickClip-2.1.0-win-arm64.zip">下载 ARM64</a>　·　
  <a href="https://github.com/ibi6/QuickClip/releases">所有版本</a>
</p>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="preview/capture-dark.png">
  <img src="preview/capture-light.png" width="100%" alt="轻贴区域截图，选区外的工具箱变暗，选区下方显示标注、文字识别、录屏和复制工具">
</picture>

## 从一块选区开始

按 **Win + Shift + S** 或 **PrtSc**，桌面随即暗下。拖动鼠标，只有选区恢复原亮度。松开后就能标注、提取文字或开始录屏。按 **Enter** 复制，按 **Esc** 取消。

| 操作 | 快捷键 |
| --- | --- |
| 恢复上次选区 | 空格 |
| 提取文字、贴图、长截图 | T、F、L |
| 切换到区域录屏 | R |
| 保存截图 | Ctrl + S |

## 工作面板与录屏设置

在工作面板切换日常使用、教学演示等方案，或单独调整帧率、鼠标效果和自动剪辑的停顿时长。

<p align="center">
  <a href="preview/home-light.png"><img width="49%" src="preview/home-light.png" alt="浅色工作面板，展示四种使用方案和常用工具"></a>
  <a href="preview/video-dark.png"><img width="49%" src="preview/video-dark.png" alt="深色录屏与剪辑设置，展示帧率、点击高亮和停顿阈值"></a>
</p>

<p align="center">
  <a href="preview/home-dark.png">查看深色工作面板</a>　·　
  <a href="preview/video-light.png">查看浅色录屏设置</a>
</p>

## 录制一段教学演示

按 **Ctrl + Alt + R** 选择录屏区域，切换到教学录屏。录制前可以分别开启麦克风和系统声音，选择点击高亮，并设置自动剪去多长的停顿。

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="preview/lesson-dark.png">
  <img src="preview/lesson-light.png" width="100%" alt="教学录屏控制条，已开启麦克风、点击高亮和五秒停顿自动剪辑">
</picture>

录制时按 **Ctrl + Alt + M** 标记重点，按 **Ctrl + Alt + P** 暂停或继续。再次按 **Ctrl + Alt + R** 停止录制。自动剪辑会保留原片。

## 整理摘录与口述

- **合并粘贴**　按 Win + V 打开历史，按住 Ctrl 依次点选多段文字，再按 Enter 一次粘贴。
- **实时语音转文字**　通过麦克风口述，随说随记。此功能调用 Windows PowerShell 和 System.Speech，需要麦克风权限及对应语言的识别引擎。

## 使用与隐私

轻贴适用于 Windows 10 / 11，解压后双击 `QuickClip.exe` 即可使用。大多数 Intel 和 AMD 电脑选择 **x64**，搭载骁龙等 ARM 处理器的 Windows 电脑选择 **ARM64**。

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
