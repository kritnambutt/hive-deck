// Settings › Learning's drafted changes (docs/learning.md): what the office learned, written into the
// place it belongs (the rules it keeps, the project's AGENTS.md, a skill, a workflow's guidance) and
// shown line by line, removed lines red and added ones green, before anyone makes it. Apply writes
// it, Set aside drops it, and Undo puts back what was there.

import type { Net } from '../net';
import { store } from '../state';
import type { LearnProposal } from '../../shared/protocol';
import { h, timeAgo } from '../ui/dom';
import { folded, lineDiff, wordDiff } from './learning-diff';
import { talkBox, talkLines } from './learning-talk';
import './learning-proposals.css';

const TARGET: Record<LearnProposal['target'], string> = { rules: 'Rules', 'agents-md': 'AGENTS.md', skill: 'Skill', workflow: 'Workflow' };
const STATUS: Record<LearnProposal['status'], string> = { open: 'Waiting for you', applied: 'Applied', dismissed: 'Set aside', undone: 'Undone' };

export function where(p: LearnProposal): string {
  const whose = p.scope === 'machine' ? 'every project' : 'this project';
  if (p.target === 'rules') return `Rules the office keeps for ${whose}`;
  if (p.target === 'agents-md') return 'AGENTS.md in the project folder';
  return `${TARGET[p.target]} ${p.name} · ${whose}`;
}

/** How much of a replaced line must stay for it to show as one line with its changes marked. */
const KEPT = 0.3;

function diffView(p: LearnProposal): HTMLElement {
  const lines = folded(lineDiff(p.before, p.after));
  const rows: HTMLElement[] = [];
  const line = (op: string, cls: string, ...body: (HTMLElement | string)[]) => h(`div.hx-diff-line${cls}`, {}, h('span.hx-diff-op', {}, op), h('span', {}, ...body));
  for (let k = 0; k < lines.length; k++) {
    const l = lines[k];
    if ('skipped' in l) {
      rows.push(h('div.hx-diff-skip', {}, `⋯ ${l.skipped} unchanged line${l.skipped === 1 ? '' : 's'}`));
      continue;
    }
    // A line replaced by the next one, mostly kept: one line, with what was taken out struck red
    // and what was put in green.
    const next = lines[k + 1];
    if (l.op === '-' && next && 'op' in next && next.op === '+') {
      const parts = wordDiff(l.text, next.text);
      const kept = parts.filter((d) => d.op === ' ').reduce((n, d) => n + d.text.trim().length, 0);
      if (kept >= KEPT * Math.max(l.text.length, next.text.length)) {
        rows.push(line('~', '.chg', ...parts.map((d) => (d.op === ' ' ? d.text : h(d.op === '+' ? 'ins' : 'del', {}, d.text)))));
        k++;
        continue;
      }
    }
    rows.push(line(l.op, l.op === '+' ? '.add' : l.op === '-' ? '.del' : '', l.text || ' '));
  }
  return h('div.hx-diff', { role: 'figure', 'aria-label': `Change to ${p.name}` }, ...rows);
}

/** One drafted change: where, why, the diff, what was said about it, and its buttons. inChat words them for a chat. */
export function proposalRow(net: Net, floor: string, p: LearnProposal, busy = false, inChat = false): HTMLElement {
  const send = (t: 'learn.apply' | 'learn.reject' | 'learn.undo', label: string, primary = false) =>
    h(primary ? 'button.btn.primary' : 'button.btn', { type: 'button', onclick: () => net.send({ t, floor, id: p.id }) }, label);
  const actions: HTMLElement[] = [];
  if (store.me.admin) {
    if (p.status === 'open') actions.push(send('learn.reject', inChat ? 'Not now' : 'Set aside'), send('learn.apply', inChat ? 'Apply this change' : 'Apply', true));
    else if (p.status === 'applied') actions.push(send('learn.undo', 'Undo'));
  }
  const talk = p.talk ?? [];
  // Waiting on Learning's answer to what was just said.
  const asked = talk.length > 0 && talk[talk.length - 1].from === 'you';
  return h(`li.hx-learn-proposal.${p.status}`, {},
    h('b', {}, where(p)),
    h('span', {}, [STATUS[p.status], timeAgo(p.at)].join(' · ')),
    p.why && !inChat ? h('span', {}, p.why) : null,
    p.lessons.length && !inChat ? h('span.hx-learn-why', {}, `From: ${p.lessons.slice(0, 3).join(' · ')}`) : null,
    talkLines(inChat ? talk : talk.slice(-4)),
    p.status === 'open' ? diffView(p) : h('details', {}, h('summary', {}, 'Show the change'), diffView(p)),
    actions.length ? h('div.hx-set-actions', {}, ...actions) : null,
    p.status === 'open' && store.me.admin
      ? talkBox(`proposal:${p.id}`, 'Want it different? Say how, or where else it should go', (text) => net.send({ t: 'learn.talk', floor, id: p.id, text }), asked || busy)
      : null,
  );
}

/** The drafted changes, the open ones first, with a button to draft one now. */
export function proposalsBlock(net: Net, floor: string, list: LearnProposal[], busy: boolean, hasLessons: boolean): HTMLElement[] {
  const open = list.filter((p) => p.status === 'open');
  const rest = list.filter((p) => p.status !== 'open').slice(0, 8);
  return [
    h('h3', {}, `Changes to look at (${open.length})`),
    h('p.hx-set-note', {}, 'From what it learned, the office drafts a change to the rules, the project’s AGENTS.md, a skill or a workflow. Nothing changes until you apply it, and you can undo it after.'),
    open.length || rest.length
      ? h('ul.hx-set-skills.hx-learn-proposals', {}, ...[...open, ...rest].map((p) => proposalRow(net, floor, p, busy)))
      : h('p.hx-set-note', {}, 'None yet.'),
    store.me.admin
      ? h('div.hx-set-actions', {}, h('button.btn', { type: 'button', disabled: busy || !hasLessons, onclick: () => net.send({ t: 'learn.propose', floor }) }, 'Draft a change from the lessons now'))
      : h('span'),
  ];
}
