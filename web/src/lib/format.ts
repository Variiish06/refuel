const inr0 = new Intl.NumberFormat('en-IN', { style: 'currency', currency: 'INR', maximumFractionDigits: 0 });
const inr2 = new Intl.NumberFormat('en-IN', { style: 'currency', currency: 'INR', minimumFractionDigits: 2, maximumFractionDigits: 2 });
const n0 = new Intl.NumberFormat('en-IN', { maximumFractionDigits: 0 });

/** ₹1,450 (whole rupees) or ₹1,450.50 with exact=true. */
export const inr = (v: number | null | undefined, exact = false) =>
  v == null || !isFinite(v) ? '—' : (exact ? inr2 : inr0).format(v);

export const num = (v: number | null | undefined, digits = 1) =>
  v == null || !isFinite(v) ? '—' : v.toLocaleString('en-IN', { minimumFractionDigits: digits, maximumFractionDigits: digits });

export const km = (v: number | null | undefined) => (v == null ? '—' : n0.format(v));

export const pct = (v: number | null | undefined) =>
  v == null ? '—' : `${v > 0 ? '+' : v < 0 ? '−' : ''}${Math.abs(v).toFixed(1)}%`;

const TZ = 'Asia/Kolkata';
export const dayShort = (ts: string) =>
  new Date(ts).toLocaleDateString('en-IN', { day: 'numeric', month: 'short', timeZone: TZ });
export const dayLong = (ts: string) =>
  new Date(ts).toLocaleDateString('en-IN', { weekday: 'short', day: 'numeric', month: 'short', year: 'numeric', timeZone: TZ });
export const timeShort = (ts: string) =>
  new Date(ts).toLocaleTimeString('en-IN', { hour: 'numeric', minute: '2-digit', timeZone: TZ });
export const monthLabel = (key: string) => {
  const [y, m] = key.split('-').map(Number);
  return new Date(Date.UTC(y, m - 1, 15)).toLocaleDateString('en-IN', { month: 'long', year: 'numeric', timeZone: 'UTC' });
};
/** IST yyyy-mm of a timestamp. */
export const monthKey = (ts: string) => istParts(ts).slice(0, 7);
/** IST "yyyy-mm-ddThh:mm" for <input type=datetime-local>. */
export const istParts = (ts: string | Date) => {
  const d = new Date(ts);
  const p = Object.fromEntries(
    new Intl.DateTimeFormat('en-CA', { timeZone: TZ, year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', hourCycle: 'h23' })
      .formatToParts(d)
      .map((x) => [x.type, x.value]),
  );
  return `${p.year}-${p.month}-${p.day}T${p.hour}:${p.minute}`;
};
export const todayIST = () => istParts(new Date()).slice(0, 10);

/** Parse a user-typed number: tolerates Indian commas and spaces. */
export const parseNum = (s: string | number | null | undefined): number | null => {
  if (s == null) return null;
  if (typeof s === 'number') return isFinite(s) ? s : null;
  const t = s.replace(/[,\s₹]/g, '');
  if (t === '') return null;
  const n = Number(t);
  return isFinite(n) ? n : null;
};
