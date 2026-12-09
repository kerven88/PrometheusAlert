package controllers

import (
	"fmt"
	"strings"
)

var telegramMarkdownEscaper = strings.NewReplacer(
	"_", `\_`,
	"*", `\*`,
	"`", "\\`",
	"[", `\[`,
)

func escapeTelegramMarkdown(value interface{}) string {
	return telegramMarkdownEscaper.Replace(telegramTemplateText(value))
}

func telegramMarkdownCode(value interface{}) string {
	// Legacy Markdown cannot escape backticks inside a code entity.
	// Format the runs between them and render literal backticks outside code.
	runs := strings.Split(telegramTemplateText(value), "`")
	for i, run := range runs {
		if run != "" {
			runs[i] = "`" + run + "`"
		}
	}
	return strings.Join(runs, "\\`")
}

func telegramTemplateText(value interface{}) string {
	if value == nil || value == "" {
		return "—"
	}
	return fmt.Sprint(value)
}
