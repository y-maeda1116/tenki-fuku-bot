package discord

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"time"

	"github.com/y-maeda1116/tenki-fuku-bot/internal/outfit"
	"github.com/y-maeda1116/tenki-fuku-bot/internal/weather"
)

type embedField struct {
	Name   string `json:"name"`
	Value  string `json:"value"`
	Inline bool   `json:"inline"`
}

type embed struct {
	Title  string       `json:"title"`
	Color  int          `json:"color"`
	Fields []embedField `json:"fields"`
}

type webhookPayload struct {
	Embeds []embed `json:"embeds"`
}

var categoryEmoji = map[string]string{
	"men":   "👔",
	"women": "👗",
	"kids":  "🧸",
}

var categoryLabel = map[string]string{
	"men":   "男性",
	"women": "女性",
	"kids":  "子ども",
}

var weekdayJa = [...]string{"日", "月", "火", "水", "木", "金", "土"}

// formatDate は YYYY-MM-DD を「 12/2(水)」の形式にする（先頭に空白付き）。
// 解釈できない場合は空文字を返し、タイトルから日付を省く。
func formatDate(date string) string {
	t, err := time.Parse("2006-01-02", date)
	if err != nil {
		return ""
	}
	return fmt.Sprintf(" %d/%d(%s)", int(t.Month()), t.Day(), weekdayJa[t.Weekday()])
}

func buildWeatherEmbed(wd *weather.WeatherData) embed {
	fields := []embedField{}
	if wd.WeatherText != "" {
		fields = append(fields, embedField{Name: "天気", Value: wd.WeatherText, Inline: false})
	}
	for _, slot := range wd.TimeSlots {
		fields = append(fields, embedField{
			Name:   slot.Time,
			Value:  fmt.Sprintf("%s  %.1f℃", slot.Description, slot.Temp),
			Inline: true,
		})
	}
	if wd.NoTempMin {
		// 最低気温が予報に無い (今日対象の朝の発表)。最高気温だけ表示し、寒暖差は出さない
		fields = append(fields, embedField{Name: "最高", Value: fmt.Sprintf("%.1f℃", wd.TempMax), Inline: true})
		if wd.TodayMax > -100 {
			fields = append(fields, embedField{
				Name:   "前日比",
				Value:  fmt.Sprintf("最高 %+.1f℃", wd.TempMax-wd.TodayMax),
				Inline: false,
			})
		}
	} else {
		fields = append(fields,
			embedField{Name: "最高", Value: fmt.Sprintf("%.1f℃", wd.TempMax), Inline: true},
			embedField{Name: "最低", Value: fmt.Sprintf("%.1f℃", wd.TempMin), Inline: true},
			embedField{Name: "寒暖差", Value: fmt.Sprintf("%.1f℃", wd.TempMax-wd.TempMin), Inline: true},
		)

		// いずれかの気温がセンチネル値のままなら前日比を表示しない
		if wd.TodayMax > -100 && wd.TodayMin < 100 {
			diffMax := wd.TempMax - wd.TodayMax
			diffMin := wd.TempMin - wd.TodayMin
			fields = append(fields, embedField{
				Name:   "前日比",
				Value:  fmt.Sprintf("最高 %+.1f℃ / 最低 %+.1f℃", diffMax, diffMin),
				Inline: false,
			})
		}
	}

	label := wd.Label
	if label == "" {
		label = "明日"
	}

	return embed{
		Title:  fmt.Sprintf("🌤 %s%sの天気（%s）", label, formatDate(wd.Date), wd.City),
		Color:  outfit.TempColor(wd.TempMax),
		Fields: fields,
	}
}

func buildOutfitEmbed(advice outfit.OutfitAdvice) embed {
	emoji := categoryEmoji[advice.Category]
	label := categoryLabel[advice.Category]

	fields := []embedField{
		{Name: "服装", Value: advice.Outfit, Inline: false},
	}

	for _, tip := range advice.AllTips {
		fields = append(fields, embedField{
			Name:   "アドバイス",
			Value:  tip,
			Inline: false,
		})
	}

	return embed{
		Title:  fmt.Sprintf("%s %s", emoji, label),
		Color:  outfit.TempColor(advice.TempMax),
		Fields: fields,
	}
}

func buildEmbeds(advices []outfit.OutfitAdvice, wd *weather.WeatherData) []embed {
	embeds := []embed{buildWeatherEmbed(wd)}
	for _, a := range advices {
		embeds = append(embeds, buildOutfitEmbed(a))
	}
	return embeds
}

func SendWithURL(webhookURL string, advices []outfit.OutfitAdvice, wd *weather.WeatherData) error {
	embeds := buildEmbeds(advices, wd)

	payload := webhookPayload{Embeds: embeds}
	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("marshaling webhook payload: %w", err)
	}

	resp, err := http.Post(webhookURL, "application/json", bytes.NewReader(body)) //nolint:gosec // G107: 送り先は設定の Webhook URL
	if err != nil {
		return fmt.Errorf("sending webhook: %w", err)
	}
	defer func() {
		if cerr := resp.Body.Close(); cerr != nil {
			log.Printf("closing response body: %v", cerr)
		}
	}()

	if resp.StatusCode != http.StatusNoContent && resp.StatusCode != http.StatusOK {
		return fmt.Errorf("webhook returned status %d", resp.StatusCode)
	}

	return nil
}

func Send(webhookURL string, advices []outfit.OutfitAdvice, wd *weather.WeatherData) error {
	return SendWithURL(webhookURL, advices, wd)
}
