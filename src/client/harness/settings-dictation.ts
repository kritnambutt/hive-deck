// Settings › Dictation: the microphone the 🎤 listens to and the language it listens in, the same
// choices as the ⌄ beside it (ui/dictate.ts), plus whether Whisper is set up on this computer.

import { h } from '../ui/dom';
import { chooseMic, chosenMic, mics, type Mic } from '../ui/micwave';
import { dictionary, earsStatus, hearsThai, languageNames, setDictionary, setThai, setTidy, thaiOn, tidyOn, type EarsStatus } from '../ui/ears';
import { speechSupport } from '../ui/speech';
import { dictationLanguage, languages, setLanguage, type Language } from '../ui/dictate';
import { dropdown } from './choice';

/** What it has read so far: undefined until asked, then kept until Settings closes. */
let read: { mics?: Mic[]; ears?: EarsStatus | null } = {};
let asked = false;

/** The pane; repaint is Settings' own, called once the microphones and Whisper's status are in. */
export function dictationPane(repaint: () => void, toSetup: () => void): (HTMLElement | null)[] {
  if (speechSupport() === 'none') return [h('h3', {}, 'Dictation'), h('p.hx-set-note', {}, 'This browser can’t listen, so there’s no 🎤 here. The desktop app and Chrome can.')];
  if (!asked) {
    asked = true;
    void Promise.all([mics().catch(() => []), earsStatus().catch(() => undefined)]).then(([list, ears]) => {
      read = { mics: list, ears: ears ?? null };
      repaint();
    });
  }
  const list = read.mics ?? [];
  const picked = list.some((m) => m.id === chosenMic()) ? chosenMic() : '';
  const unnamed = list.length > 0 && list.every((m) => /^Microphone \d+$/.test(m.label));
  const ears = read.ears;
  return [
    h('h3', {}, 'Dictation'),
    h('p.hx-set-note', {}, 'Hold the 🎤 on a prompt box (or Ctrl+Space) and talk; what you said is typed in when you let go. Kept in this browser.'),
    h('h3', {}, 'Microphone'),
    dropdown('Microphone', [{ id: '', label: 'System default' }, ...list.map((m) => ({ id: m.id, label: m.label }))], picked, (id) => chooseMic(id)),
    unnamed ? h('p.hx-set-note', {}, 'Names show after you first allow the microphone.') : null,
    h('h3', {}, 'Language'),
    ears?.ready
      ? h('p.hx-set-note', {}, languageNames(ears.languages) ? `${languageNames(ears.languages)}, told apart by itself, with Whisper on this computer.` : 'Detected by itself, with Whisper on this computer.')
      : dropdown('Dictation language', languages(), dictationLanguage(), (id) => setLanguage(id as Language)),
    ears && !ears.ready
      ? h('div.hx-set-actions.hx-set-start', {}, h('span.hx-set-note', {}, `To detect the language by itself, set up Whisper on this computer.${ears.error ? ` ${ears.error}` : ''}`), h('button.btn', { type: 'button', onclick: toSetup }, 'Set up'))
      : null,
    ...(ears?.ready ? dictionaryRows() : []),
    ...(ears?.ready && ears.thai && hearsThai(ears) ? thaiRows(ears, repaint, toSetup) : []),
    ...(ears?.ready && ears.tidy ? tidyRows(ears, repaint, toSetup) : []),
  ];
}

/** Words to get right, which go to Whisper with every phrase (internal/voice/words.go). */
function dictionaryRows(): HTMLElement[] {
  const box = h('textarea', { rows: 4, spellcheck: 'false', placeholder: 'ทดสอบ\nHive Deck\nREADME.md', 'aria-label': 'Dictionary' }) as HTMLTextAreaElement;
  box.value = dictionary().join('\n');
  box.addEventListener('input', () => setDictionary(box.value));
  return [
    h('h3', {}, 'Dictionary'),
    box,
    h('p.hx-set-note', {}, 'Words dictation should get right, one a line: Thai words it mishears, names, files. Whisper gets them with every phrase, so it knows how they’re written. Kept in this browser.'),
  ];
}

/** Typhoon Whisper for the Thai phrases, on this computer (internal/voice/thai.go). */
function thaiRows(ears: EarsStatus, repaint: () => void, toSetup: () => void): HTMLElement[] {
  const thai = ears.thai!;
  const ready = !!thai.model;
  const box = h('input', { type: 'checkbox', checked: thaiOn() && ready, disabled: !ready, 'aria-label': 'Hear Thai with Typhoon Whisper' }) as HTMLInputElement;
  box.addEventListener('change', () => {
    setThai(box.checked);
    repaint();
  });
  return [
    h('h3', {}, 'Thai'),
    h('label.hx-set-start', {}, box, ' Hear Thai with Typhoon Whisper'),
    ready
      ? h('p.hx-set-note', {}, thai.error ?? 'Whisper trained further on Thai by SCB 10X, which gets more Thai words right. Whisper still tells the language, and hears the English phrases: Typhoon Whisper writes English words in Thai letters. About 2 GB of memory while you dictate.')
      : h('div.hx-set-actions.hx-set-start', {}, h('span.hx-set-note', {}, 'Hears Thai words better. Setup downloads it (1.6 GB) and makes it into a model Whisper can load.'), h('button.btn', { type: 'button', onclick: toSetup }, 'Set up')),
  ];
}

/** Fixing misheard words with a small model on this computer, after Whisper (internal/voice/tidy.go). */
function tidyRows(ears: EarsStatus, repaint: () => void, toSetup: () => void): HTMLElement[] {
  const tidy = ears.tidy!;
  const box = h('input', { type: 'checkbox', checked: tidyOn() && tidy.ready, disabled: !tidy.ready, 'aria-label': 'Fix misheard words' }) as HTMLInputElement;
  box.addEventListener('change', () => {
    setTidy(box.checked);
    repaint();
  });
  return [
    h('h3', {}, 'Fix misheard words'),
    h('label.hx-set-start', {}, box, ' Fix words Whisper misheard, such as ทะสอบ → ทดสอบ'),
    tidy.ready
      ? h('p.hx-set-note', {}, tidy.error ?? 'Typhoon 2.5 (4B), a small Thai and English model, does it on this computer. A fix that changes too much is thrown away. It takes about 3 GB of memory while you dictate, and gives it back after 10 minutes of quiet.')
      : h('div.hx-set-actions.hx-set-start', {}, h('span.hx-set-note', {}, 'Needs llama.cpp and the Typhoon model (2.5 GB) on this computer.'), h('button.btn', { type: 'button', onclick: toSetup }, 'Set up')),
  ];
}

/** Forget what was read, so the pane reads it again next time Settings opens. */
export function closeDictationSettings() {
  read = {};
  asked = false;
}
