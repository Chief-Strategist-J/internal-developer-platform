/**
 * Role: re-render wiring between a feature controller and the portal shell.
 * Invariant: every method the controller class declares calls done after it runs.
 */
export function observe<T extends object>(controller: T, done: () => void): T {
  const target = controller as Record<string, (...args: unknown[]) => unknown>;
  const prototype = Object.getPrototypeOf(controller);
  for (const name of Object.getOwnPropertyNames(prototype)) {
    // Getters are values, not actions: reading one here would call it.
    if (name === "constructor" || typeof Object.getOwnPropertyDescriptor(prototype, name)?.value !== "function") continue;
    const original = target[name]!.bind(controller);
    target[name] = (...args) => {
      const res = original(...args);
      if (res instanceof Promise) return res.finally(done);
      // Synchronous for setters: a controlled input loses its caret if the re-render comes later.
      done();
      return res;
    };
  }
  return controller;
}
