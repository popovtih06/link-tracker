package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"
)

type Message struct {
	Txt  string `json:"text"`
	Chat Chat   `json:"chat"`
}

type Chat struct {
	ID int64 `json:"id"`
}

type Update struct {
	Message Message `json:"message"`
	ID      int64   `json:"update_id"`
}

type Response struct {
	Result []Update `json:"result"`
}

type telegramResponse struct {
	OK bool `json:"ok"`
}

var telegramClient = &http.Client{Timeout: 30 * time.Second}

func sendTelegramMessage(token, chatID, text string) error {
	val := url.Values{}
	val.Set("chat_id", chatID)
	val.Set("text", text)
	resp, err := telegramClient.PostForm(fmt.Sprintf("https://api.telegram.org/bot%s/sendMessage", token), val)
	if err != nil {
		return errors.New("не удалось подключиться к Telegram")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("Ошибка %d при отправке сообщения ботом", resp.StatusCode)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	var result telegramResponse
	err = json.Unmarshal(body, &result)
	if err != nil {
		return err
	}
	if !result.OK {
		return errors.New("Ошибка при отправке сообщения ботом")
	}
	return nil
}

func getUpdates(token string, offset int64) ([]Update, error) {
	resp, err := telegramClient.Get(fmt.Sprintf("https://api.telegram.org/bot%s/getUpdates?offset=%d&timeout=20", token, offset))
	if err != nil {
		return []Update{}, errors.New("Ошибка при подключении к Telegram")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return []Update{}, fmt.Errorf("Ошибка %d при подключении к Telegram", resp.StatusCode)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return []Update{}, err
	}
	var response Response
	err = json.Unmarshal(body, &response)
	if err != nil {
		return []Update{}, err
	}
	return response.Result, nil
}
