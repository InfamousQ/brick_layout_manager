// A small observable state container (tech/02): get(), set(changes or
// updater), subscribe(fn). Subscribers get the new and the previous state.

export function createStore(initial) {
  let state = initial;
  const listeners = new Set();
  return {
    get: () => state,
    set(change) {
      const prev = state;
      const next = typeof change === 'function' ? change(state) : change;
      state = { ...state, ...next };
      for (const fn of listeners) fn(state, prev);
    },
    subscribe(fn) {
      listeners.add(fn);
      return () => listeners.delete(fn);
    },
  };
}
