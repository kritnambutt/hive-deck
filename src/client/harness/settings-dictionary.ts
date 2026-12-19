// Settings › Dictation › Dictionary: the words dictation should get right, added one at a time and
// kept as a list you can search and remove from (the words live in ui/ears.ts and go to Whisper with
// every phrase, internal/voice/words.go).

import { h } from '../ui/dom';
import { addWord, dictionary, DICTIONARY_MAX, removeWord, WORD_MAX } from '../ui/ears';
import './dictionary.css';

const WHY: Record<string, string> = {
  long: `A word can be up to ${WORD_MAX} letters.`,
  have: 'That’s in the dictionary already.',
  full: `The dictionary holds ${DICTIONARY_MAX} words. Remove one to add another.`,
};

/** The Dictionary rows of Settings › Dictation. */
export function dictionaryRows(): HTMLElement[] {
  const word = h('input.hx-dict-word', { type: 'text', spellcheck: 'false', maxlength: WORD_MAX * 2, placeholder: 'A word to get right, like ทดสอบ or Hive Deck', 'aria-label': 'Add word' }) as HTMLInputElement;
  const add = h('button.btn', { type: 'button', disabled: true }, 'Add') as HTMLButtonElement;
  const said = h('p.hx-set-note.bad', { hidden: true, role: 'status' });
  const count = h('span.hx-dict-count');
  const search = h('input.hx-dict-search', { type: 'search', placeholder: 'Search', 'aria-label': 'Search the dictionary' }) as HTMLInputElement;
  const list = h('ul.hx-dict-list', { 'aria-label': 'Dictionary words' });

  const show = () => {
    const words = dictionary();
    count.textContent = `Words ${words.length}/${DICTIONARY_MAX}`;
    const q = search.value.trim().toLowerCase();
    const shown = q ? words.filter((w) => w.toLowerCase().includes(q)) : words;
    list.replaceChildren(
      ...(shown.length
        ? shown.map((w) => h('li.hx-dict-item', {}, h('span.hx-dict-text', { title: w }, w), h('button.hx-dict-remove', { type: 'button', title: `Remove ${w}`, 'aria-label': `Remove ${w}`, onclick: () => { removeWord(w); show(); } }, '✕')))
        : [h('li.hx-dict-empty', {}, words.length ? 'No words match.' : 'No words yet')]),
    );
  };
  const tell = (why = '') => {
    said.textContent = why;
    said.hidden = !why;
  };
  const submit = () => {
    const result = addWord(word.value);
    if (result === 'empty') return;
    if (result !== 'added') return tell(WHY[result]);
    word.value = '';
    add.disabled = true;
    search.value = '';
    tell();
    show();
    word.focus();
  };
  word.addEventListener('input', () => {
    add.disabled = !word.value.trim();
    tell();
  });
  word.addEventListener('keydown', (e) => {
    if (e.key !== 'Enter' || e.isComposing) return;
    e.preventDefault();
    submit();
  });
  add.addEventListener('click', submit);
  search.addEventListener('input', show);
  show();

  return [
    h('h3', {}, 'Dictionary'),
    h('p.hx-set-note', {}, `Words dictation should get right: Thai words it mishears, names, files. Whisper gets them with every phrase, newest first, as many as fit, so it knows how they’re written. Up to ${DICTIONARY_MAX} words of up to ${WORD_MAX} letters each, kept in this browser.`),
    h('div.hx-dict-add', {}, word, add),
    said,
    h('div.hx-dict-head', {}, count, search),
    list,
  ];
}
