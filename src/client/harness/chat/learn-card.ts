// What Learning took from this chat, under it (docs/learning.md): when your reply corrects the
// session or says how you want things done, the lesson it kept shows here, and so does the change it
// drafted from it (a workflow, skill, AGENTS.md or rules), as a diff to apply right here, set aside,
// or change by saying how. Settings › Learning shows the same changes.

import type { Net } from '../../net';
import { store } from '../../state';
import type { LearnCase, LearnProposal } from '../../../shared/protocol';
import { h } from '../../ui/dom';
import { learnStateOf, onLearnState } from '../learn-live';
import { proposalRow } from '../learning-proposals';

/** How long a lesson or a change made from this chat stays under it. */
const RECENT = 3 * 60 * 60_000;

/** The slot under the chat, kept up to date until close. scroller is kept at the bottom if it was. */
export function learnCards(net: Net, workerId: string, scroller: HTMLElement): { el: HTMLElement; close(): void } {
  const el = h('div.hc-learn-slot');
  let shown = '';
  const draw = () => {
    const floor = store.floor ?? '';
    const s = learnStateOf(floor);
    if (!s) return;
    const now = Date.now();
    const mine = (s.proposals ?? []).filter((p) => p.session === workerId && (p.status === 'open' || now - p.at < RECENT)).slice(0, 3);
    const covered = new Set((s.proposals ?? []).flatMap((p) => p.cases));
    const lessons = [...s.cases, ...(s.everywhere ?? [])].filter((k) => k.session === workerId && !k.dismissed && !covered.has(k.id) && now - k.at < RECENT);
    const shape = JSON.stringify([mine, lessons.map((k) => k.id), s.busy ?? '']);
    if (shape === shown) return;
    shown = shape;
    const atBottom = scroller.scrollHeight - scroller.scrollTop - scroller.clientHeight < 80;
    el.replaceChildren(...lessons.map((k) => lessonLine(k, s.everywhere?.includes(k) ?? false, !!s.busy)), ...mine.map((p) => card(net, floor, p, !!s.busy)));
    if (atBottom) scroller.scrollTop = scroller.scrollHeight;
  };
  const off = onLearnState(draw);
  if (store.floor && !learnStateOf(store.floor)) net.send({ t: 'learn.get', floor: store.floor });
  draw();
  return { el, close: off };
}

function lessonLine(k: LearnCase, everywhere: boolean, busy: boolean): HTMLElement {
  return h('div.hc-learn', {},
    h('div.hc-learn-head', {}, 'Learning'),
    h('p.hc-learn-said', {}, `Learned from what you said${everywhere ? ' (for every project)' : ''}: ${k.lesson}`),
    busy ? h('p.hc-learn-note', {}, 'Drafting the change it should make…') : null,
  );
}

function card(net: Net, floor: string, p: LearnProposal, busy: boolean): HTMLElement {
  return h('div.hc-learn', {},
    h('div.hc-learn-head', {}, p.status === 'open' ? 'Learning wants to improve this' : 'Learning'),
    h('ul.hc-learn-list', {}, proposalRow(net, floor, p, busy, true)),
  );
}
