import { describe, expect, it, vi } from 'vitest';
import { BRIDGE, createBridge } from '../src/bridge';
import { shape } from '../src/chart';
import { words } from '../src/i18n';
import { average, dayLabel, duration, latest, series, settings, signed, value, type Day } from '../src/model';

const ORIGIN = 'https://vault.example.com';

function day(date: string, over: Partial<Day> = {}): Day {
  return {
    date, readiness: null, restingHr: null, rhrBaseline: null, sleepHrv: null, hrvBaseline: null, stress: null,
    trainingLoad: null, steps: null, sleepMinutes: null, sleepScore: null, deepMinutes: null, remMinutes: null,
    napMinutes: null, workouts: 0, ...over,
  };
}

describe('the bridge tools/1, the page side', () => {
  function setup() {
    const posted: { msg: Record<string, unknown>; origin: string }[] = [];
    const host = { postMessage: (msg: unknown, origin: string) => posted.push({ msg: msg as Record<string, unknown>, origin }) };
    const onNote = vi.fn();
    const onError = vi.fn();
    const bridge = createBridge(host, ORIGIN, onNote, onError);
    const from = (data: Record<string, unknown>, origin = ORIGIN, source: unknown = host) =>
      bridge.handle({ data: { bridge: BRIDGE, ...data }, origin, source });
    return { bridge, posted, onNote, onError, from, host };
  }

  it('says ready, and takes the note with its theme and language', () => {
    const { bridge, posted, onNote, from } = setup();
    bridge.ready();
    expect(posted[0]).toEqual({ msg: { bridge: BRIDGE, type: 'ready' }, origin: ORIGIN });
    from({ type: 'note', note: { path: 'p/n.md', project: 'p', title: 'n', etag: 'E' }, theme: 'dark', lang: 'it' });
    expect(onNote).toHaveBeenCalledWith({ note: { path: 'p/n.md', project: 'p', title: 'n', etag: 'E', frontmatter: {} }, theme: 'dark', lang: 'it' });
  });

  it('calls a tool and resolves with its result, or rejects with the error', async () => {
    const { bridge, posted, from } = setup();
    const a = bridge.call('get_training_context', { days: 7 });
    const b = bridge.call('sync_status');
    expect(posted.map((p) => p.msg)).toEqual([
      { bridge: BRIDGE, type: 'call', id: 'c1', tool: 'get_training_context', arguments: { days: 7 } },
      { bridge: BRIDGE, type: 'call', id: 'c2', tool: 'sync_status', arguments: {} },
    ]);
    from({ type: 'result', id: 'c2', ok: false, error: 'the library is empty: no sync has run yet' });
    from({ type: 'result', id: 'c1', ok: true, result: { days: [] } });
    await expect(a).resolves.toEqual({ days: [] });
    await expect(b).rejects.toThrow('no sync has run yet');
  });

  it('takes messages only from the window that frames it, at its origin', () => {
    const { onNote, from } = setup();
    expect(from({ type: 'note', note: { path: 'p/n.md' } }, 'https://evil.example')).toBe(false);
    expect(from({ type: 'note', note: { path: 'p/n.md' } }, ORIGIN, {})).toBe(false);
    expect(onNote).not.toHaveBeenCalled();
  });

  it('calls the timers as plain functions, as a browser wants them', async () => {
    const host = { postMessage: () => {} };
    const real = globalThis.setTimeout;
    // A browser's setTimeout throws when called as another object's method.
    const strict = function (this: unknown, f: () => void, ms: number) {
      if (this !== undefined && this !== globalThis) throw new TypeError('Illegal invocation');
      return real(f, ms);
    } as unknown as typeof setTimeout;
    const bridge = createBridge(host, ORIGIN, vi.fn(), vi.fn());
    globalThis.setTimeout = strict;
    let p: Promise<unknown> | undefined;
    try {
      p = bridge.call('sync_status');
    } finally {
      globalThis.setTimeout = real;
    }
    bridge.handle({ data: { bridge: BRIDGE, type: 'result', id: 'c1', ok: true, result: {} }, origin: ORIGIN, source: host });
    await expect(p).resolves.toEqual({});
  });

  it('gives up on a call the window never answers', async () => {
    vi.useFakeTimers();
    const { bridge } = setup();
    const p = bridge.call('get_training_context');
    vi.advanceTimersByTime(200_000);
    await expect(p).rejects.toThrow('timeout');
    vi.useRealTimers();
  });
});

describe('the model', () => {
  it("reads the note's settings, keeping only what it knows", () => {
    expect(settings({})).toEqual({ days: 28, sections: ['latest', 'trends', 'workouts'], metrics: ['sleepMinutes', 'restingHr', 'sleepHrv', 'readiness', 'steps', 'stress'] });
    expect(settings({ days: 14, sections: 'trends, nope', metrics: ['restingHr', 'restingHr', 'x'] })).toEqual({ days: 14, sections: ['trends'], metrics: ['restingHr'] });
    expect(settings({ days: 500, sections: [] }).days).toBe(28);
    expect(settings({ days: 'seven' }).days).toBe(28);
  });

  it('finds the latest value of a metric, and never makes one of a gap', () => {
    const days = [day('2026-12-02', { steps: 8000 }), day('2026-12-03', { restingHr: 52 }), day('2026-12-04', { steps: null })];
    expect(latest(days, 'steps')).toMatchObject({ date: '2026-12-02', value: 8000 });
    expect(latest(days, 'sleepHrv')).toBeNull();
    expect(series(days, 'steps')).toEqual([8000, null, null]);
    expect(average(series(days, 'steps'))).toBe(8000);
    expect(average([null, null])).toBeNull();
  });

  it('writes values as a reader reads them', () => {
    expect(value('sleepMinutes', 497, 'it')).toBe('8 h 17');
    expect(value('sleepMinutes', 45, 'en')).toBe('45 min');
    expect(value('restingHr', 51, 'it')).toBe('51 bpm');
    expect(value('steps', 12345, 'it')).toBe('12.345');
    expect(duration(2700)).toBe('45 min');
    expect(duration(0)).toBe('');
    expect(signed(3, 'it')).toBe('+3');
    expect(signed(-2.4, 'en')).toBe('−2');
  });

  it('names today and yesterday', () => {
    const w = words('it');
    expect(dayLabel('2026-12-04', '2026-12-04', w)).toBe('oggi');
    expect(dayLabel('2026-12-03', '2026-12-04', w)).toBe('ieri');
    expect(dayLabel('2026-11-30', '2026-12-04', w)).toMatch(/30/);
  });
});

describe('the chart', () => {
  it('breaks the line at a gap and dots a value alone', () => {
    const s = shape([10, 12, null, 11, null, null, 9, 10])!;
    expect(s.line.match(/M/g)).toHaveLength(2);
    expect(s.dots).toHaveLength(1);
    expect(s.min).toBe(9);
    expect(s.max).toBe(12);
  });

  it('draws nothing without values, and keeps the baseline in range', () => {
    expect(shape([null, null])).toBeNull();
    const s = shape([50, 52], 60)!;
    expect(s.max).toBe(60);
    expect(s.base).not.toBeNull();
  });
});

describe('the words', () => {
  it('speaks Italian or English, and names sports by the catalogue', () => {
    expect(words('it-IT').t('sleep')).toBe('Sonno');
    expect(words('fr').t('sleep')).toBe('Sleep');
    expect(words('it').t('lastSync', { when: 'ora' })).toBe('Ultimo sync ora');
    expect(words('it').sport('pool_swimming')).toBe('Nuoto in piscina');
    expect(words('en').sport('table_tennis')).toBe('Table tennis');
  });
});
