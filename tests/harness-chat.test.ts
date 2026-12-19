// A session's chat in the harness (src/client/harness/chat/shape.ts): runs of tool calls folded
// into one line, their states, and the turn in progress.
import test from 'node:test';
import assert from 'node:assert/strict';
import { chatRows, countsLine, currentTurn, elapsed, stepCounts, stepState, stepsSummary, toolName, toolVerb, type ChatMessage } from '../src/client/harness/chat/shape.js';

const step = (tool: string, state?: ChatMessage['state']): ChatMessage => ({ role: 'step', tool, text: tool, state });

test('each thing said is a row of its own; a run of steps is one row', () => {
  const ms: ChatMessage[] = [{ role: 'you', text: 'hi' }, step('Read'), step('Edit'), { role: 'agent', text: 'ok' }, step('Bash'), { role: 'note', text: 'Finished' }];
  const rows = chatRows(ms);
  assert.deepEqual(rows.map((r) => [r.kind, r.messages.length]), [['you', 1], ['steps', 2], ['agent', 1], ['steps', 1], ['note', 1]]);
  // Keys stay put as the chat grows, so an opened run stays open.
  assert.deepEqual(chatRows([...ms, step('Read')]).map((r) => r.key).slice(0, 5), rows.map((r) => r.key));
});

test('a run says what it did in words, as Claude does', () => {
  assert.equal(stepsSummary([step('Bash'), step('Bash'), step('Read'), step('Edit')]), 'Ran 2 commands, read a file, edited a file');
  assert.equal(stepsSummary([step('exec_command'), step('apply_patch'), step('apply_patch')]), 'Ran a command, edited 2 files');
  assert.equal(stepsSummary([step('Grep'), step('WebSearch'), step('Task'), step('TodoWrite')]), 'Searched once, looked on the web once, ran a subagent, updated the plan');
  assert.equal(stepsSummary([step('mcp__github__get_issue'), step('mcp__github__list_prs')]), 'Used github ×2');
  assert.equal(stepsSummary([step('mcp__remote-devices__Claude_Browser__navigate')]), 'Used the browser');
  assert.equal(stepsSummary(['Bash', 'Read', 'Edit', 'Grep', 'Task', 'WebFetch'].map((t) => step(t))), 'Ran a command, read a file, edited a file, searched once, 2 more');
  assert.equal(toolVerb('run_shell_command'), 'command');
  assert.equal(toolName('mcp__claude-artifacts__guide'), 'claude-artifacts');
});

test('steps keep their state while it works; nothing runs once it has stopped', () => {
  assert.equal(stepState(step('Bash', 'running'), true), 'running');
  assert.equal(stepState(step('Bash', 'running'), false), 'stopped');
  assert.equal(stepState(step('Bash', 'failed'), false), 'failed');
  assert.equal(stepState(step('Bash'), true), 'done');
  const run = [step('Bash', 'running'), step('Task', 'running'), step('Read', 'done'), step('Edit', 'failed')];
  assert.deepEqual(stepCounts(run, true), { running: 2, done: 1, failed: 1, stopped: 0 });
  assert.equal(countsLine(stepCounts(run, true)), '2 running · 1 done · 1 failed');
  assert.equal(countsLine(stepCounts(run, false)), '1 done · 1 failed · 2 stopped');
});

test('the turn in progress is every step since the last thing you said', () => {
  const ms: ChatMessage[] = [{ role: 'you', text: 'a' }, step('Old'), { role: 'you', text: 'b' }, step('Bash'), { role: 'agent', text: 'x' }, step('Read')];
  assert.deepEqual(currentTurn(ms).map((m) => m.tool), ['Bash', 'Read']);
  assert.deepEqual(currentTurn([step('Read')]).map((m) => m.tool), ['Read']);
});

test('how long a turn has run, as a clock says it', () => {
  assert.deepEqual([0, 12_400, 185_000, 3_725_000].map(elapsed), ['0s', '12s', '3m 05s', '1h 02m']);
});
