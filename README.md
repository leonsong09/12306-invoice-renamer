# 报销票据整理器

把报销邮箱 / 下载目录里命名混乱的电子票据（12306 铁路电子发票、数电票、滴滴行程单），按「日期 + 类型 + 关键信息」统一重命名，并按类型分好文件夹，直接交给财务或报销系统。命名前缀、报销人、字段顺序均可配置，默认仍保持旧版经典命名。

**纯本地离线** · 不联网、不上传票据 · **零第三方依赖**（仅 Go 标准库）· 单文件 exe 双击即用。

![主界面](docs/gui-main.png)

> 界面适配 100% / 125% / 150% DPI 缩放（150% 见 [docs/gui-main-150.png](docs/gui-main-150.png)）。

![整理前后对比（合成示例，非真实票据）](docs/before-after.png)

## 3 步上手

1. 到 [Releases](https://github.com/leonsong09/12306-invoice-renamer/releases) 下载 `reimburse-organizer.exe`（单文件，双击运行）
2. 选择**输入目录** —— 输出目录自动填为 `<输入目录>\已整理_报销票据`，可再手动修改
3. 点「开始整理」，日志区查看 `OK / SKIP / ERR`，完成后弹窗点「打开输出目录」即可交差

![整理完成弹窗](docs/gui-done.png)

可选：勾选「按类型分文件夹（火车票 / 数电票 / 滴滴行程单）」；12306 火车票日期可选「乘车/出行日期（推荐）」或「开票日期」。设置自动保存到 exe 同目录的 `settings.json`。窗口右上角「★ 关于与支持」提供 GitHub 点 Star 入口与打赏码。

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

### 命名可配置：前缀 / 报销人 / 自定义字段

主窗「命名」一行可设置：

- **报销人**：只用于文件名，不写入票据；手动填写优先，留空时 12306 火车票会回退到 XML 中的乘车人。数电票的 `Buyer` 是公司抬头，**不会**被当作报销人。
- **前缀**：本次报销批次标签，如 `2026差旅`；会自动清理首尾 `-` 后置顶。
- **命名格式**：
  - `经典命名`（默认）：与旧版完全一致，老配置无感升级；
  - `带报销人`：`前缀-报销人-经典命名`；
  - `自定义字段`：按「自定义字段…」弹窗中的勾选与顺序拼接。
- **实时预览**：输入框/下拉框变化时，下方浅灰预览条会即时显示 12306 示例文件名。

![自定义命名字段弹窗](docs/gui-custom-fields.png)

「自定义命名字段」弹窗（420×360）左侧勾选字段并用「上移 / 下移」排序，右侧「恢复默认」；底部三类票据各一行实时预览。字段与示例：

| 字段 token | 含义 | 12306 火车票 | 数电票 | 滴滴行程单 |
| --- | --- | --- | --- | --- |
| `reimburser` | 报销人 | 手填 / 回退乘车人 | 手填 | 手填 |
| `date` | 日期 | 乘车或开票日期（按口径） | 开票日期 | 行程日期（区间取首日） |
| `kind` | 票据类型 | 火车票 | 数电票 | 滴滴行程单 |
| `dep` / `dst` | 出发站 / 到达站 | 有 | 空（跳过） | 空（跳过） |
| `seller` | 销售方 | 空（跳过） | 销方名称 | 滴滴出行 |
| `amount` | 金额（带 `元`） | 加强后提取票价 | 有 | 有 |
| `buyer` | 购买方 | 购买方 / 乘车人 | XML 购买方 | 空（跳过） |
| `invoiceNo` | 发票号 | 有 | 有 | 空（跳过） |

拼接规则：`前缀` 与各非空字段分别清理非法字符并截断到 24 字，再用 `-` 连接；空字段静默跳过（不留 `--`）；非法字符实时替换为 `-`，不弹窗打断；若所选字段全为空，则保留原文件名并在日志提示「未提取到可用字段，已保留原文件名」，绝不生成空名或错误扩展名。

示例：

```text
带报销人：2026差旅-张三-2026-04-15-北京南-上海虹桥.pdf
自定义：  2026差旅-张三-2026-04-15-火车票-北京南-上海虹桥-553.00元.pdf
```

![处理中主界面（底部进度条 + 日志滚动，处理期间控件禁用）](docs/gui-log.png)

- **去重**：内容 SHA-256 相同、或同类型同发票号的 PDF/XML 只保留一份，其余记 `SKIP`
- **冲突**：不同内容但同名 → 自动追加 `-2`、`-3`…
- **不做**：机票 / 酒店 / `.ofd` / 图片型扫描件会明确报 `ERR`，绝不生成错误文件名
- **已知限制**：12306 PDF 文本层兜底（无嵌 XML 时）延后，不在本轮范围；此类 PDF 请优先导出带 XML 的版本。

## 命令行用法

<details>
<summary>展开 reimburse-cli.exe 用法</summary>

```powershell
reimburse-cli.exe -in D:\Downloads\票据 -out D:\报销\整理后 -group -v
reimburse-cli.exe -in ... -out ... -group -json            # 机器可读摘要
reimburse-cli.exe -in ... -out ... -date issue             # 12306 用开票日期
reimburse-cli.exe -in ... -out ... -preset reimburser -prefix "2026差旅" -reimburser "张三"
reimburse-cli.exe -in ... -out ... -fields "reimburser,date,dep,dst,amount"   # 自定义字段序（传即 custom）
```

参数：`-in` / `-out` 目录，`-date travel|issue`（仅 12306），`-group` 按类型分子目录，`-preset classic|reimburser|custom`（默认 `classic`，旧参数行为不变），`-prefix` 前缀，`-reimburser` 报销人，`-fields` 逗号分隔字段序（传入即启用 `custom`），`-json` 摘要（有失败退出码 1），`-v` 逐条日志，`-version`。

</details>

## 纯本地隐私承诺

- 不发起任何网络请求，票据不上传，断网可用；解析全部在本机完成
- 原始文件只读不删；仅点击 Star / 打开目录时才调用系统浏览器或资源管理器
- 零第三方依赖（仅 Go 标准库），代码公开可审计

## 支持项目 / Support

如果它帮你省下了整理票据的时间，欢迎：

- 到 [GitHub 仓库](https://github.com/leonsong09/12306-invoice-renamer) 点个 **Star**，或推荐给同样被报销折磨的同事
- 有 bug 或想要的票据格式，提 Issue 告诉我
- 请作者喝杯咖啡（完全自愿，不影响任何功能）：

<p align="center">
  <img src="docs/sponsor/alipay.png" width="200" alt="支付宝收款码">
</p>

<p align="center"><sub>支付宝 —— 扫码请作者喝杯咖啡，谢谢！</sub></p>

程序内右上角「★ 关于与支持」提供同样的 Star 入口与打赏码；打赏码缺失或损坏时自动降级为虚线占位提示（不裂图、不崩溃）：

![关于与支持窗口](docs/gui-about.png)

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
