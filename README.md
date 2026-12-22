# 报销票据整理器

把报销邮箱 / 下载目录里命名混乱的电子票据（12306 铁路电子发票、数电票、滴滴行程单），按「日期 + 类型 + 关键信息」统一重命名，并按类型分好文件夹，直接交给财务或报销系统。

**纯本地离线** · 不联网、不上传票据 · **零第三方依赖**（仅 Go 标准库）· 单文件 exe 双击即用。

![主界面](docs/gui-main.png)

![整理前后对比（合成示例，非真实票据）](docs/before-after.png)

## 3 步上手

1. 到 [Releases](https://github.com/leonsong09/12306-invoice-renamer/releases) 下载 `reimburse-organizer.exe`（单文件，双击运行）
2. 选择**输入目录** —— 输出目录自动填为 `<输入目录>\已整理_报销票据`，可再手动修改
3. 点「开始整理」，日志区查看 `OK / SKIP / ERR`，完成后弹窗点「打开输出目录」即可交差

![整理完成弹窗](docs/gui-done.png)

可选：勾选「按类型分文件夹（火车票 / 数电票 / 滴滴行程单）」；12306 火车票日期可选「乘车/出行日期（推荐）」或「开票日期」。设置自动保存到 exe 同目录的 `settings.json`。窗口右下角「关于与支持」提供 GitHub 点 Star 入口与打赏码。

## 支持票据与命名规则

| 类型 | 输入 | 输出文件名 |
| --- | --- | --- |
| 12306 铁路电子发票 | `.pdf`（内嵌 XBRL）、`.xml`、邮件附件 `.zip`（可嵌套） | `yyyy-mm-dd-出发站-到达站.pdf` |
| 数电票 | `.pdf`（内嵌 `<EInvoice>`/`<xbrl>`）、`.xml` | `yyyy-mm-dd-数电票-销售方-金额元.pdf` |
| 滴滴出行行程单 | `.pdf`（需有文本层） | `yyyy-mm-dd-滴滴行程单-金额元.pdf` |

```text
火车票/2026-02-24-郑州东-三门峡南.pdf
数电票/2026-02-22-数电票-北京如家酒店管理有限公司-520.00元.pdf
滴滴行程单/2026-02-20-滴滴行程单-86.40元.pdf
```

![处理后主界面（日志区约 5 行，可滚动）](docs/gui-log.png)

- **去重**：内容 SHA-256 相同、或同类型同发票号的 PDF/XML 只保留一份，其余记 `SKIP`
- **冲突**：不同内容但同名 → 自动追加 `-2`、`-3`…
- **不做**：机票 / 酒店 / `.ofd` / 图片型扫描件会明确报 `ERR`，绝不生成错误文件名

## 命令行用法

<details>
<summary>展开 reimburse-cli.exe 用法</summary>

```powershell
reimburse-cli.exe -in D:\Downloads\票据 -out D:\报销\整理后 -group -v
reimburse-cli.exe -in ... -out ... -group -json            # 机器可读摘要
reimburse-cli.exe -in ... -out ... -date issue             # 12306 用开票日期
```

参数：`-in` / `-out` 目录，`-date travel|issue`（仅 12306），`-group` 按类型分子目录，`-json` 摘要（有失败退出码 1），`-v` 逐条日志，`-version`。

</details>

## 纯本地隐私承诺

- 不发起任何网络请求，票据不上传，断网可用；解析全部在本机完成
- 原始文件只读不删；仅点击 Star / 打开目录时才调用系统浏览器或资源管理器
- 零第三方依赖（仅 Go 标准库），代码公开可审计

## 支持项目 / Support

如果它帮你省下了整理票据的时间，欢迎：

- 到 [GitHub 仓库](https://github.com/leonsong09/12306-invoice-renamer) 点个 **Star**，或推荐给同样被报销折磨的同事
- 有 bug 或想要的票据格式，提 Issue 告诉我
- 请作者喝杯咖啡（完全自愿，不影响任何功能）：微信 / 支付宝收款码将在作者提供后放到
  `docs/sponsor/wechat.png`、`docs/sponsor/alipay.png`（当前仓库**不含**任何二维码图片）；
  图片就位前 README 不显示占位图，程序内「关于与支持」窗口同样自动降级为纯文字，不会裂图。

<!--
打赏码图片就位后，取消下面注释即可在 GitHub 展示（建议图片自带白边、宽度 200）：
<p align="center">
  <img src="docs/sponsor/wechat.png" width="200" alt="微信赞赏码">
  &nbsp;&nbsp;&nbsp;
  <img src="docs/sponsor/alipay.png" width="200" alt="支付宝收款码">
</p>
-->

程序内右下角「关于与支持」提供同样的 Star 入口与打赏码；打赏码缺失或损坏时自动降级为文字提示（不裂图、不崩溃）：

![关于与支持窗口（未内置打赏码时的降级形态）](docs/gui-about.png)

<details>
<summary>更多界面：处理日志与完成弹窗</summary>

处理日志（OK / SKIP / ERR，约 5 行高度）：

![处理日志](docs/gui-log.png)

完成弹窗可一键打开输出目录：

![整理完成弹窗](docs/gui-done.png)

</details>

<details>
<summary>开发与发布</summary>

```powershell
./build.ps1                    # dist/reimburse-organizer.exe + dist/reimburse-cli.exe
go vet -unsafeptr=false ./...
go test ./...
```

`internal/gui` 为手写 Win32 封装（`//go:build windows`，无第三方 GUI 库）；`docs/sponsor` 用 `//go:embed` 把打赏码编进 exe（缺图自动降级）。推送 `v*` tag 后 GitHub Actions 会 vet/test/冒烟并发布带 `SHA256SUMS.txt` 的 Release。

</details>

## License

[MIT](LICENSE)
