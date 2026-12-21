package processor

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"TrainTicketsTool/internal/invoice"
)

const (
	extPDF        = ".pdf"
	extXML        = ".xml"
	extZIP        = ".zip"
	maxInputSize  = 64 << 20 // 单个输入文件上限 64MB
	maxZipDepth   = 5        // 嵌套 ZIP 最大深度
	maxZipEntries = 2000     // 单个 ZIP 最多处理的条目数
)

// Run 扫描 InputDir，把受支持的票据统一命名后写入 OutputDir。
func Run(cfg Config, logLine func(string)) (Summary, error) {
	if logLine == nil {
		return Summary{}, errors.New("logLine 不能为空")
	}
	if strings.TrimSpace(cfg.InputDir) == "" {
		return Summary{}, errors.New("未选择输入目录")
	}
	if strings.TrimSpace(cfg.OutputDir) == "" {
		return Summary{}, errors.New("未选择输出目录")
	}

	normalizedCfg, err := normalizeConfigDirs(cfg)
	if err != nil {
		return Summary{}, err
	}
	if sameDir(normalizedCfg.InputDir, normalizedCfg.OutputDir) {
		return Summary{}, errors.New("输出目录不能与输入目录相同")
	}

	skipOutputDir := ""
	if isChildDir(normalizedCfg.OutputDir, normalizedCfg.InputDir) {
		skipOutputDir = normalizedCfg.OutputDir
		logLine(fmt.Sprintf("INFO: 输出目录位于输入目录下，扫描时将跳过输出目录: %s", skipOutputDir))
	}

	if err := EnsureDir(normalizedCfg.OutputDir); err != nil {
		return Summary{}, err
	}

	sum := Summary{ByKind: make(map[string]int)}
	r := &runner{
		cfg:         normalizedCfg,
		logLine:     logLine,
		sum:         &sum,
		skipDir:     skipOutputDir,
		seenHash:    make(map[string]string),
		seenInvoice: make(map[string]string),
	}
	if err := r.walk(); err != nil {
		return sum, err
	}
	return sum, nil
}

type runner struct {
	cfg         Config
	logLine     func(string)
	sum         *Summary
	skipDir     string
	seenHash    map[string]string // sha256(content) -> 首次来源
	seenInvoice map[string]string // kind|invoiceNo -> 首次来源
}

func (r *runner) walk() error {
	return filepath.WalkDir(r.cfg.InputDir, func(path string, d fs.DirEntry, err error) error {
		return r.onWalk(path, d, err)
	})
}

func (r *runner) onWalk(path string, d fs.DirEntry, walkErr error) error {
	if walkErr != nil {
		r.logLine(fmt.Sprintf("ERR: 访问失败: %s: %v", path, walkErr))
		r.sum.Failed++
		r.addItem(Item{Source: path, Status: "err", Error: walkErr.Error()})
		return nil
	}
	if d.IsDir() {
		if r.skipDir != "" && sameDir(path, r.skipDir) {
			return filepath.SkipDir
		}
		return nil
	}

	switch strings.ToLower(filepath.Ext(path)) {
	case extPDF, extXML:
		data, err := readFileLimited(path)
		if err != nil {
			r.fail(path, err)
			return nil
		}
		r.processBytes(path, data, strings.ToLower(filepath.Ext(path)))
	case extZIP:
		if err := r.processZipFile(path); err != nil {
			r.fail(path, err)
		}
	}
	return nil
}

func (r *runner) fail(source string, err error) {
	r.sum.Failed++
	r.logLine(fmt.Sprintf("ERR: %s: %v", source, err))
	r.addItem(Item{Source: source, Status: "err", Error: err.Error()})
}

func (r *runner) addItem(it Item) {
	r.sum.Items = append(r.sum.Items, it)
}

func readFileLimited(path string) ([]byte, error) {
	st, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("读取失败: %w", err)
	}
	if st.Size() > maxInputSize {
		return nil, fmt.Errorf("文件过大（%d 字节，上限 %d）", st.Size(), maxInputSize)
	}
	return os.ReadFile(path)
}

// processBytes 是统一入口：内容哈希去重 → 解析 → 发票号去重 → 命名 → 写出。
func (r *runner) processBytes(source string, data []byte, ext string) {
	r.sum.Found++

	if prev, ok := r.seenHash[sha256Hex(data)]; ok {
		r.sum.Skipped++
		r.logLine(fmt.Sprintf("SKIP: 内容重复（与 %s 相同）: %s", prev, source))
		r.addItem(Item{Source: source, Status: "skip", Error: "内容重复: " + prev})
		return
	}
	r.seenHash[sha256Hex(data)] = source

	rec, err := invoice.ParseBytes(ext, data)
	if err != nil {
		r.fail(source, err)
		return
	}

	if rec.InvoiceNo != "" {
		key := string(rec.Kind) + "|" + rec.InvoiceNo
		if prev, ok := r.seenInvoice[key]; ok {
			r.sum.Skipped++
			r.logLine(fmt.Sprintf("SKIP: 发票号重复（%s，与 %s 相同）: %s", rec.InvoiceNo, prev, source))
			r.addItem(Item{Source: source, Status: "skip", Error: "发票号重复: " + prev})
			return
		}
		r.seenInvoice[key] = source
	}

	fileName, date, err := r.buildOutputName(rec, ext)
	if err != nil {
		r.fail(source, err)
		return
	}
	outDir := r.cfg.OutputDir
	if r.cfg.GroupByKind {
		outDir = filepath.Join(outDir, rec.Kind.Label())
	}
	outPath, err := WriteOutputFile(outDir, fileName, data)
	if err != nil {
		r.fail(source, err)
		return
	}

	r.sum.Succeeded++
	r.sum.ByKind[string(rec.Kind)]++
	r.logLine(fmt.Sprintf("OK: [%s] %s -> %s", rec.Kind.Label(), source, outPath))
	r.addItem(Item{
		Source:       source,
		Output:       outPath,
		Kind:         rec.Kind.Label(),
		Date:         date,
		Amount:       rec.Amount,
		Counterparty: rec.Counterparty,
		Status:       "ok",
	})
}

func sha256Hex(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

func (r *runner) buildOutputName(rec invoice.Record, ext string) (string, string, error) {
	ext = strings.ToLower(ext)
	switch rec.Kind {
	case invoice.KindTrain12306:
		// 保持 v0.1.x 命名：yyyy-mm-dd-出发站-到达站.ext
		dateStr := rec.TravelDate
		label := "乘车日期(TravelDate)"
		if r.cfg.DateField == invoice.DateFieldIssue {
			dateStr = rec.IssueDate
			label = "开票日期(DateOfIssue)"
		}
		if strings.TrimSpace(dateStr) == "" {
			return "", "", fmt.Errorf("缺少%s", label)
		}
		date, err := NormalizeDate(dateStr)
		if err != nil {
			return "", "", err
		}
		dep := TruncateRunes(SanitizeFileNamePart(rec.Departure), 24)
		dst := TruncateRunes(SanitizeFileNamePart(rec.Destination), 24)
		if dep == "" || dst == "" {
			return "", "", errors.New("站点为空")
		}
		name := fmt.Sprintf("%s-%s-%s%s", date, dep, dst, ext)
		if err := ValidateOutputFileName(name); err != nil {
			return "", "", err
		}
		return name, date, nil
	case invoice.KindEInvoice:
		date, err := NormalizeDate(rec.Date)
		if err != nil {
			return "", "", fmt.Errorf("数电票开票日期无效: %w", err)
		}
		seller := TruncateRunes(SanitizeFileNamePart(rec.Counterparty), 24)
		if seller == "" {
			seller = "未知销方"
		}
		amount := rec.Amount
		if amount == "" {
			amount = "未知金额"
		}
		name := fmt.Sprintf("%s-%s-%s-%s元%s", date, rec.Kind.Label(), seller, amount, ext)
		if err := ValidateOutputFileName(name); err != nil {
			return "", "", err
		}
		return name, date, nil
	case invoice.KindDidiTrip:
		date, err := NormalizeDate(rec.Date)
		if err != nil {
			return "", "", fmt.Errorf("滴滴行程单日期无效: %w", err)
		}
		amount := rec.Amount
		if amount == "" {
			return "", "", errors.New("滴滴行程单缺少合计金额")
		}
		name := fmt.Sprintf("%s-%s-%s元%s", date, rec.Kind.Label(), amount, ext)
		if err := ValidateOutputFileName(name); err != nil {
			return "", "", err
		}
		return name, date, nil
	default:
		return "", "", fmt.Errorf("未知票据类型: %q", rec.Kind)
	}
}

func (r *runner) processZipFile(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("打开 ZIP 失败: %w", err)
	}
	defer f.Close()

	st, err := f.Stat()
	if err != nil {
		return fmt.Errorf("读取 ZIP 信息失败: %w", err)
	}
	if st.Size() > maxInputSize {
		return fmt.Errorf("ZIP 过大（%d 字节）", st.Size())
	}
	zr, err := zip.NewReader(f, st.Size())
	if err != nil {
		return fmt.Errorf("解析 ZIP 失败: %w", err)
	}
	return r.processZipReader(path, zr, 0)
}

func (r *runner) processZipReader(ctxPath string, zr *zip.Reader, depth int) error {
	if depth > maxZipDepth {
		return fmt.Errorf("ZIP 嵌套超过 %d 层", maxZipDepth)
	}
	count := 0
	for _, entry := range zr.File {
		if entry.FileInfo().IsDir() {
			continue
		}
		if count >= maxZipEntries {
			return fmt.Errorf("ZIP 条目数超过上限 %d，剩余条目未处理", maxZipEntries)
		}
		count++
		ext := strings.ToLower(filepath.Ext(entry.Name))
		switch ext {
		case extPDF, extXML:
			data, err := readZipEntry(entry)
			if err != nil {
				r.fail(fmt.Sprintf("%s!%s", ctxPath, entry.Name), err)
				continue
			}
			r.processBytes(fmt.Sprintf("%s!%s", ctxPath, entry.Name), data, ext)
		case extZIP:
			if err := r.processZipZipEntry(ctxPath, entry, depth); err != nil {
				r.fail(fmt.Sprintf("%s!%s", ctxPath, entry.Name), err)
			}
		}
	}
	return nil
}

func readZipEntry(entry *zip.File) ([]byte, error) {
	if entry.UncompressedSize64 > maxInputSize {
		return nil, fmt.Errorf("ZIP 内文件过大（%d 字节）", entry.UncompressedSize64)
	}
	rc, err := entry.Open()
	if err != nil {
		return nil, fmt.Errorf("打开 ZIP 内文件失败: %w", err)
	}
	defer rc.Close()
	// 不信任 ZIP 头里的 UncompressedSize64：按实际读取量限流。
	data, err := io.ReadAll(io.LimitReader(rc, maxInputSize+1))
	if err != nil {
		return nil, fmt.Errorf("读取 ZIP 内文件失败: %w", err)
	}
	if len(data) > maxInputSize {
		return nil, fmt.Errorf("ZIP 内文件解压后超过上限 %d 字节", maxInputSize)
	}
	return data, nil
}

func (r *runner) processZipZipEntry(ctxPath string, entry *zip.File, depth int) error {
	if depth+1 > maxZipDepth {
		return fmt.Errorf("ZIP 嵌套超过 %d 层", maxZipDepth)
	}
	b, err := readZipEntry(entry)
	if err != nil {
		return err
	}
	nested, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return fmt.Errorf("解析内层 ZIP 失败: %w", err)
	}
	nextCtx := fmt.Sprintf("%s!%s", ctxPath, entry.Name)
	return r.processZipReader(nextCtx, nested, depth+1)
}
