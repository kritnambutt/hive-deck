// A question the session asked you (Claude Code's AskUserQuestion), as a card in the chat: each
// question with the answers it offered, the one it suggests marked, and "Other" to type your own.
// While it waits on you the card takes your answer; once answered (or for an earlier turn) it just
// says what was asked. What you pick and type stays put while the chat is drawn again.

import { h } from '../../ui/dom';
import { answerText, plainLabel, suggested, type ChatMessage } from './shape';

/** What's been picked and typed on a card, by its row, while you answer. */
const drafts = new Map<string, { picks: Set<number>[]; other: string[]; otherOn: boolean[]; sent?: string }>();

/**
 * The card for an ask step. `live`: it's waiting on this answer now, and `send` takes it (the
 * questions and answers as one message). `key` names the row, to keep what you picked.
 */
export function askCard(m: ChatMessage, key: string, live: boolean, send: (answer: string) => void): HTMLElement {
  const qs = m.ask ?? [];
  let d = drafts.get(key);
  if (!d) {
    d = { picks: qs.map(() => new Set<number>()), other: qs.map(() => ''), otherOn: qs.map(() => false) };
    drafts.set(key, d);
  }
  const draft = d;
  const card = h('div.hc-ask', { class: live && !draft.sent ? 'live' : '' });
  const single = qs.length === 1 && !qs[0].multi;

  const answers = () =>
    qs.map((q, i) => {
      const picked = [...draft.picks[i]].sort((a, b) => a - b).map((n) => plainLabel(q.options?.[n]?.label ?? ''));
      const other = draft.otherOn[i] ? draft.other[i].trim() : '';
      return [...picked, ...(other ? [other] : [])].join(', ');
    });
  const ready = () => answers().every((a) => a);
  const submit = () => {
    if (!ready() || draft.sent) return;
    draft.sent = answerText(qs, answers());
    send(draft.sent);
    redraw();
  };

  const redraw = () => {
    const open = live && !draft.sent;
    card.classList.toggle('live', open);
    const blocks = qs.map((q, i) => {
      const opts = q.options ?? [];
      const best = suggested(opts);
      const choose = (n: number) => () => {
        if (!open) return;
        if (q.multi) draft.picks[i].has(n) ? draft.picks[i].delete(n) : draft.picks[i].add(n);
        else {
          draft.picks[i] = new Set([n]);
          draft.otherOn[i] = false;
        }
        if (single) return submit();
        redraw();
      };
      const buttons = opts.map((o, n) =>
        h(
          'button.hc-opt',
          { type: 'button', disabled: !open, class: draft.picks[i].has(n) ? 'on' : '', 'aria-pressed': String(draft.picks[i].has(n)), onclick: choose(n) },
          h('span.hc-opt-label', {}, plainLabel(o.label), n === best ? h('span.hc-opt-best', {}, 'Suggested') : null),
          o.about ? h('span.hc-opt-about', {}, o.about) : null,
        ),
      );
      const field = h('input.hc-other-text', { type: 'text', placeholder: 'Type your own answer', 'aria-label': 'Your own answer', value: draft.other[i] }) as HTMLInputElement;
      field.addEventListener('input', () => {
        draft.other[i] = field.value;
        go.disabled = !ready();
      });
      field.addEventListener('keydown', (e) => {
        if (e.key === 'Enter' && !e.isComposing && e.keyCode !== 229) {
          e.preventDefault();
          submit();
        }
      });
      const other = h(
        'button.hc-opt.hc-other',
        {
          type: 'button',
          disabled: !open,
          class: draft.otherOn[i] ? 'on' : '',
          onclick: () => {
            draft.otherOn[i] = q.multi ? !draft.otherOn[i] : true;
            if (!q.multi) draft.picks[i].clear();
            redraw();
            card.querySelectorAll<HTMLInputElement>('.hc-other-text')[i]?.focus();
          },
        },
        h('span.hc-opt-label', {}, 'Other'),
        h('span.hc-opt-about', {}, 'Say something else'),
      );
      // Asked before (or answered): the question and what it offered, small.
      if (!open)
        return h(
          'div.hc-q.past',
          {},
          h('p.hc-q-text', {}, q.question),
          h('div.hc-q-offered', {}, ...opts.map((o, n) => h('span', { class: n === best ? 'best' : '' }, plainLabel(o.label)))),
        );
      return h(
        'div.hc-q',
        {},
        q.header ? h('span.hc-q-head', {}, q.header) : null,
        h('p.hc-q-text', {}, q.question, q.multi ? h('small', {}, ' (pick any)') : null),
        h('div.hc-opts', {}, ...buttons, open ? other : null),
        open && draft.otherOn[i] ? h('div.hc-other-row', {}, field) : null,
      );
    });
    const go = h('button.btn.primary.hc-ask-go', { type: 'button', disabled: !ready(), onclick: submit }, 'Send answer') as HTMLButtonElement;
    const foot = open
      ? h('div.hc-ask-foot', {}, h('span', {}, single ? 'Pick one, or type your own.' : 'Answer each, then send.'), single && !draft.otherOn[0] ? null : go)
      : live && draft.sent
        ? h('p.hc-ask-sent', {}, 'Your answer went in; it carries on from there.')
        : null;
    card.replaceChildren(h('div.hc-ask-title', {}, open ? 'It’s asking you' : 'It asked'), ...blocks, ...(foot ? [foot] : []));
  };
  redraw();
  return card;
}
