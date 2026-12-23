package main

import (
	"image"
	"log"
	"time"
)

// calendarView 是目前顯示的內容：月份、資料、畫布與觸控判定區。
type calendarView struct {
	month time.Time
	data  StatsData
	img   *image.Gray
	hits  map[string]rect
}

// change 先顯示載入框並停用按鈕，再執行 update。
// update 失敗時還原成切換前的內容並重畫，讓按鈕（含 ✕）恢復可用。
func (v *calendarView) change(loading func() (*image.Gray, error), draw func(), update func() error) error {
	previous := *v
	if overlay, err := loading(); err != nil {
		log.Printf("render loading failed: %v", err)
	} else {
		v.img = overlay
		v.hits = map[string]rect{}
		draw()
	}
	err := update()
	if err != nil {
		*v = previous
	}
	draw()
	return err
}
