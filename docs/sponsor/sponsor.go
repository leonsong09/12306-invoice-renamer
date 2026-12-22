// Package sponsor 内嵌赞助二维码图片，供 GUI「关于与支持」窗口离线展示。
//
// 把带白边的 wechat.png / alipay.png 放进本目录后重新构建即可自动生效；
// 图片缺失时 Read 返回错误，界面自动降级为纯文字提示，不会裂图或崩溃。
package sponsor

import (
	"embed"
	"io/fs"
)

//go:embed *
var files embed.FS

// 约定的二维码文件名（与本目录同级的 png 文件）。
const (
	WeChatFile = "wechat.png"
	AliPayFile = "alipay.png"
)

// Read 返回 name 对应的图片字节；文件尚未提供时返回 fs.ErrNotExist。
func Read(name string) ([]byte, error) {
	return files.ReadFile(name)
}

// Exists 报告 name 是否已内嵌且非空。
func Exists(name string) bool {
	b, err := Read(name)
	return err == nil && len(b) > 0
}

// ErrNotExist 便于调用方用 errors.Is 判断缺图。
var ErrNotExist = fs.ErrNotExist
