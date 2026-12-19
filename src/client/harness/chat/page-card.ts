// The page a session's turn made, as a card under its answer: a small live picture of it (for a
// page served on this computer), its address, and two ways to see it: here, in the office's browser
// beside the chat, or in the computer's own browser.

import { h } from '../../ui/dom';
import { inDesktop, openOutside } from '../../shared/outside';
import { localPage } from './shape';

const GLOBE = '<svg viewBox="0 0 20 20" aria-hidden="true"><circle cx="10" cy="10" r="7"/><path d="M3 10h14M10 3c2.2 2 2.2 12 0 14M10 3c-2.2 2-2.2 12 0 14"/></svg>';

/** What the card says the page is: its file's name, or its host and path. */
export function pageName(url: string): string {
  try {
    const u = new URL(url);
    if (u.protocol === 'file:') return decodeURIComponent(u.pathname.split('/').filter(Boolean).slice(-2).join('/'));
    return `${u.host}${u.pathname === '/' ? '' : u.pathname}`;
  } catch {
    return url;
  }
}

/** The card for url (null: the page is the session's own tab in the office's browser); `here` shows it beside the chat. */
export function pageCard(url: string | null, here: () => void): HTMLElement {
  const icon = h('span.hc-page-ico');
  icon.innerHTML = GLOBE;
  // A picture of the page: only one served here, which a frame can show (a file can't be framed from the office, a site elsewhere won't be).
  const thumb = url && localPage(url)
    ? h('div.hc-page-thumb', { 'aria-hidden': 'true' }, h('iframe', { src: url, loading: 'lazy', tabindex: '-1', sandbox: 'allow-scripts allow-same-origin', title: '' }))
    : h('div.hc-page-thumb.none', { 'aria-hidden': 'true' }, icon);
  // The computer's browser takes a web address; from the app, a page on disk too.
  const outside = !!url && (/^https?:/i.test(url) || inDesktop());
  return h(
    'div.hc-page',
    {},
    h('button.hc-page-show', { type: 'button', title: 'Open it in the browser beside the chat', onclick: here }, thumb),
    h(
      'div.hc-page-info',
      {},
      h('b', {}, url ? pageName(url) : 'Its page'),
      h('small', {}, url ? url.replace(/^file:\/\//, '') : 'Open in the office’s browser, on its own tab'),
      h(
        'div.hc-page-acts',
        {},
        h('button.btn.small.primary', { type: 'button', onclick: here }, 'Open here'),
        outside ? h('button.btn.small', { type: 'button', title: 'Open it in this computer’s browser', onclick: () => openOutside(url!) }, 'Open in browser ↗') : null,
      ),
    ),
  );
}
