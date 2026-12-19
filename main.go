// kobo-touch-test：Kobo Clara BW 自製閱讀統計畫面。
//
// 做的事：
//  1. 獨占觸控（EVIOCGRAB），Nickel 收不到你的點擊
//  2. 用 RenderStats（stats.go）畫出閱讀統計，底部中間有 ✕，點了就離開
//  3. 用 FBInk 把畫布整張顯示在螢幕上（從 y=0 開始，會蓋掉 Nickel 的狀態列）
//
// 檔案結構（由上到下）：
//
//	第 1 區  繪圖工具     ← 灰階小工具、關閉鈕
//	第 2 區  主流程       ← 啟動、事件迴圈、離開
//	第 3 區  外部指令     ← 呼叫 fbink
//	第 4 區  觸控底層     ← evdev 偵測、獨占、點擊解碼、座標轉換（通常不用動）
//
// 統計畫面本體在 stats.go。
package main

import (
	"encoding/binary"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"log"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

// =====================================================================
// 第 1 區：繪圖工具
// =====================================================================

type rect struct{ x0, y0, x1, y1 int }

func (r rect) contains(x, y int) bool { return x >= r.x0 && x < r.x1 && y >= r.y0 && y < r.y1 }
func (r rect) w() int                 { return r.x1 - r.x0 }
func (r rect) h() int                 { return r.y1 - r.y0 }

var (
	black = color.Gray{0}
	white = color.Gray{255}
	grey  = color.Gray{190}
)

func fillRect(img *image.Gray, r rect, c color.Gray) {
	b := img.Bounds()
	for y := max(r.y0, b.Min.Y); y < min(r.y1, b.Max.Y); y++ {
		for x := max(r.x0, b.Min.X); x < min(r.x1, b.Max.X); x++ {
			img.SetGray(x, y, c)
		}
	}
}

func abs(a int) int {
	if a < 0 {
		return -a
	}
	return a
}

func clampMonth(month, earliest, latest time.Time) time.Time {
	if month.Before(earliest) {
		return earliest
	}
	if month.After(latest) {
		return latest
	}
	return month
}

// thickLine 用方形筆刷畫粗線，r 是筆刷半徑。
func thickLine(img *image.Gray, x0, y0, x1, y1, r int, c color.Gray) {
	steps := max(abs(x1-x0), abs(y1-y0))
	for i := 0; i <= steps; i++ {
		x := x0 + (x1-x0)*i/max(steps, 1)
		y := y0 + (y1-y0)*i/max(steps, 1)
		fillRect(img, rect{x - r, y - r, x + r + 1, y + r + 1}, c)
	}
}

func writePNG(path string, img image.Image) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return png.Encode(f, img)
}

// besideExe：相對路徑優先找「執行檔所在資料夾」底下的檔案，
// 找不到就維持原樣（相對於目前工作目錄，電腦上 go run 預覽時用）。
// 從 NickelMenu 啟動時，工作目錄不是程式資料夾，所以需要這個。
func besideExe(p string) string {
	if filepath.IsAbs(p) {
		return p
	}
	exe, err := os.Executable()
	if err != nil {
		return p
	}
	cand := filepath.Join(filepath.Dir(exe), p)
	if _, err := os.Stat(cand); err == nil {
		return cand
	}
	return p
}

// =====================================================================
// 第 2 區：主流程
// =====================================================================

func flagWasSet(name string) bool {
	prefix := "-" + name
	doublePrefix := "--" + name
	for _, arg := range os.Args[1:] {
		if arg == prefix || arg == doublePrefix ||
			strings.HasPrefix(arg, prefix+"=") ||
			strings.HasPrefix(arg, doublePrefix+"=") {
			return true
		}
	}
	return false
}

type deviceSize struct {
	name string
	w, h int
}

var deviceSizes = []deviceSize{
	{name: "nia", w: 758, h: 1024},
	{name: "clara", w: 1072, h: 1448},
	{name: "libra", w: 1264, h: 1680},
	{name: "forma", w: 1440, h: 1920},
	{name: "sage", w: 1440, h: 1920},
	{name: "elipsa", w: 1404, h: 1872},
}

func devicePreviewSizes(name string) ([]deviceSize, error) {
	if name == "all" {
		return deviceSizes, nil
	}
	for _, device := range deviceSizes {
		if device.name == name {
			return []deviceSize{device}, nil
		}
	}
	return nil, fmt.Errorf("unknown device %q (supported: nia, clara, libra, forma, sage, elipsa, all)", name)
}

func main() {
	var (
		devPath    = flag.String("dev", "", "觸控裝置路徑，預設自動偵測")
		screenW    = flag.Int("w", 1072, "螢幕寬度（Clara BW）")
		screenH    = flag.Int("h", 1448, "螢幕高度（Clara BW）")
		swapXY     = flag.Bool("swapxy", true, "觸控 X/Y 互換（Clara BW 需要）")
		invX       = flag.Bool("invx", true, "觸控左右反向（Clara BW 需要）")
		invY       = flag.Bool("invy", false, "觸控上下反向")
		fbinkLib   = flag.String("fbink-lib", "../lib/libfbink.so.0", "shared bundled FBInk library")
		pre        = flag.String("pre", "", "獨占觸控、第一次畫圖前執行的 shell 指令")
		post       = flag.String("post", "", "放開觸控後、結束前執行的 shell 指令")
		logPath    = flag.String("log", "", "log 檔路徑（從 NickelMenu 啟動時建議設定）")
		preview    = flag.Bool("p", false, "本地預覽模式，輸出到 out/")
		imgPath    = flag.String("img", "/tmp/kobo-touch-test.png", "暫存圖片路徑")
		ssFlag     = flag.Int("ss", 2, "超取樣倍數（2 或 3 較平滑；1 = 關閉）")
		noDraw     = flag.Bool("nodraw", false, "不呼叫 fbink，只看觸控 log")
		noSnapshot = flag.Bool("nosnapshot", false, "不自行 snapshot／restore 螢幕，由呼叫端管理")
		fontReg    = flag.String("font", "fonts/NotoSansTC-Regular.ttf", "一般字型 (.ttf)，相對路徑以執行檔所在資料夾為準")
		fontBold   = flag.String("fontbold", "fonts/NotoSansTC-Bold.ttf", "粗體字型 (.ttf)")
		page       = flag.Int("page", 1, "預覽起始頁（1 或 2）")
		monthArg   = flag.String("m", time.Now().Format("2006-01"), "月份（YYYY-MM）")
		device     = flag.String("d", "clara", "裝置代號：nia, clara, libra, forma, sage, elipsa, all")
	)
	flag.Parse()

	dataDir := "/mnt/onboard/.adds/nickel-hs/reading-calendar/data"
	if *preview {
		dataDir = "data"
	}

	log.SetFlags(log.Ltime | log.Lmicroseconds)
	if *logPath != "" {
		if f, err := os.OpenFile(*logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644); err == nil {
			defer f.Close()
			log.SetOutput(io.MultiWriter(os.Stderr, f))
		} else {
			log.Printf("open log %s failed: %v", *logPath, err)
		}
	}

	SuperSample = *ssFlag
	*fontReg = besideExe(*fontReg)
	*fontBold = besideExe(*fontBold)
	*fbinkLib = besideExe(*fbinkLib)
	log.Printf("fonts: %s | %s", *fontReg, *fontBold)
	log.Printf("fbink library: %s", *fbinkLib)

	dataDir = besideExe(dataDir)
	currentMonth, err := time.Parse("2006-01", *monthArg)
	if err != nil {
		log.Fatalf("invalid month %q: %v", *monthArg, err)
	}
	earliestMonth := time.Date(2023, time.January, 1, 0, 0, 0, 0, time.Local)
	now := time.Now()
	latestMonth := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.Local)
	currentMonth = clampMonth(currentMonth, earliestMonth, latestMonth)
	data, err := LoadStats(dataDir, currentMonth.Format("2006-01"))
	if err != nil {
		log.Fatal(err)
	}
	if *page == 2 {
		data.Page = 2
	}
	selectedDevices, deviceErr := devicePreviewSizes(*device)
	if deviceErr != nil {
		log.Fatal(deviceErr)
	}
	if *preview || flagWasSet("d") {
		*screenW = selectedDevices[0].w
		*screenH = selectedDevices[0].h
	}

	var (
		img  *image.Gray
		hits map[string]rect
	)
	var fbink *fbinkLibrary
	var fbinkFD int32
	var fbinkScreen *fbinkDump

	// Real-device mode: ask FBInk for its effective framebuffer dimensions.
	// Keep -w/-h as explicit preview and testing overrides.
	if !*preview && !*noDraw {
		var err error
		fbink, err = loadFBInk(*fbinkLib)
		if err != nil {
			log.Fatal(err)
		}
		fbinkFD, err = fbink.openFramebuffer()
		if err != nil {
			log.Fatal(err)
		}
		width, height, err := fbink.getScreenSize()
		if err != nil {
			log.Printf("FBInk screen-size detection failed: %v; using %dx%d",
				err, *screenW, *screenH)
		} else {
			if !flagWasSet("w") && !flagWasSet("d") {
				*screenW = width
			}
			if !flagWasSet("h") && !flagWasSet("d") {
				*screenH = height
			}
			log.Printf("screen size: %dx%d", *screenW, *screenH)
		}
	}

	// rerender 重新產生畫布（資料或頁碼變了就呼叫）。
	rerender := func() error {
		im, h, err := RenderStats(data, *screenW, *screenH, *fontReg, *fontBold)
		if err != nil {
			return err
		}
		img, hits = im, h
		return nil
	}
	if err := rerender(); err != nil {
		log.Fatal(err)
	}

	// 預覽模式：只輸出 PNG，不需要 Kobo
	if *preview {
		for _, previewDevice := range selectedDevices {
			*screenW = previewDevice.w
			*screenH = previewDevice.h
			previewImage, _, err := RenderStats(data, *screenW, *screenH, *fontReg, *fontBold)
			if err != nil {
				log.Fatal(err)
			}

			outDir := "out"
			if err := os.MkdirAll(outDir, 0o755); err != nil {
				log.Fatal(err)
			}
			out := filepath.Join(outDir, fmt.Sprintf("%s-page%d.png", previewDevice.name, data.Page))
			if err := writePNG(out, previewImage); err != nil {
				log.Fatal(err)
			}
			log.Println("wrote", out)
		}
		return
	}

	dev, err := findTouch(*devPath)
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("touch device %s (%q) mt=%v X[%d..%d] Y[%d..%d]",
		dev.path, dev.name, dev.mt, dev.minX, dev.maxX, dev.minY, dev.maxY)
	log.Printf("touch mapping: screen=%dx%d swapXY=%t invX=%t invY=%t",
		*screenW, *screenH, *swapXY, *invX, *invY)

	m := mapping{w: *screenW, h: *screenH, swapXY: *swapXY, invX: *invX, invY: *invY}

	fullRefreshPending := true

	// 把畫布整張畫到螢幕（x=0, y=0）。
	draw := func() {
		if err := writePNG(*imgPath, img); err != nil {
			log.Printf("write png failed: %v", err)
			return
		}
		if *noDraw {
			return
		}
		if fbink != nil {
			var err error
			if fullRefreshPending {
				err = fbink.drawImageFull(fbinkFD, *imgPath)
			} else {
				err = fbink.drawImage(fbinkFD, *imgPath)
			}
			if err != nil {
				log.Printf("draw image failed: %v", err)
			}
		}
		fullRefreshPending = false
	}

	// 離開時一定要放開觸控。程式即使被殺掉，核心也會自動放開。
	cleaned := false
	cleanup := func() {
		if cleaned {
			return
		}
		cleaned = true
		if !*noSnapshot && fbink != nil && fbinkScreen != nil {
			if err := fbink.restoreScreen(fbinkFD, fbinkScreen); err != nil {
				log.Printf("restore failed: %v", err)
			} else {
				log.Println("screen snapshot restored")
			}
			fbink.freeDump(fbinkScreen)
			fbinkScreen = nil
		}
		if fbink != nil {
			fbink.close(fbinkFD)
		}
		if err := dev.grab(false); err != nil {
			log.Printf("ungrab failed: %v", err)
		}
		dev.f.Close()
		log.Println("touch released")
		shell(*post)
	}
	defer cleanup()

	if fbink != nil {
		fbinkScreen, err = fbink.dumpScreen(fbinkFD)
		if err != nil {
			log.Printf("snapshot failed: %v", err)
			fbinkScreen = nil
		} else {
			log.Println("screen snapshot saved")
		}
	}
	shell(*pre)
	if err := dev.grab(true); err != nil {
		log.Fatalf("grab failed: %v", err)
	}
	log.Println("touch grabbed")

	// 另開 goroutine 讀事件，主迴圈才能同時等逾時與訊號。
	events := make(chan inputEvent, 64)
	go func() {
		for {
			var ev inputEvent
			if err := binary.Read(dev.f, binary.LittleEndian, &ev); err != nil {
				log.Printf("event reader stopped: %v", err)
				close(events)
				return
			}
			events <- ev
		}
	}()

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)

	dec := &tapDecoder{mt: dev.mt}
	draw()

loop:
	for {
		select {
		case ev, ok := <-events:
			if !ok {
				break loop
			}
			fired, rx, ry := dec.feed(ev)
			if !fired {
				continue
			}
			cx, cy := m.apply(dev, rx, ry) // 畫布從 (0,0) 開始，與螢幕座標相同
			log.Printf("tap raw=(%d,%d) canvas=(%d,%d)", rx, ry, cx, cy)

			name := hitStats(hits, cx, cy)
			switch name {
			case "close":
				log.Println("close pressed")
				break loop
			case "prev":
				if data.Page > 1 {
					data.Page--
					loading, err := RenderLoadingOverlay(img, *screenW, *screenH, *fontReg, *fontBold)
					if err != nil {
						log.Printf("render loading failed: %v", err)
					} else {
						img = loading
						hits = map[string]rect{}
						draw()
					}
					if err := rerender(); err != nil {
						log.Printf("render failed: %v", err)
						continue
					}
					draw()
				}
			case "next":
				if data.Page < data.Pages {
					data.Page++
					loading, err := RenderLoadingOverlay(img, *screenW, *screenH, *fontReg, *fontBold)
					if err != nil {
						log.Printf("render failed: %v", err)
					} else {
						img = loading
						hits = map[string]rect{}
						draw()
					}
					if err := rerender(); err != nil {
						log.Printf("render failed: %v", err)
						continue
					}
					draw()
				}
			case "month_reset":
				now := time.Now()
				targetMonth := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.Local)
				if currentMonth.Equal(targetMonth) {
					continue
				}
				currentPage := data.Page
				loading, err := RenderLoadingOverlay(img, *screenW, *screenH, *fontReg, *fontBold)
				if err != nil {
					log.Printf("render loading failed: %v", err)
				} else {
					img = loading
					hits = map[string]rect{}
					draw()
				}
				currentMonth = targetMonth
				nextData, err := LoadStats(dataDir, currentMonth.Format("2006-01"))
				if err != nil {
					log.Printf("load month %s failed: %v", currentMonth.Format("2006-01"), err)
					continue
				}
				data = nextData
				if currentPage <= data.Pages {
					data.Page = currentPage
				}
				if err := rerender(); err != nil {
					log.Printf("render failed: %v", err)
					continue
				}
				draw()
			case "month_prev", "month_next":
				if name == "month_prev" {
					earliestMonth := time.Date(2023, time.January, 1, 0, 0, 0, 0, time.Local)
					if currentMonth.Year() == earliestMonth.Year() && currentMonth.Month() == earliestMonth.Month() {
						log.Println("already at earliest month: 2023-01")
						continue
					}
					currentMonth = currentMonth.AddDate(0, -1, 0)
				} else {
					now := time.Now()
					latestMonth := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.Local)
					if currentMonth.Year() == latestMonth.Year() && currentMonth.Month() == latestMonth.Month() {
						log.Println("already at latest month:", latestMonth.Format("2006-01"))
						continue
					}
					currentMonth = currentMonth.AddDate(0, 1, 0)
				}
				loading, err := RenderLoadingOverlay(img, *screenW, *screenH, *fontReg, *fontBold)
				if err != nil {
					log.Printf("render loading failed: %v", err)
				} else {
					img = loading
					hits = map[string]rect{}
					draw()
				}
				currentPage := data.Page
				monthKey := currentMonth.Format("2006-01")
				nextData, err := LoadStats(dataDir, monthKey)
				if err != nil {
					log.Printf("load month %s failed: %v", monthKey, err)
					if name == "month_prev" {
						currentMonth = currentMonth.AddDate(0, 1, 0)
					} else {
						currentMonth = currentMonth.AddDate(0, -1, 0)
					}
					continue
				}
				data = nextData
				if currentPage <= data.Pages {
					data.Page = currentPage
				}
				if err := rerender(); err != nil {
					log.Printf("render failed: %v", err)
					continue
				}
				draw()
			}
		case s := <-sig:
			log.Printf("got signal %v, exiting", s)
			break loop
		}
	}
}

// =====================================================================
// 第 3 區：外部指令
// =====================================================================

// runCmd 執行外部程式，並把指令與輸出都記進 log，方便除錯。
func runCmd(name string, args ...string) {
	out, err := exec.Command(name, args...).CombinedOutput()
	log.Printf("run: %s %q -> err=%v out=%q", name, args, err, strings.TrimSpace(string(out)))
}

func runCmdResult(name string, args ...string) error {
	out, err := exec.Command(name, args...).CombinedOutput()
	log.Printf("run: %s %q -> err=%v out=%q", name, args, err, strings.TrimSpace(string(out)))
	return err
}

func shell(cmd string) error {
	if strings.TrimSpace(cmd) != "" {
		return runCmdResult("sh", "-c", cmd)
	}
	return nil
}

// =====================================================================
// 第 4 區：觸控底層（evdev）
// =====================================================================

const (
	evSyn = 0x00
	evKey = 0x01
	evAbs = 0x03

	absX            = 0x00
	absY            = 0x01
	absMTSlot       = 0x2f
	absMTPosX       = 0x35
	absMTPosY       = 0x36
	absMTTrackingID = 0x39
	btnTouch        = 0x14a
)

// Linux ioctl 編號：方向 | 大小 | 類型 | 序號
func ioc(dir, typ, nr, size uintptr) uintptr { return dir<<30 | size<<16 | typ<<8 | nr }

func eviocgname(n uintptr) uintptr    { return ioc(2, 'E', 0x06, n) }
func eviocgbit(ev, n uintptr) uintptr { return ioc(2, 'E', 0x20+ev, n) }
func eviocgabs(abs uintptr) uintptr   { return ioc(2, 'E', 0x40+abs, 24) }

var eviocgrab = ioc(1, 'E', 0x90, 4)

func ioctlPtr(fd int, req uintptr, p unsafe.Pointer) error {
	if _, _, e := syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), req, uintptr(p)); e != 0 {
		return e
	}
	return nil
}

func ioctlVal(fd int, req uintptr, v uintptr) error {
	if _, _, e := syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), req, v); e != 0 {
		return e
	}
	return nil
}

// inputEvent 對應核心的 struct input_event。用 syscall.Timeval，
// 這樣 32 位元 ARM（16 bytes）和 64 位元（24 bytes）都正確。
type inputEvent struct {
	Time  syscall.Timeval
	Type  uint16
	Code  uint16
	Value int32
}

type absInfo struct {
	Value, Min, Max, Fuzz, Flat, Res int32
}

func hasBit(b []byte, n int) bool { return n/8 < len(b) && b[n/8]&(1<<(uint(n)%8)) != 0 }

func cstr(b []byte) string {
	for i, c := range b {
		if c == 0 {
			return string(b[:i])
		}
	}
	return string(b)
}

type touchDev struct {
	path                   string
	name                   string
	fd                     int
	f                      *os.File
	mt                     bool
	minX, maxX, minY, maxY int32
}

// probe 判斷這個 event 裝置是不是觸控螢幕。
func probe(path string) *touchDev {
	fd, err := syscall.Open(path, syscall.O_RDONLY|syscall.O_CLOEXEC, 0)
	if err != nil {
		return nil
	}
	fail := func() *touchDev { syscall.Close(fd); return nil }

	name := make([]byte, 256)
	_ = ioctlPtr(fd, eviocgname(256), unsafe.Pointer(&name[0]))

	evbits := make([]byte, 8)
	if ioctlPtr(fd, eviocgbit(0, 8), unsafe.Pointer(&evbits[0])) != nil || !hasBit(evbits, evAbs) {
		return fail()
	}
	absbits := make([]byte, 16)
	if ioctlPtr(fd, eviocgbit(evAbs, 16), unsafe.Pointer(&absbits[0])) != nil {
		return fail()
	}

	d := &touchDev{path: path, name: cstr(name), fd: fd}
	ax, ay := uintptr(absX), uintptr(absY)
	if hasBit(absbits, absMTPosX) && hasBit(absbits, absMTPosY) {
		d.mt = true
		ax, ay = absMTPosX, absMTPosY
	} else {
		// 後備：單點觸控裝置（ABS_X/Y + BTN_TOUCH），排除加速度計之類
		keybits := make([]byte, 96)
		_ = ioctlPtr(fd, eviocgbit(evKey, 96), unsafe.Pointer(&keybits[0]))
		if !(hasBit(absbits, absX) && hasBit(absbits, absY) && hasBit(keybits, btnTouch)) {
			return fail()
		}
	}

	var ix, iy absInfo
	if ioctlPtr(fd, eviocgabs(ax), unsafe.Pointer(&ix)) != nil ||
		ioctlPtr(fd, eviocgabs(ay), unsafe.Pointer(&iy)) != nil || ix.Max <= ix.Min || iy.Max <= iy.Min {
		return fail()
	}
	d.minX, d.maxX, d.minY, d.maxY = ix.Min, ix.Max, iy.Min, iy.Max
	d.f = os.NewFile(uintptr(fd), path)
	return d
}

func findTouch(override string) (*touchDev, error) {
	if override != "" {
		if d := probe(override); d != nil {
			return d, nil
		}
		return nil, fmt.Errorf("%s is not a usable touch device", override)
	}
	paths, _ := filepath.Glob("/dev/input/event*")
	sort.Strings(paths)
	for _, p := range paths {
		if d := probe(p); d != nil {
			return d, nil
		}
	}
	return nil, fmt.Errorf("no touch device found in /dev/input/event*")
}

// grab 獨占（或放開）這個裝置，獨占期間其他程式（Nickel）收不到事件。
func (d *touchDev) grab(on bool) error {
	v := uintptr(0)
	if on {
		v = 1
	}
	return ioctlVal(d.fd, eviocgrab, v)
}

// tapDecoder 把原始事件轉成「手指放開」的點擊（只看第一指）。
type tapDecoder struct {
	slot     int32
	x, y     int32
	touching bool
	mt       bool
}

func (t *tapDecoder) feed(ev inputEvent) (fired bool, x, y int32) {
	release := func() (bool, int32, int32) {
		if t.touching {
			t.touching = false
			return true, t.x, t.y
		}
		return false, 0, 0
	}
	switch ev.Type {
	case evAbs:
		switch ev.Code {
		case absMTSlot:
			t.slot = ev.Value
		case absMTPosX:
			if t.slot == 0 {
				t.x = ev.Value
			}
		case absMTPosY:
			if t.slot == 0 {
				t.y = ev.Value
			}
		case absMTTrackingID:
			if t.slot == 0 {
				if ev.Value < 0 {
					return release()
				}
				t.touching = true
			}
		case absX:
			if !t.mt {
				t.x = ev.Value
			}
		case absY:
			if !t.mt {
				t.y = ev.Value
			}
		}
	case evKey:
		if ev.Code == btnTouch {
			if ev.Value == 0 {
				return release()
			}
			t.touching = true
		}
	}
	return false, 0, 0
}

// mapping 把觸控原始座標轉成螢幕像素座標。
// Clara BW 的觸控 X 範圍是 0..1447、Y 範圍是 0..1071，與螢幕 1072x1448 軸向互換，
// 且左右鏡像，所以預設 swapXY=true、invX=true。
type mapping struct {
	w, h               int
	swapXY, invX, invY bool
}

func (m mapping) apply(d *touchDev, rx, ry int32) (int, int) {
	nx := float64(rx-d.minX) / float64(d.maxX-d.minX)
	ny := float64(ry-d.minY) / float64(d.maxY-d.minY)
	if m.swapXY {
		nx, ny = ny, nx
	}
	if m.invX {
		nx = 1 - nx
	}
	if m.invY {
		ny = 1 - ny
	}
	clamp := func(v float64) float64 {
		if v < 0 {
			return 0
		}
		if v > 1 {
			return 1
		}
		return v
	}
	return int(clamp(nx) * float64(m.w-1)), int(clamp(ny) * float64(m.h-1))
}
