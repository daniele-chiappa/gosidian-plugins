/**
 * The page's side of the bridge tools/1 (gosidian docs/plugins.md): the page
 * says ready, gosidian's window answers with the note (its frontmatter says
 * what to show), the theme and the language, and calls the plugin's read
 * tools for it. The page holds no credentials and makes no request of its
 * own: everything goes through the window that frames it.
 */

export const BRIDGE = 'tools/1';

/** How long a call may take before the page gives up on it: past gosidian's
 *  own timeout for a plugin's answer. */
const CALL_MS = 150_000;

export interface Note {
  path: string;
  project: string;
  title: string;
  frontmatter: Record<string, unknown>;
  etag: string;
}

export interface NoteMessage {
  note: Note;
  theme: 'light' | 'dark';
  lang: string;
}

/** Where the page posts: gosidian's window. */
export interface Host {
  postMessage(message: unknown, targetOrigin: string): void;
}

export interface Bridge {
  /** ready tells the window the page is loaded. */
  ready(): void;
  refresh(): void;
  call(tool: string, args?: Record<string, unknown>): Promise<unknown>;
  open(path: string): void;
  /** handle takes a message event: true when it was the window's. */
  handle(e: { data: unknown; origin: string; source: unknown }): boolean;
}

export function createBridge(
  host: Host,
  origin: string,
  onNote: (m: NoteMessage) => void,
  onError: (message: string) => void,
  // Wrapped: a browser's setTimeout called as a method of another object
  // throws «Illegal invocation».
  timers: { set: (f: () => void, ms: number) => ReturnType<typeof setTimeout>; clear: (t: ReturnType<typeof setTimeout>) => void } = {
    set: (f, ms) => setTimeout(f, ms),
    clear: (t) => clearTimeout(t),
  },
): Bridge {
  let next = 0;
  const pending = new Map<string, { resolve: (v: unknown) => void; reject: (e: Error) => void; timer: ReturnType<typeof setTimeout> }>();
  const post = (msg: Record<string, unknown>) => host.postMessage({ bridge: BRIDGE, ...msg }, origin);

  return {
    ready: () => post({ type: 'ready' }),
    refresh: () => post({ type: 'refresh' }),
    open: (path) => post({ type: 'open', path }),
    call(tool, args = {}) {
      const id = `c${++next}`;
      return new Promise((resolve, reject) => {
        const timer = timers.set(() => {
          pending.delete(id);
          reject(new Error('timeout'));
        }, CALL_MS);
        pending.set(id, { resolve, reject, timer });
        post({ type: 'call', id, tool, arguments: args });
      });
    },
    handle(e) {
      if (e.origin !== origin || e.source !== host) return false;
      const d = e.data as Record<string, unknown> | null;
      if (!d || typeof d !== 'object' || d.bridge !== BRIDGE) return false;
      switch (d.type) {
        case 'note': {
          const note = d.note as Note | undefined;
          if (note && typeof note === 'object' && typeof note.path === 'string') {
            onNote({ note: { ...note, frontmatter: note.frontmatter ?? {} }, theme: d.theme === 'dark' ? 'dark' : 'light', lang: typeof d.lang === 'string' ? d.lang : 'en' });
          }
          break;
        }
        case 'result': {
          const p = typeof d.id === 'string' ? pending.get(d.id) : undefined;
          if (!p) break;
          pending.delete(d.id as string);
          timers.clear(p.timer);
          if (d.ok === true) p.resolve(d.result);
          else p.reject(new Error(typeof d.error === 'string' ? d.error : 'error'));
          break;
        }
        case 'error':
          onError(typeof d.message === 'string' ? d.message : 'error');
          break;
      }
      return true;
    },
  };
}
