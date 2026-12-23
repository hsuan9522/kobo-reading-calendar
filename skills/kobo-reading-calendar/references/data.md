# 資料流程

1. Kobo 的 AnalyticsEvent 活動經共用 hs-kobo-backup 的 `sync.sh analytics` 同步至 `.adds/nickel-hs/HsKobo.sqlite`。
2. `calculateReadingStatistics.sh YYYY-MM` 讀取備份的 `Analytics`、`Books`，以 sqlite3 JSON 模式寫入暫存檔，內容有變才替換 `data/YYYY-MM.json`。`--dev` 使用專案內 `HsKobo.sqlite` 與 PATH 中的 sqlite3；預設 `--kobo` 使用裝置路徑與隨附函式庫。
3. JSON 欄位為 `Date`、`Title`、`Author`、`TotalMinutesRead`、`TotalBookMinutesRead`、`IsFinished`。SQL 依日期、書名、作者彙總秒數轉分鐘，保留至少一分鐘的群組。讀完判定比對 Books 的百分比、最後閱讀日期、書名與作者。
4. `LoadStats` 在 `stats.go` 將 JSON 轉成 `StatsData`。缺檔、空檔、損壞或格式不符的檔案都視為無資料，以空白顯示該月，後兩者會記錄日誌。目標月份讀取失敗時（例如 I/O 錯誤）回報錯誤，畫面退回切換前的月份。每日分鐘四捨五入，平均以有閱讀的天數計算。讀完清單取 `IsFinished == 1`，累計時間缺值時有月內回退計算。
5. 全年熱度圖掃描同年各月 JSON，依每日分鐘分成 0 至 4 級，門檻為有閱讀、60、120、180 分鐘。

## 相容性

`readingCalendar.sh` 對舊月 JSON 檢查 `IsFinished`，透過 `.json-schema-v1` 標記遷移。修改欄位時同時檢查 SQL、Go 解碼、舊資料遷移及測試。JSON 產生流程避免覆寫未變更的檔案。裝置使用者資料位於共用備份路徑，須保留。
