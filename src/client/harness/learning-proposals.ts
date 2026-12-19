// Settings › Learning's drafted changes (docs/learning.md): what the office learned, written into the
// place it belongs (the rules it keeps, the project's AGENTS.md, a skill, a workflow's guidance) and
// shown line by line, removed lines red and added ones green, before anyone makes it. Apply writes
// it, Set aside drops it, and Undo puts back what was there.

import type { Net } from '../net';
import { store } from '../state';
import type { LearnProposal } from '../../shared/protocol';
import { h, timeAgo } from '../ui/dom';
import { folded, lineDiff, wordChange } from './learning-diff';
import './learning-proposals.css';

const TARGET: Record<LearnProposal['target'], string> = { rules: 'Rules', 'agents-md': 'AGENTS.md', skill: 'Skill', workflow: 'Workflow' };
const STATUS: Record<LearnProposal['status'], string> = { open: 'Waiting for you', applied: 'Applied', dismissed: 'Set aside', undone: 'Undone' };

function where(p: LearnProposal): string {
  const whose = p.scope === 'machine' ? 'every project' : 'this project';
  if (p.target === 'rules') return `Rules the office keeps for ${whose}`;
  if (p.target === 'agents-md') return 'AGENTS.md in the project folder';
  return `${TARGET[p.target]} ${p.name} · ${whose}`;
}

function diffView(p: LearnProposal): HTMLElement {
  const lines = folded(lineDiff(p.before, p.after));
  const rows: HTMLElement[] = [];
  lines.forEach((l, k) => {
    if ('skipped' in l) {
      rows.push(h('div.hx-diff-skip', {}, `⋯ ${l.skipped} unchanged line${l.skipped === 1 ? '' : 's'}`));
      return;
    }
    const cls = l.op === '+' ? '.add' : l.op === '-' ? '.del' : '';
    // A line replaced by the next one shows the words that changed in it.
    const prev = lines[k - 1];
    const next = lines[k + 1];
    const pair = l.op === '-' && next && 'op' in next && next.op === '+' ? next.text : l.op === '+' && prev && 'op' in prev && prev.op === '-' ? prev.text : null;
    let body: (HTMLElement | string)[] = [l.text || ' '];
    if (pair !== null) {
      const w = l.op === '-' ? wordChange(l.text, pair) : wordChange(pair, l.text);
      const mid = l.op === '-' ? w.was : w.now;
      if (mid.length < l.text.length) body = mid ? [w.head, h('mark', {}, mid), w.tail] : [l.text];
    }
    rows.push(h(`div.hx-diff-line${cls}`, {}, h('span.hx-diff-op', {}, l.op), h('span', {}, ...body)));
  });
  return h('div.hx-diff', { role: 'figure', 'aria-label': `Change to ${p.name}` }, ...rows);
}

function proposalRow(net: Net, floor: string, p: LearnProposal): HTMLElement {
  const send = (t: 'learn.apply' | 'learn.reject' | 'learn.undo', label: string, primary = false) =>
    h(primary ? 'button.btn.primary' : 'button.btn', { type: 'button', onclick: () => net.send({ t, floor, id: p.id }) }, label);
  const actions: HTMLElement[] = [];
  if (store.me.admin) {
    if (p.status === 'open') actions.push(send('learn.reject', 'Set aside'), send('learn.apply', 'Apply', true));
    else if (p.status === 'applied') actions.push(send('learn.undo', 'Undo'));
  }
  return h(`li.hx-learn-proposal.${p.status}`, {},
    h('b', {}, where(p)),
    h('span', {}, [STATUS[p.status], timeAgo(p.at)].join(' · ')),
    p.why ? h('span', {}, p.why) : null,
    p.lessons.length ? h('span.hx-learn-why', {}, `From: ${p.lessons.slice(0, 3).join(' · ')}`) : null,
    p.status === 'open' ? diffView(p) : h('details', {}, h('summary', {}, 'Show the change'), diffView(p)),
    actions.length ? h('div.hx-set-actions', {}, ...actions) : null,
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
      ? h('ul.hx-set-skills.hx-learn-proposals', {}, ...[...open, ...rest].map((p) => proposalRow(net, floor, p)))
      : h('p.hx-set-note', {}, 'None yet.'),
    store.me.admin
      ? h('div.hx-set-actions', {}, h('button.btn', { type: 'button', disabled: busy || !hasLessons, onclick: () => net.send({ t: 'learn.propose', floor }) }, 'Draft a change from the lessons now'))
      : h('span'),
  ];
}
