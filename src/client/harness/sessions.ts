// The harness's side: every floor (a project), and under the one you're on, its sessions (workers),
// the ones waiting on you first. Another floor shows how many are waiting there, and picking it goes
// there. The office only sends the workers of the floor you're on, so that's the one that opens out.
// Hovering a session shows its ⋯ menu (session-menu.ts); archived ones fold away under "Archived".

import type { Net } from '../net';
import { store } from '../state';
import type { FloorInfo, WorkerInfo } from '../../shared/protocol';
import { cloneLabel } from '../../shared/floors';
import { isAsleep, sessionName } from '../../shared/status';
import { $, clip, h, STATUS_LABEL, timeAgo } from '../ui/dom';
import { modelBadge, providerLabel } from '../ui/provider';
import { byUrgency } from '../nextup';
import { waitingOnSomeone } from '../notify';
import { menuOpenFor, moreButton, renameField, renamingNow } from './session-menu';

export interface SessionsDeps {
  net: Net;
  /** The session open on the right, if any. */
  selected(): string | null;
  open(id: string): void;
  /** The floor's project run, as a card under its name, if there's one to show. */
  run?(): HTMLElement | null;
  /** A session was just archived from its menu. */
  archived?(id: string): void;
}

/** Whether the floor's archived sessions are shown, under their heading. */
let showArchived = false;

/** What it's asking, doing or did, in a line. */
export function nowLine(w: WorkerInfo): string | undefined {
  if (w.lost) return 'Its worktree was deleted outside the office';
  if (w.status === 'needs_input') return w.activity ?? 'Waiting on an answer';
  if (isAsleep(w.status)) return 'Asleep: open it to wake it up';
  if (w.status === 'done') return w.task?.summary;
  return w.task?.summary ?? w.activity;
}

/** "3m", "2h", "now": how long it's been waiting on you, or how long ago it started. */
function when(w: WorkerInfo): string {
  const t = waitingOnSomeone(w) && w.waitingSince ? w.waitingSince : w.createdAt;
  return timeAgo(t).replace(' ago', '').replace('just now', 'now');
}

function session(w: WorkerInfo, deps: SessionsDeps): HTMLElement {
  const task = sessionName(w) ?? (w.prompt ? clip(w.prompt, 60) : undefined);
  const badge = w.kind === 'agent' ? modelBadge(w.provider, w.model, w.effort, w.usage?.model) : undefined;
  const engine = w.kind === 'agent' ? `${providerLabel(w.provider, store.project)}${badge ? ` ${badge}` : ''}` : 'Shell';
  const now = nowLine(w);
  const on = deps.selected() === w.id;
  const state = STATUS_LABEL[w.status] ?? w.status;
  const redraw = () => renderSessions(deps);
  const renaming = renamingNow() === w.id;
  const row = h(
    renaming ? 'div.hx-session' : 'button.hx-session',
    {
      type: renaming ? undefined : 'button',
      class: `${w.status}${waitingOnSomeone(w) ? ' waiting' : ''}${on ? ' on' : ''}${w.archived ? ' archived' : ''}`,
      'aria-current': on ? 'true' : undefined,
      title: renaming ? undefined : `${w.name}, ${engine}: ${now ?? state}`,
      onclick: renaming ? undefined : () => deps.open(w.id),
    },
    h('span.hx-s-status', { 'aria-label': state }),
    h('span.hx-s-text', {}, renaming ? renameField(w, deps.net, redraw) : h('span.hx-s-task', {}, task ?? w.name), h('span.hx-s-sub', {}, now ?? `${w.name}, ${engine}`)),
    h('span.hx-s-when', {}, when(w)),
  );
  const archived = deps.archived;
  return h('div.hx-s-row', { class: menuOpenFor() === w.id ? 'menu' : '' }, row, renaming ? null : moreButton(w, deps.net, redraw, archived && (() => archived(w.id))));
}

/** The floor's archived sessions, folded under a heading you open them with. */
function archivedList(list: WorkerInfo[], deps: SessionsDeps): HTMLElement | null {
  if (!list.length) return null;
  const caret = h('span.hx-f-caret');
  caret.innerHTML = CARET;
  const head = h(
    'button.hx-archived-head',
    {
      type: 'button',
      'aria-expanded': String(showArchived),
      onclick: () => {
        showArchived = !showArchived;
        renderSessions(deps);
      },
    },
    caret,
    h('span', {}, 'Archived'),
    h('span.hx-archived-n', {}, String(list.length)),
  );
  return h('div.hx-archived', { class: showArchived ? 'open' : '' }, head, showArchived ? h('div.hx-sessions', {}, ...list.map((w) => session(w, deps))) : null);
}

const CARET = '<svg viewBox="0 0 20 20" aria-hidden="true"><path d="M7.5 5l5 5-5 5"/></svg>';

function floorRow(f: FloorInfo, deps: SessionsDeps): HTMLElement {
  const here = f.id === store.floor;
  const caret = h('span.hx-f-caret');
  caret.innerHTML = CARET;
  const head = h(
    'button.hx-floor',
    {
      type: 'button',
      class: here ? 'here' : '',
      disabled: !!f.cloning,
      'aria-expanded': here ? 'true' : 'false',
      onclick: () => {
        if (!here) deps.net.send({ t: 'floor.go', floor: f.id });
      },
    },
    caret,
    h('span.hx-f-name', {}, f.name),
    f.cloning ? h('small', {}, cloneLabel(f.clone)) : f.waiting ? h('span.hx-f-waiting', { title: `${f.waiting} waiting on you` }, String(f.waiting)) : null,
  );
  if (!here) return h('div.hx-f', {}, head);
  const all = byUrgency(store.workers.values());
  const list = all.filter((w) => !w.archived);
  const p = store.project;
  return h(
    'div.hx-f.here',
    {},
    head,
    p ? h('p.hx-f-meta', {}, [p.branch, f.repo ?? p.dir].filter(Boolean).join('  ')) : null,
    deps.run?.() ?? null,
    list.length ? h('div.hx-sessions', {}, ...list.map((w) => session(w, deps))) : h('p.hx-f-empty', {}, all.length ? 'No sessions here: the rest are archived.' : 'No sessions yet.'),
    archivedList(
      all.filter((w) => w.archived),
      deps,
    ),
  );
}

export function renderSessions(deps: SessionsDeps) {
  const box = $('hx-floors');
  // Not under someone typing a session's new name: it draws again when they're done.
  if (renamingNow() && box.contains(document.activeElement) && document.activeElement?.classList.contains('hx-s-rename')) return;
  if (!store.floors.length) return box.replaceChildren(h('p.hx-f-empty', {}, 'No projects yet. Add one with + above.'));
  box.replaceChildren(...store.floors.map((f) => floorRow(f, deps)));
}
