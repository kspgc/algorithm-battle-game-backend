package bot

import (
	"context"
	"fmt"
	"strings"
	"sync"

	"match-judge-service/internal/sandbox"
)

type Client struct {
	process     *sandbox.BotProcess
	requestLock sync.Mutex
}

func NewClient(process *sandbox.BotProcess) *Client {
	return &Client{
		process: process,
	}
}

func formatBoard(board [][]string) string {
	var builder strings.Builder

	for i, row := range board {
		if i > 0 {
			builder.WriteByte('\n')
		}

		for j, value := range row {
			if j > 0 {
				builder.WriteByte(' ')
			}

			builder.WriteString(value)
		}
	}

	return builder.String()
}

func (client *Client) InitRequest(
	ctx context.Context,
) (string, error) {

	// 避免多個請求同時操作同一個玩家程式
	client.requestLock.Lock()
	defer client.requestLock.Unlock()

	// 1. 傳送請求
	if err := client.process.SendLine("init"); err != nil {
		return "", fmt.Errorf("send request: %w", err)
	}

	// 2. 等待玩家回應
	response, err := client.process.ReadLine(ctx)
	if err != nil {
		return "", fmt.Errorf("read response: %w", err)
	}

	// 3. 回傳回應
	return response, nil
}

func (client *Client) ActionRequest(
	ctx context.Context,
	unit string,
	board [][]string,
) (string, error) {

	client.requestLock.Lock()
	defer client.requestLock.Unlock()

	boardText := formatBoard(board)

	// 組合要傳給玩家程式的資料
	payload := unit + "\n" + boardText

	if err := client.process.SendLine(payload); err != nil {
		return "", fmt.Errorf("send request: %w", err)
	}

	response, err := client.process.ReadLine(ctx)
	if err != nil {
		return "", fmt.Errorf("read response: %w", err)
	}

	return response, nil
}

func (client *Client) Stderr() string {
	return client.process.Stderr()
}

func (client *Client) Close() {
	client.process.Close()
}
