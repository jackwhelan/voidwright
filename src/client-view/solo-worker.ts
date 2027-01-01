/// <reference lib="webworker" />
// Runs the server's rules (server/cmd/voidwright-solo) in the background, and keeps the save in this
// device's database. solo-transport.ts talks to it.

import type { FromSolo, StartAgain, ToSolo } from './solo-transport';

interface Answer {
  error?: string;
  send: string[];
  save: Record<string, string | null>;
}
interface SoloRules {
  open(seed: number, save: string): Answer;
  message(raw: string): Answer;
  tick(sec: number): Answer;
  save(): Answer;
}
declare const self: DedicatedWorkerGlobalScope & {
  Go: new () => { importObject: WebAssembly.Imports; run(i: WebAssembly.Instance): Promise<void> };
  voidwrightSolo: SoloRules;
};

const DB = 'voidwright-solo';
const TABLE = 'save';
/** Where the last save that could not be opened is kept, beside the one in use. */
const SET_ASIDE = 'set-aside';
/** How long to wait for another tab, or the game just left, to let go of the save. */
const LOCK_MS = 5000;
/** One message is easily missed, and everything played since would be lost. */
const WARN_AGAIN_MS = 120_000;

const post = (msg: FromSolo): void => self.postMessage(msg);
const fail = (message: string): void => post({ type: 'failed', message });

function done<T>(req: IDBRequest<T>): Promise<T> {
  return new Promise((resolve, reject) => {
    req.onsuccess = () => resolve(req.result);
    req.onerror = () => reject(req.error ?? new Error('storage failed'));
  });
}

function openDb(): Promise<IDBDatabase> {
  const req = indexedDB.open(DB, 1);
  req.onupgradeneeded = () => req.result.createObjectStore(TABLE);
  return done(req);
}

async function readSave(db: IDBDatabase): Promise<Record<string, string>> {
  const table = db.transaction(TABLE).objectStore(TABLE);
  const [keys, values] = await Promise.all([done(table.getAllKeys()), done(table.getAll())]);
  return Object.fromEntries(keys.map((k, i) => [String(k), values[i] as string]).filter(([k]) => k !== SET_ASIDE));
}

/** Writes all of the changes or none of them. */
function writeSave(db: IDBDatabase, change: (table: IDBObjectStore) => void): Promise<void> {
  return new Promise((resolve, reject) => {
    const tx = db.transaction(TABLE, 'readwrite');
    tx.oncomplete = () => resolve();
    tx.onabort = () => reject(tx.error ?? new Error('storage failed'));
    change(tx.objectStore(TABLE));
  });
}

async function loadRules(base: string): Promise<SoloRules> {
  await import(/* @vite-ignore */ `${base}go.js`);
  const resp = await fetch(`${base}rules.bin`);
  if (!resp.ok) throw new Error(`HTTP ${resp.status}`);
  let bytes = await resp.arrayBuffer();
  const head = new Uint8Array(bytes, 0, 2);
  if (head[0] === 0x1f && head[1] === 0x8b) {
    bytes = await new Response(new Blob([bytes]).stream().pipeThrough(new DecompressionStream('gzip'))).arrayBuffer();
  }
  const go = new self.Go();
  const { instance } = await WebAssembly.instantiate(bytes, go.importObject);
  void go.run(instance).then(
    () => fail('The offline game stopped working. Reload to continue from the last save.'),
    () => fail('The offline game stopped working. Reload to continue from the last save.'),
  );
  return self.voidwrightSolo;
}

/** What arrived while the game was still starting. */
const waiting: ToSolo[] = [];

class SaveError extends Error {}

async function play(seed: number, base: string, startAgain: StartAgain): Promise<void> {
  const db = await openDb();
  let writing: Promise<void> = Promise.resolve();
  let warnedAt = -Infinity;
  // What could not be written goes with the next write, as the rules will not hand it over again.
  let unwritten: Answer['save'] = {};
  let finish = (): void => {};
  const finished = new Promise<void>((resolve) => (finish = resolve));

  const rules = await loadRules(base);
  const deliver = (a: Answer): void => {
    if (a.error) throw new SaveError(a.error);
    for (const text of a.send) post({ type: 'message', text });
    if (Object.keys(a.save).length === 0) return;
    writing = writing
      .then(async () => {
        unwritten = { ...unwritten, ...a.save };
        await writeSave(db, (t) => Object.entries(unwritten).forEach(([k, v]) => (v === null ? t.delete(k) : t.put(v, k))));
        unwritten = {};
        warnedAt = -Infinity;
      })
      .catch(() => {
        if (performance.now() - warnedAt < WARN_AGAIN_MS) return;
        warnedAt = performance.now();
        post({ type: 'warning', message: 'Your progress cannot be saved. This device may be out of space.' });
      });
  };
  let save = await readSave(db);
  if (startAgain) {
    const old = JSON.stringify(save);
    await writeSave(db, (t) => {
      t.clear();
      if (startAgain === 'aside') t.put(old, SET_ASIDE);
    });
    save = {};
  }
  deliver(rules.open(seed, JSON.stringify(save)));

  const handle = (msg: ToSolo): void => {
    if (msg.type === 'message') deliver(rules.message(msg.text));
    else if (msg.type === 'tick') {
      deliver(rules.tick(msg.sec));
      post({ type: 'ticked' });
    } else if (msg.type === 'save') deliver(rules.save());
    else if (msg.type === 'close' || msg.type === 'leave') {
      self.onmessage = null;
      if (msg.type === 'close') deliver(rules.save());
      void writing.finally(finish);
    }
  };
  self.onmessage = (ev: MessageEvent<ToSolo>) => handle(ev.data);
  waiting.forEach(handle);
  await finished;
  db.close();
}

self.onmessage = (ev: MessageEvent<ToSolo>) => {
  const msg = ev.data;
  if (msg.type !== 'open') return;
  self.onmessage = (e: MessageEvent<ToSolo>) => waiting.push(e.data);
  // Two games on one save would overwrite each other.
  const lock = navigator.locks.request('voidwright-solo', { signal: AbortSignal.timeout(LOCK_MS) }, () => play(msg.seed, msg.base, msg.startAgain));
  lock.then(
    () => self.close(),
    (err: unknown) => {
      if (err instanceof SaveError) {
        post({ type: 'failed', message: err.message, unreadable: true });
        return;
      }
      const name = err instanceof DOMException ? err.name : '';
      fail(
        name === 'TimeoutError' || name === 'AbortError'
          ? 'The offline game is already open in another tab.'
          : `The offline game could not start: ${err instanceof Error ? err.message : String(err)}`,
      );
    },
  );
};
