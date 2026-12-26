/**
 * The page of gosidian-zepp: a watch's latest values, the trends of the
 * window and its workouts, for a note of type zepp, in a window of gosidian.
 * Its data come from the plugin's tools through the window (the bridge
 * tools/1); the note's frontmatter says the days, the sections and the
 * metrics. Everything is drawn with the DOM's own calls: no text of the data
 * becomes markup.
 */
import { createBridge, type Note, type NoteMessage } from './bridge';
import { svg, shape } from './chart';
import { words, type Key, type Words } from './i18n';
import {
  average, baselineOf, DAY_CHOICES, dayLabel, duration, isContext, latest, localDate, number, series, settings, signed, value,
  type Context, type Metric, type Settings,
} from './model';

const params = new URLSearchParams(window.location.search);
const origin = params.get('origin') ?? '';
const root = document.getElementById('app')!;
let w: Words = words(params.get('lang') ?? 'en');

interface State {
  note: Note | null;
  set: Settings | null;
  days: number;
  context: Context | null;
  lastSync: string | null;
  loading: boolean;
  error: string;
}
const state: State = { note: null, set: null, days: 28, context: null, lastSync: null, loading: false, error: '' };

function el<K extends keyof HTMLElementTagNameMap>(tag: K, cls = '', text?: string): HTMLElementTagNameMap[K] {
  const e = document.createElement(tag);
  if (cls) e.className = cls;
  if (text !== undefined) e.textContent = text;
  return e;
}

const METRIC_KEY: Record<Metric, Key> = {
  readiness: 'readiness', sleepMinutes: 'sleep', sleepScore: 'sleepScore', restingHr: 'restingHr',
  sleepHrv: 'sleepHrv', steps: 'steps', stress: 'stress', trainingLoad: 'trainingLoad',
};

function header(): HTMLElement {
  const h = el('header', 'top');
  const left = el('div', 'top-title');
  left.append(el('h1', '', state.note?.title || w.t('title')));
  const sync = state.lastSync
    ? w.t('lastSync', { when: new Date(state.lastSync).toLocaleString(w.lang === 'it' ? 'it-IT' : 'en-GB', { dateStyle: 'medium', timeStyle: 'short' }) })
    : w.t('neverSynced');
  left.append(el('p', 'muted', sync));
  const controls = el('div', 'controls');
  const label = el('label', 'days');
  label.append(el('span', '', w.t('days')));
  const select = el('select');
  for (const n of DAY_CHOICES) {
    const o = el('option', '', String(n));
    o.value = String(n);
    if (n === state.days) o.selected = true;
    select.append(o);
  }
  if (!DAY_CHOICES.includes(state.days)) {
    const o = el('option', '', String(state.days));
    o.value = String(state.days);
    o.selected = true;
    select.prepend(o);
  }
  select.addEventListener('change', () => {
    state.days = Number(select.value);
    void load();
  });
  label.append(select);
  const refresh = el('button', 'refresh', w.t('refresh'));
  refresh.type = 'button';
  refresh.disabled = state.loading;
  refresh.addEventListener('click', () => void load());
  controls.append(label, refresh);
  h.append(left, controls);
  return h;
}

function latestSection(c: Context, set: Settings): HTMLElement {
  const s = el('section', 'block');
  s.append(el('h2', '', w.t('latest')));
  const grid = el('div', 'cards');
  const today = localDate(new Date());
  for (const m of set.metrics) {
    const card = el('div', 'card');
    card.append(el('div', 'card-label', w.t(METRIC_KEY[m])));
    const l = latest(c.days, m);
    if (!l) {
      card.append(el('div', 'card-value muted', w.t('noData')));
      grid.append(card);
      continue;
    }
    card.append(el('div', 'card-value', value(m, l.value, w.lang)));
    const notes: string[] = [dayLabel(l.date, today, w)];
    if (m === 'sleepMinutes') {
      if (l.day.sleepScore !== null) notes.push(w.t('score', { score: l.day.sleepScore }));
      if (l.day.deepMinutes !== null && l.day.remMinutes !== null)
        notes.push(w.t('stages', { deep: value('sleepMinutes', l.day.deepMinutes, w.lang), rem: value('sleepMinutes', l.day.remMinutes, w.lang) }));
    }
    card.append(el('div', 'card-note muted', notes.join(' · ')));
    const base = baselineOf(l.day, m);
    if (base !== null) {
      const delta = l.value - base;
      const d = el('div', 'card-note', w.t('vsBase', { delta: signed(delta, w.lang), base: value(m, base, w.lang) }));
      // A resting heart rate above the baseline, an HRV below it: worth a look.
      if ((m === 'restingHr' && delta > 0) || (m === 'sleepHrv' && delta < 0)) d.classList.add('warn');
      card.append(d);
    }
    grid.append(card);
  }
  s.append(grid);
  return s;
}

function trendsSection(c: Context, set: Settings): HTMLElement {
  const s = el('section', 'block');
  s.append(el('h2', '', w.t('trends')));
  const grid = el('div', 'trends');
  for (const m of set.metrics) {
    const values = series(c.days, m);
    const box = el('div', 'trend');
    const head = el('div', 'trend-head');
    head.append(el('span', 'card-label', w.t(METRIC_KEY[m])));
    const avg = average(values);
    head.append(el('span', 'muted', avg === null ? w.t('noData') : w.t('average', { value: value(m, avg, w.lang) })));
    box.append(head);
    const lastDay = [...c.days].reverse().find((d) => baselineOf(d, m) !== null);
    const sh = shape(values, lastDay ? baselineOf(lastDay, m) : null);
    if (sh) {
      box.append(svg(document, sh, w.t(METRIC_KEY[m])));
      const range = el('div', 'trend-range muted');
      const short = (date: string | undefined) =>
        date ? new Date(`${date}T12:00:00`).toLocaleDateString(w.lang === 'it' ? 'it-IT' : 'en-GB', { day: 'numeric', month: 'short' }) : '';
      range.append(el('span', '', short(c.days[0]?.date)), el('span', '', short(c.days[c.days.length - 1]?.date)));
      box.append(range);
    }
    grid.append(box);
  }
  s.append(grid);
  return s;
}

function workoutsSection(c: Context): HTMLElement {
  const s = el('section', 'block');
  s.append(el('h2', '', w.t('workouts')));
  if (!c.workouts.length) {
    s.append(el('p', 'muted', w.t('noWorkouts')));
    return s;
  }
  const table = el('table', 'workouts');
  const head = el('tr');
  for (const k of ['date', 'activity', 'duration', 'distance', 'avgHr', 'load'] as const) head.append(el('th', '', w.t(k)));
  table.append(el('thead'));
  table.tHead!.append(head);
  const body = el('tbody');
  const today = localDate(new Date());
  for (const wk of [...c.workouts].sort((a, b) => b.startTime.localeCompare(a.startTime))) {
    const tr = el('tr');
    const time = new Date(wk.startTime).toLocaleTimeString(w.lang === 'it' ? 'it-IT' : 'en-GB', { hour: '2-digit', minute: '2-digit' });
    tr.append(
      el('td', '', `${dayLabel(wk.date, today, w)} ${time}`),
      el('td', '', w.sport(wk.type)),
      el('td', '', duration(wk.movingSeconds ?? wk.elapsedSeconds) || '—'),
      el('td', '', wk.distanceMeters ? `${number(wk.distanceMeters / 1000, w.lang, 2)} km` : '—'),
      el('td', '', wk.avgHr ? `${wk.avgHr} bpm` : '—'),
      el('td', '', wk.trainingLoad !== null ? number(wk.trainingLoad, w.lang) : '—'),
    );
    body.append(tr);
  }
  table.append(body);
  s.append(table);
  return s;
}

function render() {
  root.replaceChildren();
  root.append(header());
  if (state.error) {
    root.append(el('p', 'error', state.error));
  } else if (state.loading && !state.context) {
    root.append(el('p', 'muted', w.t('loading')));
  }
  const c = state.context;
  const set = state.set;
  if (c && set) {
    if (set.sections.includes('latest')) root.append(latestSection(c, set));
    if (set.sections.includes('trends')) root.append(trendsSection(c, set));
    if (set.sections.includes('workouts')) root.append(workoutsSection(c));
  }
  root.append(el('footer', 'muted', w.t('footer')));
}

function readError(e: unknown): string {
  const msg = e instanceof Error ? e.message : String(e);
  return msg.includes('no sync has run yet') ? w.t('emptyLibrary') : w.t('cannotRead', { message: msg });
}

let loads = 0;
async function load() {
  const mine = ++loads;
  state.loading = true;
  state.error = '';
  render();
  const [ctx, status] = await Promise.allSettled([
    bridge.call('get_training_context', { days: state.days }),
    bridge.call('sync_status'),
  ]);
  if (mine !== loads) return; // a newer load is under way
  state.loading = false;
  if (ctx.status === 'fulfilled' && isContext(ctx.value)) state.context = ctx.value;
  else state.error = readError(ctx.status === 'rejected' ? ctx.reason : 'unexpected answer');
  if (status.status === 'fulfilled') {
    const v = (status.value as { lastCloudSyncAt?: unknown } | null)?.lastCloudSyncAt;
    state.lastSync = typeof v === 'string' ? v : null;
  }
  render();
}

function onNote(m: NoteMessage) {
  document.documentElement.dataset.theme = m.theme;
  w = words(m.lang);
  document.documentElement.lang = w.lang;
  const first = !state.note;
  const before = state.set;
  state.note = m.note;
  state.set = settings(m.note.frontmatter);
  // The note's days rule until the reader picks others here; a new theme,
  // language, list of sections or metrics only draws again.
  if (first || before?.days !== state.set.days) {
    state.days = state.set.days;
    void load();
  } else {
    render();
  }
}

const bridge = createBridge(window.parent, origin, onNote, (message) => {
  state.error = w.t('cannotRead', { message });
  render();
});

if (window.parent === window || !origin) {
  root.replaceChildren(el('p', 'muted', w.t('standalone')));
} else {
  window.addEventListener('message', (e) => bridge.handle({ data: e.data, origin: e.origin, source: e.source }));
  render();
  bridge.ready();
}
