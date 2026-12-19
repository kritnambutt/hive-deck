// A session's conversation drawn as a chat in the harness (pane.ts asks for it): what you said on
// the right, what it answered on the left, and each run of tool calls between them folded into one
// line that says what they did and how many are still running ("Ran 6 commands, read 3 files ·
// 2 running · 7 done"). A run opens to list every call with its state; it stays folded until you
// open it, and stays open while the chat grows.

import { h } from '../../ui/dom';
import { markdownFile } from '../../ui/markdown';
import { when } from '../../phone/shape';
import { chatRows, countsLine, stepCounts, stepLine, stepState, stepsSummary, type ChatMessage, type ChatPage, type Row, type StepState } from './shape';
import { askCard } from './ask';

/** A message the harness sent with a workflow's brief after it (solo-flow.ts): the bubble shows what you typed. */
const BRIEF = /\n\n— Hive Deck workflow: (.+?) —\n[\s\S]*$/;

const ICON: Record<StepState | 'group', string> = {
  running: '<span class="hc-spin" aria-hidden="true"></span>',
  done: '<svg viewBox="0 0 20 20" aria-hidden="true"><path d="M5 10.5l3.2 3.2L15 7"/></svg>',
  failed: '<svg viewBox="0 0 20 20" aria-hidden="true"><path d="M6 6l8 8M14 6l-8 8"/></svg>',
  stopped: '<svg viewBox="0 0 20 20" aria-hidden="true"><path d="M6 10h8"/></svg>',
  group: '<svg viewBox="0 0 20 20" aria-hidden="true"><path d="M4 6h12M4 10h12M4 14h7"/></svg>',
};

function icon(kind: keyof typeof ICON, cls = 'hc-ico'): HTMLElement {
  const el = h(`span.${cls}`, { 'data-state': kind });
  el.innerHTML = ICON[kind];
  return el;
}

function said(m: ChatMessage): HTMLElement {
  if (m.role === 'you') {
    const flow = BRIEF.exec(m.text ?? '');
    const text = flow ? (m.text ?? '').slice(0, flow.index) : (m.text ?? '');
    return h('div.hc-you', {}, h('div.hc-bubble', {}, text), h('div.hc-you-foot', {}, flow ? h('span.hc-flow', { title: 'It works through this workflow’s stages' }, `${flow[1]} workflow`) : null, m.at ? h('time.hc-at', {}, when(m.at)) : null));
  }
  const body = markdownFile(m.text ?? '');
  // Its links open outside, and its pictures stay put: nothing loads from elsewhere.
  for (const a of body.querySelectorAll('a')) Object.assign(a, { target: '_blank', rel: 'noopener noreferrer' });
  for (const img of body.querySelectorAll('img')) img.replaceWith(h('span.hc-img', {}, `🖼 ${img.getAttribute('alt') || 'picture'}`));
  return h('div.hc-agent', {}, body, m.cut ? h('p.hc-cut', {}, 'Cut short here: the rest is in its terminal') : null);
}

function steps(row: Row, working: boolean, open: boolean): HTMLElement {
  const c = stepCounts(row.messages, working);
  const lead: StepState | 'group' = c.running ? 'running' : c.failed ? 'failed' : 'group';
  const tally = c.running || c.failed || c.stopped ? countsLine(c) : '';
  const list = h(
    'ol.hc-steps-list',
    {},
    ...row.messages.map((s) => {
      const st = stepState(s, working);
      const { label, detail } = stepLine(s);
      return h('li', { class: st, title: s.tool ?? '' }, icon(st), h('b', {}, label), detail ? h('code', {}, detail) : null);
    }),
  );
  const d = h(
    'details.hc-steps',
    { class: c.running ? 'live' : '' },
    h('summary', {}, icon(lead), h('span.hc-steps-what', {}, stepsSummary(row.messages)), tally ? h('span.hc-steps-tally', {}, tally) : null),
    list,
  ) as HTMLDetailsElement;
  d.open = open;
  return d;
}

/** The question it's waiting on (its row, by key), and where your answer goes. */
export interface Asking {
  key: string | null;
  answer(text: string): void;
}

/** Draws the chat into el, keeping opened runs open and the reader where they were unless at the bottom. */
export function drawChat(el: HTMLElement, page: ChatPage, scroller: HTMLElement, working: boolean, asking?: Asking) {
  const atBottom = scroller.scrollHeight - scroller.scrollTop - scroller.clientHeight < 80;
  const open = new Set([...el.querySelectorAll('details.hc-steps[open]')].map((d) => (d as HTMLElement).dataset.key));
  const out: HTMLElement[] = [];
  if (!page.messages.length) out.push(h('p.hc-empty', {}, 'Nothing said yet. It will show here as soon as it starts.'));
  if (page.source === 'log' && page.messages.length) out.push(h('p.hc-source', {}, 'Its CLI keeps no transcript the office can read, so this shows what was asked and what it did. Its answers are in its terminal.'));
  for (const row of chatRows(page.messages)) {
    let node: HTMLElement;
    const old = el.querySelector<HTMLElement>(`:scope > [data-key="${row.key}"]`);
    if (row.kind === 'ask') {
      const live = row.key === asking?.key;
      // The card you may be typing in stays as it is.
      node = old?.dataset.live === String(live) ? old : askCard(row.messages[0], `${row.key}:${row.messages[0].at ?? 0}`, live, (t) => asking?.answer(t));
      node.dataset.live = String(live);
    } else if (row.kind === 'steps') node = steps(row, working, open.has(row.key));
    else if (row.kind === 'note') node = h('p.hc-note', {}, row.messages[0].text ?? '');
    else node = said(row.messages[0]);
    node.dataset.key = row.key;
    out.push(node);
  }
  el.replaceChildren(...out);
  if (atBottom) scroller.scrollTop = scroller.scrollHeight;
}

/** The line under the chat while it works: a spinner, what it's doing now, and the turn's steps by state. */
export function liveLine(activity: string | undefined, counts: string, took: string): HTMLElement {
  return h(
    'div.hc-live',
    {},
    icon('running'),
    h('span.hc-live-what', {}, activity || 'Working…'),
    h('span.hc-live-tally', {}, [counts, took].filter(Boolean).join(' · ')),
  );
}
