# 报销票据整理器（Reimburse Organizer）

> 原 `12306 车票重命名工具`，v0.2.0 起扩展（当前 v0.2.1）为面向报销场景的本地票据整理器。

把报销邮箱/下载目录里命名混乱的电子票据，按「日期 + 类型 + 关键信息」统一重命名，并可自动分到 `火车票 / 数电票 / 滴滴行程单` 子目录，直接交给财务或报销系统。

**纯本地离线**：程序不发起任何网络请求，不上传票据，所有解析都在本机完成。**零第三方依赖**（仅 Go 标准库），单文件 exe 双击即用。

![前后对比](docs/before-after.png)

## 支持范围

| 类型 | 输入 | 提取字段 | 输出文件名 |
| --- | --- | --- | --- |
| 12306 铁路电子发票 | `.pdf`（内嵌 XBRL）、`.xml`、邮件附件 `.zip`（可嵌套 ZIP） | 乘车日期 / 开票日期、出发站、到达站、发票号码 | `yyyy-mm-dd-出发站-到达站.pdf`（与 v0.1.x 保持一致） |
| 数电票 | `.pdf`（内嵌 `<EInvoice>`/`<xbrl>` 附件）、`.xml` | 开票日期、销售方、价税合计、发票号码 | `yyyy-mm-dd-数电票-销售方-金额元.pdf` |
| 滴滴出行行程单 | `.pdf`（需有文本层） | 行程日期、合计金额、笔数 | `yyyy-mm-dd-滴滴行程单-金额元.pdf` |

命名示例：

```
火车票/2026-02-24-郑州东-三门峡南.pdf
数电票/2026-02-22-数电票-北京如家酒店管理有限公司-520.00元.pdf
数电票/2026-02-21-数电票-上海某某餐饮有限公司-128.50元.xml
滴滴行程单/2026-02-20-滴滴行程单-86.40元.pdf
```

### 去重与冲突

- **内容去重**：SHA-256 完全相同的文件只保留一份（含 ZIP 内文件），其余记 `SKIP: 内容重复`
- **票号去重**：同一类型、同一发票号码的 PDF 与 XML 只保留一份（先扫到的优先），其余记 `SKIP: 发票号重复`
- **重名冲突**：不同内容但输出名相同的文件自动追加 `-2`、`-3`…
- 原始输入目录不会被修改，只写入输出目录

### 明确不做（避免版式泥潭）

- 不处理机票 / 酒店 / 其他版式各异的行程单
- 不处理 `.ofd`、图片型（扫描件）PDF —— 会给出明确 `ERR` 日志，不会生成错误文件名
- 不做 OCR、不做联网查验

## 快速开始

### 下载（推荐）

到 [Releases](https://github.com/leonsong09/12306-invoice-renamer/releases) 下载：

- `reimburse-organizer.exe`：Windows 图形界面（单文件，双击运行）
- `reimburse-cli.exe`：命令行版本（适合批处理 / 定时任务）
- `SHA256SUMS.txt`：校验值

### 命令行用法

```powershell
# 平铺输出（保持 12306 旧命名）
reimburse-cli.exe -in D:\Downloads\票据 -out D:\报销\整理后 -v

# 按类型分子目录（火车票 / 数电票 / 滴滴行程单）
reimburse-cli.exe -in D:\Downloads\票据 -out D:\报销\整理后 -group -v

# 机器可读摘要（JSON 输出到 stdout，退出码：有失败=1）
reimburse-cli.exe -in D:\Downloads\票据 -out D:\报销\整理后 -group -json

# 12306 火车票改用开票日期
reimburse-cli.exe -in ... -out ... -date issue
```

参数：`-in` 输入目录（递归扫描 `.pdf` / `.xml` / `.zip`）、`-out` 输出目录、`-date travel|issue`（仅影响 12306 火车票）、`-group` 按类型分子目录、`-json` JSON 摘要、`-v` 逐条日志（写入 stderr）、`-version`。

### 图形界面

1. 双击 `reimburse-organizer.exe`
2. 选择输入目录与输出目录（首次默认 `.\input`、`.\output`）
3. 可选：勾选「按类型分文件夹」、选择 12306 日期字段
4. 点击「开始处理」，在日志区查看 `OK / SKIP / ERR`

设置自动保存到 exe 同目录的 `settings.json`（输入/输出目录、按类型分文件夹、日期字段）。详见 `使用说明.txt`。

## 合成示例与冒烟

仓库内置合成夹具生成器（不含任何真实票据数据）：

```powershell
go run ./cmd/demo-fixtures -out demo_in -include-invalid
go run ./cmd/reimburse-cli -in demo_in -out demo_out -group -v
```

预期：`发现 8，成功 6，跳过(重复) 1，失败 1`（失败项为无文字层的扫描件 PDF）。
去掉 `-include-invalid` 则共 7 个文件全部成功/跳过（成功 6、跳过 1）、退出码为 0 —— CI 的冒烟步骤即按此断言。

## 开发

```powershell
./build.ps1                # 输出 dist/reimburse-organizer.exe 与 dist/reimburse-cli.exe
go vet -unsafeptr=false ./...
go test ./...
```

本地需要 Go 1.22+。`internal/gui` 为手写 Win32 封装（`//go:build windows`），其余包纯 Go、无平台依赖。

### 目录结构

```
cmd/invoicegui        GUI 入口（windowsgui）
cmd/reimburse-cli     命令行入口
cmd/demo-fixtures     合成票据生成器（演示 / CI 冒烟）
internal/gui          手写 Win32 GUI
internal/processor    扫描 → 去重 → 命名 → 输出 的统一管道
internal/invoice      票据识别与字段解析（12306 / 数电票 / 滴滴）
internal/pdftext      最小 PDF 解析与文本抽取（对象/ObjStm/Flate/ToUnicode）
internal/testpdf      测试用合成 PDF 构造器
internal/version      构建时注入的版本号
```

### 发布

推送 `v*` tag 后，GitHub Actions（`.github/workflows/build.yml`）会执行 vet/test/CLI 冒烟，构建两个单文件 Windows exe，上传 artifact，并创建带有 `SHA256SUMS.txt` 的 GitHub Release。

## License

[MIT](LICENSE)
