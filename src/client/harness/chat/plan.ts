// The session's plan, as the bar under the chat's header: the to-do list it keeps (TodoWrite,
// update_plan), each item with how far it's got. A workflow's stages are such a list (solo-flow.ts),
// so "Grill me ✓ › Spec ● › Plan ○" shows where it is in them.

import { h } from '../../ui/dom';
import type { ChatTodo } from '../../phone/shape';

const MARK: Record<string, string> = { completed: '✓', in_progress: '●', pending: '○' };

/** Draws todos into bar; hides it when there's no plan. */
export function drawPlan(bar: HTMLElement, todos: ChatTodo[]) {
  bar.hidden = !todos.length;
  if (!todos.length) return void bar.replaceChildren();
  const done = todos.filter((t) => t.state === 'completed').length;
  const now = todos.findIndex((t) => t.state === 'in_progress');
  const items = todos.map((t, i) =>
    h('li', { class: t.state === 'completed' ? 'done' : t.state === 'in_progress' ? 'now' : '', title: t.text }, h('span.hc-plan-mark', { 'aria-hidden': 'true' }, MARK[t.state] ?? '○'), h('span', {}, t.text), i < todos.length - 1 ? h('span.hc-plan-sep', { 'aria-hidden': 'true' }, '›') : null),
  );
  const list = h('ol.hc-plan-list', { 'aria-label': 'Its plan' }, ...items);
  bar.replaceChildren(h('span.hc-plan-count', {}, `${done}/${todos.length}`), list);
  // The step it's on stays in view.
  const on = list.children[now >= 0 ? now : Math.min(done, todos.length - 1)] as HTMLElement | undefined;
  if (on) list.scrollLeft = Math.max(0, on.offsetLeft - list.clientWidth / 3);
}
