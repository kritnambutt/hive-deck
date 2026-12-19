// What a session's chat in the harness shows, worked out without a page (view.ts draws it), so
// Node tests can check it: the conversation in turns, each run of tool calls folded into one line
// ("Ran 6 commands, read 3 files · 2 running"), and how the turn in progress is getting on.

import type { ChatMessage } from '../../phone/shape';

export type { ChatMessage, ChatPage } from '../../phone/shape';

/** How a step is getting on, as the chat draws it. */
export type StepState = 'running' | 'done' | 'failed' | 'stopped';

/** One row of the chat: something said, a note, or a run of steps folded into one line. */
export interface Row {
  kind: 'you' | 'agent' | 'note' | 'steps' | 'ask';
  messages: ChatMessage[];
  /** A stable name for the row while the chat grows, so an opened run stays open. */
  key: string;
}

/**
 * A step's state as it should show: what the office said, except that with the session no longer
 * working nothing is running any more (its CLI was stopped, or the file hasn't caught up).
 */
export function stepState(m: ChatMessage, working: boolean): StepState {
  const s = m.state;
  if (s === 'failed' || s === 'stopped') return s;
  if (s === 'running') return working ? 'running' : 'stopped';
  return 'done';
}

/** The chat as rows: each thing said on its own, each run of steps together. */
export function chatRows(ms: ChatMessage[]): Row[] {
  const out: Row[] = [];
  ms.forEach((m, i) => {
    // A question it asked the person is a row of its own, not one more step.
    const kind = m.role === 'step' ? (m.ask?.length ? 'ask' : 'steps') : m.role;
    const last = out[out.length - 1];
    if (kind === 'steps' && last?.kind === 'steps') last.messages.push(m);
    else out.push({ kind, messages: [m], key: `${kind}-${i}` });
  });
  return out;
}

// ---- What a tool did, in words -----------------------------------------------------------------

type Verb = 'command' | 'read' | 'edit' | 'search' | 'web' | 'agent' | 'plan' | 'image' | 'browser' | 'other';

const VERBS: [RegExp, Verb][] = [
  [/^(bash|shell|exec_command|run_shell_command|local_shell|BashOutput|KillShell|terminal|run_command|write_stdin)$/i, 'command'],
  [/^(read|view|read_file|read_many_files|view_file|NotebookRead|cat)$/i, 'read'],
  [/^(edit|multiedit|write|apply_patch|notebookedit|write_file|replace|edit_file|create_file|str_replace_editor)$/i, 'edit'],
  [/^(grep|glob|ls|search|grep_search|glob_search|list_directory|list_dir|find|codebase_search|file_search|ToolSearch)$/i, 'search'],
  [/^(webfetch|websearch|web_search|web_fetch|google_web_search|read_url|fetch)$/i, 'web'],
  [/^(task|agent|spawn_agent|subagent|delegate)$/i, 'agent'],
  [/^(todowrite|update_plan|todo_write|todoread|ExitPlanMode)$/i, 'plan'],
  [/^(view_image|screenshot)$/i, 'image'],
  [/browser|chrome|playwright|computer/i, 'browser'],
];

/** Which kind of thing a tool does, by its name in any of the CLIs. */
export function toolVerb(tool: string | undefined): Verb {
  const name = (tool ?? '').replace(/^mcp__/, '');
  for (const [re, verb] of VERBS) if (re.test(name)) return verb;
  return 'other';
}

/** A tool's own name made readable: an MCP tool by its server ("mcp__github__get_issue" → "github"). */
export function toolName(tool: string | undefined): string {
  const t = tool ?? 'a tool';
  const mcp = /^mcp__([^_]+(?:[-_][^_]+)*?)__/.exec(t);
  return mcp ? mcp[1] : t;
}

const plural = (n: number, one: string, many: string) => (n === 1 ? one : `${n} ${many}`);

/** "Ran 6 commands, read 3 files, edited a file": a run of steps in one line, in the order first done. */
export function stepsSummary(steps: ChatMessage[]): string {
  const counts = new Map<string, number>();
  for (const s of steps) {
    const v = toolVerb(s.tool);
    const key = v === 'other' ? `other:${toolName(s.tool)}` : v;
    counts.set(key, (counts.get(key) ?? 0) + 1);
  }
  const parts = [...counts.entries()].map(([key, n]) => {
    switch (key) {
      case 'command':
        return `ran ${plural(n, 'a command', 'commands')}`;
      case 'read':
        return `read ${plural(n, 'a file', 'files')}`;
      case 'edit':
        return `edited ${plural(n, 'a file', 'files')}`;
      case 'search':
        return `searched ${n === 1 ? 'once' : `${n} times`}`;
      case 'web':
        return `looked on the web ${n === 1 ? 'once' : `${n} times`}`;
      case 'agent':
        return `ran ${plural(n, 'a subagent', 'subagents')}`;
      case 'plan':
        return 'updated the plan';
      case 'image':
        return `viewed ${plural(n, 'an image', 'images')}`;
      case 'browser':
        return 'used the browser';
      default:
        return `used ${key.slice(6)}${n > 1 ? ` ×${n}` : ''}`;
    }
  });
  const shown = parts.slice(0, 4);
  if (parts.length > 4) shown.push(`${parts.length - 4} more`);
  const line = shown.join(', ');
  return line.charAt(0).toUpperCase() + line.slice(1);
}

/** How many of a run's steps are in each state. */
export function stepCounts(steps: ChatMessage[], working: boolean): Record<StepState, number> {
  const out: Record<StepState, number> = { running: 0, done: 0, failed: 0, stopped: 0 };
  for (const s of steps) out[stepState(s, working)]++;
  return out;
}

/** What one step did, as a row in an opened run: its verb's word, and what it was given. */
export function stepLine(s: ChatMessage): { label: string; detail: string } {
  const v = toolVerb(s.tool);
  const label: Record<Verb, string> = {
    command: 'Ran',
    read: 'Read',
    edit: 'Edited',
    search: 'Searched',
    web: 'Web',
    agent: 'Subagent',
    plan: 'Plan',
    image: 'Viewed',
    browser: 'Browser',
    other: toolName(s.tool),
  };
  return { label: label[v], detail: s.text ?? '' };
}

/** The steps of the turn in progress: everything since the last thing you said. */
export function currentTurn(ms: ChatMessage[]): ChatMessage[] {
  let i = ms.length;
  while (i > 0 && ms[i - 1].role !== 'you') i--;
  return ms.slice(i).filter((m) => m.role === 'step');
}

/** "2 running · 18 done · 1 failed": the turn's steps by state, leaving out the ones with none. */
export function countsLine(c: Record<StepState, number>): string {
  const parts: string[] = [];
  if (c.running) parts.push(`${c.running} running`);
  if (c.done) parts.push(`${c.done} done`);
  if (c.failed) parts.push(`${c.failed} failed`);
  if (c.stopped) parts.push(`${c.stopped} stopped`);
  return parts.join(' · ');
}

/** "12s", "3m 05s", "1h 02m": how long the turn has run. */
export function elapsed(ms: number): string {
  const s = Math.max(0, Math.floor(ms / 1000));
  if (s < 60) return `${s}s`;
  const m = Math.floor(s / 60);
  if (m < 60) return `${m}m ${String(s % 60).padStart(2, '0')}s`;
  return `${Math.floor(m / 60)}h ${String(m % 60).padStart(2, '0')}m`;
}

// ---- The web page a turn worked on -------------------------------------------------------------

/** One of the office browser's tools (internal/webtools), which the harness's Browser can show live. */
export function officeBrowserTool(tool: string | undefined): boolean {
  return /(^|[_.])browser_(open|read|click|type|key|scroll|back|screenshot)$/.test(tool ?? '');
}

/** A file a web page is made of. */
const WEB_FILE = /\.(html?|css|scss|sass|less|jsx?|tsx?|mjs|vue|svelte|astro)$/i;

/** A web server a worker started (ServiceInfo, as the office lists them). */
export interface Served {
  host: string;
  port: number;
  since: number;
}

/** The links a message gives, as written: http(s) only, without the punctuation after them. */
export function linksIn(text: string): string[] {
  return [...text.matchAll(/\bhttps?:\/\/[^\s<>()"'`\]]+/gi)].map((m) => m[0].replace(/[.,;:!?*_]+$/, ''));
}

/** A page on this computer: localhost, 127.0.0.1, 0.0.0.0 or [::1]. */
export const localPage = (url: string) => /^https?:\/\/(localhost|127\.0\.0\.1|0\.0\.0\.0|\[::1?\])(:\d+)?(\/|$)/i.test(url);

/** A step that put a page somewhere to be seen: a claude.ai artifact, a deploy. */
const PUBLISH = /artifact|publish|deploy|vercel|netlify|surge/i;

/** The messages of the latest turn: everything since the last thing you said. */
export function lastTurn(ms: ChatMessage[]): ChatMessage[] {
  let i = ms.length;
  while (i > 0 && ms[i - 1].role !== 'you') i--;
  return ms.slice(i);
}

/**
 * The page a turn made, to open: a page on this computer its answer links to (the dev server it
 * started), else its web server (the newest the office saw it start), else the page it edited as a
 * file, else a page it published and linked to (a claude.ai artifact, a deploy). null when the turn
 * made no web page. `turn` is the turn's messages, its answer with them; `base` is the folder it
 * works in, for an edited file named relative to it.
 */
export function pageOf(turn: ChatMessage[], served: Served[], base?: string): string | null {
  const steps = turn.filter((m) => m.role === 'step');
  const edited = steps.filter((s) => toolVerb(s.tool) === 'edit' && WEB_FILE.test((s.text ?? '').trim())).map((s) => (s.text ?? '').trim());
  const published = steps.some((s) => PUBLISH.test(s.tool ?? ''));
  // The links its answer gave, the latest first.
  const said = turn.filter((m) => m.role === 'agent').flatMap((m) => linksIn(m.text ?? '')).reverse();
  const local = said.find(localPage);
  if (local && (edited.length || published || steps.some((s) => toolVerb(s.tool) === 'command'))) return local.replace(/^(https?:\/\/)0\.0\.0\.0/i, '$1localhost');
  if (!edited.length && !published) return null;
  const server = [...served].sort((a, b) => b.since - a.since)[0];
  if (server && edited.length) {
    const host = !server.host || server.host === '0.0.0.0' || server.host === '::' ? 'localhost' : server.host.includes(':') ? `[${server.host}]` : server.host;
    return `http://${host}:${server.port}/`;
  }
  const page = [...edited].reverse().find((p) => /\.html?$/i.test(p));
  if (page) {
    const abs = page.startsWith('/') ? page : /^[a-z]:[\\/]/i.test(page) ? `/${page.replace(/\\/g, '/')}` : base ? `${base.replace(/\/+$/, '')}/${page.replace(/^\.\//, '')}` : '';
    if (abs) return `file://${encodeURI(abs)}`;
  }
  return published ? (said.find((u) => !localPage(u)) ?? null) : null;
}

/**
 * What to show once a turn that made a web page has finished: the worker's own tab in the office's
 * browser when it looked at the page there itself, else the page (pageOf). null when it made none.
 */
export function webResult(turn: ChatMessage[], served: Served[], base?: string): { follow: true } | { open: string } | null {
  const page = pageOf(turn, served, base);
  const steps = turn.filter((m) => m.role === 'step');
  const edited = steps.some((s) => toolVerb(s.tool) === 'edit' && WEB_FILE.test((s.text ?? '').trim()));
  if ((page || edited) && steps.some((s) => officeBrowserTool(s.tool))) return { follow: true };
  return page ? { open: page } : null;
}

// ---- Its questions and its plan ------------------------------------------------------------------

/** The question it's waiting on: the last thing in the chat, a question still open. */
export function openQuestion(ms: ChatMessage[]): ChatMessage | null {
  const turn = lastTurn(ms);
  const ask = [...turn].reverse().find((m) => m.ask?.length);
  return ask && ask.state !== 'done' && ask.state !== 'failed' && ask.state !== 'stopped' ? ask : null;
}

/** The option it suggests: one marked "(Recommended)", else its first. */
export function suggested(options: { label: string }[]): number {
  const i = options.findIndex((o) => /\(recommended\)|\(แนะนำ\)/i.test(o.label));
  return i < 0 ? 0 : i;
}

/** An option's label without its "(Recommended)". */
export const plainLabel = (label: string) => label.replace(/\s*\((recommended|แนะนำ)\)\s*/i, ' ').trim();

/** The answers as one message: each question with what was picked or typed for it. */
export function answerText(questions: { question: string; header?: string }[], answers: string[]): string {
  if (questions.length === 1) return `My answer to “${questions[0].question}”: ${answers[0] ?? ''}`;
  return ['My answers to your questions:', ...questions.map((q, i) => `- ${q.question} → ${answers[i] ?? ''}`)].join('\n');
}

/** Its plan as it stands: the to-do list it wrote down last (TodoWrite, update_plan), if it keeps one. */
export function latestTodos(ms: ChatMessage[]): NonNullable<ChatMessage['todos']> {
  for (let i = ms.length - 1; i >= 0; i--) if (ms[i].todos) return ms[i].todos!;
  return [];
}
