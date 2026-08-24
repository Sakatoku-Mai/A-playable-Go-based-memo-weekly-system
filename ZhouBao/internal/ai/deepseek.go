package ai

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

const (
	deepseekURL   = "https://api.deepseek.com/chat/completions"
	deepseekModel = "deepseek-chat"
)

// ChatMessage 消息结构
type ChatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// chatRequest 请求体
type chatRequest struct {
	Model    string        `json:"model"`
	Messages []ChatMessage `json:"messages"`
	Stream   bool          `json:"stream"`
}

// chatResponse 响应体
type chatResponse struct {
	Choices []struct {
		Message ChatMessage `json:"message"`
	} `json:"choices"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
}

// PolishReport 调用 DeepSeek 润色周报内容，返回润色后的文本
func PolishReport(apiKey, reportContent string) (string, error) {
	if apiKey == "" {
		return "", fmt.Errorf("未配置 API Key，请先在设置中填写")
	}

	systemPrompt := "你是一位专业的周报撰写助手。请对用户提供的周报内容进行润色，使其表达更专业、流畅、条理清晰。要求：1) 保持原有的章节结构（本周计划、下周计划）和 Markdown 格式；2) 保留所有事项的实质内容，不增删事实；3) 用简洁专业的书面语改写；4) 直接输出润色后的完整周报 Markdown 内容，不要添加任何解释说明。"

	reqBody := chatRequest{
		Model: deepseekModel,
		Messages: []ChatMessage{
			{Role: "system", Content: systemPrompt},
			{Role: "user", Content: reportContent},
		},
		Stream: false,
	}

	data, err := json.Marshal(reqBody)
	if err != nil {
		return "", fmt.Errorf("构造请求失败: %w", err)
	}

	req, err := http.NewRequest(http.MethodPost, deepseekURL, bytes.NewReader(data))
	if err != nil {
		return "", fmt.Errorf("创建请求失败: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+apiKey)

	client := &http.Client{Timeout: 60 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("请求 API 失败: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("读取响应失败: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("API 返回错误状态 %d: %s", resp.StatusCode, string(body))
	}

	var result chatResponse
	if err := json.Unmarshal(body, &result); err != nil {
		return "", fmt.Errorf("解析响应失败: %w", err)
	}
	if result.Error != nil {
		return "", fmt.Errorf("API 错误: %s", result.Error.Message)
	}
	if len(result.Choices) == 0 {
		return "", fmt.Errorf("API 返回内容为空")
	}

	return result.Choices[0].Message.Content, nil
}
