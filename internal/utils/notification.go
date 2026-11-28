package utils

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	log "log/slog"

	"github.com/BingyanStudio/backend-template-go/internal/config"
)

type SingleNotification struct {
	Title  string `json:"title"`
	Body   string `json:"body"`
	Data   any    `json:"data,omitempty"`
	App    string `json:"app,omitempty"`
	UserID string `json:"to_user_id,omitempty"`
}

type BatchNotification struct {
	Title   string   `json:"title"`
	Body    string   `json:"body"`
	Data    any      `json:"data,omitempty"`
	App     string   `json:"app,omitempty"`
	UserIDs []string `json:"to_user_id,omitempty"`
}

type NotificationResp struct {
	Success bool `json:"success"`
	Data    any  `json:"data,omitempty"`
}

func PushSingleNotification(notification SingleNotification) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	body, err := json.Marshal(notification)
	if err != nil {
		return fmt.Errorf("marshal notification: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, config.C.Get().NotificationAPI+"/push", bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("create request: %w", err)
	}

	// fmt.Println(string(body))

	req.Header.Set("Content-Type", "application/json")
	client := http.Client{}

	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("send request: %w", err)
	}

	defer resp.Body.Close()

	var notificationResp NotificationResp

	if err := json.NewDecoder(resp.Body).Decode(&notificationResp); err != nil {
		return fmt.Errorf("decode response: %w", err)
	}

	if !notificationResp.Success {
		return fmt.Errorf("notification failed: %v", notificationResp.Data)
	}

	msg_id, ok := notificationResp.Data.(float64)
	if !ok {
		return fmt.Errorf("unexpected response data type: %T", notificationResp.Data)
	}

	log.Info("Notification sent successfully",
		"user_id", notification.UserID,
		"msg_id", msg_id,
	)

	return nil
}

func PushBatchNotification(notification BatchNotification) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	body, err := json.Marshal(notification)
	if err != nil {
		return fmt.Errorf("marshal notification: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, config.C.Get().NotificationAPI+"/push_batch", bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("create request: %w", err)
	}
	client := http.Client{}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("send request: %w", err)
	}
	defer resp.Body.Close()

	var notificationResp NotificationResp
	if err := json.NewDecoder(resp.Body).Decode(&notificationResp); err != nil {
		return fmt.Errorf("decode response: %w", err)
	}
	if !notificationResp.Success {
		return fmt.Errorf("notification failed: %v", notificationResp.Data)
	}

	msg_ids, ok := notificationResp.Data.([]float64)
	if !ok {
		return fmt.Errorf("unexpected response data type: %T", notificationResp.Data)
	}

	log.Info("Batch notification sent successfully",
		"user_count", len(notification.UserIDs),
		"success_count", len(msg_ids),
	)
	return nil
}
