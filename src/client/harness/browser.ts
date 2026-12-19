// The Browser pane: the office's own browser (internal/chrome), one tab at a time, drawn live from
// its screencast. Click, scroll and type on it to take over from a worker, or to sign in to a site
// once so the workers can use it. The tabs along the top say whose each one is.
//
// The pane tells the server its size, so the page is laid out to fill it; frames come as binary
// messages (width, height, JPEG) and are decoded off the main thread onto a canvas.

import './browser.css';
import { store } from '../state';
import { h, openModal, toast } from '../ui/dom';

interface LiveTab {
  id: string;
  title: string;
  url: string;
  owner?: string;
}

type LiveMsg =
  | { t: 'tabs'; tabs: LiveTab[]; active: string }
  | { t: 'toast'; text: string }
  | { t: 'error'; text: string };

/** Who a tab is for, by the id the browser tools saved it under. */
function ownerName(owner?: string): string {
  if (!owner) return '';
  if (owner === 'person') return 'You';
  if (owner === 'terminal') return 'Terminal';
  return store.workers.get(owner)?.name ?? 'A worker';
}

/** Modifier bits as DevTools counts them: Alt 1, Ctrl 2, Meta 4, Shift 8. */
const mods = (e: KeyboardEvent | MouseEvent | WheelEvent) => (e.altKey ? 1 : 0) | (e.ctrlKey ? 2 : 0) | (e.metaKey ? 4 : 0) | (e.shiftKey ? 8 : 0);

export interface BrowserView {
  /** The tabs, the address bar and the live page, without a window around them. */
  el: HTMLElement;
  focus(): void;
  /** Stops the live picture (closes its connection). */
  close(): void;
  /** Shows the tab a worker's browser tools use (its id), as soon as it has one: to watch it work. */
  follow(owner: string): void;
  /** Opens url in a new tab of yours and shows it (a page a session just made). */
  open(url: string): void;
}

/** The live browser, to put in a window (openBrowser) or in the harness's right panel (panels.ts). */
export function browserView(tab = ''): BrowserView {
  const scheme = location.protocol === 'https:' ? 'wss:' : 'ws:';
  const ws = new WebSocket(`${scheme}//${location.host}/api/browser/live${tab ? `?tab=${encodeURIComponent(tab)}` : ''}`);
  ws.binaryType = 'arraybuffer';
  const send = (m: Record<string, unknown>) => ws.readyState === WebSocket.OPEN && ws.send(JSON.stringify(m));

  const tabs = h('div.hx-bw-tabs', { role: 'tablist', 'aria-label': 'Tabs' });
  const address = h('input.hx-bw-url', { type: 'text', spellcheck: 'false', placeholder: 'Search or type an address', 'aria-label': 'Address' }) as HTMLInputElement;
  const button = (label: string, title: string, onclick: () => void) => h('button.hx-bw-btn', { type: 'button', title, 'aria-label': title, onclick }, label);
  const bar = h(
    'div.hx-bw-bar',
    {},
    button('‹', 'Back', () => send({ t: 'back' })),
    button('›', 'Forward', () => send({ t: 'forward' })),
    button('↻', 'Reload', () => send({ t: 'reload' })),
    address,
    button('Esc', 'Press Escape in the page', () => send({ t: 'key', key: 'Escape', code: 'Escape', keyCode: 27, mods: 0 })),
  );
  const img = h('canvas.hx-bw-frame', {}) as HTMLCanvasElement;
  const paint = img.getContext('2d');
  const note = h('p.hx-bw-note', {}, 'Starting the browser…');
  const screen = h('div.hx-bw-screen', { tabindex: '0', 'aria-label': 'The page: click to use it, type while it has focus' }, img, note);
  const el = h('div.hx-bw-view', {}, tabs, bar, screen);

  address.addEventListener('keydown', (e) => {
    if (e.key !== 'Enter') return;
    send({ t: 'go', url: address.value });
    screen.focus();
  });

  // ---- What the server sends ------------------------------------------------------------------
  let active = '';
  /** The worker whose tab to show once it's there, and a page to open once the browser is up. */
  let following = '';
  let toOpen = '';
  let ready = false;
  /** The tab showing is an empty one (the browser just started): a page goes in it, not a new one. */
  let blank = false;
  const openNow = () => {
    if (!toOpen || !ready) return;
    if (!blank) send({ t: 'new' });
    send({ t: 'go', url: toOpen });
    toOpen = '';
  };
  /** The newest frame not yet drawn: while one decodes, later ones replace each other here. */
  let waiting: ArrayBuffer | null = null;
  let decoding = false;
  const draw = async () => {
    if (decoding || !waiting) return;
    const buf = waiting;
    waiting = null;
    decoding = true;
    try {
      const bitmap = await createImageBitmap(new Blob([new Uint8Array(buf, 4)], { type: 'image/jpeg' }));
      if (img.width !== bitmap.width || img.height !== bitmap.height) {
        img.width = bitmap.width;
        img.height = bitmap.height;
      }
      paint?.drawImage(bitmap, 0, 0);
      bitmap.close();
      // Shown at the page's CSS size (the frame has the screen's pixel ratio), shrunk to fit while
      // the pane is being resized and the page hasn't caught up yet.
      const head = new DataView(buf, 0, 4);
      const w = head.getUint16(0) || img.width;
      const hgt = head.getUint16(2) || img.height;
      const fit = Math.min(1, screen.clientWidth / w, screen.clientHeight / hgt);
      img.style.width = `${Math.floor(w * fit)}px`;
      img.style.height = `${Math.floor(hgt * fit)}px`;
      note.hidden = true;
    } catch {
      // a frame that won't decode is skipped; the next one draws
    } finally {
      decoding = false;
    }
    void draw();
  };
  ws.onmessage = (ev) => {
    if (ev.data instanceof ArrayBuffer) {
      waiting = ev.data;
      void draw();
      return;
    }
    const m = JSON.parse(ev.data as string) as LiveMsg;
    switch (m.t) {
      case 'tabs': {
        active = m.active;
        ready = true;
        const showing = m.tabs.find((t) => t.id === m.active);
        blank = !!showing && (showing.url === 'about:blank' || showing.url === '');
        const theirs = following ? m.tabs.find((t) => t.owner === following) : undefined;
        if (theirs) {
          following = '';
          if (theirs.id !== active) send({ t: 'tab', id: theirs.id });
        }
        openNow();
        const cur = m.tabs.find((t) => t.id === m.active);
        if (cur && document.activeElement !== address) address.value = cur.url === 'about:blank' ? '' : cur.url;
        tabs.replaceChildren(
          ...m.tabs.map((t) => {
            const who = ownerName(t.owner);
            return h(
              'div.hx-bw-tab',
              { role: 'tab', class: t.id === active ? 'on' : '', 'aria-selected': t.id === active ? 'true' : 'false', title: t.url, onclick: () => send({ t: 'tab', id: t.id }) },
              who ? h('b', {}, who) : null,
              h('span', {}, t.title || t.url || 'New tab'),
              h('button.hx-bw-x', { type: 'button', title: 'Close the tab', 'aria-label': 'Close the tab', onclick: (e: Event) => (e.stopPropagation(), send({ t: 'close', id: t.id })) }, '×'),
            );
          }),
          h('button.hx-bw-new', { type: 'button', title: 'New tab', 'aria-label': 'New tab', onclick: () => send({ t: 'new' }) }, '+'),
        );
        break;
      }
      case 'toast':
        toast(m.text, 'warn');
        break;
      case 'error':
        note.hidden = false;
        note.textContent = m.text;
        break;
    }
  };
  // The page is laid out at the pane's size, so it fills it top to bottom and keeps doing so as the
  // pane is dragged wider or the window grows.
  let sized = '';
  const saySize = () => {
    const r = screen.getBoundingClientRect();
    const size = { t: 'size', w: Math.round(r.width), h: Math.round(r.height), scale: window.devicePixelRatio || 1 };
    const key = `${size.w}x${size.h}@${size.scale}`;
    if (key === sized || size.w < 50 || size.h < 50 || ws.readyState !== WebSocket.OPEN) return;
    sized = key;
    send(size);
  };
  let resizeTimer = 0;
  const resized = new ResizeObserver(() => {
    clearTimeout(resizeTimer);
    resizeTimer = window.setTimeout(saySize, 120);
  });
  resized.observe(screen);
  ws.addEventListener('open', saySize);

  ws.onclose = () => {
    resized.disconnect();
    note.hidden = false;
    if (!note.textContent || note.textContent === 'Starting the browser…') note.textContent = 'The browser connection closed. Close this and open it again.';
  };

  // ---- The person's mouse and keys -------------------------------------------------------------
  /** Where the event is, as a fraction of the picture (the server knows the page's size). */
  const at = (e: MouseEvent) => {
    const r = img.getBoundingClientRect();
    return { x: Math.min(Math.max((e.clientX - r.left) / r.width, 0), 1), y: Math.min(Math.max((e.clientY - r.top) / r.height, 0), 1) };
  };
  const BUTTONS = ['left', 'middle', 'right'];
  img.addEventListener('mousedown', (e) => {
    e.preventDefault();
    screen.focus();
    send({ t: 'down', ...at(e), button: BUTTONS[e.button] ?? 'left', count: e.detail || 1, mods: mods(e) });
  });
  img.addEventListener('mouseup', (e) => send({ t: 'up', ...at(e), button: BUTTONS[e.button] ?? 'left', count: e.detail || 1, mods: mods(e) }));
  // At most one move a frame (the server merges any the browser hasn't taken yet).
  let moveAt: { x: number; y: number; mods: number } | null = null;
  img.addEventListener('mousemove', (e) => {
    const first = !moveAt;
    moveAt = { ...at(e), mods: mods(e) };
    if (first)
      requestAnimationFrame(() => {
        if (moveAt) send({ t: 'move', ...moveAt });
        moveAt = null;
      });
  });
  img.addEventListener('contextmenu', (e) => e.preventDefault());
  screen.addEventListener(
    'wheel',
    (e) => {
      e.preventDefault();
      // Lines and pages (a mouse wheel on some systems) as pixels, which is what the browser takes.
      const unit = e.deltaMode === 1 ? 40 : e.deltaMode === 2 ? screen.clientHeight : 1;
      send({ t: 'wheel', ...at(e), dx: e.deltaX * unit, dy: e.deltaY * unit, mods: mods(e) });
    },
    { passive: false },
  );
  screen.addEventListener('keydown', (e) => {
    // In a window, Esc closes it before it gets here (openModal listens first); in the side panel it goes to the page.
    // Paste goes in as text: the page can't read this computer's clipboard.
    if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'v') return;
    e.preventDefault();
    send({ t: 'key', key: e.key, code: e.code, keyCode: e.keyCode, mods: mods(e) });
  });
  screen.addEventListener('paste', (e) => {
    const text = e.clipboardData?.getData('text/plain');
    if (text) send({ t: 'paste', text });
    e.preventDefault();
  });

  return {
    el,
    focus: () => screen.focus(),
    close: () => {
      resized.disconnect();
      ws.close();
    },
    follow(owner) {
      following = owner; // the list of tabs comes every second: the next one switches to it
    },
    open(url) {
      toOpen = url;
      openNow();
    },
  };
}

/** The browser in a window of its own. */
export function openBrowser(tab = '') {
  const view = browserView(tab);
  const el = h(
    'div.modal.hx-browser',
    { role: 'dialog', 'aria-label': 'Browser' },
    h('header', {}, h('h2', {}, 'Browser'), h('small.hx-bw-hint', {}, 'The office’s own browser. Workers keep the sign-ins you make here.')),
    view.el,
  );
  openModal(el, { onClose: () => view.close() });
  view.focus();
}
