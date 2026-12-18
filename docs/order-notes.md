# Notes on orders

Status: built.

## Goal
Eli writes a note when he sends an order, one order or a group. Later he can see why a stock was traded, and find it by the text of the note.

## What the app had before
- Orders are sent from five places: the scanner row, the scanner bulk button, the order form, the "הכל" tab, and the buy button in "מניות עבר". All use `POST /api/orders`.
- "סגור נבחרות" in the positions tab uses `DELETE /api/positions/{symbol}`. It also makes an order.
- The "פקודות" tab shows open orders only. After an order fills, no table shows it. Only the chart markers do.
- "פוזיציות" and "מניות עבר" group many orders of one symbol into one row.
- The app has no database. The scan result is a JSON file in `data/`, which git ignores and a deploy keeps.

## Storage
One file, `data/notes.json`: Alpaca order id -> note. The name is a setting in `config.yaml`, as for the scan file.

| Option | Good | Bad |
|---|---|---|
| JSON file by order id (chosen) | any length, can be edited later, old orders can get a note | each computer has its own file; needs a backup |
| `client_order_id` at Alpaca | no file; the same on every computer | 128 characters, must be unique, cannot be changed after the order is sent |

- Write: a lock, then a temp file and a rename, as `scanner.Save` does. Move that write to one shared helper.
- The order is sent first, then the note is saved. If the save fails, the order stays and the page shows a warning. The page must not show "order failed", or Eli could send it again.
- The notes on prod are only on `tal`. The same paper account in local development does not show them.

## API
- `POST /api/orders`: new field `note`, up to 500 characters. The answer has `note`, and `noteFailed` when the order was sent but the note was not saved.
- `DELETE /api/positions/{symbol}`: new field `note`, for the reason of the close.
- `PUT /api/orders/{id}/note`: add, change or delete (empty text) the note of an order that exists.
- `GET /api/orders?status=all`: open and past orders, newest first. Without `status`, open orders only, as now.
- `note` is added to each order and each fill. `notes` (a list with day, side and text) is added to each position and each past stock.

## Which notes a symbol row shows
- Position: the notes of the filled orders since the position was last zero.
- Past stock: the notes of all filled orders that the row sums.
- Limit: the newest 500 orders, as "מניות עבר" has now.

## Screens
- Sending: a "הערה" field in the scanner (above the table; for one row and for the group), in the order form, in "הכל", in "מניות עבר" and next to "סגור נבחרות". The field is optional.
- Scanner: the field stays full after an order, so the next orders of the same scan get the same note. A new scan clears it. The other fields are cleared after each order.
- "פקודות": a checkbox, "הצג גם פקודות עבר". A click on the note edits it.
- "פוזיציות", "פקודות", "מניות עבר": a note column and one search box for symbol or note text. The total and "select all" use only the rows that show.
- Chart: the marker text stays short. The notes show in a list below the chart for the symbol on the chart.
- "סורק", "הכל", "מעקב", "מועדפים": these list symbols, not orders, so they have no note column.

## Files
- New: `internal/logic/notes/notes.go` and its test, `internal/logic/jsonfile/jsonfile.go` (shared write), `resource/public/js/notes.js` (note cell, edit, search), `resource/public/js/scanner-orders.js` (orders and automatic notes of the scanner).
- Changed: `internal/logic/trade/trade.go`, `internal/logic/scanner/scanner.go`, `internal/model/model.go`, `api/trade/v1/trade.go`, `internal/controller/trade/trade.go`, `manifest/config/config.yaml`, `resource/template/index.html`, `scanner.js`, `trade.js`, `closed.js`, `all.js`, `chart-trades.js`, `README.md`.
- SQL: none.

## Tests
- Notes: save, load, edit, delete, two writes at the same time, a missing file, a broken file (an error, never an overwrite).
- Trade: the notes of a position after it was zero and opened again; a short; a past stock with more than one order.
- Browser with fake data: one order, a group, a failed save, search in each table.

## Decisions (Eli, 18/12/26)
1. The "פקודות" tab also shows past orders, with a checkbox.
2. A note can be added, changed or deleted after the order was sent.
3. An order from the scanner with an empty note gets an automatic note: the scan rule, the signal, daily or weekly, and the day of the scan. Example: "SMA 200, איתות קנייה, יומי, 18/12/26".
