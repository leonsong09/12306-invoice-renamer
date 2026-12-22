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
	return RunWithProgress(cfg, logLine, nil)
}

type runner struct {
	cfg         Config
	logLine     func(string)
	sum         *Summary
	skipDir     string
	seenHash    map[string]string // sha256(content) -> 首次来源
	seenInvoice map[string]string // kind|invoiceNo -> 首次来源

	total      int            // 顶层候选文件总数（pdf/xml/zip）
	doneCount  int            // 已完成的顶层候选文件数
	onProgress func(Progress) // 进度回调（可为 nil）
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
		} else {
			r.processBytes(path, data, strings.ToLower(filepath.Ext(path)))
		}
	case extZIP:
		if err := r.processZipFile(path); err != nil {
			r.fail(path, err)
		}
	default:
		return nil
	}
	r.doneCount++
	r.emitProgress()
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

	fileName, date, err := r.buildOutputName(rec, ext, source)
	if errors.Is(err, ErrNoNamingFields) {
		fileName = FallbackFileName(source, ext)
		date = recordDate(rec, r.cfg.DateField)
		r.logLine(fmt.Sprintf("WARN: 未提取到可用字段，已保留原文件名: %s", source))
		err = nil
	}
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

func (r *runner) buildOutputName(rec invoice.Record, ext, source string) (string, string, error) {
	return r.cfg.Naming.BuildName(rec, ext, r.cfg.DateField)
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
