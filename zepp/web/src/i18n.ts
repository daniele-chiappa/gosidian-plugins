/** The page's words, in Italian and English: gosidian's window says which. */

const it = {
  title: 'Orologio',
  standalone: 'Questa pagina si apre in una finestra di gosidian, da una nota di tipo zepp.',
  loading: 'Leggo i dati…',
  lastSync: 'Ultimo sync {when}',
  neverSynced: 'Mai sincronizzato',
  days: 'Giorni',
  refresh: 'Aggiorna',
  latest: 'Ultimi valori',
  trends: 'Andamento',
  workouts: 'Allenamenti',
  readiness: 'Prontezza',
  sleep: 'Sonno',
  sleepScore: 'Punteggio del sonno',
  restingHr: 'FC a riposo',
  sleepHrv: 'HRV notturna',
  steps: 'Passi',
  stress: 'Stress',
  trainingLoad: 'Carico',
  stages: 'profondo {deep} · REM {rem}',
  score: 'punteggio {score}',
  vsBase: '{delta} sulla tua base ({base})',
  today: 'oggi',
  yesterday: 'ieri',
  noData: 'nessun dato',
  average: 'media {value}',
  noWorkouts: 'Nessun allenamento in questi giorni.',
  date: 'Data',
  activity: 'Attività',
  duration: 'Durata',
  distance: 'Distanza',
  avgHr: 'FC media',
  load: 'Carico',
  emptyLibrary: 'La libreria è ancora vuota: fai partire una volta una pipeline con il nodo zepp.sync.',
  cannotRead: 'Non riesco a leggere i dati: {message}',
  footer: 'Dati di Zepp letti con ZeppBridge. Un valore che manca è un buco, mai uno zero.',
  openDay: 'Apri la nota del giorno',
} as const;

export type Key = keyof typeof it;

const en: Record<Key, string> = {
  title: 'Watch',
  standalone: 'This page opens in a window of gosidian, from a note of type zepp.',
  loading: 'Reading the data…',
  lastSync: 'Last sync {when}',
  neverSynced: 'Never synced',
  days: 'Days',
  refresh: 'Refresh',
  latest: 'Latest',
  trends: 'Trends',
  workouts: 'Workouts',
  readiness: 'Readiness',
  sleep: 'Sleep',
  sleepScore: 'Sleep score',
  restingHr: 'Resting HR',
  sleepHrv: 'Night HRV',
  steps: 'Steps',
  stress: 'Stress',
  trainingLoad: 'Load',
  stages: 'deep {deep} · REM {rem}',
  score: 'score {score}',
  vsBase: '{delta} against your baseline ({base})',
  today: 'today',
  yesterday: 'yesterday',
  noData: 'no data',
  average: 'average {value}',
  noWorkouts: 'No workouts in these days.',
  date: 'Date',
  activity: 'Activity',
  duration: 'Duration',
  distance: 'Distance',
  avgHr: 'Avg HR',
  load: 'Load',
  emptyLibrary: 'The library is still empty: run a pipeline with the node zepp.sync once.',
  cannotRead: 'The data cannot be read: {message}',
  footer: "Zepp's data read with ZeppBridge. A missing value is a gap, never a zero.",
  openDay: "Open the day's note",
};

/** Workout types of ZeppBridge 3.2.1's catalogue (its keys and English
 *  labels), the common ones: any other is shown by its key. */
const sports: Record<string, [string, string]> = {
  run: ['Corsa', 'Outdoor running'],
  trail_running: ['Trail running', 'Trail running'],
  treadmill: ['Tapis roulant', 'Treadmill'],
  walking: ['Camminata', 'Walking'],
  indoor_walking: ['Camminata al chiuso', 'Indoor walking'],
  hiking: ['Escursione', 'Hiking'],
  ride: ['Bici', 'Outdoor cycling'],
  indoor_cycling: ['Bici al chiuso', 'Indoor cycling'],
  pool_swimming: ['Nuoto in piscina', 'Pool swimming'],
  open_water_swimming: ['Nuoto in acque libere', 'Open water swimming'],
  strength: ['Forza', 'Strength training'],
  core_training: ['Core', 'Core training'],
  free_training: ['Allenamento libero', 'Free training'],
  hiit: ['HIIT', 'HIIT'],
  stretching: ['Stretching', 'Stretching'],
  pilates: ['Pilates', 'Pilates'],
  yoga: ['Yoga', 'Yoga'],
  elliptical: ['Ellittica', 'Elliptical'],
  rowing: ['Vogatore', 'Rowing machine'],
};

export interface Words {
  lang: 'it' | 'en';
  t(key: Key, vars?: Record<string, string | number>): string;
  sport(type: string): string;
}

export function words(lang: string): Words {
  const l = lang.toLowerCase().startsWith('it') ? 'it' : 'en';
  const dict: Record<Key, string> = l === 'it' ? it : en;
  return {
    lang: l,
    t(key, vars = {}) {
      return dict[key].replace(/\{(\w+)\}/g, (m, k: string) => (k in vars ? String(vars[k]) : m));
    },
    sport(type) {
      const s = sports[type];
      if (s) return l === 'it' ? s[0] : s[1];
      const plain = type.replace(/_/g, ' ');
      return plain.charAt(0).toUpperCase() + plain.slice(1);
    },
  };
}
