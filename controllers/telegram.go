package controllers

import (
	"PrometheusAlert/models"
	"errors"
	"strings"

	"github.com/astaxie/beego"
	"github.com/astaxie/beego/logs"
	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

// SendTG 发送电报消息
func SendTG(msg, logsign string) string {
	open := beego.AppConfig.String("open-tg")
	if open != "1" {
		logs.Info(logsign, "[tg]", "telegram未配置未开启状态,请先配置open-tg为1")
		return "telegram未配置未开启状态,请先配置open-tg为1"
	}
	tgbottoken := beego.AppConfig.String("TG_TOKEN")
	tgmsgmode := beego.AppConfig.String("TG_MODE_CHAN")
	tguserid, _ := beego.AppConfig.Int64("TG_USERID")
	tgchanname := beego.AppConfig.String("TG_CHANNAME")
	tgapi := beego.AppConfig.String("TG_API_PROXY")
	tgParseMode := beego.AppConfig.String("TG_PARSE_MODE")

	botapi := newBot(tgbottoken, logsign, tgapi)
	if botapi == nil {
		return "telegram bot initialization failed"
	}
	message := tgbotapi.NewMessageToChannel(tgchanname, msg)
	if tgmsgmode == "0" {
		message = tgbotapi.NewMessage(tguserid, msg)
	}
	if tgParseMode == "1" {
		message.ParseMode = tgbotapi.ModeMarkdown
	}
	plainText, err := sendTelegramMessage(botapi, message)
	if err != nil {
		logs.Error(logsign, "[tg]", err.Error())
		return err.Error()
	}
	models.AlertToCounter.WithLabelValues("telegram").Add(1)
	ChartsJson.Telegram += 1
	logs.Info(logsign, "[tg]", "tg send ok.")
	if plainText {
		logs.Info(logsign, "[tg]", "sent as plain text after Markdown was rejected")
		return models.TelegramPlainTextDelivered
	}
	return models.TelegramDelivered
}

type telegramSender interface {
	Send(tgbotapi.Chattable) (tgbotapi.Message, error)
}

func sendTelegramMessage(bot telegramSender, message tgbotapi.MessageConfig) (bool, error) {
	_, err := bot.Send(message)
	var apiErr *tgbotapi.Error
	if message.ParseMode == "" || !errors.As(err, &apiErr) || apiErr.Code != 400 ||
		!strings.Contains(strings.ToLower(apiErr.Message), "can't parse entities") {
		return false, err
	}

	// Telegram explicitly rejected the first request. Retry once without markup.
	message.ParseMode = ""
	_, err = bot.Send(message)
	return true, err
}

func newBot(token, logsign string, api ...string) *tgbotapi.BotAPI {
	endpoint := tgbotapi.APIEndpoint
	if len(api) != 0 && strings.HasPrefix(api[0], "http") {
		endpoint = api[0]
	}
	bot, err := tgbotapi.NewBotAPIWithAPIEndpoint(token, endpoint)
	if err != nil {
		logs.Error(logsign, "[tg]", err)
		return nil
	}
	runmode := beego.AppConfig.String("runmode")
	if runmode == "dev" {
		bot.Debug = true
	}
	return bot
}
