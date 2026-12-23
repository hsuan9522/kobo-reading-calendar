# 裝置執行

- NickelMenu 設定在 `readingCalendar`，由主畫面及閱讀器啟動 `readingCalendar.sh`。腳本位於 `.adds/nickel-hs/reading-calendar/`，日誌位於 `.adds/nickel-hs/logs/reading-calendar.log`。
- 使用者設定在 `reading-calendar/settings.conf`，目前只有 `first_page`。檔案由使用者將安裝包附的 `settings.example.conf` 改名建立，`stats.go` 的 `calendarFirst` 讀取，只有值為 `calendar` 時月曆在前。`settings.conf` 本身不放入安裝包，以免更新時覆寫。啟動腳本會刪除舊版的 `config.ini`，設定檔勿用此名稱。
- 啟動腳本負責鎖定、防止重複執行、備份同步、舊 JSON 遷移、計算當月資料及通知。啟動 Go 時傳 `-nosnapshot`，外層腳本管理 framebuffer 快照與還原。
- `main.go` 管理 CLI、事件迴圈、月份與頁面切換、evdev 觸控及清理。裝置預設 Clara BW 映射為 swapXY=true、invX=true、invY=false。實機尺寸透過 FBInk 相關介面讀取 framebuffer 資訊，預覽尺寸由 `deviceSizes` 指定。
- `fbink.go` 經 `fbink_wrapper.c/.h` 呼叫動態載入的 FBInk，C 標頭在 `include/fbink.h`。首次繪製可用全刷新，後續一般刷新。C 層管理 FBInk session 與 dump。
- 觸控獨占須在所有退出路徑釋放。畫面監看以關閉鈕區域連續變更判定接管，並監看 framebuffer blank。退出碼 75 通知外層略過舊畫面還原，避免覆蓋接管畫面。
- `nudge.go` 使用嵌入的 `nudge.json` 事件維持持續操作時的裝置活動，注入期間忽略自身事件。變更時留意 grab/ungrab、時序及退出行為。
- README 記錄實機驗證主要為 Clara BW，早期版本為 Nia。其他機型的預覽尺寸不能證明觸控與實機行為正常。
