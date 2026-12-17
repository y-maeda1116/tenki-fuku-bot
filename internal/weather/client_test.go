package weather

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// jmaFixture は JMA forecast API のレスポンス構造を模した JSON を返す
func jmaFixture(t *testing.T, today, tomorrow string) []byte {
	t.Helper()
	resp := []map[string]interface{}{
		{
			"timeSeries": []map[string]interface{}{
				{
					// 天気: [今日, 明日]
					"timeDefines": []string{
						today + "T05:00:00+09:00",
						tomorrow + "T00:00:00+09:00",
					},
					"areas": []map[string]interface{}{
						{
							"area":     map[string]interface{}{"name": "東京地方"},
							"weathers": []string{"晴れ 昼過ぎ から くもり", "くもり　夜遅く　雨"},
						},
					},
				},
				{
					// 降水確率 (この実装では未使用)
					"timeDefines": []string{tomorrow + "T00:00:00+09:00"},
					"areas": []map[string]interface{}{
						{
							"area": map[string]interface{}{"name": "東京地方"},
							"pops": []string{"50"},
						},
					},
				},
				{
					// 気温: [今日 最高(09時), 今日 最低(00時), 明日 最低(00時), 明日 最高(09時)]
					"timeDefines": []string{
						today + "T09:00:00+09:00",
						today + "T00:00:00+09:00",
						tomorrow + "T00:00:00+09:00",
						tomorrow + "T09:00:00+09:00",
					},
					"areas": []map[string]interface{}{
						{
							"area":  map[string]interface{}{"name": "東京"},
							"temps": []string{"19", "11", "12", "18"},
						},
					},
				},
			},
		},
	}
	body, err := json.Marshal(resp)
	if err != nil {
		t.Fatalf("marshaling fixture: %v", err)
	}
	return body
}

func jmaTestServer(t *testing.T, body []byte) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if _, err := w.Write(body); err != nil {
			t.Errorf("write response: %v", err)
		}
	}))
	t.Cleanup(server.Close)
	return server
}

// testNow は JST 20:00 (通常の cron 実行時刻) を返す。実行時刻に依存しないよう固定する。
func testNow() time.Time {
	n := time.Now().In(jst)
	return time.Date(n.Year(), n.Month(), n.Day(), 20, 0, 0, 0, jst)
}

func tomorrowDates() (today, tomorrow string) {
	today, tomorrow, _ = targetDates(testNow())
	return today, tomorrow
}

func TestFetchTomorrow(t *testing.T) {
	today, tomorrow := tomorrowDates()
	server := jmaTestServer(t, jmaFixture(t, today, tomorrow))

	data, err := FetchForecastAt(server.URL, "東京地方", "東京", testNow())
	if err != nil {
		t.Fatalf("FetchTomorrow() error = %v", err)
	}
	if data.City != "東京地方" {
		t.Errorf("City = %q, want 東京地方", data.City)
	}
	if data.Date != tomorrow {
		t.Errorf("Date = %q, want %q", data.Date, tomorrow)
	}
	// 全角スペースは半角に正規化される
	if data.WeatherText != "くもり 夜遅く 雨" {
		t.Errorf("WeatherText = %q, want %q", data.WeatherText, "くもり 夜遅く 雨")
	}
	if data.TempMax != 18.0 {
		t.Errorf("TempMax = %f, want 18.0", data.TempMax)
	}
	if data.TempMin != 12.0 {
		t.Errorf("TempMin = %f, want 12.0", data.TempMin)
	}
	if data.TodayMax != 19.0 {
		t.Errorf("TodayMax = %f, want 19.0", data.TodayMax)
	}
	if data.TodayMin != 11.0 {
		t.Errorf("TodayMin = %f, want 11.0", data.TodayMin)
	}
}

func TestFetchTomorrow_missingTodayTempEntry(t *testing.T) {
	// 気温の一部が空文字の場合はその項目をスキップする (今日の最低が欠損)
	today, tomorrow := tomorrowDates()

	body := jmaFixture(t, today, tomorrow)
	var resp []map[string]interface{}
	if err := json.Unmarshal(body, &resp); err != nil {
		t.Fatalf("unmarshal fixture: %v", err)
	}
	temps := tempArea(t, resp)
	temps["temps"] = []string{"19", "", "12", "18"}
	mutated, err := json.Marshal(resp)
	if err != nil {
		t.Fatalf("re-marshaling fixture: %v", err)
	}
	body = mutated

	server := jmaTestServer(t, body)
	data, err := FetchForecastAt(server.URL, "東京地方", "東京", testNow())
	if err != nil {
		t.Fatalf("FetchTomorrow() error = %v", err)
	}
	if data.TempMax != 18.0 {
		t.Errorf("TempMax = %f, want 18.0", data.TempMax)
	}
	if data.TempMin != 12.0 {
		t.Errorf("TempMin = %f, want 12.0", data.TempMin)
	}
	if data.TodayMax != 19.0 {
		t.Errorf("TodayMax = %f, want 19.0", data.TodayMax)
	}
	if data.TodayMin != 100 {
		t.Errorf("TodayMin = %f, want 100 (欠損)", data.TodayMin)
	}
}

func TestFetchTomorrow_missingTomorrowMinTemp(t *testing.T) {
	// 明日の最低気温が欠損している場合はエラー (センチネル値を通知しない)
	today, tomorrow := tomorrowDates()

	body := jmaFixture(t, today, tomorrow)
	var resp []map[string]interface{}
	if err := json.Unmarshal(body, &resp); err != nil {
		t.Fatalf("unmarshal fixture: %v", err)
	}
	temps := tempArea(t, resp)
	temps["temps"] = []string{"19", "11", "", "18"}
	mutated, err := json.Marshal(resp)
	if err != nil {
		t.Fatalf("re-marshaling fixture: %v", err)
	}

	server := jmaTestServer(t, mutated)
	_, err = FetchForecastAt(server.URL, "東京地方", "東京", testNow())
	if err == nil {
		t.Error("FetchTomorrow() expected error when tomorrow's min temp is missing")
	}
}

func TestFetchTomorrow_serverError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()

	_, err := FetchForecastAt(server.URL, "東京地方", "東京", testNow())
	if err == nil {
		t.Error("FetchTomorrow() expected error for 500 response")
	}
}

func TestFetchTomorrow_noDataForTomorrow(t *testing.T) {
	// 明日のデータが一切ないレスポンス
	now := time.Now().In(jst)
	yst := now.AddDate(0, 0, -1).Format("2006-01-02")
	today := now.Format("2006-01-02")

	body := jmaFixture(t, yst, today)
	server := jmaTestServer(t, body)

	_, err := FetchForecastAt(server.URL, "東京地方", "東京", testNow())
	if err == nil {
		t.Error("FetchTomorrow() expected error when no data for tomorrow")
	}
}

func TestTargetDates(t *testing.T) {
	tests := []struct {
		name                      string
		now                       time.Time
		wantBase, wantTarget, lbl string
	}{
		{"JST 20:00 は明日", time.Date(2026, 12, 1, 20, 0, 0, 0, jst), "2026-12-01", "2026-12-02", "明日"},
		{"JST 12:00 は明日", time.Date(2026, 12, 2, 12, 0, 0, 0, jst), "2026-12-02", "2026-12-03", "明日"},
		{"JST 11:59 は今日", time.Date(2026, 12, 2, 11, 59, 0, 0, jst), "2026-12-01", "2026-12-02", "今日"},
		{"JST 翌朝 01:47 (UTC 16:47) は今日", time.Date(2026, 12, 1, 16, 47, 0, 0, time.UTC), "2026-12-01", "2026-12-02", "今日"},
		{"JST 翌朝 08:58 (UTC 23:58) は今日", time.Date(2026, 12, 1, 23, 58, 0, 0, time.UTC), "2026-12-01", "2026-12-02", "今日"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			base, target, label := targetDates(tt.now)
			if base != tt.wantBase || target != tt.wantTarget || label != tt.lbl {
				t.Errorf("targetDates() = (%s, %s, %s), want (%s, %s, %s)", base, target, label, tt.wantBase, tt.wantTarget, tt.lbl)
			}
		})
	}
}

func TestFetchForecastAt_delayedRunTargetsToday(t *testing.T) {
	// JST 20:00 実行予定が翌朝 JST 03:00 に遅延した場合は、その日 (今日) の予報を対象にする
	delayed := time.Date(2026, 12, 2, 3, 0, 0, 0, jst)
	base, target, _ := targetDates(delayed)
	server := jmaTestServer(t, jmaFixture(t, base, target))

	data, err := FetchForecastAt(server.URL, "東京地方", "東京", delayed)
	if err != nil {
		t.Fatalf("FetchForecastAt() error = %v", err)
	}
	if data.Date != "2026-12-02" {
		t.Errorf("Date = %q, want 2026-12-02", data.Date)
	}
	if data.Label != "今日" {
		t.Errorf("Label = %q, want 今日", data.Label)
	}
}

// morningFixture は 05時/11時発表を模したレスポンス。今日の最低気温 (00時) が含まれない。
func morningFixture(t *testing.T, today string) []byte {
	t.Helper()
	body := jmaFixture(t, "1999-01-01", today)
	var resp []map[string]interface{}
	if err := json.Unmarshal(body, &resp); err != nil {
		t.Fatalf("unmarshal fixture: %v", err)
	}
	series := asSlice(t, resp[0]["timeSeries"])
	t1 := asMap(t, series[0])
	t1["timeDefines"] = []string{today + "T05:00:00+09:00"}
	asMap(t, asSlice(t, t1["areas"])[0])["weathers"] = []string{"晴れ"}
	t3 := asMap(t, series[2])
	t3["timeDefines"] = []string{today + "T09:00:00+09:00"}
	asMap(t, asSlice(t, t3["areas"])[0])["temps"] = []string{"17"}
	out, err := json.Marshal(resp)
	if err != nil {
		t.Fatalf("re-marshaling fixture: %v", err)
	}
	return out
}

func TestFetchForecastAt_morningTodayWithoutMinTemp(t *testing.T) {
	// 正午前に今日を対象にしても、朝の発表には今日の最低気温が無いだけでエラーにしない
	morning := time.Date(2026, 12, 2, 8, 0, 0, 0, jst)
	server := jmaTestServer(t, morningFixture(t, "2026-12-02"))

	data, err := FetchForecastAt(server.URL, "東京地方", "東京", morning)
	if err != nil {
		t.Fatalf("FetchForecastAt() error = %v", err)
	}
	if data.Label != "今日" || data.Date != "2026-12-02" {
		t.Errorf("Label/Date = %q/%q, want 今日/2026-12-02", data.Label, data.Date)
	}
	if data.TempMax != 17.0 {
		t.Errorf("TempMax = %f, want 17.0", data.TempMax)
	}
	if !data.NoTempMin {
		t.Error("NoTempMin = false, want true")
	}
}

func TestFetchForecastAt_morningTodayWithoutMaxTemp(t *testing.T) {
	// 最高気温まで無い場合は従来どおりエラー
	morning := time.Date(2026, 12, 2, 8, 0, 0, 0, jst)
	body := morningFixture(t, "2026-12-02")
	var resp []map[string]interface{}
	if err := json.Unmarshal(body, &resp); err != nil {
		t.Fatal(err)
	}
	tempArea(t, resp)["temps"] = []string{""}
	mutated, err := json.Marshal(resp)
	if err != nil {
		t.Fatal(err)
	}
	server := jmaTestServer(t, mutated)
	if _, err := FetchForecastAt(server.URL, "東京地方", "東京", morning); err == nil {
		t.Error("expected error when max temp is missing")
	}
}

func TestFetchTomorrow_eveningKeepsMinTempRequired(t *testing.T) {
	// 夜の明日パスでは最低気温が必ず取れ、NoTempMin は false
	today, tomorrow := tomorrowDates()
	server := jmaTestServer(t, jmaFixture(t, today, tomorrow))
	data, err := FetchForecastAt(server.URL, "東京地方", "東京", testNow())
	if err != nil {
		t.Fatal(err)
	}
	if data.NoTempMin {
		t.Error("NoTempMin = true on evening run")
	}
}

// asMap・asSlice は fixture の JSON をたどるための型変換。型が想定と違えばテストを失敗させる。
func asMap(t *testing.T, v interface{}) map[string]interface{} {
	t.Helper()
	m, ok := v.(map[string]interface{})
	if !ok {
		t.Fatalf("want map, got %T", v)
	}
	return m
}

func asSlice(t *testing.T, v interface{}) []interface{} {
	t.Helper()
	s, ok := v.([]interface{})
	if !ok {
		t.Fatalf("want slice, got %T", v)
	}
	return s
}

// tempArea は fixture の気温の系列 (timeSeries[2]) の最初のエリアを返す。
func tempArea(t *testing.T, resp []map[string]interface{}) map[string]interface{} {
	t.Helper()
	ts := asSlice(t, resp[0]["timeSeries"])
	return asMap(t, asSlice(t, asMap(t, ts[2])["areas"])[0])
}
