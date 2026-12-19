import type { WorkflowScope } from './workflows.js';

/**
 * A mistake the office keeps so it isn't made again: a checker's FAIL, a run that ended still
 * failing, a chat whose next message showed something went wrong (kept by itself), or a note
 * someone wrote down. Its lesson goes into every new session on the project and the briefs of later
 * runs of the same workflow, and the cases are what a skill is rewritten from and judged against.
 */
export interface LearnCase {
  id: string;
  at: number;
  kind: 'verify-fail' | 'run-failed' | 'chat' | 'note';
  goal: string;
  /** The workflow the run came from, when it did. */
  workflow?: string;
  /** Who it was: the checker that failed it, the session whose chat it came from, or who wrote the note. */
  by: string;
  /** What was said, cut short. */
  report: string;
  /** One line to remember, written when the case came in. */
  lesson: string;
  /** The session (worker id) whose chat it came from, so that chat can show what it learned. */
  session?: string;
  dismissed?: boolean;
}

/** A line of talking to Learning: what you told it, or what it answered. */
export interface LearnTalk {
  from: 'you' | 'learning';
  text: string;
  at: number;
  /** The drafted change it's about, if it's about one. */
  proposal?: string;
}

/** How a candidate did against the live version, judged on the floor's cases. */
export interface LearnEval {
  at: number;
  cases: number;
  /** Cases where the candidate would more likely have prevented the mistake, where the live one would, and neither. */
  wins: number;
  losses: number;
  ties: number;
  verdict: 'better' | 'worse' | 'same';
  notes: string[];
}

/** One version of a skill's SKILL.md that the office wrote or kept. */
export interface SkillVersion {
  n: number;
  at: number;
  by: string;
  /** What changed, in a line. */
  note: string;
  /**
   * live: what workers get now. trial: live, but on trial (Keep or Undo). candidate: written but not
   * live, waiting for its eval or a person. old: what was live before.
   */
  status: 'live' | 'trial' | 'candidate' | 'old';
  eval?: LearnEval;
}

export interface LearnSkill {
  name: string;
  description: string;
  /** Where its live SKILL.md is: built-in (only revised into the machine's), machine or floor. */
  from: 'built-in' | 'machine' | 'floor';
  versions: SkillVersion[];
}

/**
 * A change the office drafted from what it learned, waiting for someone to look at it: a rules file
 * the learning loop keeps (rules), the project's own AGENTS.md, a skill's SKILL.md, or a workflow's
 * guidance. before and after are the whole text, so the change can be shown line by line. Nothing is
 * changed until it's applied, and an applied one can be undone.
 */
export interface LearnProposal {
  id: string;
  at: number;
  target: 'rules' | 'agents-md' | 'skill' | 'workflow';
  /** Whose it is: the machine's (every project) or this project's. */
  scope: WorkflowScope;
  /** The skill or workflow, or the file's name. */
  name: string;
  /** Why this change, in a line. */
  why: string;
  before: string;
  after: string;
  /** The lessons it came from. */
  lessons: string[];
  /** The cases it came from, so they aren't proposed from twice. */
  cases: string[];
  /** The session (worker id) whose chat it came from: that chat shows it, to apply there. */
  session?: string;
  /** What was said about it since: your asks to change it, and what was changed. */
  talk?: LearnTalk[];
  status: 'open' | 'applied' | 'dismissed' | 'undone';
}

export interface LearnState {
  cases: LearnCase[];
  /** Lessons learned here that hold on every project, kept for the whole machine. */
  everywhere: LearnCase[];
  /** Changes drafted from the lessons, the newest first. */
  proposals: LearnProposal[];
  /** What was said to Learning in Settings lately, and its answers, the oldest first. */
  talk: LearnTalk[];
  /** The skills that can be revised: the machine's (with the built-in ones), then the floor's. */
  machine: LearnSkill[];
  floor: LearnSkill[];
  /** What the office is working on now, like "Rewriting team-board", if anything. */
  busy?: string;
}

export type LearnClientMsg =
  | { t: 'learn.get'; floor: string }
  | { t: 'learn.note'; floor: string; text: string; workflow?: string }
  /** Set a lesson aside; scope machine for one of the lessons that hold everywhere. */
  | { t: 'learn.dismiss'; floor: string; id: string; scope?: WorkflowScope }
  /** Draft a change from the lessons now. */
  | { t: 'learn.propose'; floor: string }
  /**
   * Tell Learning something in your own words: with id, how to change that drafted change (or where
   * else it should go); without, something to improve, which it keeps as a lesson and drafts a change from.
   */
  | { t: 'learn.talk'; floor: string; text: string; id?: string }
  /** Make a drafted change, set it aside, or put back what was there before it. */
  | { t: 'learn.apply'; floor: string; id: string }
  | { t: 'learn.reject'; floor: string; id: string }
  | { t: 'learn.undo'; floor: string; id: string }
  /** trial: write it and make it live now, on trial. eval: write it, judge it on the cases, and make it live only if it's better. */
  | { t: 'learn.revise'; floor: string; scope: WorkflowScope; skill: string; mode: 'trial' | 'eval' }
  /** Make version n live (Keep a trial, take a candidate, or go back to an old one). */
  | { t: 'learn.use'; floor: string; scope: WorkflowScope; skill: string; n: number };

export type LearnServerMsg =
  | { t: 'learn.state'; floor: string; state: LearnState }
  | { t: 'learn.error'; floor: string; error: string };
