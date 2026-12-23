# Automatic engine on its own Alpaca account: plan

Status: phases 1-4 built, 23/12/26 (Eli: "סע", then "תבנה הכל"). The kernel sends orders only with engine.orders: true in config.yaml (false now: days 1-10 of the rollout).

## What Eli asked
A prompt that Eli got and did not check (23/12/26): an automatic trader in three loops. Eli's decisions on 23/12/26:
- It is part of this app (Go), not a separate Python program.
- It trades its own Alpaca account, with its own keys. Eli puts the keys on the server; they are never in chat or in git.
- A paper account first.

The three loops of the prompt:
1. **Regime radar**, every 4 hours and on a volatility spike: QUIET_TREND, VOL_EXPANSION, MEAN_REVERT_CHOP or MACRO_EVENT_RISK, invalidation triggers, a state file, 2-tick hysteresis.
2. **Tournament of four sleeves** in a shadow book (simulated fills): A volatility-compression breakout, B pairs, C carry and basis, D post-catalyst drift. Purged walk-forward validation with an embargo. Weight by a health ratio: lower or 0 below 0.40 or on a regime mismatch; at most 35% for each sleeve.
3. **Execution kernel**, no LLM: limit or TWAP orders with an idempotent client_order_id; circuit breaker GREEN, YELLOW (-2% day or high volatility), ORANGE (-4% day or high slippage), RED (-6% week, stale feed or desync: close everything and write a lock file); reconciliation every 5 seconds.

Also: a post-mortem of each trade in a ledger; at most 0.25 x Kelly from the lower confidence bound; risk of 0.5%-1% for each trade; a correlation haircut; tests for the breaker, the splitter and the fill simulation; a 30-day rollout.

## What fits and what does not
| Part | Verdict | Why |
|---|---|---|
| Regime radar, numbers | build | realized volatility, ADX, trend of SPY and QQQ, breadth of the S&P 500 list, VIX through an ETF; all from data we have |
| Regime radar, chart image to an LLM | not now | costs money every 4 hours, gives a different answer for the same data, and cannot be tested. The numbers decide; an LLM note can come later, for display only |
| Hysteresis, invalidation | build | in code: a new regime counts after 2 runs in a row |
| Sleeve A, volatility-compression breakout | build | needs only bars |
| Sleeve B, pairs | build, small | pairs of stocks or ETFs in the same sector; no bonds, FX or futures except through ETFs |
| Sleeve C, carry and basis | drop | Alpaca has stocks, ETFs, options and spot crypto, no futures. There is no carry or basis to trade |
| Sleeve D, post-catalyst drift | build, weak | Alpaca has news but no earnings calendar. The catalyst is a gap with high volume on a day with news |
| Shadow book | build | needed anyway: Alpaca paper fills do not model slippage, the queue or market impact. Own cost model: a limit fills only when the price trades through it, a fixed share of misses, slippage from the spread |
| Purged walk-forward with embargo | build | a sleeve gets weight only after it passes. Earlier backtests in this app found no edge for three strategies, so most sleeves may get 0 |
| Kelly 0.25 from the lower bound, 0.5%-1% per trade, 35% per sleeve, correlation haircut | build | the smallest of the limits wins |
| Kernel: limit orders, client_order_id, breaker, lock file | build | |
| Reconciliation every 5 seconds | build, 15 s | 5 s is 12 requests a minute only for this; 15 s is enough for a few orders a day. The account limit is 200 a minute |
| TWAP | later | for paper and small sizes one limit order is enough |
| Real-time prices | needed | our SIP data is 16 minutes late. Limit prices need the real-time IEX quote (free, real time, a small part of the volume). The "stale feed" check uses it |

## How it fits in the app
- **Code:** `internal/logic/engine` (radar, sleeves, shadow, validation, allocator, kernel, ledger, each a file or a sub-package), `api/engine/v1`, `internal/controller/engine`, a screen.
- **Process:** inside the app, as a goroutine like the automatic scans, only in the packed binary (the server), and only when its keys are there. A crash of one loop does not stop the app; the breaker goes to RED on a panic.
- **Its own account, never live:** keys `APCA_ENGINE_API_KEY_ID` and `APCA_ENGINE_API_SECRET_KEY`. Its client is made in one place with the paper URL fixed in the code, and the engine has no other client. It does not start when its keys are missing, or are the same as the keys of the live account or of the current paper account. A test proves that. The screens of the app (positions, orders) do not show this account unless Eli asks.
- **When:** the radar every 4 hours in trading hours and when SPY moves more than a limit in 30 minutes; the sleeves on closed bars (daily and 4 hours, from the store that exists); the kernel on trading days only, reconciliation every 15 seconds.
- **State on the server:** `data/engine/regime_state.json`, `data/engine/weights.json`, `data/engine/breaker.json`, `data/engine/LOCK` (RED: the kernel does not trade until Eli deletes it or presses a button), `data/engine/trade_ledger.jsonl`. `data/` is not in git.
- **Screen (Eli, 23/12/26):** a separate page `/engine` (with a link from the top bar), not a tab of the main page. It shows: the account of the engine (equity, cash, profit and loss of today and of the week, positions, open orders); the market regime, its numbers (volatility, ADX, trend of SPY and QQQ, breadth) and its invalidation triggers, with the time of the last run; the sleeves with health, validation result and weight; the breaker state and its reason, with a button to release RED; the shadow book against the real fills (slippage, misses); the last trades and post-mortems from the ledger. It reads only; the page sends no orders. It refreshes every 30 seconds.
- **Config:** all the limits (-2%/-4%/-6%, 0.40, 35%, 0.25 Kelly, risk per trade, periods) in `manifest/config/config.yaml`, `engine:`, not in code.
- **Tests:** breaker state machine, purged walk-forward splitter, fill simulation, the guard against live keys, client_order_id on a retry.

## Phases and the 30-day rollout
1. Account guard, kernel with breaker, lock and reconciliation, ledger, the `/engine` page with the account data. Tests.
2. Radar from numbers, hysteresis, state file.
3. Sleeves A, B, D, shadow book, purged walk-forward. Each sleeve is tested on the past; the result goes here.
4. Allocator and orders on the paper account.

Days 1-10: shadow only, no orders. Days 11-20: paper orders from the kernel. Days 21-30: shadow against paper, costs, breaker events; Eli decides. Real money only after Eli decides, with keys that he puts on the server, and through a separate change.

## Open questions
1. **LLM in the radar:** numbers only, as above? My default: numbers only now.
2. **Sleeve C:** drop it? My default: drop.
3. **Which stocks:** ~100 liquid stocks and ETFs, the short list (518) or the strategy list (~4,460)? My default: ~100 liquid ones, because limit orders need a narrow spread.
4. **Real-time data:** the free IEX quote, or buy the real-time plan of Alpaca? My default: IEX.
5. **Reconciliation:** every 15 seconds instead of 5? My default: 15.
6. **Start of phase 4:** automatic after day 10, or only when Eli says? My default: only when Eli says.

## Built (23/12/26)
Code: `internal/logic/engine` (account guard, breaker, radar, sleeves, shadow book, validation, allocator, ledger, loop), `internal/controller/engine`, `api/engine/v1`, the page `/engine` (`resource/template/engine.html`, `resource/public/js/engine.js`), config `engine:` in `manifest/config/config.yaml`.

Decisions:
1. The open questions took the defaults: numbers only in the radar, no sleeve C, 99 liquid stocks and ETFs (config), the IEX quote on the key of the engine, reconciliation every 15 seconds, phase 4 only when Eli says.
2. Radar from daily candles of SPY, QQQ, VIXY and the universe: MACRO_EVENT_RISK when VIXY rose 15% in 5 days or SPY moved 2.5% in a day; VOL_EXPANSION when the volatility of 10 days is 1.3 times that of 60; QUIET_TREND when ADX 14 of SPY is at least 20 and the ratio is below 1.1; else MEAN_REVERT_CHOP. All limits are in config.
3. Sleeve A: Bollinger width at its low of 120 candles within 5 candles, and a close above the high of 20; stop 2 ATR, exit below the low of 10, at most 30 candles. Sleeve B: 15 pairs of one sector (config), z-score of the log ratio of 60 candles at 2, exit at 0.5, stop at 3.5, at most 20. Sleeve D: a gap of 4% with twice the volume and a close on the side of the gap; stop 1.5 ATR, 20 candles.
4. Without its keys the engine still runs the radar and the shadow book; the page says that the account is not connected. With keys that are the same as those of the app or of the live account it does not start.
5. RED closes all the positions of the engine account and writes `data/engine/LOCK`.
6. Phase 4, the kernel (`internal/logic/engine/kernel.go`, book in `data/engine/book.json`): after the daily cycle, exits first (a market order for the next open, after the stop leg is canceled), then entries for the sleeves with a weight above 0. Sleeves A and D: a limit order at the signal close with its stop (OTO, good till canceled), canceled by the next daily cycle when it did not fill. Sleeve B: two market orders. The size is the smaller of risk / distance to the stop and the free capital of the sleeve; YELLOW halves it, ORANGE sends exits only. The client_order_id is `eng-<sleeve>-<symbol>-<signal day>`; when Alpaca refuses a used id, the kernel reads that order and sends no other. Every reconciliation compares the shares of the book with the account: 3 differences in a row are RED. A closed position adds a post-mortem with its slippage to the ledger; the average slippage of the last 20 goes to the breaker (ORANGE above 15 basis points).

Backtest of the three sleeves on 3 years of the universe (Alpaca daily candles to 22/12/26, with the costs of the shadow book), purged walk-forward, 5 folds, embargo 20:

| Sleeve | Out-of-sample trades | Mean | Lower bound 95% | Wins | Folds above 0 | Result |
|---|---|---|---|---|---|---|
| A breakout | 131 | -0.13% | -1.46% | 34% | 2 of 5 | failed |
| B pairs | 189 | -0.49% | -0.94% | 49% | 0 of 5 | failed |
| D after a gap | 162 | -0.62% | -1.97% | 29% | 2 of 5 | failed |

No sleeve passed, so all the weights are 0, as in the earlier backtests of this app. The engine keeps the shadow book and tests again every day.
