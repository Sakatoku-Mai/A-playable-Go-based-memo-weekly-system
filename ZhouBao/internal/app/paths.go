package app

import (
	"os"
	"path/filepath"
)

// baseDir 返回数据根目录（用户主目录下的 .zhoubao）
func baseDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		home = "."
	}
	return filepath.Join(home, ".zhoubao")
}

// dataDir 返回便签数据目录
func dataDir() string {
	return filepath.Join(baseDir(), "data")
}

// reportDir 返回周报输出目录
func reportDir() string {
	return filepath.Join(baseDir(), "reports")
}
