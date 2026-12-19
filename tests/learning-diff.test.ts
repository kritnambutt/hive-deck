import test from 'node:test';
import assert from 'node:assert/strict';
import { folded, lineDiff, wordDiff } from '../src/client/harness/learning-diff.js';

test('a drafted change shows each line kept, removed or added', () => {
  const d = lineDiff('# Web\nBuild it.\nTest it.\n', '# Web\nShow a plan page first.\nBuild it.\nTest it before saying done.\n');
  assert.deepEqual(d, [
    { op: ' ', text: '# Web' },
    { op: '+', text: 'Show a plan page first.' },
    { op: ' ', text: 'Build it.' },
    { op: '-', text: 'Test it.' },
    { op: '+', text: 'Test it before saying done.' },
  ]);
  assert.deepEqual(lineDiff('', 'New\n'), [{ op: '+', text: 'New' }]);
});

test('long unchanged stretches fold away around the changes', () => {
  const before = Array.from({ length: 20 }, (_, i) => `line ${i}`).join('\n');
  const after = before.replace('line 10', 'line ten');
  const f = folded(lineDiff(before, after));
  assert.deepEqual(f[0], { skipped: 8 });
  assert.equal(f.filter((l) => 'op' in l && l.op !== ' ').length, 2);
  assert.deepEqual(f.at(-1), { skipped: 7 });
});

test('a replaced line shows only the words that changed, where they are', () => {
  const d = wordDiff('Plan it. Agree the routes. Build it.', 'Plan it. Show a plan page first. Agree the routes. Build it. Use real names.');
  assert.deepEqual(d.filter((x) => x.op !== ' ').map((x) => x.op + x.text.trim()), ['+Show a plan page first.', '+Use real names.']);
  assert.equal(d.filter((x) => x.op !== '-').map((x) => x.text).join(''), 'Plan it. Show a plan page first. Agree the routes. Build it. Use real names.');
  assert.equal(d.filter((x) => x.op !== '+').map((x) => x.text).join(''), 'Plan it. Agree the routes. Build it.');
  const swap = wordDiff('Use a dark theme.', 'Use a light theme.');
  assert.deepEqual(swap.filter((x) => x.op !== ' '), [{ op: '-', text: 'dark' }, { op: '+', text: 'light' }]);
});
