// Autosave and retry (tech/02; rules 14–16 and 59).
//
// changed() is called after every edit; about a second later save() sends the
// whole module as it is then. One request at a time; edits made meanwhile go
// in the next one. Network and server failures retry every few seconds while
// the page is open – nothing is kept in the browser. A conflict (the module
// changed elsewhere) stops saving for good; other refusals wait for the next
// edit.
//
// Status: 'saved' | 'saving' | 'retrying' | 'error' | 'conflict'.

export function createAutosave({ save, onStatus, onSaved, onConflict, delay = 1000, retryDelay = 4000 }) {
  let dirty = false;
  let running = null;
  let timer = null;
  let stopped = false;
  let status = 'saved';

  function setStatus(next, message = '') {
    status = next;
    onStatus?.(next, message);
  }

  function schedule(ms) {
    clearTimeout(timer);
    timer = setTimeout(run, ms);
  }

  function run() {
    clearTimeout(timer);
    if (stopped || running || !dirty) return running ?? Promise.resolve();
    dirty = false;
    setStatus('saving');
    running = (async () => {
      try {
        const result = await save();
        if (stopped) return;
        onSaved?.(result);
        if (dirty) schedule(0);
        else setStatus('saved');
      } catch (err) {
        if (stopped) return;
        if (err.kind === 'conflict') {
          stopped = true;
          setStatus('conflict');
          onConflict?.();
          return;
        }
        dirty = true;
        if (err.kind === 'network' || err.status >= 500) {
          setStatus('retrying');
          schedule(retryDelay);
        } else {
          setStatus('error', err.message); // e.g. signed out or invalid: retrying wouldn't help
        }
      } finally {
        running = null;
      }
    })();
    return running;
  }

  return {
    changed() {
      if (stopped) return;
      dirty = true;
      if (!running) setStatus('saving');
      schedule(delay);
    },
    // Saves now and waits; true when everything is saved.
    async flush() {
      if (running) await running;
      if (dirty && !stopped) await run();
      return !dirty && !running && status === 'saved';
    },
    pending: () => dirty || running !== null,
    get status() {
      return status;
    },
    // After reloading the module: start again from a clean state.
    reset() {
      clearTimeout(timer);
      dirty = false;
      stopped = false;
      setStatus('saved');
    },
    stop() {
      clearTimeout(timer);
      stopped = true;
    },
  };
}
