// Command reimburse-cli 是报销票据整理器的命令行入口（GUI 之外的无界面等价物）。
// 纯本地离线运行，不发起任何网络请求。
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"

	"TrainTicketsTool/internal/invoice"
	"TrainTicketsTool/internal/processor"
	"TrainTicketsTool/internal/version"
)

func main() {
	in := flag.String("in", "", "输入目录（扫描 .pdf/.xml/.zip）")
	out := flag.String("out", "", "输出目录")
	dateMode := flag.String("date", "travel", "12306 火车票取日期字段：travel=乘车日期，issue=开票日期")
	group := flag.Bool("group", false, "按类型分文件夹输出（火车票/数电票/滴滴行程单）")
	jsonOut := flag.Bool("json", false, "仅向 stdout 输出 JSON 摘要")
	verbose := flag.Bool("v", false, "同时输出逐条处理日志（-json 时写入 stderr）")
	showVersion := flag.Bool("version", false, "打印版本号")
	flag.Parse()

	if *showVersion {
		fmt.Println(version.Version)
		return
	}
	if strings.TrimSpace(*in) == "" || strings.TrimSpace(*out) == "" {
		fmt.Fprintln(os.Stderr, "用法: reimburse-cli -in <输入目录> -out <输出目录> [-date travel|issue] [-group] [-json] [-v]")
		os.Exit(2)
	}

	dateField := invoice.DateFieldTravel
	switch strings.ToLower(strings.TrimSpace(*dateMode)) {
	case "travel", "":
		dateField = invoice.DateFieldTravel
	case "issue":
		dateField = invoice.DateFieldIssue
	default:
		fmt.Fprintf(os.Stderr, "未知 -date 取值: %q（可选 travel / issue）\n", *dateMode)
		os.Exit(2)
	}

	logFn := func(line string) {
		if *jsonOut {
			if *verbose {
				fmt.Fprintln(os.Stderr, line)
			}
			return
		}
		fmt.Println(line)
	}

	sum, err := processor.Run(processor.Config{
		InputDir:    *in,
		OutputDir:   *out,
		DateField:   dateField,
		GroupByKind: *group,
	}, logFn)
	if err != nil {
		if *jsonOut {
			enc := json.NewEncoder(os.Stdout)
			enc.SetIndent("", "  ")
			_ = enc.Encode(map[string]any{"ok": false, "error": err.Error()})
		} else {
			fmt.Fprintln(os.Stderr, "错误:", err)
		}
		os.Exit(1)
	}

	if *jsonOut {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(map[string]any{
			"ok":      true,
			"version": version.Version,
			"summary": sum,
			"offline": true,
		})
	} else {
		fmt.Printf("完成：发现 %d，成功 %d，跳过(重复) %d，失败 %d\n", sum.Found, sum.Succeeded, sum.Skipped, sum.Failed)
	}
	if sum.Failed > 0 {
		os.Exit(1)
	}
}
