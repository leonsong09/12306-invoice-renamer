package processor

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"
)

// 进度阶段常量（供 GUI 状态栏区分「扫描中 / 处理中」）。
const (
	PhaseScanning   = "scanning"
	PhaseProcessing = "processing"
)

// Progress 是一次进度快照：Total 为顶层候选文件（pdf/xml/zip，跳过输出目录）数量，
// Done 为已完成的顶层候选文件数；ZIP 内多张票据不改变分母，保证 0 <= Done <= Total。
type Progress struct {
	Phase string
	Done  int
	Total int
}

// RunWithProgress 与 Run 行为完全一致，额外在扫描前与每完成一个顶层文件后回调进度。
// onProgress 可为 nil。
func RunWithProgress(cfg Config, logLine func(string), onProgress func(Progress)) (Summary, error) {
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

	total := countCandidateFiles(normalizedCfg.InputDir, skipOutputDir)
	if onProgress != nil {
		onProgress(Progress{Phase: PhaseScanning, Done: 0, Total: total})
	}

	sum := Summary{ByKind: make(map[string]int)}
	r := &runner{
		cfg:         normalizedCfg,
		logLine:     logLine,
		sum:         &sum,
		skipDir:     skipOutputDir,
		seenHash:    make(map[string]string),
		seenInvoice: make(map[string]string),
		total:       total,
		onProgress:  onProgress,
	}
	if onProgress != nil {
		onProgress(Progress{Phase: PhaseProcessing, Done: 0, Total: total})
	}
	if err := r.walk(); err != nil {
		return sum, err
	}
	return sum, nil
}

func (r *runner) emitProgress() {
	if r.onProgress == nil {
		return
	}
	done := r.doneCount
	if done > r.total {
		done = r.total
	}
	r.onProgress(Progress{Phase: PhaseProcessing, Done: done, Total: r.total})
}

// countCandidateFiles 预先统计顶层候选文件数（与 onWalk 的扩展名口径一致）。
func countCandidateFiles(inputDir, skipDir string) int {
	count := 0
	_ = filepath.WalkDir(inputDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if skipDir != "" && sameDir(path, skipDir) {
				return filepath.SkipDir
			}
			return nil
		}
		switch strings.ToLower(filepath.Ext(path)) {
		case extPDF, extXML, extZIP:
			count++
		}
		return nil
	})
	return count
}
