package main

import (
	"errors"
	"image"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func writeMonth(t *testing.T, dir, month, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, month+".json"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestLoadStatsTreatsBrokenMonthAsEmpty(t *testing.T) {
	tests := map[string]string{
		"truncated":   `[{"Date":`,
		"not json":    "\x00\x00",
		"wrong shape": `{"Date":"2024-02-01"}`,
		"wrong type":  `[{"Date":"2024-02-01","Title":"書","TotalMinutesRead":60},{"Date":"2024-02-02","Title":"書","TotalMinutesRead":"60"}]`,
	}
	for name, content := range tests {
		t.Run(name, func(t *testing.T) {
			dataDir := t.TempDir()
			writeMonth(t, dataDir, "2024-01", `[{"Date":"2024-01-01","Title":"書","TotalMinutesRead":60}]`)
			writeMonth(t, dataDir, "2024-02", content)

			broken, err := LoadStats(dataDir, "2024-02")
			if err != nil {
				t.Fatalf("broken month could not be shown: %v", err)
			}
			if broken.Month != 2 || broken.TotalMinutes != 0 || len(broken.Calendar) != 0 || len(broken.Books) != 0 {
				t.Fatalf("broken month is not empty: %+v", broken)
			}
			// 熱度圖仍保留同年其他月份，損壞的月份為空白。
			if broken.Habit[0] != 2 || broken.Habit[31] != 0 {
				t.Fatalf("habit = %d, %d; want 2, 0", broken.Habit[0], broken.Habit[31])
			}
			other, err := LoadStats(dataDir, "2024-01")
			if err != nil || other.TotalMinutes != 60 {
				t.Fatalf("other month = %d minutes, err = %v", other.TotalMinutes, err)
			}
		})
	}
}

func TestViewChangeRestoresButtonsOnFailure(t *testing.T) {
	month := time.Date(2024, time.March, 1, 0, 0, 0, 0, time.UTC)
	original := image.NewGray(image.Rect(0, 0, 1, 1))
	overlay := image.NewGray(image.Rect(0, 0, 1, 1))
	next := image.NewGray(image.Rect(0, 0, 1, 1))
	newView := func() *calendarView {
		return &calendarView{
			month: month,
			data:  StatsData{Year: 2024, Month: 3, Page: 2, Pages: 2},
			img:   original,
			hits:  map[string]rect{"close": {0, 0, 10, 10}},
		}
	}
	loading := func() (*image.Gray, error) { return overlay, nil }

	for _, fail := range []bool{true, false} {
		view := newView()
		var drawn []*image.Gray
		var closable []bool
		err := view.change(loading, func() {
			drawn = append(drawn, view.img)
			closable = append(closable, hitStats(view.hits, 5, 5) == "close")
		}, func() error {
			view.month = month.AddDate(0, -1, 0)
			view.data = StatsData{Year: 2024, Month: 2, Page: 1, Pages: 2}
			if fail {
				return errors.New("broken month")
			}
			view.img = next
			view.hits = map[string]rect{"close": {0, 0, 10, 10}}
			return nil
		})
		if (err != nil) != fail {
			t.Fatalf("fail=%t: err = %v", fail, err)
		}
		wantImg, wantMonth, wantPage := next, 2, 1
		if fail {
			wantImg, wantMonth, wantPage = original, 3, 2
		}
		if len(drawn) != 2 || drawn[0] != overlay || drawn[1] != wantImg {
			t.Fatalf("fail=%t: unexpected draw sequence", fail)
		}
		if closable[0] || !closable[1] {
			t.Fatalf("fail=%t: close button usable = %v, want [false true]", fail, closable)
		}
		if int(view.month.Month()) != wantMonth || view.data.Month != wantMonth || view.data.Page != wantPage {
			t.Fatalf("fail=%t: view = %v page %d", fail, view.month, view.data.Page)
		}
	}
}
