/**
 * A small line of a metric over the window's days, in SVG: a gap where a day
 * has no value (the line breaks, it does not bridge it), a dot for a value
 * alone between gaps, the baseline as a dashed line when there is one.
 */

const W = 300;
const H = 64;
const PAD = 4;

export interface Shape {
  /** The path's d: one M per stretch of days with values. */
  line: string;
  /** Values alone between gaps, which a path would not show. */
  dots: { x: number; y: number }[];
  /** The baseline's y, when given and inside the range. */
  base: number | null;
  min: number;
  max: number;
}

/** shape scales a series to the chart's box; null without any value. */
export function shape(values: (number | null)[], baseline: number | null = null): Shape | null {
  const present = values.filter((v): v is number => v !== null);
  if (!present.length) return null;
  let min = Math.min(...present);
  let max = Math.max(...present);
  if (baseline !== null) {
    min = Math.min(min, baseline);
    max = Math.max(max, baseline);
  }
  if (max === min) {
    max += 1;
    min -= 1;
  }
  const n = values.length;
  const x = (i: number) => (n === 1 ? W / 2 : PAD + (i * (W - 2 * PAD)) / (n - 1));
  const y = (v: number) => PAD + ((max - v) * (H - 2 * PAD)) / (max - min);
  const parts: string[] = [];
  const dots: { x: number; y: number }[] = [];
  let run: string[] = [];
  const close = () => {
    if (run.length > 1) parts.push(run.join(' '));
    run = [];
  };
  values.forEach((v, i) => {
    if (v === null) {
      close();
      return;
    }
    const px = Math.round(x(i) * 10) / 10;
    const py = Math.round(y(v) * 10) / 10;
    run.push(`${run.length ? 'L' : 'M'}${px} ${py}`);
    const before = i === 0 || values[i - 1] === null;
    const after = i === n - 1 || values[i + 1] === null;
    if (before && after) dots.push({ x: px, y: py });
  });
  close();
  return { line: parts.join(' '), dots, base: baseline === null ? null : Math.round(y(baseline) * 10) / 10, min, max };
}

const NS = 'http://www.w3.org/2000/svg';

/** svg draws a shape; its colours come from the page's CSS classes. */
export function svg(doc: Document, s: Shape, label: string): SVGSVGElement {
  const root = doc.createElementNS(NS, 'svg');
  root.setAttribute('viewBox', `0 0 ${W} ${H}`);
  root.setAttribute('preserveAspectRatio', 'none');
  root.setAttribute('role', 'img');
  root.setAttribute('aria-label', label);
  root.classList.add('chart');
  if (s.base !== null) {
    const base = doc.createElementNS(NS, 'line');
    for (const [k, v] of [['x1', 0], ['x2', W], ['y1', s.base], ['y2', s.base]] as const) base.setAttribute(k, String(v));
    base.classList.add('chart-base');
    root.append(base);
  }
  if (s.line) {
    const path = doc.createElementNS(NS, 'path');
    path.setAttribute('d', s.line);
    path.classList.add('chart-line');
    root.append(path);
  }
  for (const d of s.dots) {
    const c = doc.createElementNS(NS, 'circle');
    c.setAttribute('cx', String(d.x));
    c.setAttribute('cy', String(d.y));
    c.setAttribute('r', '2.5');
    c.classList.add('chart-dot');
    root.append(c);
  }
  return root;
}
