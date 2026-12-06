// Undo / redo stack of whole snapshots (tech/02): modules are small, so
// copies are simpler than inverse commands.

export function createHistory(limit = 200) {
  let past = [];
  let future = [];
  return {
    push(snapshot) {
      past.push(snapshot);
      if (past.length > limit) past.shift();
      future = [];
    },
    undo(current) {
      if (!past.length) return null;
      future.push(current);
      return past.pop();
    },
    redo(current) {
      if (!future.length) return null;
      past.push(current);
      return future.pop();
    },
    clear() {
      past = [];
      future = [];
    },
    get canUndo() {
      return past.length > 0;
    },
    get canRedo() {
      return future.length > 0;
    },
  };
}
