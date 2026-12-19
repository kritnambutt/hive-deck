// A session's chat in the harness (src/client/harness/chat/shape.ts): runs of tool calls folded
// into one line, their states, and the turn in progress.
import test from 'node:test';
import assert from 'node:assert/strict';
import { chatRows, countsLine, currentTurn, elapsed, officeBrowserTool, stepCounts, stepState, stepsSummary, toolName, toolVerb, webResult, type ChatMessage } from '../src/client/harness/chat/shape.js';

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

test('a finished turn that changed a web page opens it: its own tab, its server, or the file', () => {
  const edit = (path: string): ChatMessage => ({ role: 'step', tool: 'Write', text: path });
  const site = [edit('/w/site/index.html'), edit('/w/site/style.css')];
  assert.equal(webResult([step('Bash'), edit('/w/notes.md')], []), null);
  assert.deepEqual(webResult([...site, step('mcp__office-web__browser_open')], [{ host: '127.0.0.1', port: 5173, since: 1 }]), { follow: true });
  assert.deepEqual(webResult(site, [{ host: '127.0.0.1', port: 3000, since: 1 }, { host: '0.0.0.0', port: 5173, since: 2 }]), { open: 'http://localhost:5173/' });
  assert.deepEqual(webResult(site, []), { open: 'file:///w/site/index.html' });
  assert.deepEqual(webResult([edit('site/my page.html')], [], '/w/proj/'), { open: 'file:///w/proj/site/my%20page.html' });
  assert.equal(webResult([edit('src/app.tsx')], []), null);
  assert.equal(officeBrowserTool('mcp__office-web__browser_click'), true);
  assert.equal(officeBrowserTool('mcp__claude-in-chrome__navigate'), false);
});

test('the page a turn made: a local link in its answer, a published one, or none', async () => {
  const { pageOf, linksIn, lastTurn } = await import('../src/client/harness/chat/shape.js');
  const edit = (p: string): ChatMessage => ({ role: 'step', tool: 'Write', text: p });
  const say = (text: string): ChatMessage => ({ role: 'agent', text });
  assert.deepEqual(linksIn('See http://localhost:5173/, or (https://example.com/a).'), ['http://localhost:5173/', 'https://example.com/a']);
  assert.equal(pageOf([step('Bash'), say('Running at http://0.0.0.0:8000/index.html')], []), 'http://localhost:8000/index.html');
  // A link in a chat about something else isn't a page it made.
  assert.equal(pageOf([say('The docs are at https://react.dev')], []), null);
  assert.equal(pageOf([edit('/w/a.html'), say('Done: https://react.dev')], []), 'file:///w/a.html');
  // Published as a claude.ai artifact: its link.
  assert.equal(pageOf([step('mcp__claude-artifacts__publish_version'), say('Here it is: https://claude.ai/artifact/abc')], []), 'https://claude.ai/artifact/abc');
  assert.deepEqual(lastTurn([{ role: 'you', text: 'a' }, say('b'), { role: 'you', text: 'c' }, say('d')]).map((m) => m.text), ['d']);
});

test('a question it asked: the one it suggests, and the answers as one message', async () => {
  const { openQuestion, suggested, plainLabel, answerText, latestTodos, chatRows } = await import('../src/client/harness/chat/shape.js');
  const ask: ChatMessage = { role: 'step', tool: 'AskUserQuestion', state: 'running', ask: [{ question: 'Style?', options: [{ label: 'Bold' }, { label: 'Calm (Recommended)' }] }] };
  const ms: ChatMessage[] = [{ role: 'you', text: 'make a page' }, ask];
  assert.equal(openQuestion(ms), ask);
  assert.equal(openQuestion([...ms.slice(0, 1), { ...ask, state: 'done' }]), null);
  assert.equal(chatRows(ms)[1].kind, 'ask');
  assert.equal(suggested(ask.ask![0].options!), 1);
  assert.equal(suggested([{ label: 'A' }, { label: 'B' }]), 0);
  assert.equal(plainLabel('Calm (Recommended)'), 'Calm');
  assert.equal(answerText(ask.ask!, ['Calm']), 'My answer to “Style?”: Calm');
  assert.equal(answerText([{ question: 'A?' }, { question: 'B?' }], ['x', 'y']), 'My answers to your questions:\n- A? → x\n- B? → y');
  assert.deepEqual(latestTodos([{ role: 'step', todos: [{ text: 'a', state: 'completed' }] }, { role: 'step', todos: [{ text: 'b', state: 'pending' }] }]), [{ text: 'b', state: 'pending' }]);
});

test('one session follows the workflow its task points to, told as stages', async () => {
  const { soloPick, soloPrompt, stagesOf, keywordHits } = await import('../src/client/harness/solo-flow.js');
  const web = {
    name: 'web-app', label: 'Web app', about: '', keywords: ['web', 'landing', 'เว็บ'], shape: 'stages' as const, guidance: 'Run it.',
    roles: [
      { role: 'Interviewer', focus: 'Interview them.', kind: 'plan' as const, stage: 'Grill me', ask: true },
      { role: 'Spec writer', focus: 'Write the spec.', kind: 'plan' as const, stage: 'Spec', approve: true },
      { role: 'Developer', focus: 'Build it.', kind: 'build' as const, stage: 'Build' },
      { role: 'Security', focus: 'Check security.', kind: 'verify' as const, stage: 'Code review' },
      { role: 'Practice', focus: 'Check practice.', kind: 'verify' as const, stage: 'Code review' },
    ],
  };
  const fix = { ...web, name: 'bugfix', label: 'Bug fix', keywords: ['bug'], shape: 'solo' as const };
  assert.equal(keywordHits(web, 'ทำหน้าเว็บเปิดตัวหูฟัง'), 1);
  assert.equal(keywordHits(web, 'a webhook'), 0);
  assert.equal(soloPick('ทำหน้าเว็บเปิดตัวหูฟัง', [fix, web], '')?.name, 'web-app');
  assert.equal(soloPick('fix the bug', [fix, web], ''), null);
  assert.equal(soloPick('ทำหน้าเว็บ', [fix, web], 'none'), null);
  assert.equal(soloPick('anything', [fix, web], 'bugfix')?.name, 'bugfix');
  assert.deepEqual(stagesOf(web).map((s) => s.name), ['Grill me', 'Spec', 'Build', 'Code review']);
  const p = soloPrompt('ทำหน้าเว็บ', web, 'claude');
  assert.ok(p.startsWith('ทำหน้าเว็บ\n\n— Hive Deck workflow: Web app —\n'));
  assert.match(p, /TodoWrite/);
  assert.match(p, /1\. Grill me: Interview them\. Before going on, use the AskUserQuestion tool/);
  assert.match(p, /2\. Spec: .*show it as a page .*office-artifact.* then ask the person to approve it/);
  assert.match(p, /4\. Code review: Security: Check security\. Practice: Check practice\. Check it honestly; if it fails, go back to "Build"/);
  assert.doesNotMatch(soloPrompt('x', web, 'codex'), /AskUserQuestion/);
});
