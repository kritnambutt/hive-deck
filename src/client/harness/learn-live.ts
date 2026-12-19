// The project's learning as the office last sent it (learn.state), for whatever shows a part of it
// outside Settings: a session's chat shows the change drafted from what you said in it.

import type { LearnState } from '../../shared/protocol';

let latest: { floor: string; state: LearnState } | null = null;
const listeners = new Set<() => void>();

/** Settings' router hands each learn.state here too. */
export function setLearnState(floor: string, state: LearnState) {
  latest = { floor, state };
  for (const fn of listeners) fn();
}

/** What's known of floor's learning, if anything yet. */
export function learnStateOf(floor: string): LearnState | null {
  return latest?.floor === floor ? latest.state : null;
}

/** Calls fn on each new state; returns the way to stop. */
export function onLearnState(fn: () => void): () => void {
  listeners.add(fn);
  return () => listeners.delete(fn);
}
