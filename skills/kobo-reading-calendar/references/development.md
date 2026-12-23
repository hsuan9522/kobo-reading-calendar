# 開發與打包

## 本機

- 使用 Go 1.26 或更新版本及支援 CGo 的 C 編譯器。Linux / WSL 較適合此專案。Windows 的平台差異可能影響 `x/sys/unix` 與 CGo 編譯。
- `go test ./...` 執行 Go 測試。`stats_test.go` 包含裝置尺寸、資料與清單容量測試，`screen_watch_test.go` 測連續變更判定。
- `go run . -p -m 2024-02 -d clara -page 1` 與 `-page 2` 輸出 `out/` PNG。`-d all` 可預覽所有尺寸。頁面順序依專案資料夾內的 `settings.conf`，沒有此檔則統計頁在前。預覽讀取 `data/`，不需 Kobo。`devPreview.sh` 產生兩頁；`readingCalendar.sh --dev` 預覽當月，需對應 JSON。
- 預覽機型：nia 758×1024、clara 1072×1448、libra 1264×1680、forma/sage 1440×1920、elipsa 1404×1872。實際輸出檔由機型與頁碼命名。
- 修改 Go 後依環境執行 `gofmt` 與相關測試。輸出目錄 `out/`、`dist/` 已忽略，預覽圖 `preview/` 為文件素材。

## KoboRoot

- `build.sh` 需要 Kobo ARM C 交叉編譯器，預設 `arm-kobo-linux-gnueabihf-gcc`，可用 `KOBO_CC` 指定。共用備份來源由 `BACKUP_SOURCE` 指定，預設尋找 `vendor/hs-kobo-backup` 或相鄰目錄。
- `HS_KOBO_BACKUP_VERSION` 固定 CI 使用的備份版本。`PACKAGE_VERSION`、`BACKUP_VERSION` 可覆寫打包版本。腳本以 linux/arm、GOARM=7、CGo 建置，並在可用時檢查 GLIBC 版本需求。
- `./build.sh` 產生 `dist/KoboRoot.tgz`，包含 NickelMenu 設定、`settings.example.conf`、備份腳本與函式庫、Go 執行檔、FBInk 工具、字型和圖示。不要將可變資料庫、月資料、日誌加入安裝包。
- `.github/workflows/release.yml` 在 master 推送時建置，版本標籤須符合格式、指向 master 上已有成功建置的 commit，然後建立 GitHub Release。發佈依使用者授權執行。
