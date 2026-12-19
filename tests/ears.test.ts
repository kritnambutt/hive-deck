import test from 'node:test';
import assert from 'node:assert/strict';
import { addWord, BLOCK, DICTIONARY_MAX, dictionary, Hearing, hearsThai, languageNames, Phrases, RATE, removeWord, resample, WORD_MAX, wav } from '../src/client/ui/ears.js';

const quiet = () => new Float32Array(BLOCK).fill(0.001);
const loud = () => Float32Array.from({ length: BLOCK }, (_, i) => 0.2 * Math.sin(i / 3));

test('a phrase starts when it has been loud a little while and ends at a pause', () => {
  const p = new Phrases();
  let out: Float32Array | undefined;
  for (let i = 0; i < 50; i++) assert.equal(p.push(quiet()), undefined);
  for (let i = 0; i < 3; i++) p.push(loud());
  assert.equal(p.inPhrase, false, 'a click is not speech');
  for (let i = 0; i < 100; i++) p.push(loud());
  assert.equal(p.inPhrase, true);
  // Short pauses between words keep it going.
  for (let i = 0; i < 20; i++) assert.equal(p.push(quiet()), undefined);
  for (let i = 0; i < 50; i++) p.push(loud());
  for (let i = 0; i < 40 && !out; i++) out = p.push(quiet());
  assert.ok(out, 'a pause ends it');
  // What came just before it started is kept; most of the pause at the end isn't.
  const blocks = out.length / BLOCK;
  assert.ok(blocks > 3 + 100 + 20 + 50 && blocks < 3 + 100 + 20 + 50 + 15 + 4 + 15, `${blocks} blocks`);
  assert.equal(p.inPhrase, false);
});

test('stopping mid-phrase hands over what was said so far, and nothing when quiet', () => {
  const p = new Phrases();
  assert.equal(p.flush(), undefined);
  for (let i = 0; i < 30; i++) p.push(loud());
  const out = p.flush();
  assert.ok(out && out.length >= 26 * BLOCK);
  assert.equal(p.flush(), undefined);
});

test('a phrase is a 16 kHz mono 16-bit WAV', () => {
  const w = wav(Float32Array.from([0, 1, -1, 2]));
  const v = new DataView(w.buffer);
  assert.equal(String.fromCharCode(...w.slice(0, 4)), 'RIFF');
  assert.equal(String.fromCharCode(...w.slice(8, 12)), 'WAVE');
  assert.deepEqual([v.getUint16(22, true), v.getUint32(24, true), v.getUint16(34, true), v.getUint32(40, true)], [1, RATE, 16, 8]);
  assert.deepEqual([v.getInt16(44, true), v.getInt16(46, true), v.getInt16(48, true), v.getInt16(50, true)], [0, 32767, -32767, 32767]);
});

test('sound at the microphone rate is brought down to 16 kHz', () => {
  const at48 = new Float32Array(4800).fill(0.5);
  const out = resample(at48, 48000);
  assert.equal(out.length, 1600);
  assert.ok(Math.abs(out[100] - 0.5) < 1e-6);
  const same = new Float32Array(10);
  assert.equal(resample(same, RATE), same);
});

test('phrases are typed in the order they were said, each heard with what came before', async () => {
  const said: string[] = [];
  const problems: string[] = [];
  const asked: string[] = [];
  const replies: ({ text: string } | { error: string })[] = [{ text: 'ทดสอบ' }, { error: 'busy' }, { text: 'ทดสอบ 1 2 3' }];
  const h = new Hearing(
    { said: (t) => said.push(t), interim: () => undefined },
    async (_clip, before) => {
      asked.push(before);
      return replies[asked.length - 1];
    },
    (p) => problems.push(p),
  );
  h.add(new Uint8Array(1));
  h.add(new Uint8Array(1));
  h.add(new Uint8Array(1));
  assert.equal(h.busy, true);
  await h.done();
  assert.deepEqual(said, ['ทดสอบ', 'ทดสอบ 1 2 3']);
  assert.deepEqual(asked, ['', 'ทดสอบ', 'ทดสอบ']);
  assert.deepEqual(problems, ['busy']);
  assert.equal(h.busy, false);
});

test('names the languages Whisper listens for', () => {
  assert.equal(languageNames(['th', 'en'], 'en'), 'Thai and English');
  assert.equal(languageNames(['th', 'ja', 'en'], 'en'), 'Thai, Japanese and English');
  assert.equal(languageNames(['th'], 'en'), 'Thai');
  assert.equal(languageNames([], 'en'), '');
  assert.equal(languageNames(undefined, 'en'), '');
});

test('Typhoon Whisper is offered only where the office listens for Thai', () => {
  const st = { ready: true, server: 's', model: 'm', running: false };
  assert.equal(hearsThai({ ...st, languages: ['th', 'en'] }), true);
  assert.equal(hearsThai({ ...st, languages: [] }), true, 'any language');
  assert.equal(hearsThai({ ...st, languages: ['ja', 'en'] }), false);
});

test('the dictionary adds a word at a time, newest first, each once, and takes one out', () => {
  const store = new Map<string, string>();
  const was = Object.getOwnPropertyDescriptor(globalThis, 'localStorage');
  Object.defineProperty(globalThis, 'localStorage', {
    configurable: true,
    value: { getItem: (k: string) => store.get(k) ?? null, setItem: (k: string, v: string) => void store.set(k, v), removeItem: (k: string) => void store.delete(k) },
  });
  try {
    assert.deepEqual(dictionary(), []);
    assert.equal(addWord('  '), 'empty');
    assert.equal(addWord(' ทดสอบ '), 'added');
    assert.equal(addWord('Hive   Deck'), 'added');
    assert.equal(addWord('hive deck'), 'have');
    assert.equal(addWord('ก'.repeat(WORD_MAX + 1)), 'long');
    assert.deepEqual(dictionary(), ['Hive Deck', 'ทดสอบ']);
    removeWord('Hive Deck');
    assert.deepEqual(dictionary(), ['ทดสอบ']);
    for (let i = 1; i < DICTIONARY_MAX; i++) assert.equal(addWord(`w${i}`), 'added');
    assert.equal(addWord('one more'), 'full');
    for (const w of dictionary()) removeWord(w);
    assert.deepEqual(dictionary(), []);
    assert.equal(store.size, 0, 'an empty dictionary is forgotten');
  } finally {
    if (was) Object.defineProperty(globalThis, 'localStorage', was);
    else delete (globalThis as { localStorage?: unknown }).localStorage;
  }
});
