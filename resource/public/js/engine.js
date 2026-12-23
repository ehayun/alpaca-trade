// The /engine page: the account, the breaker, the regime, the sleeves and the ledger of the automatic engine.
// It only reads; the one action is the release of RED. It refreshes every 30 seconds.
import { api, usd, num, dateTime, cell, showMessage, hideMessage } from './common.js';
import { REGIME, LEVEL, TEXT, TELEMETRY } from './engine-text.js';

const $ = (id) => document.getElementById(id);
const msg = $('engine-msg');
const pct = (v) => (v === null || v === undefined ? '-' : `${num(Number(v).toFixed(2))}%`);
const signed = (v) => (Number(v) > 0 ? 'text-primary' : Number(v) < 0 ? 'text-danger' : ''); // blue up, red down
const regimeName = (r) => REGIME[r] ?? r ?? TEXT.waiting;
const at = (t) => (t && !t.startsWith('0001') ? dateTime(t) : TEXT.waiting);

function pairs(dl, list) {
  dl.replaceChildren();
  for (const [k, v, cls = ''] of list) {
    const dt = document.createElement('dt');
    dt.className = 'col-7 fw-normal text-body-secondary';
    dt.textContent = k;
    const dd = document.createElement('dd');
    dd.className = `col-5 mb-1 ${cls}`;
    const b = document.createElement('bdi');
    b.textContent = v;
    dd.append(b);
    dl.append(dt, dd);
  }
}

function rows(body, list, make, empty = TEXT.none) {
  body.replaceChildren();
  if (!list?.length) {
    const tr = body.insertRow();
    const td = cell(empty, { cls: 'text-body-secondary' });
    td.colSpan = 20;
    tr.append(td);
    return;
  }
  for (const x of list) {
    const tr = document.createElement('tr');
    tr.append(...make(x));
    body.append(tr);
  }
}

function drawAccount(s) {
  const a = s.account;
  if (!a) {
    pairs($('engine-account'), [['', s.keys ? TEXT.waiting : TEXT.none]]);
    return;
  }
  pairs($('engine-account'), [
    ['הון', usd(a.equity)],
    ['מזומן', usd(a.cash)],
    ['רווח/הפסד היום', pct(a.dayPct), signed(a.dayPct)],
    ['רווח/הפסד השבוע', pct(a.weekPct), signed(a.weekPct)],
    ['גיל המחיר האחרון (IEX)', a.feedAgeSec ? `${num(Math.round(a.feedAgeSec))} שניות` : '-'],
    ['בדיקה אחרונה מול החשבון', at(s.reconcileAt)],
    ['פוזיציות', num(a.positions.length)],
    ['פקודות פתוחות', num(a.orders.length)],
  ]);
}

function drawBreaker(s) {
  const b = s.breaker;
  const level = LEVEL[b.level] ?? LEVEL.GREEN;
  $('engine-level').className = `badge fs-6 ${level.cls}`;
  $('engine-level').textContent = level.text;
  $('engine-breaker').textContent = [b.reason, b.since && !b.since.startsWith('0001') ? TEXT.since(dateTime(b.since)) : ''].filter(Boolean).join(' · ');
  const l = s.limits;
  $('engine-limits').textContent = `צהוב: הפסד יומי ${l.YellowDayPct}% · כתום: ${l.OrangeDayPct}% · אדום: הפסד שבועי ${l.RedWeekPct}%, מחירים תקועים, או חוסר סנכרון`;
  $('engine-release').hidden = !(s.locked || b.level === 'RED');
}

function drawRegime(s) {
  const r = s.regime;
  $('engine-regime').textContent = regimeName(r.regime);
  $('engine-regime-at').textContent = at(r.at);
  $('engine-candidate').textContent = r.candidate ? TEXT.candidate(regimeName(r.candidate), r.count, s.limits.Ticks) : '';
  const t = r.telemetry ?? {};
  const fmt = { usd, pct, num: (v) => num(Number(v ?? 0).toFixed(2)), bool: (v) => (v ? 'כן' : 'לא') };
  pairs($('engine-telemetry'), TELEMETRY.map(([k, name, f]) => [name, fmt[f](t[k])]));
  $('engine-invalid').replaceChildren(...(r.invalidated ?? []).map((x) => {
    const li = document.createElement('li');
    li.textContent = x;
    return li;
  }));
}

function drawSleeves(s) {
  rows($('engine-sleeves'), s.sleeves, (x) => {
    const v = x.validation;
    return [
      cell(`${x.name} · ${x.title}`),
      cell(x.regimes.map(regimeName).join(', ')),
      cell(v.passed ? TEXT.passed : TEXT.failed, { cls: v.passed ? 'text-primary' : 'text-danger' }),
      cell(num(v.n), { ltr: true }),
      cell(pct(v.mean), { ltr: true, cls: signed(v.mean) }),
      cell(pct(v.lowerPct), { ltr: true, cls: signed(v.lowerPct) }),
      cell(pct(v.winPct), { ltr: true }),
      cell(x.liveN < 10 ? TEXT.liveFew(x.liveN) : `${num(x.liveN)} · ${pct(x.liveMean)}`),
      cell(num(x.health.toFixed(2)), { ltr: true }),
      cell(pct(100 * x.weight), { ltr: true, cls: x.weight > 0 ? 'text-primary fw-bold' : '' }),
      cell(x.risk ? pct(100 * x.risk) : '-', { ltr: true }),
      cell(`${num(x.fills.filled)}/${num(x.fills.placed)} מולאו · ${num(x.fills.missed)} בתור · החלקה ${num(x.fills.slipBps.toFixed(1))}`),
      cell(x.why),
    ];
  }, TEXT.waiting);
  const folds = (s.sleeves ?? []).flatMap((x) => x.validation.folds.map((f) => ({ ...f, sleeve: x.name })));
  rows($('engine-folds'), folds, (f) => [
    cell(f.sleeve), cell(`${f.from} עד ${f.to}`), cell(num(f.trainN), { ltr: true }),
    cell(pct(f.trainMean), { ltr: true, cls: signed(f.trainMean) }), cell(num(f.testN), { ltr: true }),
    cell(pct(f.testMean), { ltr: true, cls: signed(f.testMean) }),
  ]);
}

function drawShadow(s) {
  const open = (s.sleeves ?? []).flatMap((x) => x.open.map((o) => ({ ...o, sleeve: x.name })));
  rows($('engine-shadow'), open, (o) => [
    cell(o.sleeve),
    cell(o.other ? `${o.symbol}/${o.other}` : o.symbol, { ltr: true }),
    cell(o.long ? TEXT.long : TEXT.short, { cls: o.long ? 'text-primary' : 'text-danger' }),
    cell(o.entryDay, { ltr: true }),
    cell(usd(o.entry), { ltr: true }),
    cell(pct(o.returnPct), { ltr: true, cls: signed(o.returnPct) }),
  ]);
}

function drawAccountTables(s) {
  rows($('engine-positions'), s.account?.positions, (p) => [
    cell(p.symbol, { ltr: true }), cell(num(p.qty), { ltr: true }), cell(usd(p.avgEntry), { ltr: true }),
    cell(usd(p.price), { ltr: true }), cell(usd(p.pl), { ltr: true, cls: signed(p.pl) }),
  ]);
  rows($('engine-orders'), s.account?.orders, (o) => [
    cell(o.symbol, { ltr: true }), cell(o.side, { ltr: true }), cell(o.type, { ltr: true }), cell(num(o.qty), { ltr: true }),
    cell(o.limit ? usd(o.limit) : '-', { ltr: true }), cell(o.status, { ltr: true }),
  ]);
}

function drawBook(s) {
  rows($('engine-book'), s.book, (b) => [
    cell(b.sleeve), cell(b.other ? `${b.symbol}/${b.other}` : b.symbol, { ltr: true }),
    cell(b.long ? TEXT.long : TEXT.short, { cls: b.long ? 'text-primary' : 'text-danger' }),
    cell(b.signalDay, { ltr: true }), cell(num(b.qty), { ltr: true }), cell(usd(b.entry || b.ref), { ltr: true }),
    cell(b.stop ? usd(b.stop) : '-', { ltr: true }), cell(TEXT.state[b.state] ?? b.state), cell(b.reason ?? ''),
  ]);
}

function drawLedger(s) {
  rows($('engine-ledger'), s.ledger, (a) => [
    cell(a.book === 'shadow' ? 'מדומה' : 'דמו'), cell(a.sleeve), cell(a.symbol, { ltr: true }),
    cell(a.long ? TEXT.long : TEXT.short, { cls: a.long ? 'text-primary' : 'text-danger' }),
    cell(`${a.entryDay} · ${usd(a.entry)}`, { ltr: true }), cell(`${a.exitDay} · ${usd(a.exit)}`, { ltr: true }),
    cell(pct(a.returnPct), { ltr: true, cls: signed(a.returnPct) }), cell(a.r ? num(a.r.toFixed(2)) : '-', { ltr: true }),
    cell(num(a.slipBps.toFixed(1)), { ltr: true }), cell(a.reason),
    cell(regimeName(a.regimeIn)), cell(regimeName(a.regimeOut)), cell(num(a.holdCandles), { ltr: true }),
  ]);
}

function draw(s) {
  if (!s.running) {
    showMessage(msg, TEXT.notRunning, 'warning');
    return;
  }
  const notes = [!s.keys && TEXT.noKeys, s.error].filter(Boolean);
  if (notes.length) showMessage(msg, notes.join(' · '), s.error ? 'danger' : 'warning');
  else hideMessage(msg);
  $('engine-phase').textContent = `${s.orders ? TEXT.orders : TEXT.noOrders} ${s.started ? TEXT.since(s.started) : ''} · חישוב יומי אחרון: ${at(s.cycleAt)}`;
  drawAccount(s);
  drawBreaker(s);
  drawRegime(s);
  drawSleeves(s);
  drawShadow(s);
  drawAccountTables(s);
  drawBook(s);
  drawLedger(s);
}

async function load() {
  try {
    draw(await api('/api/engine'));
  } catch (err) {
    showMessage(msg, err.message);
  }
}

$('engine-release').addEventListener('click', async () => {
  if (!confirm(TEXT.release)) return;
  try {
    draw(await api('/api/engine/release', { method: 'POST' }));
  } catch (err) {
    showMessage(msg, err.message);
  }
});

load();
setInterval(load, 30000);
