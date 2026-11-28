package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

const (
	geminiModel = "gemini-3.1-flash-lite"
	sorryMsg    = "сорян разраб гей нищий и лимит закончился"
	greetMsg    = "бот на коленке сделан"
)

var (
	telegramToken string
	geminiKey     string
)

func init() {
	telegramToken = os.Getenv("TELEGRAM_BOT_TOKEN")
	geminiKey = os.Getenv("GEMINI_API_KEY")
	if telegramToken == "" || geminiKey == "" {
		log.Fatal("set TELEGRAM_BOT_TOKEN and GEMINI_API_KEY environment variables")
	}
}

// ErrRateLimit is returned when Gemini rejects the request due to quota.
var ErrRateLimit = fmt.Errorf("rate limit")

type geminiPart struct {
	Text string `json:"text"`
}

type geminiContent struct {
	Parts []geminiPart `json:"parts"`
}

type geminiRequest struct {
	Contents []geminiContent `json:"contents"`
}

type geminiResponse struct {
	Candidates []struct {
		Content struct {
			Parts []struct {
				Text string `json:"text"`
			} `json:"parts"`
		} `json:"content"`
	} `json:"candidates"`
	Error struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Status  string `json:"status"`
	} `json:"error"`
}

func askGemini(prompt string) (string, error) {
	url := fmt.Sprintf("https://generativelanguage.googleapis.com/v1beta/models/%s:generateContent?key=%s", geminiModel, geminiKey)

	reqBody := geminiRequest{
		Contents: []geminiContent{
			{Parts: []geminiPart{{Text: prompt}}},
		},
	}
	b, err := json.Marshal(reqBody)
	if err != nil {
		return "", err
	}

	client := &http.Client{Timeout: 60 * time.Second}
	resp, err := client.Post(url, "application/json", bytes.NewReader(b))
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}

	// HTTP-level rate limit.
	if resp.StatusCode == 429 {
		return "", ErrRateLimit
	}

	var r geminiResponse
	if err := json.Unmarshal(data, &r); err != nil {
		return "", fmt.Errorf("parse error: %w", err)
	}

	// API-level errors (quota / exhausted).
	if r.Error.Status == "RESOURCE_EXHAUSTED" || r.Error.Code == 429 {
		return "", ErrRateLimit
	}
	if r.Error.Code != 0 {
		// Some quota errors arrive with code 400/403 but resource-exhausted status text.
		msg := strings.ToLower(r.Error.Message + " " + r.Error.Status)
		if strings.Contains(msg, "quota") || strings.Contains(msg, "exhausted") || strings.Contains(msg, "rate") {
			return "", ErrRateLimit
		}
		return "", fmt.Errorf("gemini error %d: %s", r.Error.Code, r.Error.Message)
	}
	if resp.StatusCode != 200 {
		return "", fmt.Errorf("gemini http %d: %s", resp.StatusCode, string(data))
	}

	if len(r.Candidates) == 0 || len(r.Candidates[0].Content.Parts) == 0 {
		return "", fmt.Errorf("empty response from gemini")
	}
	return strings.TrimSpace(r.Candidates[0].Content.Parts[0].Text), nil
}

func main() {
	// Small HTTP server so Render (and uptime monitors) see the service as alive.
	go func() {
		port := os.Getenv("PORT")
		if port == "" {
			port = "8080"
		}
		http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			w.Write([]byte("ok"))
		})
		http.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			w.Write([]byte("ok"))
		})
		log.Printf("HTTP server listening on :%s", port)
		if err := http.ListenAndServe(":"+port, nil); err != nil {
			log.Printf("http server error: %v", err)
		}
	}()

	bot, err := tgbotapi.NewBotAPI(telegramToken)
	if err != nil {
		log.Fatalf("telegram init failed: %v", err)
	}
	bot.Debug = false
	log.Printf("Authorized on account %s", bot.Self.UserName)

	u := tgbotapi.NewUpdate(0)
	u.Timeout = 60
	u.AllowedUpdates = []string{"message", "chat_member"}

	updates := bot.GetUpdatesChan(u)

	for update := range updates {
		// --- Bot added to a group/channel ---
		if update.ChatMember != nil {
			cm := update.ChatMember
			if cm.NewChatMember.User.ID == bot.Self.ID {
				old := cm.OldChatMember.Status
				newStatus := cm.NewChatMember.Status
				if (old == "left" || old == "kicked") && (newStatus == "member" || newStatus == "administrator") {
					msg := tgbotapi.NewMessage(cm.Chat.ID, greetMsg)
					bot.Send(msg)
				}
			}
			continue
		}

		// Also handle "new_chat_members" message (older clients / supergroups).
		if update.Message != nil && update.Message.NewChatMembers != nil {
			for u := range update.Message.NewChatMembers {
				if update.Message.NewChatMembers[u].ID == bot.Self.ID {
					msg := tgbotapi.NewMessage(update.Message.Chat.ID, greetMsg)
					bot.Send(msg)
				}
			}
			continue
		}

		if update.Message == nil || update.Message.Text == "" {
			continue
		}
		m := update.Message

		// Determine whether the bot should respond.
		shouldRespond := false
		prompt := m.Text
		if m.Chat.IsPrivate() {
			shouldRespond = true
		} else {
			// In groups: respond when replied to or mentioned.
			if m.ReplyToMessage != nil && m.ReplyToMessage.From != nil && m.ReplyToMessage.From.ID == bot.Self.ID {
				shouldRespond = true
			}
			for _, e := range m.Entities {
				if e.Type == "mention" {
					mention := m.Text[e.Offset : e.Offset+e.Length]
					if strings.EqualFold(mention, "@"+bot.Self.UserName) {
						shouldRespond = true
						prompt = strings.TrimSpace(strings.Replace(prompt, mention, "", 1))
					}
				}
			}
		}

		if !shouldRespond {
			continue
		}
		if prompt == "" {
			prompt = "привет"
		}

		// Show typing indicator.
		bot.Send(tgbotapi.NewChatAction(m.Chat.ID, tgbotapi.ChatTyping))

		reply, err := askGemini(prompt)
		if err != nil {
			if err == ErrRateLimit {
				reply = sorryMsg
			} else {
				reply = "ошибка: " + err.Error()
				log.Printf("gemini error: %v", err)
			}
		}

		resp := tgbotapi.NewMessage(m.Chat.ID, reply)
		resp.ReplyToMessageID = m.MessageID
		if _, err := bot.Send(resp); err != nil {
			log.Printf("send error: %v", err)
		}
	}
}