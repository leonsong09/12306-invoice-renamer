package processor

import (
	"fmt"
	"path/filepath"
	"strings"
)

func normalizeConfigDirs(cfg Config) (Config, error) {
	inAbs, err := absClean(cfg.InputDir)
	if err != nil {
		return Config{}, fmt.Errorf("输入目录无效: %w", err)
	}
	outAbs, err := absClean(cfg.OutputDir)
	if err != nil {
		return Config{}, fmt.Errorf("输出目录无效: %w", err)
	}
	return Config{
		InputDir:    inAbs,
		OutputDir:   outAbs,
		DateField:   cfg.DateField,
		GroupByKind: cfg.GroupByKind,
		Naming:      normalizeNamingConfig(cfg.Naming),
	}, nil
}

func absClean(path string) (string, error) {
	p := strings.TrimSpace(path)
	if p == "" {
		return "", fmt.Errorf("路径为空")
	}
	abs, err := filepath.Abs(p)
	if err != nil {
		return "", err
	}
	return filepath.Clean(abs), nil
}

func sameDir(a string, b string) bool {
	return strings.EqualFold(filepath.Clean(a), filepath.Clean(b))
}

func isChildDir(child string, parent string) bool {
	c := filepath.Clean(child)
	p := filepath.Clean(parent)
	if strings.EqualFold(c, p) {
		return false
	}
	sep := string(filepath.Separator)
	// 根目录（如 "D:\"）本身已以分隔符结尾，避免拼出 "D:\\"
	if !strings.HasSuffix(p, sep) {
		p += sep
	}
	return strings.HasPrefix(strings.ToLower(c), strings.ToLower(p))
}
