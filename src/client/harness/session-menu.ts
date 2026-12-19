// A session's ⋯ menu in the harness's side, shown when you hover its row: Rename (in place, in the
// row), Archive (stopped and put away under "Archived", its session kept so opening it wakes it) or
// Unarchive, and Delete (sent home for good). The menu hangs off the page rather than the row, so
// the side redrawing under it doesn't close it; Esc, a click outside or a pick does. Its letters
// work while it's open, as in Claude's own: R, A, and Delete or Backspace.

import './session-menu.css';
import type { Net } from '../net';
import type { WorkerInfo } from '../../shared/protocol';
import { sessionName } from '../../shared/status';
import { store } from '../state';
import { h } from '../ui/dom';
import { confirmDialog, sendHomeDialog } from '../ui/prompt';

const DOTS = '<svg viewBox="0 0 20 20" aria-hidden="true"><circle cx="4.5" cy="10" r="1.5"/><circle cx="10" cy="10" r="1.5"/><circle cx="15.5" cy="10" r="1.5"/></svg>';

/** The session whose menu is open, and the menu. */
let open: { id: string; menu: HTMLElement; off: () => void } | null = null;
/** The session being renamed in its row, and what's typed so far. */
let renaming: { id: string; draft: string } | null = null;

export function menuOpenFor(): string | null {
  return open?.id ?? null;
}

export function renamingNow(): string | null {
  return renaming?.id ?? null;
}

export function closeSessionMenu() {
  if (!open) return;
  open.menu.remove();
  open.off();
  const more = document.querySelector(`.hx-s-more[data-id="${CSS.escape(open.id)}"]`);
  more?.classList.remove('on');
  more?.parentElement?.classList.remove('menu');
  open = null;
}

/** What's called this session, for the menu's words. */
function called(w: WorkerInfo): string {
  return sessionName(w) ?? w.name;
}

/** The ⋯ button at the end of a session's row. `redraw` draws the side again (for renaming). */
export function moreButton(w: WorkerInfo, net: Net, redraw: () => void, archived?: () => void): HTMLElement {
  const b = h('button.hx-s-more', { type: 'button', 'data-id': w.id, title: 'More', 'aria-label': `More for ${called(w)}`, 'aria-haspopup': 'menu' });
  b.innerHTML = DOTS;
  if (open?.id === w.id) b.classList.add('on');
  b.addEventListener('click', (e) => {
    e.stopPropagation();
    if (open?.id === w.id) return closeSessionMenu();
    showMenu(w.id, b, net, redraw, archived);
  });
  return b;
}

function item(label: string, key: string, act: () => void, cls = ''): HTMLElement {
  const b = h('button.hx-sm-item', { type: 'button', role: 'menuitem', class: cls }, h('span', {}, label), h('kbd', {}, key));
  b.addEventListener('click', act);
  return b;
}

function showMenu(id: string, anchor: HTMLElement, net: Net, redraw: () => void, archived?: () => void) {
  closeSessionMenu();
  const w = store.workers.get(id);
  if (!w) return;
  const pick = (fn: () => void) => () => {
    closeSessionMenu();
    fn();
  };
  const rename = pick(() => startRename(id, redraw));
  const archive = pick(() => {
    net.send({ t: 'worker.archive', workerId: id, archived: !w.archived });
    if (!w.archived) archived?.();
  });
  const remove = pick(() => deleteSession(id, net));
  const menu = h(
    'div.hx-sm',
    { role: 'menu', 'aria-label': called(w) },
    item('Rename', 'R', rename),
    h('div.hx-sm-sep'),
    item(w.archived ? 'Unarchive' : 'Archive', 'A', archive),
    item('Delete', '⌫', remove, 'danger'),
  );
  document.body.append(menu);
  // Under the ⋯ and lined up with its right edge, or over it when there's no room below.
  const r = anchor.getBoundingClientRect();
  const left = Math.max(8, Math.min(r.right - menu.offsetWidth, window.innerWidth - menu.offsetWidth - 8));
  const top = r.bottom + 4 + menu.offsetHeight > window.innerHeight - 8 ? r.top - 4 - menu.offsetHeight : r.bottom + 4;
  menu.style.left = `${left}px`;
  menu.style.top = `${Math.max(8, top)}px`;
  anchor.classList.add('on');
  anchor.parentElement?.classList.add('menu');

  const onKey = (e: KeyboardEvent) => {
    if (e.metaKey || e.ctrlKey || e.altKey) return;
    const k = e.key.toLowerCase();
    const act = k === 'escape' ? closeSessionMenu : k === 'r' ? rename : k === 'a' ? archive : k === 'delete' || k === 'backspace' ? remove : null;
    if (act) {
      e.preventDefault();
      e.stopPropagation();
      act();
      if (k === 'escape') anchor.focus();
      return;
    }
    if (k !== 'arrowdown' && k !== 'arrowup') return;
    e.preventDefault();
    const items = [...menu.querySelectorAll<HTMLElement>('.hx-sm-item')];
    const i = items.indexOf(document.activeElement as HTMLElement);
    items[(i + (k === 'arrowdown' ? 1 : items.length - 1)) % items.length].focus();
  };
  const onDown = (e: PointerEvent) => {
    const t = e.target as HTMLElement;
    if (!menu.contains(t) && !t.closest(`.hx-s-more[data-id="${CSS.escape(id)}"]`)) closeSessionMenu();
  };
  window.addEventListener('keydown', onKey, true);
  document.addEventListener('pointerdown', onDown, true);
  window.addEventListener('blur', closeSessionMenu);
  open = {
    id,
    menu,
    off: () => {
      window.removeEventListener('keydown', onKey, true);
      document.removeEventListener('pointerdown', onDown, true);
      window.removeEventListener('blur', closeSessionMenu);
    },
  };
  menu.querySelector<HTMLElement>('.hx-sm-item')?.focus();
}

/** Deleting a session sends it home; one with a worktree of its own asks what becomes of that. */
export function deleteSession(id: string, net: Net) {
  const w = store.workers.get(id);
  if (!w) return;
  const kill = (cleanup?: 'keep' | 'worktree' | 'all') => net.send({ t: 'worker.kill', workerId: id, cleanup });
  if (w.worktree && !w.meeting) {
    return sendHomeDialog({
      workerId: id,
      name: called(w),
      where: store.project?.name ?? 'this project',
      worktree: w.worktree,
      repos: w.repos?.length ? [w.worktree.path.split(/[\\/]/).pop() ?? 'its own', ...w.repos.map((r) => r.name)] : undefined,
      ask: () => net.send({ t: 'worker.worktree', workerId: id }),
      onConfirm: kill,
      deleting: true,
    });
  }
  confirmDialog(`Delete “${called(w)}”?`, 'This stops the session and removes it from the list for good. Its conversation can’t be opened here again.', 'Delete', () => kill());
}

/** The row's name turns into a box to type a new one: Enter keeps it, Esc or leaving it empty doesn't. */
function startRename(id: string, redraw: () => void) {
  const w = store.workers.get(id);
  if (!w) return;
  renaming = { id, draft: called(w) };
  redraw();
  // Typing goes straight in, from the first letter.
  const input = document.querySelector<HTMLInputElement>('.hx-s-rename');
  input?.focus();
  input?.select();
}

/** The box a row being renamed shows in place of its name. */
export function renameField(w: WorkerInfo, net: Net, redraw: () => void): HTMLElement {
  const input = h('input.hx-s-rename', { type: 'text', 'aria-label': 'Session name', maxlength: '120', spellcheck: 'false' }) as HTMLInputElement;
  input.value = renaming?.draft ?? called(w);
  let done = false;
  const finish = (keep: boolean) => {
    if (done) return;
    done = true;
    const text = input.value.trim();
    renaming = null;
    // Clearing the name gives it back its task's name.
    if (keep && text !== called(w)) net.send({ t: 'worker.rename', workerId: w.id, label: text === (w.task?.name ?? w.title) ? '' : text });
    redraw();
  };
  input.addEventListener('input', () => renaming && (renaming.draft = input.value));
  input.addEventListener('keydown', (e) => {
    e.stopPropagation();
    if (e.isComposing) return;
    if (e.key === 'Enter') {
      e.preventDefault();
      finish(true);
    } else if (e.key === 'Escape') {
      e.preventDefault();
      finish(false);
    }
  });
  input.addEventListener('blur', () => finish(true));
  for (const ev of ['click', 'pointerdown', 'dblclick'] as const) input.addEventListener(ev, (e) => e.stopPropagation());
  // Drawn again under someone typing (startRename focuses the first one itself): pick up where they were.
  requestAnimationFrame(() => {
    if (!input.isConnected || document.activeElement === input) return;
    input.focus();
    input.select();
  });
  return input;
}
