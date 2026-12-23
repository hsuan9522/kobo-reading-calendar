package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestMappingDefaultRotationPreservesCoordinates(t *testing.T) {
	dev := &touchDev{minX: 0, maxX: 100, minY: 0, maxY: 100}
	m := mapping{w: 100, h: 200, swapXY: false}
	x, y := m.apply(dev, 25, 50)
	if x != 24 || y != 99 {
		t.Fatalf("default mapping = (%d,%d), want (24,99)", x, y)
	}
}

func TestDevicePreviewSizes(t *testing.T) {
	tests := map[string][2]int{
		"nia":    {758, 1024},
		"clara":  {1072, 1448},
		"libra":  {1264, 1680},
		"forma":  {1440, 1920},
		"sage":   {1440, 1920},
		"elipsa": {1404, 1872},
	}

	for name, want := range tests {
		devices, err := devicePreviewSizes(name)
		if err != nil {
			t.Fatalf("devicePreviewSizes(%q): %v", name, err)
		}
		if len(devices) != 1 {
			t.Fatalf("devicePreviewSizes(%q) returned %d devices", name, len(devices))
		}
		if devices[0].w != want[0] || devices[0].h != want[1] {
			t.Fatalf("devicePreviewSizes(%q) = %dx%d, want %dx%d",
				name, devices[0].w, devices[0].h, want[0], want[1])
		}
	}

	devices, err := devicePreviewSizes("all")
	if err != nil {
		t.Fatalf("devicePreviewSizes(all): %v", err)
	}
	if len(devices) != 6 {
		t.Fatalf("devicePreviewSizes(all) returned %d devices, want 6", len(devices))
	}
}

func TestLoadStatsFinishedBooksOnly(t *testing.T) {
	dataDir := t.TempDir()
	records := []map[string]any{
		{"Date": "2024-01-18", "Title": "書名R", "Author": "作者甲", "TotalMinutesRead": 30.0, "TotalBookMinutesRead": 30.0, "IsFinished": 0},
		{"Date": "2024-01-19", "Title": "書名R", "Author": "作者甲", "TotalMinutesRead": 20.0, "TotalBookMinutesRead": 50.0, "IsFinished": 0},
		{"Date": "2024-01-20", "Title": "書名R", "Author": "作者甲", "TotalMinutesRead": 15.0, "TotalBookMinutesRead": 65.0, "IsFinished": 1},
	}
	data, err := json.Marshal(records)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dataDir, "2024-01.json"), data, 0o644); err != nil {
		t.Fatal(err)
	}

	stats, err := LoadStats(dataDir, "2024-01")
	if err != nil {
		t.Fatal(err)
	}
	if len(stats.Books) != 1 {
		t.Fatalf("finished books = %d, want 1", len(stats.Books))
	}
	if stats.Books[0].Title != "書名R" {
		t.Fatalf("finished book title = %q, want 書名R", stats.Books[0].Title)
	}
	if stats.Books[0].Minutes != 65 {
		t.Fatalf("finished book minutes = %d, want 65", stats.Books[0].Minutes)
	}
}

func TestMonthlyColumnsUseCalculatedCapacity(t *testing.T) {
	titles4 := []string{"1", "2", "3", "4"}
	left, right, overflow := monthlyTitleColumns(titles4, 3)
	if len(left) != 3 || len(right) != 1 || overflow != 0 {
		t.Fatalf("4 titles with capacity 3 = left %d, right %d, overflow %d", len(left), len(right), overflow)
	}

	titles8 := []string{"1", "2", "3", "4", "5", "6", "7", "8"}
	left, right, overflow = monthlyTitleColumns(titles8, 3)
	if len(left) != 3 || len(right) != 2 || overflow != 3 {
		t.Fatalf("8 titles with capacity 3 = left %d, right %d, overflow %d", len(left), len(right), overflow)
	}
}

func TestMonthlyColumnCapacityDependsOnRemainingHeight(t *testing.T) {
	pageOneCapacity := monthlyColumnCapacity(345, 444, 19.5)
	sixWeekPageTwoCapacity := monthlyColumnCapacity(374, 444, 17.5)

	if pageOneCapacity != 5 {
		t.Fatalf("page 1 capacity = %d, want 5", pageOneCapacity)
	}
	if sixWeekPageTwoCapacity != 4 {
		t.Fatalf("6-week page 2 capacity = %d, want 4", sixWeekPageTwoCapacity)
	}
}

func TestMonthlyTitleColumns(t *testing.T) {
	tests := []struct {
		name         string
		count        int
		wantLeft     int
		wantRight    int
		wantOverflow int
	}{
		{name: "four books stay in one column", count: 4, wantLeft: 4},
		{name: "five books use two columns", count: 5, wantLeft: 3, wantRight: 2},
		{name: "seven books use capacity beyond three per column", count: 7, wantLeft: 4, wantRight: 3},
		{name: "ten books fill both columns", count: 10, wantLeft: 5, wantRight: 5},
		{name: "eleven books show overflow in the final row", count: 11, wantLeft: 5, wantRight: 4, wantOverflow: 2},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			titles := make([]string, tt.count)
			for i := range titles {
				titles[i] = "書名"
			}
			left, right, overflow := monthlyTitleColumns(titles, 5)
			if len(left) != tt.wantLeft || len(right) != tt.wantRight || overflow != tt.wantOverflow {
				t.Fatalf("layout = left %d, right %d, overflow %d; want left %d, right %d, overflow %d",
					len(left), len(right), overflow, tt.wantLeft, tt.wantRight, tt.wantOverflow)
			}
		})
	}
}

func TestCalendarFirst(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.conf")
	if calendarFirst(path) {
		t.Error("missing file: calendar is first")
	}
	for content, want := range map[string]bool{
		"":                                 false,
		"first_page=stats\n":               false,
		"first_page=3\n":                   false,
		"#first_page=calendar\n":           false,
		"# x\r\nfirst_page = calendar\r\n": true,
	} {
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		if got := calendarFirst(path); got != want {
			t.Errorf("%q: calendarFirst = %t, want %t", content, got, want)
		}
		d := StatsData{Page: 1, CalendarFirst: want}
		if d.showsCalendar() != want {
			t.Errorf("%q: wrong first page", content)
		}
		d.Page = 2
		if d.showsCalendar() == want {
			t.Errorf("%q: wrong second page", content)
		}
	}
}
