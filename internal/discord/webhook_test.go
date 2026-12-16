package discord

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/y-maeda1116/tenki-fuku-bot/internal/outfit"
	"github.com/y-maeda1116/tenki-fuku-bot/internal/weather"
)

func TestSend(t *testing.T) {
	var receivedBody map[string]interface{}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			t.Errorf("Method = %q, want POST", r.Method)
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read body: %v", err)
		}
		if err := json.Unmarshal(body, &receivedBody); err != nil {
			t.Errorf("unmarshal body: %v", err)
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	wd := &weather.WeatherData{
		City:    "Tokyo",
		TempMax: 18.0,
		TempMin: 12.0,
		TimeSlots: []weather.TimeSlot{
			{Time: "朝 (9時)", Description: "晴れ", Temp: 12.0},
			{Time: "昼 (12時)", Description: "くもり", Temp: 18.0},
			{Time: "夕 (18時)", Description: "雨", Temp: 14.0},
		},
	}
	advice := []outfit.OutfitAdvice{
		{
			Category: "men",
			Outfit:   "薄手のジャケット、カーディガン",
			AllTips:  []string{"寒暖差が大きいです。脱ぎ着しやすい服装をおすすめします"},
			TempMax:  18.0,
			TempMin:  12.0,
			TempDiff: 6.0,
		},
		{
			Category: "kids",
			Outfit:   "薄手のジャケット、カーディガン",
			AllTips:  []string{"活動量を考慮して+1枚多めに着せるのがおすすめ"},
			TempMax:  18.0,
			TempMin:  12.0,
			TempDiff: 6.0,
		},
	}

	err := SendWithURL(server.URL, advice, wd)
	if err != nil {
		t.Fatalf("Send() error = %v", err)
	}

	embeds, ok := receivedBody["embeds"].([]interface{})
	if !ok {
		t.Fatal("embeds not found in response")
	}
	// 1 weather embed + 2 outfit embeds = 3
	if len(embeds) != 3 {
		t.Fatalf("len(embeds) = %d, want 3", len(embeds))
	}
}

func TestSend_serverError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()

	wd := &weather.WeatherData{City: "Tokyo", TempMax: 18.0, TempMin: 12.0}
	advice := []outfit.OutfitAdvice{
		{
			Category: "men",
			Outfit:   "薄手のジャケット、カーディガン",
			AllTips:  nil,
			TempMax:  18.0,
			TempMin:  12.0,
			TempDiff: 6.0,
		},
	}

	err := SendWithURL(server.URL, advice, wd)
	if err == nil {
		t.Error("Send() expected error for 500 response")
	}
}

func TestBuildWeatherEmbed(t *testing.T) {
	wd := &weather.WeatherData{
		City:        "Tokyo",
		TempMax:     22.5,
		TempMin:     12.0,
		Description: "くもり",
		TimeSlots: []weather.TimeSlot{
			{Time: "朝 (9時)", Description: "晴れ", Temp: 12.0},
			{Time: "昼 (12時)", Description: "くもり", Temp: 22.5},
			{Time: "夕 (18時)", Description: "雨", Temp: 15.0},
		},
	}

	embed := buildWeatherEmbed(wd)
	if embed.Title == "" {
		t.Error("embed Title is empty")
	}
	if embed.Color == 0 {
		t.Error("embed Color is 0")
	}
	if len(embed.Fields) < 6 {
		t.Errorf("expected at least 6 fields (3 time + 3 temp), got %d", len(embed.Fields))
	}
}

func TestBuildWeatherEmbed_todayDiff(t *testing.T) {
	base := weather.WeatherData{
		City:    "Tokyo",
		TempMax: 18.0,
		TempMin: 12.0,
	}

	t.Run("shows diff when today's temps are available", func(t *testing.T) {
		wd := base
		wd.TodayMax = 19.0
		wd.TodayMin = 11.0
		embed := buildWeatherEmbed(&wd)
		found := false
		for _, f := range embed.Fields {
			if f.Name == "前日比" {
				found = true
			}
		}
		if !found {
			t.Error("embed missing 前日比 field")
		}
	})

	t.Run("omits diff when TodayMin is missing (sentinel)", func(t *testing.T) {
		wd := base
		wd.TodayMax = 19.0
		wd.TodayMin = 100 // 欠損
		embed := buildWeatherEmbed(&wd)
		for _, f := range embed.Fields {
			if f.Name == "前日比" {
				t.Error("前日比 field should be omitted when TodayMin is missing")
			}
		}
	})
}

func TestBuildOutfitEmbed(t *testing.T) {
	advice := outfit.OutfitAdvice{
		Category: "kids",
		Outfit:   "薄手のジャケット、カーディガン",
		AllTips:  []string{"活動量を考慮して+1枚多めに着せるのがおすすめ"},
		TempMax:  18.0,
		TempMin:  12.0,
		TempDiff: 6.0,
	}

	embed := buildOutfitEmbed(advice)
	if embed.Title == "" {
		t.Error("embed Title is empty")
	}
	if embed.Color == 0 {
		t.Error("embed Color is 0")
	}
	if len(embed.Fields) == 0 {
		t.Error("embed has no Fields")
	}

	// Verify outfit field
	foundOutfit := false
	for _, f := range embed.Fields {
		if f.Name == "服装" {
			foundOutfit = true
		}
	}
	if !foundOutfit {
		t.Error("embed missing 服装 field")
	}
}

func TestBuildWeatherEmbed_titleShowsTargetDate(t *testing.T) {
	tests := []struct {
		name string
		wd   weather.WeatherData
		want string
	}{
		{"明日", weather.WeatherData{City: "東京地方", Label: "明日", Date: "2026-12-02"}, "🌤 明日 12/2(水)の天気（東京地方）"},
		{"今日", weather.WeatherData{City: "東京地方", Label: "今日", Date: "2026-12-06"}, "🌤 今日 12/6(日)の天気（東京地方）"},
		{"ラベル未設定は明日", weather.WeatherData{City: "東京地方", Date: "2026-12-02"}, "🌤 明日 12/2(水)の天気（東京地方）"},
		{"日付不明は日付を省く", weather.WeatherData{City: "東京地方", Label: "明日"}, "🌤 明日の天気（東京地方）"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := buildWeatherEmbed(&tt.wd).Title; got != tt.want {
				t.Errorf("Title = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestBuildWeatherEmbed_noTempMin(t *testing.T) {
	wd := &weather.WeatherData{City: "Tokyo", TempMax: 18.0, TempMin: 100, NoTempMin: true, TodayMax: -100, TodayMin: 100, Label: "今日"}
	embed := buildWeatherEmbed(wd)
	hasMax := false
	for _, f := range embed.Fields {
		switch f.Name {
		case "最高":
			hasMax = true
		case "最低", "寒暖差", "前日比":
			t.Errorf("field %q should be omitted when min temp is missing", f.Name)
		}
	}
	if !hasMax {
		t.Error("embed missing 最高 field")
	}
}
