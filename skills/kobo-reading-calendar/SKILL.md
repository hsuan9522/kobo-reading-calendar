---
name: kobo-reading-calendar
description: 協助開發 kobo-reading-calendar 專案的 Go 閱讀統計畫面、灰階版面、Kobo 觸控與 FBInk 整合、SQLite 月資料匯出及 KoboRoot 打包。處理此專案的修改、除錯、預覽與測試時使用。
---

# Kobo Reading Calendar

先確認目前工作目錄與 Git 差異，保留使用者既有修改。以現有程式碼為準，以下參考文件記錄專案慣例與跨檔案關係。

## 工作範圍

- 畫面與排版請讀 [版面與繪圖](references/rendering.md)。
- 統計、SQL、JSON 或月份資料請讀 [資料流程](references/data.md)。
- 觸控、生命週期、FBInk 或裝置問題請讀 [裝置執行](references/device.md)。
- 建置、預覽、測試與發佈請讀 [開發與打包](references/development.md)。

## 修改原則

- 專案現行版本以 Go、CGo、FBInk 和 POSIX shell 組成。保持桌面 PNG 預覽不依賴 Kobo 裝置。
- 版面調整同時檢查視覺位置、觸控範圍及不同螢幕比例。涉及畫面時優先產生預覽供檢查。
- 保留已安裝裝置的資料庫、月 JSON 和日誌。涉及裝置行為時檢查離開時的觸控釋放與畫面還原。
- 執行與修改範圍依使用者要求決定。實機驗證與桌面測試的結果分別說明。
