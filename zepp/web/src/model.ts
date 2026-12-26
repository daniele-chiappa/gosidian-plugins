/**
 * What the page makes of ZeppBridge's data: the note's settings, the latest
 * value of each metric with its day, the series of the window. A missing
 * value stays missing: never a zero, never the day before's.
 */

/** A day of get_training_context. */
export interface Day {
  date: string;
  readiness: number | null;
  restingHr: number | null;
  rhrBaseline: number | null;
  sleepHrv: number | null;
  hrvBaseline: number | null;
  stress: number | null;
  trainingLoad: number | null;
  steps: number | null;
  sleepMinutes: number | null;
  sleepScore: number | null;
  deepMinutes: number | null;
  remMinutes: number | null;
  napMinutes: number | null;
  workouts: number;
}

/** A workout of get_training_context. */
export interface Workout {
  workoutId: string;
  type: string;
  startTime: string;
  date: string;
  elapsedSeconds: number;
  movingSeconds: number | null;
  distanceMeters: number | null;
  avgPaceSecPerKm: number | null;
  avgHr: number | null;
  maxHr: number | null;
  trainingLoad: number | null;
  trainingEffect: number | null;
}

export interface Context {
  start: string;
  end: string;
  days: Day[];
  workouts: Workout[];
}

export type Metric = 'readiness' | 'sleepMinutes' | 'sleepScore' | 'restingHr' | 'sleepHrv' | 'steps' | 'stress' | 'trainingLoad';
export type Section = 'latest' | 'trends' | 'workouts';

export const METRICS: Metric[] = ['readiness', 'sleepMinutes', 'sleepScore', 'restingHr', 'sleepHrv', 'steps', 'stress', 'trainingLoad'];
const SECTIONS: Section[] = ['latest', 'trends', 'workouts'];
export const DAY_CHOICES = [7, 14, 28, 60, 90];

export interface Settings {
  days: number;
  sections: Section[];
  metrics: Metric[];
}

function listOf<T extends string>(v: unknown, allowed: readonly T[], fallback: T[]): T[] {
  const raw = Array.isArray(v) ? v : typeof v === 'string' ? v.split(',') : null;
  if (!raw) return fallback;
  const out = raw.map((x) => String(x).trim()).filter((x): x is T => (allowed as readonly string[]).includes(x));
  return out.length ? [...new Set(out)] : fallback;
}

/** settings reads the note's frontmatter: days (1 to 90, ZeppBridge's most),
 *  sections and metrics, each a list or comma-separated; what it does not
 *  know it leaves out. */
export function settings(fm: Record<string, unknown>): Settings {
  const d = Number(fm.days);
  return {
    days: Number.isInteger(d) && d >= 1 && d <= 90 ? d : 28,
    sections: listOf(fm.sections, SECTIONS, [...SECTIONS]),
    metrics: listOf(fm.metrics, METRICS, ['sleepMinutes', 'restingHr', 'sleepHrv', 'readiness', 'steps', 'stress']),
  };
}

/** latest is a metric's most recent value in the window, with its day; null
 *  when no day has it. */
export function latest(days: Day[], metric: Metric): { date: string; value: number; day: Day } | null {
  for (let i = days.length - 1; i >= 0; i--) {
    const day = days[i]!;
    const v = day[metric];
    if (typeof v === 'number' && Number.isFinite(v)) return { date: day.date, value: v, day };
  }
  return null;
}

/** series is a metric day by day, null where a day has none. */
export function series(days: Day[], metric: Metric): (number | null)[] {
  return days.map((d) => {
    const v = d[metric];
    return typeof v === 'number' && Number.isFinite(v) ? v : null;
  });
}

/** average is the mean of the values a series has, null without any. */
export function average(values: (number | null)[]): number | null {
  const v = values.filter((x): x is number => x !== null);
  return v.length ? v.reduce((a, b) => a + b, 0) / v.length : null;
}

/** baselineOf is the baseline ZeppBridge gives a day for a metric, if any. */
export function baselineOf(day: Day, metric: Metric): number | null {
  if (metric === 'restingHr') return day.rhrBaseline;
  if (metric === 'sleepHrv') return day.hrvBaseline;
  return null;
}

export function hoursMinutes(minutes: number): string {
  const m = Math.round(minutes);
  const h = Math.floor(m / 60);
  return h > 0 ? `${h} h ${String(m % 60).padStart(2, '0')}` : `${m} min`;
}

/** duration is a workout's time; empty when it has none. */
export function duration(seconds: number): string {
  const s = Math.round(seconds);
  if (s <= 0) return '';
  const h = Math.floor(s / 3600);
  const m = Math.floor((s % 3600) / 60);
  return h > 0 ? `${h}:${String(m).padStart(2, '0')} h` : `${m} min`;
}

export function number(value: number, lang: string, digits = 0): string {
  return value.toLocaleString(lang === 'it' ? 'it-IT' : 'en-GB', { maximumFractionDigits: digits, minimumFractionDigits: digits });
}

/** value is a metric's value as the page writes it. */
export function value(metric: Metric, v: number, lang: string): string {
  switch (metric) {
    case 'sleepMinutes':
      return hoursMinutes(v);
    case 'restingHr':
      return `${number(v, lang)} bpm`;
    case 'sleepHrv':
      return `${number(v, lang)} ms`;
    case 'trainingLoad':
      return number(v, lang, v < 10 ? 1 : 0);
    default:
      return number(v, lang);
  }
}

/** signed writes a difference with its sign. */
export function signed(v: number, lang: string, digits = 0): string {
  const s = number(Math.abs(v), lang, digits);
  return v > 0 ? `+${s}` : v < 0 ? `−${s}` : s;
}

/** dayLabel is a date as today, yesterday or the day itself. */
export function dayLabel(date: string, today: string, w: { t(k: 'today' | 'yesterday'): string; lang: string }): string {
  if (date === today) return w.t('today');
  const y = new Date(`${today}T12:00:00`);
  y.setDate(y.getDate() - 1);
  if (date === localDate(y)) return w.t('yesterday');
  const d = new Date(`${date}T12:00:00`);
  return d.toLocaleDateString(w.lang === 'it' ? 'it-IT' : 'en-GB', { weekday: 'short', day: 'numeric', month: 'short' });
}

export function localDate(d: Date): string {
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
}

/** isContext checks get_training_context's answer enough to draw it. */
export function isContext(v: unknown): v is Context {
  const c = v as Context | null;
  return !!c && typeof c === 'object' && Array.isArray(c.days) && Array.isArray(c.workouts);
}
