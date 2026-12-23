# kobo-reading-calendar

[中文說明檔](https://kobo.cjhsuan.com/tools/koboCalendar)

Reading Calendar displays monthly reading statistics and a reading calendar on
Kobo. Version 5 uses a Go application to render the pages, with FBInk displaying
them on the device. Shell scripts prepare the data and launch the application.

### Preview

<p align="center">
  <img src="https://raw.githubusercontent.com/hsuan9522/kobo-reading-calendar/master/preview/page1.png" width="32%" alt="Monthly statistics" />
  <img src="https://raw.githubusercontent.com/hsuan9522/kobo-reading-calendar/master/preview/page2.png" width="32%" alt="Reading calendar" />
  <img src="https://raw.githubusercontent.com/hsuan9522/kobo-reading-calendar/master/preview/real.jpg" width="32%" alt="Kobo device" />
</p>

### Data source

The data source is the AnalyticsEvent table in Kobo's database. This table
records the time from when a book is opened to when it is closed. The reading
calendar is generated from the total time recorded here, so there may be slight
discrepancies compared to Kobo's own records of reading time for each book.

I'm not sure if it's related to the privacy setting “share data with Kobo”, but
I think the default setting is enabled. If you've read books and consistently
can't find the data in this table, it may be worth checking this setting.

Since the data in the AnalyticsEvent table may disappear in some situations,
missing previous reading statistics are not necessarily a bug. Run
**閱讀統計日曆** before connecting to Wi-Fi to sync and preserve the available
reading activity in the backup database.

The bundled HS Kobo Backup scripts sync analytics and book information into
`HsKobo.sqlite`. The calendar exports monthly JSON files from this database.
The `Analytics` table contains reading activity, `Books` contains book
information, and `TimeInfo` stores running and update times. The monthly export
also checks book completion information.

Updates are not real-time. After closing a book, you may need to wait a few
minutes or run the calendar again to see the latest statistics. Syncing and
calculating statistics can also take some time.

## Device compatibility

Layouts can be previewed at the resolutions of several Kobo models. A successful
preview does not guarantee that the full workflow will behave identically on
real hardware. Releases from
[v3.0](https://github.com/hsuan9522/kobo-reading-calendar/releases/tag/v3.0)
onward have been verified on a **Clara BW** only; releases up to and including
[v2.3](https://github.com/hsuan9522/kobo-reading-calendar/releases/tag/v2.3)
were verified on a **Nia** only. Other models have not yet been verified on
physical devices.



Screen size is detected at runtime through FBInk. The default touch mapping is
for the Clara BW with `swapXY=true`, `invX=true`, and `invY=false`. Other
models may require `-swapxy`, `-invx`, or `-invy` adjustments and physical
device verification. The runtime log records the screen size, touch range,
and active mapping settings.

Back up your device before installing.

## Install

1. Install [NickelMenu](https://pgaskin.net/NickelMenu/).
2. Download `KoboRoot.tgz` from the latest
   [release](https://github.com/hsuan9522/kobo-reading-calendar/releases).
3. Copy it to the `.kobo/` folder on your Kobo, then safely eject the device.
   Kobo will install the package and restart automatically.
4. Open **閱讀統計日曆** from NickelMenu on the home screen or in the reader.

The same package can be used for a first install or an upgrade. Existing reading
data is preserved. The launcher syncs analytics, updates monthly JSON files,
and starts the Go application. See
`.adds/nickel-hs/logs/reading-calendar.log` for runtime messages.

## Settings

The monthly statistics page opens first by default. To open the reading
calendar first, connect the Kobo to a computer and rename
`settings.example.conf` in `.adds/nickel-hs/reading-calendar/` to
`settings.conf`. It contains this setting

```ini
first_page=calendar
```

The change applies the next time the calendar is opened. To go back to the
default, use `first_page=stats` or delete the file. Upgrades do not change
`settings.conf`.

## Installed files

```text
.adds/
├── nm/
│   ├── readingCalendar
│   └── hsBackup
└── nickel-hs/
    ├── HsKobo.sqlite                 # created from the template on first use
    ├── HsKobo.sqlite.template
    ├── sqlite3
    ├── lib/                        # SQLite and FBInk libraries
    ├── bin/                        # FBInk notification and screen utilities
    ├── logs/
    │   ├── reading-calendar.log
    │   └── hs-kobo-backup.log
    ├── backup/                     # shared HS Kobo Backup scripts
    └── reading-calendar/
        ├── readingCalendar.sh       # launcher
        ├── calculateReadingStatistics.sh
        ├── reading-calendar         # Go application
        ├── settings.example.conf
        ├── settings.conf           # optional, created by the user
        ├── data/                   # YYYY-MM.json
        ├── fonts/
        └── assets/
```

## Uninstall

Connect the Kobo to a computer. Copy `.adds/nickel-hs/HsKobo.sqlite`
elsewhere first if you want to preserve the backup database.

To remove Reading Calendar while keeping HS Kobo Backup, delete

```text
.adds/nickel-hs/reading-calendar/
.adds/nickel-hs/logs/reading-calendar.log
.adds/nm/readingCalendar
```

Keep `.adds/nickel-hs/backup/`, `sqlite3`, `lib/`, `HsKobo.sqlite`, and
`.adds/nm/hsBackup` for the shared backup installation. If you want to remove
both projects, also remove `.adds/nickel-hs/` and `.adds/nm/hsBackup`.

Safely eject and restart the Kobo so NickelMenu reloads its configuration.

## Local development

Use Go 1.26 or newer and a C compiler with CGo support. Linux or WSL is
recommended for building and running the application locally.

Generate a preview without FBInk or a connected device

```sh
go run . -p -m 2024-02 -d clara -page 1
go run . -p -m 2024-02 -d clara -page 2
```

Preview mode reads existing `data/YYYY-MM.json` files and writes PNGs to
`out/`. The `-m` flag selects the month and `-page` selects the page.
The page order follows `settings.conf` in the project folder, if there is one.
Use `-d all` to render all supported resolutions.

| Model | Resolution |
| --- | --- |
| `nia` | 758 × 1024 |
| `clara` | 1072 × 1448 |
| `libra` | 1264 × 1680 |
| `forma`, `sage` | 1440 × 1920 |
| `elipsa` | 1404 × 1872 |

For a current-month Clara preview, run `./readingCalendar.sh --dev`.
Run the Go tests with

```sh
go test ./...
```

### Build a Kobo package

The package build requires the `hs-kobo-backup` source tree, its bundled
libraries and headers, and a Kobo ARM C cross-compiler. By default,
`build.sh` looks for `vendor/hs-kobo-backup` or a sibling
`../hs-kobo-backup` directory, and uses
`arm-kobo-linux-gnueabihf-gcc`.

```sh
./build.sh
```

Set `BACKUP_SOURCE` to override the backup source directory and `KOBO_CC`
to select the cross-compiler. `PACKAGE_VERSION` and `BACKUP_VERSION` can
override the versions written into the package. The output is
`dist/KoboRoot.tgz`. The package excludes mutable databases, monthly data,
and runtime logs.

## Fonts

The bundled font is Noto Sans TC,
licensed under the SIL Open Font License 1.1. See `fonts/OFL.txt` for the full
license text

---

<a href="https://www.buymeacoffee.com/hsuan" target="_blank"><img src="https://cdn.buymeacoffee.com/buttons/v2/default-yellow.png" alt="Buy Me A Coffee" style="height: 41px !important;width: 165px !important;" ></a>
