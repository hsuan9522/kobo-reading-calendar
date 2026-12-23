// stats.go：閱讀統計畫面（用 gg 繪製）。
//
// 版面以「邏輯座標」寬 366 為基準設計（對照你的截圖），
// 再依實際螢幕寬度等比放大（Clara BW 1072 寬 → 約 2.93 倍）。
// 所有尺寸都寫成邏輯單位，換螢幕只需要改 w/h。
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	stdpng "image/png"
	"log"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/fogleman/gg"
	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
)

// ---------- 資料（到時候由你計算後塞進來） ----------

type BookStat struct {
	Title   string
	Minutes int // 這個月在這本書花的總分鐘
}

type CalendarEntry struct {
	Title   string
	Minutes int
}

type CalendarDay struct {
	Day     int
	Entries []CalendarEntry
}

type StatsData struct {
	Year, Month  int
	Page, Pages  int     // 目前頁 / 總頁數（右上角 "1 / 2"、上一頁/下一頁是否可按）
	TotalMinutes int     // 本月總閱讀分鐘
	DaysRead     int     // 有閱讀的天數
	AvgMinutes   int     // 每日平均分鐘
	Daily        []int   // 每天分鐘，長度 = 該月天數
	Habit        []uint8 // 全年每天的強度 0..4，index 0 = 1/1，長度 = 該年天數
	Books        []BookStat
	Calendar     []CalendarDay

	CalendarFirst bool // 月曆頁排在第一頁（settings.conf 的 first_page）
}

// calendarFirst 讀取設定檔，只有 first_page=calendar 時月曆頁在前，其他情況都是統計頁在前。
func calendarFirst(path string) bool {
	content, _ := os.ReadFile(path)
	for _, line := range strings.Split(string(content), "\n") {
		key, value, _ := strings.Cut(line, "=")
		if strings.TrimSpace(key) == "first_page" {
			return strings.TrimSpace(value) == "calendar"
		}
	}
	return false
}

// showsCalendar 回報目前頁碼對應的是月曆頁還是統計頁。
func (d StatsData) showsCalendar() bool {
	return (d.Page == 1) == d.CalendarFirst
}

var (
	iconCacheMu sync.Mutex
	iconCache   = make(map[string]image.Image)
)

func loadIcon(path string) (image.Image, error) {
	iconCacheMu.Lock()
	defer iconCacheMu.Unlock()
	if cached := iconCache[path]; cached != nil {
		return cached, nil
	}

	f, err := os.Open(besideExe(path))
	if err != nil {
		return nil, err
	}
	defer f.Close()

	src, err := stdpng.Decode(f)
	if err != nil {
		return nil, err
	}
	iconCache[path] = src
	return src, nil
}

type readingJSONRecord struct {
	Date                 string
	Title                string
	Author               string
	TotalMinutesRead     float64
	TotalBookMinutesRead float64
	IsFinished           int
}

// LoadStats loads a YYYY-MM monthly JSON file and builds the data consumed by
// RenderStats. Missing monthly files are treated as no reading data.
func LoadStats(dataDir, monthKey string) (StatsData, error) {
	monthTime, err := time.Parse("2006-01", monthKey)
	if err != nil {
		return StatsData{}, fmt.Errorf("invalid month %q: %w", monthKey, err)
	}

	year, month := monthTime.Year(), int(monthTime.Month())
	daysInMonth := time.Date(year, time.Month(month)+1, 0, 0, 0, 0, 0, time.UTC).Day()
	daily := make([]int, daysInMonth)
	calendarByDay := make(map[int]map[string]int)
	bookMinutes := make(map[string]int)

	readRecords := func(path string) ([]readingJSONRecord, error) {
		data, err := os.ReadFile(path)
		if os.IsNotExist(err) {
			return []readingJSONRecord{}, nil
		}
		if err != nil {
			return nil, err
		}
		if len(bytes.TrimSpace(data)) == 0 {
			return []readingJSONRecord{}, nil
		}
		var records []readingJSONRecord
		if err := json.Unmarshal(data, &records); err != nil {
			// 損壞或格式不符的月份當成沒有資料，畫面以空白顯示。
			log.Printf("treat broken month as empty: %s: %v", path, err)
			return []readingJSONRecord{}, nil
		}
		return records, nil
	}

	monthPath := filepath.Join(dataDir, monthKey+".json")
	records, err := readRecords(monthPath)
	if err != nil {
		return StatsData{}, err
	}

	for _, record := range records {
		date, err := time.Parse("2006-01-02", record.Date)
		if err != nil {
			continue
		}
		if date.Year() != year || int(date.Month()) != month {
			continue
		}

		minutes := int(math.Round(record.TotalMinutesRead))
		if minutes < 0 {
			minutes = 0
		}
		title := strings.TrimSpace(record.Title)
		if title == "" {
			continue
		}

		day := date.Day()
		daily[day-1] += minutes
		if record.IsFinished == 1 {
			cumulativeMinutes := record.TotalBookMinutesRead
			if cumulativeMinutes <= 0 {
				cumulativeMinutes = 0
				for _, cumulativeRecord := range records {
					cumulativeDate, parseErr := time.Parse("2006-01-02", cumulativeRecord.Date)
					if parseErr != nil ||
						cumulativeDate.After(date) ||
						cumulativeRecord.Title != record.Title ||
						cumulativeRecord.Author != record.Author {
						continue
					}
					cumulativeMinutes += cumulativeRecord.TotalMinutesRead
				}
			}
			bookMinutes[title] = int(math.Round(cumulativeMinutes))
		}
		if calendarByDay[day] == nil {
			calendarByDay[day] = make(map[string]int)
		}
		calendarByDay[day][title] += minutes
	}

	calendarDays := make([]CalendarDay, 0, len(calendarByDay))
	for day, entriesByTitle := range calendarByDay {
		entries := make([]CalendarEntry, 0, len(entriesByTitle))
		for title, minutes := range entriesByTitle {
			entries = append(entries, CalendarEntry{Title: title, Minutes: minutes})
		}
		sort.Slice(entries, func(i, j int) bool {
			if entries[i].Minutes != entries[j].Minutes {
				return entries[i].Minutes > entries[j].Minutes
			}
			return entries[i].Title < entries[j].Title
		})
		calendarDays = append(calendarDays, CalendarDay{Day: day, Entries: entries})
	}
	sort.Slice(calendarDays, func(i, j int) bool {
		return calendarDays[i].Day < calendarDays[j].Day
	})

	books := make([]BookStat, 0, len(bookMinutes))
	for title, minutes := range bookMinutes {
		books = append(books, BookStat{Title: title, Minutes: minutes})
	}
	sort.Slice(books, func(i, j int) bool {
		if books[i].Minutes != books[j].Minutes {
			return books[i].Minutes > books[j].Minutes
		}
		return books[i].Title < books[j].Title
	})

	totalMinutes := 0
	daysRead := 0
	for _, minutes := range daily {
		totalMinutes += minutes
		if minutes > 0 {
			daysRead++
		}
	}
	avgMinutes := 0
	if daysRead > 0 {
		avgMinutes = int(math.Round(float64(totalMinutes) / float64(daysRead)))
	}

	daysInYear := time.Date(year, time.January, 1, 0, 0, 0, 0, time.UTC)
	daysInYear = daysInYear.AddDate(1, 0, 0).Add(-24 * time.Hour)
	habit := make([]uint8, daysInYear.YearDay())

	pattern := filepath.Join(dataDir, fmt.Sprintf("%04d-*.json", year))
	files, err := filepath.Glob(pattern)
	if err != nil {
		return StatsData{}, err
	}
	for _, path := range files {
		records, err := readRecords(path)
		if err != nil {
			// 其他月份讀取失敗只影響熱度圖，不該擋住目前月份。
			log.Printf("skip month in heatmap: %v", err)
			continue
		}
		yearDaily := make(map[int]int)
		for _, record := range records {
			date, err := time.Parse("2006-01-02", record.Date)
			if err != nil || date.Year() != year {
				continue
			}
			minutes := int(math.Round(record.TotalMinutesRead))
			if minutes > 0 {
				yearDaily[date.YearDay()-1] += minutes
			}
		}
		for index, minutes := range yearDaily {
			if index >= len(habit) {
				continue
			}
			switch {
			case minutes >= 180:
				habit[index] = 4
			case minutes >= 120:
				habit[index] = 3
			case minutes >= 60:
				habit[index] = 2
			default:
				habit[index] = 1
			}
		}
	}

	return StatsData{
		Year:         year,
		Month:        month,
		Page:         1,
		Pages:        2,
		TotalMinutes: totalMinutes,
		DaysRead:     daysRead,
		AvgMinutes:   avgMinutes,
		Daily:        daily,
		Habit:        habit,
		Books:        books,
		Calendar:     calendarDays,
	}, nil
}

// ---------- 主函式 ----------

// RenderStats 回傳灰階畫布與各按鈕的觸控判定區（畫布像素座標）。
func RenderStats(d StatsData, w, h int, regPath, boldPath string) (*image.Gray, map[string]rect, error) {
	ss := max(SuperSample, 1)
	r := &renderer{
		dc:    gg.NewContext(w*ss, h*ss),
		k:     float64(w*ss) / 366.0,
		reg:   regPath,
		bold:  boldPath,
		faces: map[string]font.Face{},
	}
	r.dc.SetRGB(1, 1, 1)
	r.dc.Clear()

	const (
		L       = 18.0  // 左邊界
		R       = 348.0 // 右邊界
		footTop = 444.0
	)
	k := r.k
	hits := map[string]rect{}
	addHit := func(name string, x0, y0, x1, y1 float64) {
		ko := float64(w) / 366.0 // 判定區用最終輸出的像素座標
		hits[name] = rect{int(x0 * ko), int(y0 * ko), int(x1 * ko), int(y1 * ko)}
	}

	// ---- 頂端：頁碼 + 分隔線 ----
	r.text(fmt.Sprintf("%d / %d", d.Page, d.Pages), R, 26, 8, false, 110, 1, 0.5)
	r.hline(L, R, 38, 1.2, 0)

	// ---- 標題列：‹  2024 年 2 月閱讀統計  › ----
	r.text(fmt.Sprintf("%d 年 %d 月", d.Year, d.Month), 183, 53, 15, true, 0, 0.5, 0.5)

	prevEnabled := d.Year > 2023 || d.Year == 2023 && d.Month > 1
	now := time.Now()
	nextEnabled := d.Year < now.Year() || d.Year == now.Year() && d.Month < int(now.Month())
	r.circleButton(30, 57, 10, -1, prevEnabled)
	r.circleButton(336, 57, 10, +1, nextEnabled)
	if prevEnabled {
		addHit("month_prev", 10, 40, 56, 80)
	}
	if nextEnabled {
		addHit("month_next", 310, 40, 356, 80)
	}

	if d.showsCalendar() {
		r.drawCalendarPage(d, L, R, addHit)
		if r.err != nil {
			return nil, nil, r.err
		}
		return downscaleGray(r.dc.Image().(*image.RGBA), w, h, ss), hits, nil
	}

	// ---- 三張摘要卡 ----
	cardW := (R - L - 12) / 3
	cards := []struct {
		label string
		parts []seg
	}{
		{"總閱讀時間", []seg{
			{fmt.Sprintf("%d", d.TotalMinutes/60), 17, true},
			{"時 ", 10, false},
			{fmt.Sprintf("%02d", d.TotalMinutes%60), 17, true},
			{"分", 10, false},
		}},
		{"有閱讀的日子", []seg{
			{fmt.Sprintf("%d", d.DaysRead), 17, true},
			{fmt.Sprintf(" / %d 天", len(d.Daily)), 10, false},
		}},
		{"每日平均", []seg{
			{fmt.Sprintf("%d", d.AvgMinutes), 17, true},
			{" 分", 10, false},
		}},
	}
	for i, c := range cards {
		x := L + float64(i)*(cardW+6)
		r.roundRect(x, 82, cardW, 50, 7, 1.2, 0)
		r.text(c.label, x+7, 90, 8, false, 90, 0, 0.5)
		r.segsRight(x+cardW-9, 122, c.parts)
	}

	// ---- 每日閱讀時間（長條圖）----
	r.text("每日閱讀時間", L, 146, 10.5, true, 0, 0, 0.5)
	r.text("分鐘．日", R, 146, 8, false, 110, 1, 0.5)
	r.drawBarChart(d.Daily, 40, R, 162, 209)

	// ---- 閱讀趨勢（全年熱度圖）----
	r.text("閱讀趨勢", L, 233, 10.5, true, 0, 0, 0.5)
	r.font(true, 10.5)
	titleWidth, _ := r.dc.MeasureString("閱讀趨勢")
	r.text(fmt.Sprintf(" / %d 全年", d.Year), L+titleWidth/r.k+2, 234, 8, false, 110, 0, 0.5)
	// 圖例：少 □□□□□ 多
	ly := 240.0 // 離月份標籤留出空隙
	bs := 5.0   // 示意方塊大小
	r.text("多", R, ly-3, 7.5, false, 90, 1, 0.5)
	lx := R - 10 - bs
	for i := 4; i >= 0; i-- {
		r.gray(int(heatGray[i]))
		r.dc.DrawRectangle(lx*k, (ly-bs/2)*k, bs*k, bs*k)
		r.dc.Fill()
		r.gray(120)
		r.dc.SetLineWidth(0.6 * k)
		r.dc.DrawRectangle(lx*k, (ly-bs/2)*k, bs*k, bs*k)
		r.dc.Stroke()
		lx -= bs + 2
	}
	r.text("少", lx+bs-1, ly-3, 7.5, false, 90, 1, 0.5)

	r.drawHeatmap(d, L, R, 247, 293)

	// ---- 分隔線 + 本月讀完 ----
	r.hline(L, R, 316, 1.0, 0)
	r.text("本月讀完", L, 325, 10.5, true, 0, 0, 0.5)
	r.text("書名 / 閱讀累計時長", R, 325, 8, false, 110, 1, 0.5)
	const rowH = 17.5
	columnCapacity := monthlyColumnCapacity(345, footTop, rowH)
	leftBooks, rightBooks, overflow := monthlyBookColumns(d.Books, columnCapacity)
	drawMonthlyBookColumn := func(x0, x1 float64, books []BookStat) {
		for i, b := range books {
			cy := 345 + float64(i)*rowH
			dur := fmt.Sprintf("/ %d 小時 %d 分", b.Minutes/60, b.Minutes%60)
			r.font(false, 10)
			dw, _ := r.dc.MeasureString(dur)
			r.text(dur, x1, cy, 8, false, 30, 1, 0.5)
			r.text(r.fit(b.Title, 9, x1-x0-dw/k-10), x0, cy, 10, false, 0, 0, 0.5)
		}
	}
	colMid := L + (R-L)/2
	if len(rightBooks) == 0 && overflow == 0 {
		drawMonthlyBookColumn(L, R, leftBooks)
	} else {
		drawMonthlyBookColumn(L, colMid-6, leftBooks)
	}
	if len(rightBooks) > 0 {
		drawMonthlyBookColumn(colMid+6, R, rightBooks)
	}
	if overflow > 0 {
		colMid := L + (R-L)/2
		cy := 345 + float64(columnCapacity-1)*rowH
		r.text(fmt.Sprintf("+%d", overflow), R, cy, 10, true, 30, 1, 0.5)
		r.hline(colMid+6, R, cy+rowH/2+3, 0.6, 200)
	}
	for i := 0; i < len(leftBooks); i++ {
		cy := 345 + float64(i)*rowH
		if i < len(leftBooks)-1 {
			r.hline(L, R, cy+rowH/2+3, 0.6, 200)
		}
	}

	r.drawFooter(d, L, R, footTop, addHit)

	if r.err != nil {
		return nil, nil, r.err
	}

	// 轉成灰階給 fbink
	return downscaleGray(r.dc.Image().(*image.RGBA), w, h, ss), hits, nil
}

// SuperSample：用幾倍解析度繪製再縮小（邊緣較平滑）。1 = 不超取樣。
// 2 在 Kobo 上記憶體約 25MB；電腦預覽可以設 3 看看效果。
var SuperSample = 2

// downscaleGray 把 ss 倍大的畫布以區塊平均縮回 w×h 的灰階圖。
func downscaleGray(src *image.RGBA, w, h, ss int) *image.Gray {
	out := image.NewGray(image.Rect(0, 0, w, h))
	n := ss * ss
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			sum := 0
			for dy := 0; dy < ss; dy++ {
				i := (y*ss+dy)*src.Stride + x*ss*4
				for dx := 0; dx < ss; dx++ {
					sum += int(src.Pix[i]) // 內容都是灰階，取 R 即可
					i += 4
				}
			}
			out.Pix[y*out.Stride+x] = uint8(sum / n)
		}
	}
	return out
}

// hitStats 給觸控用：回傳點到哪個按鈕。
func hitStats(hits map[string]rect, x, y int) string {
	for name, rc := range hits {
		if rc.contains(x, y) {
			return name
		}
	}
	return ""
}

// ---------- 元件 ----------

func (r *renderer) drawBarChart(vals []int, x0, x1, top, bottom float64) {
	k := r.k
	n := len(vals)
	if n == 0 {
		return
	}
	maxV := 0
	for _, v := range vals {
		maxV = max(maxV, v)
	}
	step := ((maxV+2)/3 + 9) / 10 * 10 // 三格，每格取整到 10 分
	step = max(step, 10)
	axisMax := float64(step * 3)

	// 左側刻度
	for i := 0; i <= 3; i++ {
		y := bottom - float64(i)*(bottom-top)/3
		r.text(fmt.Sprintf("%d", i*step), x0-6, y, 7.5, false, 90, 1, 0.5)
	}

	slot := (x1 - x0) / float64(n)
	bw := slot * 0.72
	for i, v := range vals {
		if v <= 0 {
			continue
		}
		bh := float64(v) / axisMax * (bottom - top)
		bx := x0 + float64(i)*slot + (slot-bw)/2
		r.gray(30)
		r.dc.DrawRectangle(bx*k, (bottom-bh)*k, bw*k, bh*k)
		r.dc.Fill()
	}
	r.hline(x0, x1, bottom, 0.8, 120)

	// X 軸日期
	for _, day := range []int{1, 5, 10, 15, 20, 25, n} {
		if day > n || (day != n && n-day < 3 && day > 1) {
			continue
		}
		cx := x0 + (float64(day-1)+0.5)*slot
		r.text(fmt.Sprintf("%d", day), cx, bottom+6, 7.5, false, 90, 0.5, 0.5)
	}
}

func (r *renderer) drawCalendarPage(d StatsData, L, R float64, addHit func(string, float64, float64, float64, float64)) {
	// r.text("閱讀日曆", L, 82, 10.5, true, 0, 0, 0.5)
	// r.text("點選書名查看每日閱讀時間", R, 82, 8, false, 110, 1, 0.5)

	const gridTop = 92.0
	colW := (R - L) / 7
	weekdays := []string{"一", "二", "三", "四", "五", "六", "日"}
	for i, label := range weekdays {
		r.text(label, L+colW*(float64(i)+0.5), gridTop-10, 8.5, false, 90, 0.5, 0.5)
	}

	first := time.Date(d.Year, time.Month(d.Month), 1, 0, 0, 0, 0, time.UTC)
	offset := (int(first.Weekday()) + 6) % 7
	daysInMonth := time.Date(d.Year, time.Month(d.Month)+1, 0, 0, 0, 0, 0, time.UTC).Day()
	weeks := (offset + daysInMonth + 6) / 7
	rowH := 42.0

	entriesByDay := make(map[int][]CalendarEntry)
	for _, day := range d.Calendar {
		entriesByDay[day.Day] = day.Entries
	}
	bookColors := calendarBookColors(d)

	for week := 0; week < weeks; week++ {
		y := gridTop + float64(week)*rowH
		r.hline(L, R, y, 0.7, 160)
		for col := 0; col < 7; col++ {
			x := L + float64(col)*colW
			if col > 0 {
				r.gray(160)
				r.dc.SetLineWidth(0.7 * r.k)
				r.dc.DrawLine(x*r.k, y*r.k, x*r.k, (y+rowH)*r.k)
				r.dc.Stroke()
			}
			idx := week*7 + col - offset + 1
			if idx < 1 || idx > daysInMonth {
				continue
			}
			// 日期數字
			r.text(fmt.Sprintf("%d", idx), x+4, y+4, 7.5, false, 0, 0, 0.5)
		}

		type span struct {
			title      string
			start, end int
		}
		spans := make([]span, 0)
		titleRuns := make(map[string][]span)
		for _, day := range d.Calendar {
			for _, entry := range day.Entries {
				runs := titleRuns[entry.Title]
				if len(runs) == 0 || runs[len(runs)-1].end != day.Day-1 {
					runs = append(runs, span{entry.Title, day.Day, day.Day})
				} else {
					runs[len(runs)-1].end = day.Day
				}
				titleRuns[entry.Title] = runs
			}
		}
		for _, runs := range titleRuns {
			for _, run := range runs {
				if run.end > run.start {
					spans = append(spans, run)
				}
			}
		}

		sort.Slice(spans, func(i, j int) bool {
			if spans[i].start == spans[j].start {
				return spans[i].title < spans[j].title
			}
			return spans[i].start < spans[j].start
		})

		weekStart := (week)*7 - offset + 1
		weekEnd := weekStart + 6
		occupied := [2][7]bool{}
		for _, s := range spans {
			start := max(s.start, weekStart)
			end := min(s.end, weekEnd)
			if start > end {
				continue
			}
			startCol := start - weekStart
			endCol := end - weekStart
			lane := -1
			for candidate := 0; candidate < 2; candidate++ {
				free := true
				for col := startCol; col <= endCol; col++ {
					if occupied[candidate][col] {
						free = false
						break
					}
				}
				if free {
					lane = candidate
					break
				}
			}
			if lane < 0 {
				continue
			}
			for col := startCol; col <= endCol; col++ {
				occupied[lane][col] = true
			}
			x0 := L + float64(startCol)*colW + 1
			x1 := L + float64(endCol+1)*colW - 1
			by := y + 12
			if lane == 1 {
				by = y + 23
			}
			color := bookColors[s.title]
			r.gray(color.background)
			r.dc.DrawRectangle(x0*r.k, by*r.k, (x1-x0)*r.k, 10*r.k)
			r.dc.Fill()
			titleSize := 6.0
			r.text(r.ellipsis(s.title, titleSize, x1-x0-5), x0+3, by+3, titleSize, false, color.text, 0, 0.5)
		}

		// Display at most two standalone titles per date; older/extra titles become +more.
		for col := 0; col < 7; col++ {
			idx := week*7 + col - offset + 1
			if idx < 1 || idx > daysInMonth {
				continue
			}
			standalone := make([]CalendarEntry, 0)
			for _, entry := range entriesByDay[idx] {
				coveredBySpan := false
				for _, s := range spans {
					if s.title == entry.Title && idx >= s.start && idx <= s.end {
						coveredBySpan = true
						break
					}
				}
				if coveredBySpan {
					continue
				}
				duplicate := false
				for _, existing := range standalone {
					if existing.Title == entry.Title {
						duplicate = true
						break
					}
				}
				if !duplicate {
					standalone = append(standalone, entry)
				}
			}
			for i, entry := range standalone {
				if i >= 2 {
					moreY := y + 40
					r.text("+more", L+float64(col+1)*colW-3, moreY, 6, true, 0, 1, 0.5)
					break
				}
				lane := -1
				for candidate := 0; candidate < 2; candidate++ {
					if !occupied[candidate][col] {
						lane = candidate
						break
					}
				}
				if lane < 0 {
					r.text("+more", L+float64(col+1)*colW-3, y+35, 6, true, 0, 1, 0.5)
					break
				}
				occupied[lane][col] = true
				by := y + 12
				if lane == 1 {
					by = y + 23
				}
				x0 := L + float64(col)*colW + 1
				x1 := L + float64(col+1)*colW - 1
				color := bookColors[entry.Title]
				r.gray(color.background)
				r.dc.DrawRectangle(x0*r.k, by*r.k, (x1-x0)*r.k, 10*r.k)
				r.dc.Fill()
				r.text(r.ellipsis(entry.Title, 6.0, x1-x0-5), x0+3, by+3, 6.0, false, color.text, 0, 0.5)
			}
		}
	}
	r.hline(L, R, gridTop+float64(weeks)*rowH, 0.7, 160)

	monthlyY := gridTop + float64(weeks)*rowH + 15
	// r.hline(L, R, monthlyY-16, 1.0, 0)
	r.text("本月閱讀", L, monthlyY-2, 10.5, true, 0, 0, 0.5)
	r.text("每月累計", R, monthlyY-2, 8, false, 110, 1, 0.5)

	aggregate := make(map[string]int)
	order := make([]string, 0)
	for _, day := range d.Calendar {
		for _, entry := range day.Entries {
			if _, ok := aggregate[entry.Title]; !ok {
				order = append(order, entry.Title)
			}
			aggregate[entry.Title] += entry.Minutes
		}
	}
	if len(order) == 0 {
		for _, book := range d.Books {
			order = append(order, book.Title)
			aggregate[book.Title] = book.Minutes
		}
	}

	rowH2 := 15.5
	const footTop = 444.0
	titleCapacity := monthlyColumnCapacity(monthlyY+15, footTop, rowH2)
	leftTitles, rightTitles, overflow := monthlyTitleColumns(order, titleCapacity)
	drawMonthlyTitleColumn := func(x0, x1 float64, titles []string) {
		for i, title := range titles {
			minutes := aggregate[title]
			cy := monthlyY + 15 + float64(i)*rowH2
			dur := fmt.Sprintf("/ %d 小時 %d 分", minutes/60, minutes%60)
			r.font(false, 9.5)
			dw, _ := r.dc.MeasureString(dur)
			r.text(r.fit(title, 9, x1-x0-dw/r.k-10), x0, cy, 9.5, false, 0, 0, 0.5)
			r.text(dur, x1, cy, 8, false, 70, 1, 0.5)
		}
	}
	colMid := L + (R-L)/2
	if len(rightTitles) == 0 && overflow == 0 {
		drawMonthlyTitleColumn(L, R, leftTitles)
	} else {
		drawMonthlyTitleColumn(L, colMid-6, leftTitles)
	}
	if len(rightTitles) > 0 {
		drawMonthlyTitleColumn(colMid+6, R, rightTitles)
	}
	if overflow > 0 {
		cy := monthlyY + 15 + float64(titleCapacity-1)*rowH2
		r.text(fmt.Sprintf("+%d", overflow), R, cy, 9.5, true, 30, 1, 0.5)
		r.hline(colMid+6, R, cy+rowH2/2+3, 0.6, 200)
	}
	if len(rightTitles) == 0 && overflow == 0 {
		for i := 0; i < len(leftTitles); i++ {
			cy := monthlyY + 15 + float64(i)*rowH2
			if i < len(leftTitles)-1 {
				r.hline(L, R, cy+rowH2/2+3, 0.6, 200)
			}
		}
	} else {
		for i := 0; i < len(leftTitles); i++ {
			cy := monthlyY + 15 + float64(i)*rowH2
			if i < len(leftTitles)-1 {
				r.hline(L, colMid-6, cy+rowH2/2+3, 0.6, 200)
			}
		}
		for i := 0; i < len(rightTitles); i++ {
			cy := monthlyY + 15 + float64(i)*rowH2
			if i < len(rightTitles)-1 {
				r.hline(colMid+6, R, cy+rowH2/2+3, 0.6, 200)
			}
		}
	}

	r.drawFooter(d, L, R, footTop, addHit)
}

// Both pages use the same footer and button hit areas.
func (r *renderer) drawFooter(d StatsData, L, R, footTop float64, addHit func(string, float64, float64, float64, float64)) {
	const footBot = 494.0
	const btnH = 23.0
	by := (footTop+footBot)/2 - btnH/2
	r.hline(L, R, footTop, 1.0, 0)
	r.closeButton(L, by, 35, btnH)
	r.resetButton(L+41, by, 35, btnH)
	r.pageButton(R-137, by, 65, btnH, "上一頁", d.Page > 1)
	r.pageButton(R-65, by, 65, btnH, "下一頁", d.Page < d.Pages)
	if d.Page > 1 {
		addHit("prev", R-160, footTop, R-74, footBot)
	}
	if d.Page < d.Pages {
		addHit("next", R-80, footTop, R+6, footBot)
	}
	addHit("close", L-6, footTop, L+54, footBot)
	addHit("month_reset", L+35, footTop, L+95, footBot)
}

var heatGray = [5]uint8{236, 200, 150, 90, 20}

func monthlyColumnCapacity(firstRowY, footTop, rowHeight float64) int {
	if rowHeight <= 0 {
		return 1
	}
	lastRowLimit := footTop - 12
	capacity := int(math.Floor((lastRowLimit-firstRowY)/rowHeight)) + 1
	return max(1, capacity)
}

func monthlyBookColumns(books []BookStat, columnCapacity int) (left, right []BookStat, overflow int) {
	columnCapacity = max(1, columnCapacity)
	if len(books) <= 4 && len(books) <= columnCapacity {
		return append([]BookStat(nil), books...), nil, 0
	}
	leftCount := min(len(books), columnCapacity)
	if len(books) > 4 {
		leftCount = min((len(books)+1)/2, columnCapacity)
	}
	remaining := len(books) - leftCount
	rightCount := min(remaining, columnCapacity)
	overflowCount := remaining - rightCount
	if overflowCount > 0 && rightCount == columnCapacity {
		rightCount--
		overflowCount = remaining - rightCount
	}
	left = append([]BookStat(nil), books[:leftCount]...)
	right = append([]BookStat(nil), books[leftCount:leftCount+rightCount]...)
	overflow = overflowCount
	return left, right, overflow
}

func monthlyTitleColumns(titles []string, columnCapacity int) (left, right []string, overflow int) {
	columnCapacity = max(1, columnCapacity)
	if len(titles) <= 4 && len(titles) <= columnCapacity {
		return append([]string(nil), titles...), nil, 0
	}
	leftCount := min(len(titles), columnCapacity)
	if len(titles) > 4 {
		leftCount = min((len(titles)+1)/2, columnCapacity)
	}
	remaining := len(titles) - leftCount
	rightCount := min(remaining, columnCapacity)
	overflowCount := remaining - rightCount
	if overflowCount > 0 && rightCount == columnCapacity {
		rightCount--
		overflowCount = remaining - rightCount
	}
	left = append([]string(nil), titles[:leftCount]...)
	right = append([]string(nil), titles[leftCount:leftCount+rightCount]...)
	overflow = overflowCount
	return left, right, overflow
}

func (r *renderer) drawHeatmap(d StatsData, x0, x1, top, bottom float64) {
	k := r.k
	off := int(time.Date(d.Year, 1, 1, 0, 0, 0, 0, time.UTC).Weekday()) // 週日 = 0
	cols := (off+len(d.Habit)+6)/7 + 0
	cw := (x1 - x0) / float64(cols)
	ch := (bottom - top) / 7
	gap := 0.7

	for i, lv := range d.Habit {
		idx := i + off
		c, row := idx/7, idx%7
		g := heatGray[min(int(lv), 4)]
		r.gray(int(g))
		r.dc.DrawRectangle((x0+float64(c)*cw)*k, (top+float64(row)*ch)*k, (cw-gap)*k, (ch-gap)*k)
		r.dc.Fill()
	}

	// 月份標籤：放在每月 1 號所在的欄
	for m := 1; m <= 12; m++ {
		yd := time.Date(d.Year, time.Month(m), 1, 0, 0, 0, 0, time.UTC).YearDay() - 1
		c := (yd + off) / 7
		r.text(fmt.Sprintf("%d月", m), x0+float64(c)*cw, bottom+4, 8, false, 60, 0, 0.5)
	}
}

// circleButton 畫圓形按鈕，dir=-1 是「‹」，+1 是「›」。
func (r *renderer) circleButton(cx, cy, rad float64, dir float64, enabled bool) {
	k := r.k
	if enabled {
		r.gray(0)
	} else {
		r.gray(200)
	}
	r.dc.SetLineWidth(1 * k)
	r.dc.DrawCircle(cx*k, cy*k, rad*k)
	r.dc.Stroke()
	s := 3.2
	r.dc.SetLineWidth(1.6 * k)
	if enabled {
		r.gray(0)
	} else {
		r.gray(190)
	}
	r.dc.MoveTo((cx-dir*s*0.5)*k, (cy-s*1.3)*k)
	r.dc.LineTo((cx+dir*s*0.5)*k, cy*k)
	r.dc.LineTo((cx-dir*s*0.5)*k, (cy+s*1.3)*k)
	r.dc.Stroke()
}

func (r *renderer) drawIcon(path string, x, y, w, h float64, logicalSize int) bool {
	src, err := loadIcon(path)
	if err != nil {
		return false
	}

	size := max(1, int(math.Round(float64(logicalSize)*r.k)))
	icon := image.NewRGBA(image.Rect(0, 0, size, size))
	xdraw.CatmullRom.Scale(icon, icon.Bounds(), src, src.Bounds(), xdraw.Over, nil)

	dx := int(math.Round((x+w/2)*r.k)) - size/2
	dy := int(math.Round((y+h/2)*r.k)) - size/2
	r.dc.DrawImage(icon, dx, dy)
	return true
}

// closeButton 畫與上下頁同樣式的圓角框，中間是 ✕ 圖示。
func (r *renderer) closeButton(x, y, w, h float64) {
	r.roundRect(x, y, w, h, 5, 1.2, 0)
	r.drawIcon("assets/close.png", x, y, w, h, 17)
}

// resetButton 畫回到當月的環形箭頭圖示。
func (r *renderer) resetButton(x, y, w, h float64) {
	r.roundRect(x, y, w, h, 5, 1.2, 0)
	r.drawIcon("assets/reset.png", x, y, w, h, 19)
}

func (r *renderer) pageButton(x, y, w, h float64, label string, enabled bool) {
	if enabled {
		r.roundRect(x, y, w, h, 5, 1.2, 0)
		r.text(label, x+w/2, y+h/2-3, 10, true, 0, 0.5, 0.5)
	} else {
		r.roundRect(x, y, w, h, 5, 1.0, 200)
		r.text(label, x+w/2, y+h/2-3, 10, false, 190, 0.5, 0.5)
	}
}

// RenderLoadingOverlay 在目前畫面正中央疊加一個小型載入框。
func RenderLoadingOverlay(base *image.Gray, w, h int, regPath, boldPath string) (*image.Gray, error) {
	r := &renderer{
		dc:    gg.NewContextForImage(base),
		k:     float64(w) / 366.0,
		reg:   regPath,
		bold:  boldPath,
		faces: map[string]font.Face{},
	}

	// 1. 先畫白底（記得乘上 r.k 縮放比例）
	r.gray(255) // 若 255 不是白色請改用 r.dc.SetRGB(1, 1, 1)
	r.dc.DrawRoundedRectangle((183-50)*r.k, (247-22)*r.k, 100*r.k, 44*r.k, 8*r.k)
	r.dc.Fill()

	// 2. 再呼叫你原本的黑框與文字（確保畫框前顏色有設回黑色）
	r.roundRect(183-50, 247-22, 100, 44, 8, 1.2, 0)
	r.text("載入中…", 183, 243, 12, true, 0, 0.5, 0.5)
	if r.err != nil {
		return nil, r.err
	}

	overlay := r.dc.Image().(*image.RGBA)
	result := image.NewGray(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := overlay.RGBAAt(x, y)
			result.SetGray(x, y, color.Gray{Y: uint8((int(c.R)*299 + int(c.G)*587 + int(c.B)*114) / 1000)})
		}
	}
	return result, nil
}

// ---------- 繪圖底層 ----------

type seg struct {
	s    string
	size float64
	bold bool
}

type renderer struct {
	dc        *gg.Context
	k         float64
	reg, bold string
	faces     map[string]font.Face
	err       error
}

// gray 設定灰階顏色，v 為 0（黑）到 255（白）。
func (r *renderer) gray(v int) {
	r.dc.SetRGB255(v, v, v)
}

// loadFace 用 opentype 載入字型（px 為像素大小）。
// 不用 gg.LoadFontFace：它底層的光柵器遇到「重疊輪廓」（可變字型常見）
// 會把重疊處挖空，造成「4」中間、「年」等字出現白塊。
// opentype 的光柵器把重疊視為實心，另外也支援 .otf。
func loadFace(path string, px float64) (font.Face, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	f, err := opentype.Parse(data)
	if err != nil {
		return nil, err
	}
	return opentype.NewFace(f, &opentype.FaceOptions{
		Size:    px,
		DPI:     72, // 72 DPI 時 Size 就是像素
		Hinting: font.HintingNone,
	})
}

// RenderStatusCard draws a full-screen status card for snapshot-based workflows.
func RenderStatusCard(text string, w, h int, fontPath string) (image.Image, error) {
	dc := gg.NewContext(w, h)
	dc.SetRGB(1, 1, 1)
	dc.Clear()

	scale := float64(w) / 1072
	margin := 30 * scale
	cardH := 160 * scale
	cardY := 30 * scale

	dc.SetRGB(0, 0, 0)
	dc.DrawRoundedRectangle(margin, cardY, float64(w)-2*margin, cardH, 36*scale)
	dc.SetLineWidth(8 * scale)
	dc.Stroke()

	face, err := loadFace(fontPath, 68*scale)
	if err != nil {
		return nil, err
	}
	dc.SetFontFace(face)
	dc.SetRGB(0, 0, 0)
	dc.DrawStringAnchored(text, float64(w)/2, cardY+cardH/2, 0.5, 0.5)

	return dc.Image(), nil
}

func (r *renderer) font(bold bool, size float64) {
	if r.err != nil {
		return
	}
	key := fmt.Sprintf("%v-%.2f", bold, size)
	f, ok := r.faces[key]
	if !ok {
		path := r.reg
		if bold && r.bold != "" {
			path = r.bold
		}
		face, err := loadFace(path, size*r.k)
		if err != nil {
			r.err = fmt.Errorf("載入字型 %q 失敗：%w", path, err)
			return
		}
		r.faces[key] = face
		f = face
	}
	r.dc.SetFontFace(f)
}

// text：座標用邏輯單位；ax/ay 是對齊（0=左/上、0.5=置中、1=右/下）。
func (r *renderer) text(s string, x, y, size float64, bold bool, gray int, ax, ay float64) {
	r.font(bold, size)
	if r.err != nil {
		return
	}
	r.gray(gray)
	r.dc.DrawStringAnchored(s, x*r.k, y*r.k, ax, ay)
}

// segs 沿著基線從左到右畫大小不同的文字（y 是基線）。
func (r *renderer) segs(x, baseline float64, parts []seg) {
	for _, p := range parts {
		r.font(p.bold, p.size)
		if r.err != nil {
			return
		}
		r.gray(0)
		r.dc.DrawString(p.s, x*r.k, baseline*r.k)
		w, _ := r.dc.MeasureString(p.s)
		x += w / r.k
	}
}

func (r *renderer) segsRight(right, baseline float64, parts []seg) {
	total := 0.0
	for _, p := range parts {
		r.font(p.bold, p.size)
		if r.err != nil {
			return
		}
		w, _ := r.dc.MeasureString(p.s)
		total += w / r.k
	}
	r.segs(right-total, baseline, parts)
}

// fit 太長的字串截斷加「…」。
func (r *renderer) fit(s string, size, maxW float64) string {
	r.font(false, size)
	if r.err != nil {
		return s
	}
	rs := []rune(s)
	for len(rs) > 1 {
		cand := string(rs)
		if w, _ := r.dc.MeasureString(cand); w/r.k <= maxW {
			return cand
		}
		rs = rs[:len(rs)-1]
		if len(rs) > 1 {
			if w, _ := r.dc.MeasureString(string(rs) + "…"); w/r.k <= maxW {
				return string(rs) + "…"
			}
		}
	}
	return string(rs)
}

func (r *renderer) ellipsis(s string, size, maxW float64) string {
	r.font(false, size)
	if r.err != nil {
		return s
	}
	if w, _ := r.dc.MeasureString(s); w/r.k <= maxW {
		return s
	}
	rs := []rune(s)
	for len(rs) > 0 {
		cand := string(rs) + "..."
		if w, _ := r.dc.MeasureString(cand); w/r.k <= maxW {
			return cand
		}
		rs = rs[:len(rs)-1]
	}
	return "..."
}

func calendarBookColors(d StatsData) map[string]struct {
	background int
	text       int
} {
	palette := []int{200, 120, 40, 210, 175, 75, 150, 95}
	colors := make(map[string]struct {
		background int
		text       int
	})
	seen := make(map[string]bool)
	index := 0
	for _, day := range d.Calendar {
		for _, entry := range day.Entries {
			if seen[entry.Title] {
				continue
			}
			seen[entry.Title] = true
			background := palette[index%len(palette)]
			text := 0
			if background < 160 {
				text = 255
			}
			colors[entry.Title] = struct {
				background int
				text       int
			}{background, text}
			index++
		}
	}
	return colors
}

func (r *renderer) wrap(s string, size, maxW float64) []string {
	r.font(false, size)
	if r.err != nil {
		return []string{s}
	}
	words := []rune(s)
	lines := make([]string, 0, 2)
	start := 0
	for start < len(words) {
		end := start + 1
		for end < len(words) {
			cand := string(words[start:end])
			w, _ := r.dc.MeasureString(cand)
			if w/r.k > maxW {
				break
			}
			end++
		}
		cand := string(words[start:end])
		w, _ := r.dc.MeasureString(cand)
		if w/r.k > maxW && end > start+1 {
			end--
		}
		lines = append(lines, string(words[start:end]))
		start = end
	}
	return lines
}

func (r *renderer) hline(x0, x1, y, w float64, gray int) {
	r.gray(gray)
	r.dc.SetLineWidth(w * r.k)
	r.dc.DrawLine(x0*r.k, y*r.k, x1*r.k, y*r.k)
	r.dc.Stroke()
}

func (r *renderer) roundRect(x, y, w, h, rad, lw float64, gray int) {
	k := r.k
	r.gray(gray)
	r.dc.SetLineWidth(lw * k)
	r.dc.DrawRoundedRectangle(x*k, y*k, w*k, h*k, rad*k)
	r.dc.Stroke()
}

// ---------- 預覽用假資料（對照截圖） ----------

func SampleStats() StatsData {
	daily := []int{0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 104, 31, 166, 145, 99, 152, 64, 0, 62, 243, 0, 285, 134, 177, 117}
	habit := make([]uint8, 366) // 2024 是閏年
	for i := 0; i < 60; i++ {
		habit[i] = uint8(i*7%5 + 0)
	}
	return StatsData{
		Year: 2024, Month: 1, Page: 1, Pages: 2,
		TotalMinutes: 18*60 + 7, DaysRead: 12, AvgMinutes: 90,
		Daily: daily, Habit: habit,
		Books: []BookStat{
			{"書名R", 301},
			{"書名S", 460},
			{"書名T", 305},
			{"書名U", 713},
		},
		Calendar: []CalendarDay{
			{18, []CalendarEntry{{"書名R", 104}}},
			{19, []CalendarEntry{{"書名R", 31}, {"被討厭的勇氣二部曲完結篇", 26}}},
			{20, []CalendarEntry{{"The Creative Act", 166}, {"人生四千個禮拜", 42}}},
			{21, []CalendarEntry{{"書名S", 145}}},
			{22, []CalendarEntry{{"書名S", 99}}},
			{23, []CalendarEntry{{"書名S", 152}}},
			{24, []CalendarEntry{{"書名S", 64}, {"書名T", 38}, {"書名U", 27}}},
			{26, []CalendarEntry{{"書名T", 62}}},
			{27, []CalendarEntry{{"書名T", 243}}},
			{28, []CalendarEntry{{"書名U", 285}}},
			{29, []CalendarEntry{{"書名U", 134}}},
			{30, []CalendarEntry{{"書名U", 177}}},
			{31, []CalendarEntry{{"書名U", 117}}},
		},
	}
}
