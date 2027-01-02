// The time frame of the chart and of the scans (day, week, 4 hours, 1 hour or 15 minutes), and the times of intraday candles.
// The server sends such a time in UTC, e.g. "2026-12-18T14:30"; the page shows it in Israel time.
import { noteDay } from './notes.js';

export const frame = () => document.getElementById('chart-tf').value || 'day'; // day, week, 4h, 1h or 15m
export const FRAME_NAME = { day: 'יומי', week: 'שבועי', '4h': '4 שעות', '1h': 'שעה', '15m': '15 דקות' };
const MINUTES = { '1h': 60, '15m': 15 }; // of the frames that ScanStatus.frame has
export const frameOf = (scan) => (scan.h4 ? '4h' : Object.keys(MINUTES).find((k) => MINUTES[k] === scan.frame) ?? (scan.weekly ? 'week' : 'day'));
export const intraday = (tf) => ['4h', '1h', '15m'].includes(tf);
// scanFrame is the frame of a scan of the strategy, as the chart; a weekly chart scans daily candles.
export const scanFrame = (strategy) => ({ h4: strategy && frame() === '4h', frame: (strategy && MINUTES[frame()]) || 0 });

const israel = new Intl.DateTimeFormat('en-GB', {
  timeZone: 'Asia/Jerusalem', hourCycle: 'h23', year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit',
});

// chartTime is the clock in Israel as a chart time: seconds, that the library shows as they are.
export function chartTime(utc) {
  const p = Object.fromEntries(israel.formatToParts(new Date(`${utc}Z`)).map((x) => [x.type, x.value]));
  return Date.UTC(p.year, p.month - 1, p.day, p.hour, p.minute) / 1000;
}

// timeText is a chart time as DD/MM/YY HH:MM.
export function timeText(seconds) {
  const [day, time] = new Date(seconds * 1000).toISOString().split('T');
  return `${day.split('-').reverse().map((s) => s.slice(-2)).join('/')} ${time.slice(0, 5)}`;
}

// withChartTimes changes all the times of the chart data of intraday candles.
export function withChartTimes(data) {
  const all = (points) => points.map((p) => ({ ...p, time: chartTime(p.time) }));
  return {
    ...data,
    candles: all(data.candles),
    averages: data.averages.map((a) => ({ ...a, points: all(a.points) })),
    macd: Object.fromEntries(Object.entries(data.macd).map(([key, points]) => [key, all(points)])),
    cloud: all(data.cloud),
  };
}

// dateText is the date of a list item: a day (YYYY-MM-DD), or a time in UTC that shows in Israel time.
export const dateText = (date) => (date.length === 10
  ? noteDay(date)
  : timeText(chartTime(date.slice(0, 16))));
