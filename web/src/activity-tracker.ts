// Vendored from FastCAS/sdk/typescript/src/activity.ts; keep behavior and tests in sync.
/** Foreground activity deltas. No credentials, URLs or account IDs are reported. */
export interface ActivityContext { identity: string; module: string; resourceId?: string }
export interface ActivityDelta { module: string; metric_type: "active_seconds"; value: number; resource_id?: string }
export interface ActivityOptions {
  context: () => ActivityContext | null;
  report: (delta: ActivityDelta) => void | Promise<unknown>;
}

/** One tracker per application root; callers retain their normal authenticated API. */
export function startActivityTracking(options: ActivityOptions): () => void {
  let last = performance.now();
  let interaction = last;
  let foreground = document.visibilityState === "visible" && document.hasFocus();
  let current = options.context();
  let seconds = 0;
  let stopped = false;
  const same = (a: ActivityContext | null, b: ActivityContext | null) =>
    a?.identity === b?.identity && a?.module === b?.module && a?.resourceId === b?.resourceId;
  const flush = () => {
    // A newly authenticated account must never receive the previous one's time.
    if (!current || options.context()?.identity !== current.identity) { seconds = 0; return; }
    const value = Math.min(300, Math.floor(seconds));
    if (!value) return;
    seconds -= value;
    try {
      void Promise.resolve(options.report({ module: current.module, metric_type: "active_seconds", value,
        ...(current.resourceId ? { resource_id: current.resourceId } : {}) })).catch(() => {});
    } catch { /* Reporting must not interrupt the application. */ }
  };
  const tick = () => {
    const now = performance.now();
    const next = options.context();
    if (current?.identity !== next?.identity) seconds = 0;
    else if (current && foreground) {
      // Bound timer suspension and stop accruing after one minute without input.
      seconds += Math.max(0, Math.min(now, interaction + 60_000) - Math.max(last, now - 5_000)) / 1000;
    }
    last = now;
    if (!same(current, next)) { flush(); current = next; seconds = 0; }
    if (seconds >= 15) flush();
  };
  const interact = () => { tick(); interaction = performance.now(); };
  const focus = () => {
    tick();
    foreground = document.visibilityState === "visible" && document.hasFocus();
    if (foreground) interaction = performance.now(); else flush();
  };
  const hide = () => { tick(); flush(); foreground = false; };
  const inputs = ["pointerdown", "pointermove", "keydown", "scroll", "touchstart"] as const;
  inputs.forEach(event => window.addEventListener(event, interact, { passive: true }));
  window.addEventListener("focus", focus);
  window.addEventListener("blur", focus);
  window.addEventListener("pagehide", hide);
  window.addEventListener("pageshow", focus);
  document.addEventListener("visibilitychange", focus);
  const timer = window.setInterval(tick, 1000);
  return () => {
    if (stopped) return;
    stopped = true;
    tick(); flush();
    window.clearInterval(timer);
    inputs.forEach(event => window.removeEventListener(event, interact));
    window.removeEventListener("focus", focus);
    window.removeEventListener("blur", focus);
    window.removeEventListener("pagehide", hide);
    window.removeEventListener("pageshow", focus);
    document.removeEventListener("visibilitychange", focus);
  };
}
