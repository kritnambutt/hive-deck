// Talking to Learning (docs/learning.md): you tell it in your own words (typed or said) what to
// improve, instead of writing lessons line by line, and it answers with the change it drafted; on a
// drafted change, what you say changes the draft or moves it where you say. Used by Settings ›
// Learning and by the card a session's chat shows.

import type { Net } from '../net';
import type { LearnState, LearnTalk } from '../../shared/protocol';
import { h } from '../ui/dom';
import { dictateParts } from '../ui/dictate';

/** What's typed in each box, by key, so a repaint (new state) keeps it, and the box that had focus. */
const drafts = new Map<string, string>();
let focused = '';

/** A box to say something in, with 🎤 and Send; key names it across repaints. */
export function talkBox(key: string, placeholder: string, send: (text: string) => void, busy = false): HTMLElement {
  const ta = h('textarea.hx-c-text.hx-talk-text', { rows: 2, placeholder, 'aria-label': placeholder }) as HTMLTextAreaElement;
  ta.value = drafts.get(key) ?? '';
  const go = () => {
    const text = ta.value.trim();
    if (!text) return;
    send(text);
    drafts.delete(key);
    ta.value = '';
  };
  ta.addEventListener('input', () => drafts.set(key, ta.value));
  ta.addEventListener('focus', () => (focused = key));
  // Moving away clears it; a repaint taking the box away doesn't.
  ta.addEventListener('blur', () => setTimeout(() => ta.isConnected && focused === key && (focused = ''), 0));
  ta.addEventListener('keydown', (e) => {
    if (e.key === 'Enter' && !e.shiftKey && !e.isComposing && e.keyCode !== 229) {
      e.preventDefault();
      go();
    }
  });
  const parts = dictateParts(ta);
  const box = h('div.hx-talk', {}, parts.field, h('div.hx-talk-bar', {}, busy ? h('span.hx-talk-busy', {}, 'Learning is working on it…') : null, h('span.hc-grow'), parts.controls, h('button.btn.primary', { type: 'button', onclick: go }, 'Send')));
  if (focused === key) requestAnimationFrame(() => ta.isConnected && (ta.focus(), ta.setSelectionRange(ta.value.length, ta.value.length)));
  return box;
}

/** Lines of talk, yours on the right and Learning's on the left. */
export function talkLines(lines: LearnTalk[]): HTMLElement | null {
  if (!lines.length) return null;
  return h('div.hx-talk-lines', {}, ...lines.map((l) => h(`div.hx-talk-line.${l.from}`, {}, h('span.hx-talk-who', {}, l.from === 'you' ? 'You' : 'Learning'), h('span.hx-talk-said', {}, l.text))));
}

/** Settings › Learning's talk: the latest lines and the box. */
export function talkBlock(net: Net, floor: string, s: LearnState): HTMLElement[] {
  const lines = (s.talk ?? []).slice(-8);
  const waiting = lines.length > 0 && lines[lines.length - 1].from === 'you';
  return [
    h('h3', {}, 'Tell Learning what to improve'),
    h('p.hx-set-note', {}, 'Say it in your own words, like “web pages should show me a plan with real content before you build”. It keeps it as a lesson and drafts the change for you to look at below.'),
    talkLines(lines) ?? h('span'),
    talkBox(`floor:${floor}`, 'What should work differently from now on?', (text) => net.send({ t: 'learn.talk', floor, text }), waiting || !!s.busy),
  ];
}
