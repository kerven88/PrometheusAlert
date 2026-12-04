package controllers

import (
	"errors"
	"testing"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

type telegramTestSender struct {
	responses []error
	messages  []tgbotapi.MessageConfig
}

func (s *telegramTestSender) Send(request tgbotapi.Chattable) (tgbotapi.Message, error) {
	s.messages = append(s.messages, request.(tgbotapi.MessageConfig))
	return tgbotapi.Message{}, s.responses[len(s.messages)-1]
}

func TestSendTelegramMessage(t *testing.T) {
	parseFailure := &tgbotapi.Error{Code: 400, Message: "Bad Request: can't parse entities: Can't find end of the entity"}
	unknownDelivery := errors.New("connection reset")
	for _, tc := range []struct {
		name      string
		parseMode string
		responses []error
		fallback  bool
		wantErr   error
	}{
		{"markdown accepted", tgbotapi.ModeMarkdown, []error{nil}, false, nil},
		{"markdown rejected", tgbotapi.ModeMarkdown, []error{parseFailure, nil}, true, nil},
		{"fallback failed", tgbotapi.ModeMarkdown, []error{parseFailure, unknownDelivery}, true, unknownDelivery},
		{"delivery unknown", tgbotapi.ModeMarkdown, []error{unknownDelivery}, false, unknownDelivery},
		{"plain text rejected", "", []error{parseFailure}, false, parseFailure},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sender := &telegramTestSender{responses: tc.responses}
			message := tgbotapi.NewMessageToChannel("@alerts", "Topic TPAY_WALLET_UPI_ELIGIBILITY_CHANGED_TOPIC")
			message.ParseMode = tc.parseMode
			fallback, err := sendTelegramMessage(sender, message)
			if fallback != tc.fallback || err != tc.wantErr || len(sender.messages) != len(tc.responses) {
				t.Fatalf("fallback=%v err=%v attempts=%d", fallback, err, len(sender.messages))
			}
			if fallback {
				second := sender.messages[1]
				if second.ParseMode != "" || second.Text != message.Text || second.ChannelUsername != message.ChannelUsername {
					t.Fatalf("unexpected plain text retry: %+v", second)
				}
			}
		})
	}
}
