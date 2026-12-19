// A session open in the harness, as a chat rather than its terminal: the conversation (view.ts),
// what it's doing right now while it works, a bar when it's waiting on you (Allow / Deny for a
// permission), and a box under it for the next message, with files and dictation as the new-session
// box has them. The agent's CLI still runs in its terminal at the office; the chat reads its
// transcript (GET /api/conversation, internal/convo) about every second while it works, and sends
// what you type as a prompt. Its terminal is one click away (Terminal), for a menu the chat can't
// answer.

import './chat.css';
import type { Net } from '../../net';
import { store } from '../../state';
import { h, openModal, STATUS_LABEL, toast, type Modal } from '../../ui/dom';
import { dictateParts } from '../../ui/dictate';
import { usageLabel, usageTitle } from '../../ui/usage';
import { engineLabel, providerUsageState, resolvedProvider } from '../../ui/provider';
import { isAsleep, sessionName } from '../../../shared/status';
import { attachments, type Attachments } from '../attachments';
import { agentMenus } from '../model-picker';
import { chatRows, countsLine, currentTurn, elapsed, lastTurn, latestTodos, officeBrowserTool, openQuestion, pageOf, stepCounts, webResult, type ChatPage } from './shape';
import { drawChat, liveLine } from './view';
import { pageCard } from './page-card';
import { drawPlan } from './plan';
import { learnCards } from './learn-card';

/** How often the chat asks the office again while the session works, and while it doesn't. */
const POLL_BUSY = 1_000;
const POLL_IDLE = 4_000;

export interface ChatPaneOptions {
  /** Where it opens: the harness's pane. */
  dock: HTMLElement;
  /** Opens what the session changed. */
  onChanges(): void;
  /** Swaps the chat for the session's terminal. */
  onTerminal(): void;
  /** Shows the office's browser beside the chat: on the session's own tab, or on a page it made. */
  onBrowse(what: { follow?: string; open?: string }): void;
}

let current: { workerId: string; modal: Modal } | null = null;
/** One set of attachments for every chat, bound once to the pane (files dropped anywhere on it). */
let files: Attachments | null = null;
let field: HTMLTextAreaElement | null = null;

/** The session whose chat is open, if one is. */
export function openChatFor(): string | null {
  return current?.workerId ?? null;
}

/** Closes the chat that's open, if one is: its session keeps running. */
export function closeChat() {
  current?.modal.close();
}

const SEND = '<svg viewBox="0 0 20 20" aria-hidden="true"><path d="M10 16V4M5 9l5-5 5 5"/></svg>';
const STOP = '<svg viewBox="0 0 20 20" aria-hidden="true"><rect x="6" y="6" width="8" height="8" rx="1.5"/></svg>';

export function openChat(net: Net, workerId: string, opts: ChatPaneOptions) {
  if (current?.workerId === workerId) return;
  current?.modal.close();
  const info = store.workers.get(workerId);
  if (!info) return;
  if (!files) {
    files = attachments();
    files.bind(opts.dock, () => field);
  }
  const att = files;
  att.clear();
  const worker = () => store.workers.get(workerId);
  const floor = () => store.floor ?? '';

  // The top: what it is and how it's doing, and the ways out.
  const title = h('h2.hc-title', {}, info.name);
  const sub = h('span.hc-sub');
  const pill = h('span.pill');
  const cost = h('span.hc-cost');
  const changesBtn = h('button.btn', { type: 'button', title: 'What this session changed: files, diff, commit, open a PR' }, 'Changes');
  const termBtn = h('button.btn', { type: 'button', title: 'Its terminal, for a menu the chat can’t answer' }, 'Terminal');
  const hideBtn = h('button.btn.close', { type: 'button', title: 'Close the chat; the session keeps running', 'aria-label': 'Close the chat' }, '✕');
  const header = h('header.hc-head', {}, h('div.hc-who', {}, title, sub), pill, cost, changesBtn, termBtn, hideBtn);

  // The chat, what it's doing now, and what it's waiting on.
  const list = h('div.hc-list', { role: 'log', 'aria-live': 'polite' });
  const live = h('div.hc-live-slot');
  /** The page its last turn made, under its answer. */
  const pageSlot = h('div.hc-page-slot');
  const scroller = h('div.hc-scroll');
  /** What Learning took from this chat, and the change it drafted to apply here. */
  const learned = learnCards(net, workerId, scroller);
  scroller.append(h('div.hc-col', {}, list, pageSlot, learned.el, live));
  /** Its plan (the stages of its workflow), under the header. */
  const planBar = h('div.hc-plan', { hidden: true });
  const waiting = h('div.hc-wait', { hidden: true });

  // The box for the next message.
  const ta = h('textarea.hx-c-text.hc-text', { rows: 1, placeholder: 'Reply, or tell it what to do next', 'aria-label': 'Message' }) as HTMLTextAreaElement;
  field = ta;
  const dictate = dictateParts(ta);
  const stop = h('button.hc-stop', { type: 'button', title: 'Stop what it’s doing (Esc in its terminal)', 'aria-label': 'Stop', hidden: true });
  stop.innerHTML = STOP;
  const send = h('button.hx-c-go', { type: 'submit', title: 'Send (Enter; Shift+Enter for a new line)', 'aria-label': 'Send' });
  send.innerHTML = SEND;
  // Its model and effort, which can change while it's going: it starts again on them and carries on.
  const picker =
    info.kind === 'agent'
      ? agentMenus(store.project, {
          choice: () => {
            const w = worker();
            return { provider: resolvedProvider(w?.provider, store.project), ...(w?.model ? { model: w.model } : {}), ...(w?.effort ? { effort: w.effort } : {}) };
          },
          pick: (c) => {
            const w = worker();
            if (!w || ((c.model ?? '') === (w.model ?? '') && (c.effort ?? '') === (w.effort ?? ''))) return;
            net.send({ t: 'worker.configure', workerId, model: c.model ?? '', effort: c.effort ?? '' });
            toast(busy() ? `${w.name} switches now and carries on where it was` : `${w.name} switches now; your next message goes to it`);
          },
        })
      : null;
  const form = h('form.hc-compose', {}, h('div.hx-c-box.hc-box', {}, att.tray, dictate.field, h('div.hx-c-bar', {}, att.button, picker?.element ?? null, h('span.hc-grow'), dictate.controls, stop, send)));

  const el = h('div.modal.hx-chat', { role: 'region', 'aria-label': `${info.name} chat` }, header, planBar, scroller, waiting, form);

  let page: ChatPage = { source: 'log', messages: [], mark: '' };
  let timer = 0;
  let soon = 0;
  let ticker = 0;
  let closed = false;
  let loading = false;
  /** A message typed while it was asleep: sent once it's awake. */
  let queued: string | null = null;

  const working = () => worker()?.status === 'working';
  /** In the middle of a turn: working, or stopped on a question with its tools still out. */
  const busy = () => working() || worker()?.status === 'needs_input';

  /** Keys typed into its terminal (Esc, Enter): the office takes them from someone attached, for that moment. */
  const keys = (data: string) => {
    net.send({ t: 'worker.attach', workerId });
    net.send({ t: 'term.input', workerId, data });
    net.send({ t: 'worker.detach', workerId });
  };

  const drawLive = () => {
    const w = worker();
    if (!w || w.status !== 'working') return live.replaceChildren();
    const turn = currentTurn(page.messages);
    const started = [...page.messages].reverse().find((m) => m.role === 'you')?.at;
    const line = liveLine(w.activity, countsLine(stepCounts(turn, true)), started ? elapsed(Date.now() - started) : '');
    if (turn.some((m) => officeBrowserTool(m.tool)))
      line.append(h('button.hc-watch', { type: 'button', title: 'Watch it in the browser beside the chat', onclick: () => opts.onBrowse({ follow: workerId }) }, 'Watch'));
    live.replaceChildren(line);
  };

  // ---- The browser beside the chat ---------------------------------------------------------------
  /** The turn in progress, by when it started: each one opens the browser by itself at most once. */
  const turnKey = () => {
    const you = [...page.messages].reverse().find((m) => m.role === 'you');
    return you ? `${you.at ?? 0}-${(you.text ?? '').length}` : '';
  };
  /** The turn whose page was shown last, kept across windows: opening the chat again doesn't show it again. */
  const SHOWN = `hc-shown:${workerId}`;
  let watched = '';
  /** It just finished a turn, while the chat was open. */
  let finishing = false;
  /** The first read since the chat opened. */
  let first = true;
  const served = () => (store.services?.items ?? []).filter((x) => x.workerId === workerId);
  const base = () => worker()?.worktree?.path ?? store.project?.dir;
  /** What to show of the page the latest turn made: its tab, or the page. */
  const result = () => webResult(lastTurn(page.messages), served(), base());
  const browse = (r: NonNullable<ReturnType<typeof result>>) => opts.onBrowse('follow' in r ? { follow: workerId } : { open: r.open });
  /** After each read: watch it use the browser as it starts to, and show the page once it's done. */
  const browserNews = () => {
    const key = turnKey();
    if (busy() && watched !== key && currentTurn(page.messages).some((m) => officeBrowserTool(m.tool))) {
      watched = key;
      opts.onBrowse({ follow: workerId });
    }
    // Finished while you watched, or finished lately and you open the chat now: its page, once.
    const last = page.messages[page.messages.length - 1]?.at ?? 0;
    const lately = first && !!last && Date.now() - last < 15 * 60_000;
    const r = busy() ? null : result();
    if ((finishing || lately) && r && key && localStorage.getItem(SHOWN) !== key) {
      localStorage.setItem(SHOWN, key);
      browse(r);
      toast('follow' in r ? 'It finished: its page is in the browser beside the chat' : `It finished: opened ${r.open.replace(/^file:\/\//, '')} beside the chat`);
    }
    if (!busy()) finishing = false;
    first = false;
  };
  /** The card for the page under its answer, once the turn is over. */
  const drawPage = () => {
    const r = busy() ? null : result();
    const url = r ? pageOf(lastTurn(page.messages), served(), base()) : null;
    const at = r ? (url ?? 'its tab') : '';
    if (pageSlot.dataset.url === at) return;
    pageSlot.dataset.url = at;
    pageSlot.replaceChildren(...(r ? [pageCard(url, () => browse(r))] : []));
  };

  // ---- Its question ------------------------------------------------------------------------------
  /** Your answer to what it asked: its menu closes and the answer goes in as its next message. */
  const answer = (text: string) => {
    net.send({ t: 'worker.answer', workerId, answer: text });
    later(900);
  };
  /** The row of the question it's waiting on now, if it is. */
  const askingKey = () => {
    const q = busy() ? openQuestion(page.messages) : null;
    return q ? (chatRows(page.messages).find((r) => r.messages[0] === q)?.key ?? null) : null;
  };

  const draw = () => {
    const atBottom = scroller.scrollHeight - scroller.scrollTop - scroller.clientHeight < 80;
    drawChat(list, page, scroller, busy(), { key: askingKey(), answer });
    // The bar under it says whether the question is a card above, which only the chat knows.
    if (worker()?.status === 'needs_input') drawWorker();
    drawPlan(planBar, latestTodos(page.messages));
    drawPage();
    drawLive();
    if (atBottom) scroller.scrollTop = scroller.scrollHeight;
  };

  const drawWorker = () => {
    const w = worker();
    if (!w) return;
    title.textContent = sessionName(w) ?? w.name;
    sub.textContent = [w.kind === 'agent' ? engineLabel(w, store.project) : 'Shell', w.name, w.worktree?.branch].filter(Boolean).join(' · ');
    pill.className = `pill ${w.status}`;
    pill.textContent = STATUS_LABEL[w.status] ?? w.status;
    const provider = w.kind === 'agent' ? resolvedProvider(w.provider, store.project) : undefined;
    const tracked = w.kind === 'agent' && w.usage && providerUsageState(w.provider, store.project, w.usage) === 'tracked';
    cost.textContent = tracked ? usageLabel(w.usage!, provider) : '';
    cost.title = tracked ? usageTitle(w.usage!, provider) : '';
    stop.hidden = w.status !== 'working';
    // Waiting on you: a permission to give, or a question its terminal asks.
    const asks = w.status === 'needs_input';
    waiting.hidden = !asks;
    if (asks) {
      const what = w.activity ?? 'It’s waiting for you';
      const permission = /^Wants permission/i.test(what);
      const asked = !permission && !!openQuestion(page.messages);
      const shape = `${what}|${asked}`;
      // Drawn again on each update; what's typed in its box stays.
      if (waiting.dataset.shape !== shape) {
        waiting.dataset.shape = shape;
        const choices = permission
          ? [h('button.btn.primary', { type: 'button', onclick: () => keys('\r') }, 'Allow'), h('button.btn', { type: 'button', onclick: () => keys('\x1b') }, 'Deny')]
          : [];
        // A question the chat can't show as a card (its CLI keeps no transcript of it): answer it in words here.
        const reply = !permission && !asked ? (h('input.hc-wait-reply', { type: 'text', placeholder: 'Type your answer', 'aria-label': 'Your answer' }) as HTMLInputElement) : null;
        reply?.addEventListener('keydown', (e) => {
          if (e.key === 'Enter' && !e.isComposing && e.keyCode !== 229 && reply.value.trim()) {
            e.preventDefault();
            answer(reply.value.trim());
            reply.value = '';
          }
        });
        waiting.replaceChildren(
          h('span.hc-wait-what', {}, asked ? 'It’s asking you: pick an answer above' : what),
          ...choices,
          ...(reply ? [reply] : []),
          h('button.btn', { type: 'button', onclick: () => opts.onTerminal() }, permission ? 'More choices' : 'Answer in terminal'),
        );
      }
    }
    if (queued && !isAsleep(w.status) && w.status !== 'starting') {
      net.send({ t: 'worker.prompt', workerId, prompt: queued });
      queued = null;
    }
  };

  const load = async () => {
    if (closed || loading || document.hidden) return;
    loading = true;
    try {
      const q = new URLSearchParams({ floor: floor(), worker: workerId, mark: page.mark });
      const res = await fetch(`/api/conversation?${q}`, { cache: 'no-store' });
      const body = (await res.json()) as ChatPage & { same?: boolean; error?: string };
      if (!res.ok) throw new Error(body.error ?? 'Could not read the chat');
      if (!body.same && !closed) {
        page = body;
        draw();
      }
      if (!closed) browserNews();
    } catch (e) {
      if (!page.mark && !closed) list.replaceChildren(h('p.hc-empty', {}, (e as Error).message));
    } finally {
      loading = false;
    }
  };
  const loop = () => {
    window.clearTimeout(timer);
    if (closed) return;
    timer = window.setTimeout(async () => {
      await load();
      loop();
    }, working() ? POLL_BUSY : POLL_IDLE);
  };
  /** Asks again shortly: something just happened (a tool started, it finished, you sent something). */
  const later = (ms = 250) => {
    window.clearTimeout(soon);
    soon = window.setTimeout(() => void load(), ms);
  };

  // Each change to the session (a tool starting, a new status) is news the transcript has too.
  let seen = '';
  const offWorkers = store.on('workers', () => {
    const w = worker();
    if (!w) return modal.close();
    drawWorker();
    picker?.refresh();
    const now = `${w.status}|${w.activity ?? ''}`;
    if (now !== seen) {
      const was = seen;
      seen = now;
      // Its state changed (it finished, or stopped): what's running isn't any more.
      const before = was.split('|')[0];
      if (was && before !== w.status) draw();
      if ((before === 'working' || before === 'needs_input') && (w.status === 'done' || w.status === 'idle')) finishing = true;
      later();
    }
  });
  const onVisible = () => {
    if (!document.hidden) void load();
  };
  document.addEventListener('visibilitychange', onVisible);
  // The live line's clock.
  ticker = window.setInterval(() => {
    if (working()) drawLive();
  }, 1000);

  // The box grows with what's typed, up to a third of the pane.
  const fit = () => {
    ta.style.height = 'auto';
    ta.style.height = `${Math.min(ta.scrollHeight, Math.max(120, el.clientHeight / 3))}px`;
  };
  ta.addEventListener('input', fit);
  ta.addEventListener('keydown', (e) => {
    if (e.key === 'Enter' && !e.shiftKey && !e.isComposing && e.keyCode !== 229) {
      e.preventDefault();
      form.requestSubmit();
    }
  });
  form.addEventListener('submit', (e) => {
    e.preventDefault();
    const text = ta.value.trim();
    if (!text && !att.any()) return;
    const blocked = att.blocked();
    if (blocked) return toast(blocked, 'warn');
    const prompt = att.prompt(text);
    const w = worker();
    if (!w) return;
    if (isAsleep(w.status) || w.status === 'starting') {
      if (isAsleep(w.status)) net.send({ t: 'worker.resume', workerId });
      queued = prompt;
      toast(`${w.name} is waking up; your message goes as soon as it’s ready`);
    } else net.send({ t: 'worker.prompt', workerId, prompt });
    ta.value = '';
    att.clear();
    fit();
    // Show it straight away; the transcript has it a moment later.
    list.querySelector('.hc-empty')?.remove();
    list.append(h('div.hc-you.hc-pending', {}, h('div.hc-bubble', {}, prompt)));
    scroller.scrollTop = scroller.scrollHeight;
    later(700);
  });
  stop.addEventListener('click', () => {
    keys('\x1b');
    toast('Asked it to stop');
  });

  const modal = openModal(el, {
    dock: opts.dock,
    onClose: () => {
      closed = true;
      window.clearTimeout(timer);
      window.clearTimeout(soon);
      window.clearInterval(ticker);
      document.removeEventListener('visibilitychange', onVisible);
      offWorkers();
      learned.close();
      if (field === ta) field = null;
      if (current?.modal === modal) current = null;
    },
  });
  current = { workerId, modal };
  hideBtn.addEventListener('click', () => modal.close());
  changesBtn.addEventListener('click', () => opts.onChanges());
  termBtn.addEventListener('click', () => opts.onTerminal());

  drawWorker();
  draw();
  void load().then(() => {
    scroller.scrollTop = scroller.scrollHeight;
    loop();
  });
  setTimeout(() => ta.focus(), 50);
}
