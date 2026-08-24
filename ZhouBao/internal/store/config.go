package store

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// Config 保存应用设置
type Config struct {
	// ReportWeekday 周报生成的星期几：1=周一 ... 7=周日
	ReportWeekday int `json:"report_weekday"`
	// ReportHour 生成的小时（0-23）
	ReportHour int `json:"report_hour"`
	// ReportMinute 生成的分钟（0-59）
	ReportMinute int `json:"report_minute"`
	// RemindEnabled 是否启用每日提醒
	RemindEnabled bool `json:"remind_enabled"`
	// RemindHour 每日提醒的小时（0-23）
	RemindHour int `json:"remind_hour"`
	// RemindMinute 每日提醒的分钟（0-59）
	RemindMinute int `json:"remind_minute"`
	// APIKey DeepSeek API Key
	APIKey string `json:"api_key"`
}

// DefaultConfig 返回默认配置：周五下午 5 点生成周报，每日 17:30 提醒
func DefaultConfig() Config {
	return Config{
		ReportWeekday: 5,
		ReportHour:    17,
		ReportMinute:  0,
		RemindEnabled: true,
		RemindHour:    17,
		RemindMinute:  30,
	}
}

func configPath(dataDir string) string {
	return filepath.Join(dataDir, "config.json")
}

// LoadConfig 加载配置，文件不存在时返回默认配置
func LoadConfig(dataDir string) (Config, error) {
	cfg := DefaultConfig()
	data, err := os.ReadFile(configPath(dataDir))
	if err != nil {
		if os.IsNotExist(err) {
			return cfg, nil
		}
		return cfg, fmt.Errorf("读取配置文件失败: %w", err)
	}
	if len(data) == 0 {
		return cfg, nil
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return cfg, fmt.Errorf("解析配置文件失败: %w", err)
	}
	// 校验合法性，非法则回退默认值
	if cfg.ReportWeekday < 1 || cfg.ReportWeekday > 7 {
		cfg.ReportWeekday = 5
	}
	if cfg.ReportHour < 0 || cfg.ReportHour > 23 {
		cfg.ReportHour = 17
	}
	if cfg.ReportMinute < 0 || cfg.ReportMinute > 59 {
		cfg.ReportMinute = 0
	}
	if cfg.RemindHour < 0 || cfg.RemindHour > 23 {
		cfg.RemindHour = 17
	}
	if cfg.RemindMinute < 0 || cfg.RemindMinute > 59 {
		cfg.RemindMinute = 30
	}
	return cfg, nil
}

// SaveConfig 保存配置
func SaveConfig(dataDir string, cfg Config) error {
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("序列化配置失败: %w", err)
	}
	if err := os.WriteFile(configPath(dataDir), data, 0o644); err != nil {
		return fmt.Errorf("写入配置文件失败: %w", err)
	}
	return nil
}
