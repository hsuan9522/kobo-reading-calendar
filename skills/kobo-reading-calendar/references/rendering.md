# 版面與繪圖

- `stats.go` 的 `RenderStats` 繪製兩頁，`Page` 是位置，`CalendarFirst` 決定哪一頁排第一，內容以 `showsCalendar` 判斷。以下頁次為預設順序。函式回傳 `image.Gray` 與像素座標的 `map[string]rect`。第一頁有摘要卡、每日長條圖、全年熱度圖及本月讀完清單。第二頁為週一開始的月曆、書名區段及本月閱讀清單。
- 邏輯寬度為 366，左右邊界 `L=18`、`R=348`，頁尾起點 `footTop=444`。`renderer.k` 依寬度與超取樣倍數縮放，繪圖使用 `gg`，最後由 `downscaleGray` 縮成輸出尺寸。高度配置也以寬度為尺度，須注意較短的裝置比例。
- 使用 `renderer.text`、`segsRight`、`hline`、`roundRect` 等既有工具。`text` 的 `ax/ay` 為對齊比例。字型以 `opentype` 載入，預設 Noto Sans TC Regular/Bold。保留繁體中文文字及灰階對比。
- `addHit` 使用最終輸出像素比例，按鈕視覺與判定區需一起調整。頁尾由 `drawFooter` 共用，包含 close、month_reset、prev、next。月份切換按鈕位於標題列。
- 月曆依月份計算週數，每週固定列高，書名區段最多兩條，額外內容顯示 `+more`。清單容量由 `monthlyColumnCapacity`、`monthlyTitleColumns` 等計算，留意六週月份及溢位。
- 使用 `fit` / `ellipsis` 處理長書名，量測字寬需換回邏輯單位。改動清單時檢查單欄、雙欄、溢位及頁尾間距。
- 圖示在 `assets/close.png`、`reset.png`，透過 `loadIcon` 快取；預覽圖可由 CLI 產生。
