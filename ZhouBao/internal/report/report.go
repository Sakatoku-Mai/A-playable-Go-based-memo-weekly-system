package report

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Generate 根据已完成和未完成便签生成 Markdown 周报，返回生成的文件路径
func Generate(reportDir string, done []string, undone []string) (string, error) {
	if err := os.MkdirAll(reportDir, 0o755); err != nil {
		return "", fmt.Errorf("创建周报目录失败: %w", err)
	}

	now := time.Now()
	// 计算本周的周一日期
	weekday := int(now.Weekday())
	if weekday == 0 {
		weekday = 7 // 周日视为 7
	}
	monday := now.AddDate(0, 0, -(weekday - 1))

	var b strings.Builder

	// 标题
	b.WriteString("# 周报\n\n")
	b.WriteString(fmt.Sprintf("> 时间：%s ~ %s\n\n",
		monday.Format("2006-01-02"),
		monday.AddDate(0, 0, 6).Format("2006-01-02")))

	// 第一部分：本周计划（已完成）
	b.WriteString("## 一、本周计划（已完成）\n\n")
	if len(done) == 0 {
		b.WriteString("- （本周暂无已完成的记录）\n\n")
	} else {
		for _, d := range done {
			b.WriteString(fmt.Sprintf("- %s\n", d))
		}
		b.WriteString("\n")
	}

	// 第二部分：下周计划（未完成）
	b.WriteString("## 二、下周计划（未完成）\n\n")
	if len(undone) == 0 {
		b.WriteString("- （无未完成的记录）\n\n")
	} else {
		for _, u := range undone {
			b.WriteString(fmt.Sprintf("- %s\n", u))
		}
		b.WriteString("\n")
	}

	filename := fmt.Sprintf("周报_%s.md", monday.Format("20060102"))
	path := filepath.Join(reportDir, filename)
	if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
		return "", fmt.Errorf("写入周报失败: %w", err)
	}
	return path, nil
}
