# Plan: repeated scan by the chart time frame, with a browser notification

Status: built on 02/01/27 (v-4.4.97), with the defaults of the plan. No run on a day without trading (Eli). Since v-4.4.98 there are no other automatic scans and no automatic trader.

## What it does

- Next to "סרוק עכשיו" there is a second button, "סריקה מחזורית". A click turns it on; another click turns it off. While it is on, the button is blue and shows the fixed settings and the time of the next scan, e.g. "מחזורית: שעה · EliChTrade · כל השוק · הבאה 17:47".
- Each run is the same scan as "סרוק עכשיו": the same kind, list ("סריקה על"), minimum volume and time frame of the chart.
- These settings are fixed when the repeated scan is turned on (Eli, 02/01/27). A change of the chart time frame, the kind or the list after that does not change the repeated scan. To change them: turn it off and on again.
- The scan runs on the server, also when no browser has the page open (Eli, 02/01/27).
- A run starts 17 minutes after each close of a candle of the fixed time frame, because the data is 16 minutes late:

| Frame | Runs (New York time, trading days, from the market calendar) |
|---|---|
| 15 minutes | 10:02, 10:17 ... 16:17 |
| 1 hour | 10:47, 11:47 ... 15:47, 16:17 |
| 4 hours | 17 minutes after the end of each 4-hour candle (`market.H4Open`, sessions.go) |
| Daily, weekly | once a day, 16:17 |

- When another scan is running (for example an automatic scan), the run waits one minute and tries again.
- A run does not replace the list that the page shows, as the scans of the automatic trader (`Options.Done`).

## On the server

- The settings and the state are in `data/scan-repeat.json`: on, the settings, the account, the last run, the new signals. After a restart of the app, the repeated scan goes on.
- One repeated scan at a time, for all users of the app.
- The last result of each run is in `data/scan-repeat-result.json`.
- "סריקה שמורה": while the repeated scan is on, the page offers its last result, of any kind (Eli, 02/01/27). When it is off, the saved scan of the kind, as now.
- API: `POST /api/scan/repeat` (on with the settings, or off), `GET /api/scan/repeat` (the state, the next run, the new signals).
- The automatic scans and the automatic trader do not change. The repeated scan sends no orders.

## The notification

- For now in the browser (the Notification API). The first click on the button asks for the permission of the browser. When the permission is refused, the repeated scan still runs, and a message says how to allow the notification.
- The server keeps the new signals of each run: a stock that was not in the last run, or that had another signal.
- The page asks the server each minute, and shows a notification for the new signals that it did not show yet, e.g. "AAPL - קנייה (שעה)". Several new stocks: one notification.
- A click on the notification opens the stock on the chart.
- A notification shows only while a browser has the page open (it can be in a tab at the back). When the page opens again, the signals since the last notification show in one notification.
- On an iPhone, Safari shows a notification only from a page that was added to the home screen, so the iPhone is not part of this plan. An alert by email or Telegram from the server is a later step.
- A 15-minute scan runs on a saved list only, as a manual scan.

## Files

- `internal/logic/scanner/repeat.go` (new) with its test: the times of the runs, the loop, the state file, the new signals.
- `internal/controller/scanner/scanner.go`, `api/scanner/v1/scanner.go`: the two routes; `Saved` returns the result of the repeated scan while it is on.
- `internal/cmd/cmd.go`: start the loop.
- `resource/template/index.html`: the button, the version bump.
- `resource/public/js/scan-repeat.js` (new): the button, the state, the notification. `scanner.js`: no change (it is at 300 lines).
- `README.md`.

## Open question

1. A notification only for new signals (my recommendation), or for all the signals of each run?
