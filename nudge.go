package main

import (
	"bytes"
	_ "embed"
	"encoding/binary"
	"encoding/json"
	"log"
	"os"
	"sync/atomic"
	"time"

	"golang.org/x/sys/unix"
)

//go:embed nudge.json
var nudgeJSON []byte

const nudgeEvery = 3 * time.Minute // 測試時可先改成 30 * time.Second

type injEvent struct {
	Time  unix.Timeval
	Type  uint16
	Code  uint16
	Value int32
}

type ev struct {
	T, C uint16
	V    int32
	Ms   int64
}

var (
	nudgeSeq    []ev
	ignoreUntil atomic.Int64 // UnixNano，這之前收到的觸控事件視為自己注入的
	lastTouchNs atomic.Int64 // 最後一次真實觸控
)

func loadNudge() {
	nudgeSeq = nil
	if err := json.Unmarshal(nudgeJSON, &nudgeSeq); err != nil {
		log.Println("nudge: JSON 錯誤:", err)
		return
	}
	log.Printf("nudge: 已載入嵌入事件，共 %d 筆", len(nudgeSeq))
}

// 你的觸控讀取迴圈每收到事件就呼叫，回傳 false 代表要丟掉
func acceptTouch() bool {
	now := time.Now().UnixNano()
	if now < ignoreUntil.Load() {
		return false
	}
	lastTouchNs.Store(now)
	return true
}

func sinceLastTouch() time.Duration {
	return time.Since(time.Unix(0, lastTouchNs.Load()))
}

// 等使用者停手約 1 秒再注入，避免跟真實觸控交錯（最多等 10 秒）
func waitQuiet() {
	for i := 0; i < 50 && sinceLastTouch() < time.Second; i++ {
		time.Sleep(200 * time.Millisecond)
	}
}

// f 必須是 O_RDWR 開啟的觸控節點。regrab=false 用在「接著就要退出」。
func nudge(f *os.File, regrab bool) {
	if len(nudgeSeq) == 0 {
		log.Println("nudge: 沒有可注入的事件")
		return
	}
	waitQuiet()

	total := time.Duration(nudgeSeq[len(nudgeSeq)-1].Ms) * time.Millisecond
	ignoreUntil.Store(time.Now().Add(total + 400*time.Millisecond).UnixNano())

	fd := int(f.Fd())
	if err := unix.IoctlSetInt(fd, uint(eviocgrab), 0); err != nil {
		log.Printf("nudge: 解除觸控獨佔失敗: %v", err)
		return
	}
	log.Printf("nudge: 解除觸控獨佔成功；開始注入於 %s，共 %d 筆事件",
		time.Now().Format(time.RFC3339Nano), len(nudgeSeq))
	if regrab {
		defer func() {
			if err := unix.IoctlSetInt(fd, uint(eviocgrab), 1); err != nil {
				log.Printf("nudge: 重新取得觸控獨佔失敗: %v", err)
			} else {
				log.Println("nudge: 已重新取得觸控獨佔")
			}
		}()
	}

	start := time.Now()
	for i := 0; i < len(nudgeSeq); {
		j := i
		for j < len(nudgeSeq) && !(nudgeSeq[j].T == 0 && nudgeSeq[j].C == 0) {
			j++
		}
		if j < len(nudgeSeq) {
			j++ // 包含 SYN_REPORT，一幀一次寫入
		}
		time.Sleep(time.Until(start.Add(time.Duration(nudgeSeq[i].Ms) * time.Millisecond)))

		var buf bytes.Buffer
		for _, e := range nudgeSeq[i:j] {
			if err := binary.Write(&buf, binary.LittleEndian, injEvent{Type: e.T, Code: e.C, Value: e.V}); err != nil {
				log.Printf("nudge: 建立事件資料失敗: %v", err)
				return
			}
		}
		if _, err := f.Write(buf.Bytes()); err != nil {
			log.Println("nudge: 寫入失敗:", err)
			return
		}
		i = j
	}
	log.Printf("nudge: 注入完成，耗時 %s", time.Since(start).Round(time.Millisecond))
}

// 有持續操作才延長 Nickel 的睡眠計時
func keepAlive(f *os.File) {
	t := time.NewTicker(nudgeEvery)
	defer t.Stop()
	for range t.C {
		if sinceLastTouch() > nudgeEvery {
			continue // 這段期間沒操作，不延長
		}
		nudge(f, true)
	}
}
