// A workflow for one session: the composer's "One session" can follow a workflow too (Settings ›
// Workflows), not only a team. The session is one agent, so the workflow's stages go to it as a
// brief after your message: do them in order, keep them as its to-do list (the chat shows them as
// its plan), ask you where a stage asks (with options and the one it suggests), and wait for your
// OK where a stage needs one. The words of the task pick the workflow, as a team's do, unless you
// picked one.

import type { AgentProvider, Workflow, WorkflowRole } from '../../shared/protocol';

/** What the composer's chip has for one session: the task's words pick (''), no workflow, or one by name. */
export type SoloChoice = '' | 'none' | string;

const KEY = 'hx-solo-flow';
export const soloFlow = {
  chosen: (): SoloChoice => localStorage.getItem(KEY) ?? '',
  choose: (c: SoloChoice) => (c ? localStorage.setItem(KEY, c) : localStorage.removeItem(KEY)),
};

/** The workflow's keywords the goal has: a word in a script with spaces only as a whole word, one in a script without them (Thai) anywhere. */
export function keywordHits(w: Workflow, goal: string): number {
  const lower = goal.toLowerCase();
  return w.keywords.filter((k) => {
    const word = k.toLowerCase().trim();
    if (!word) return false;
    if (!/^[\x00-\u024f]+$/.test(word)) return lower.includes(word);
    return new RegExp(`(^|[^\\p{L}\\p{N}])${word.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')}($|[^\\p{L}\\p{N}])`, 'u').test(lower);
  }).length;
}

/** The workflow a session follows for goal: the one picked, else the stages workflow its words point to most, else none. */
export function soloPick(goal: string, list: Workflow[], chosen: SoloChoice): Workflow | null {
  if (chosen === 'none') return null;
  if (chosen) return list.find((w) => w.name === chosen) ?? null;
  let best: Workflow | null = null;
  let most = 0;
  for (const w of list) {
    if (w.shape !== 'stages') continue;
    const n = keywordHits(w, goal);
    if (n > most) [best, most] = [w, n];
  }
  return best;
}

/** A workflow's stages in order: each with the roles in it. */
export function stagesOf(w: Workflow): { name: string; roles: WorkflowRole[] }[] {
  const out: { name: string; roles: WorkflowRole[] }[] = [];
  for (const r of w.roles) {
    const name = r.stage || r.role;
    const last = out[out.length - 1];
    if (last?.name === name) last.roles.push(r);
    else out.push({ name, roles: [r] });
  }
  return out;
}

/** The line a session's chat looks for, to show your message without the brief after it (chat/view.ts). */
export const briefMark = (label: string) => `\n\n— Hive Deck workflow: ${label} —\n`;

/** Your message with the workflow's brief after it, in the words the provider's tools need. */
export function soloPrompt(goal: string, w: Workflow, provider: AgentProvider): string {
  const claude = provider === 'claude';
  const list = claude ? 'Keep a to-do list (TodoWrite)' : provider === 'codex' ? 'Keep a plan (update_plan)' : 'Keep a to-do list';
  const ask = claude
    ? 'use the AskUserQuestion tool: a few questions at a time, each with 2 to 4 options, the one you recommend first and marked "(Recommended)". The person can always answer something else.'
    : 'ask in your reply, each question with 2 to 4 numbered options, the one you recommend first and marked "(Recommended)", then stop and wait. The person can always answer something else.';
  const approve = claude ? 'ask the person to approve it (AskUserQuestion: "Approve" or "Change something") and wait for the answer' : 'ask the person to approve it or say what to change, and wait for the answer';
  const stages = stagesOf(w);
  const lines = stages.map((st, i) => {
    const what = st.roles.map((r) => (st.roles.length > 1 ? `${r.role}: ${r.focus}` : r.focus)).join(' ');
    const extra: string[] = [];
    if (st.roles.some((r) => r.ask)) extra.push(`Before going on, ${ask} Keep asking until it's clear.`);
    if (st.roles.some((r) => r.approve)) extra.push(`When it's done, show it as a page the person can read (publish it with \`office-artifact\`, as the artifacts skill says, and give its link), then ${approve}. If they want changes, make them, update the same page and ask again.`);
    if (st.roles.some((r) => r.kind === 'verify')) {
      const back = st.roles.find((r) => r.back)?.back ?? [...stages.slice(0, i)].reverse().find((p) => p.roles.some((r) => r.kind !== 'verify'))?.name;
      extra.push(`Check it honestly${back ? `; if it fails, go back to "${back}" and fix it` : ''}.`);
    }
    return `${i + 1}. ${st.name}: ${what}${extra.length ? ` ${extra.join(' ')}` : ''}`;
  });
  const brief = [
    `Work on this through the "${w.label}" workflow: its stages in order, each one finished before the next. ${list} with one item per stage, named exactly as below, and mark each in progress and then done as you go, so the person can follow along.`,
    '',
    ...lines,
    ...(w.guidance ? ['', `How to think about this kind of job: ${w.guidance}`] : []),
  ].join('\n');
  return `${goal.trim()}${briefMark(w.label)}${brief}`;
}
