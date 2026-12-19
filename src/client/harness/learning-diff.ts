// The line-by-line diff Settings › Learning shows a drafted change with (learning-proposals.ts).

export type DiffLine = { op: ' ' | '-' | '+'; text: string };

/** The lines of before and after, each kept, removed or added: a longest-common-subsequence diff. */
export function lineDiff(before: string, after: string): DiffLine[] {
  const a = before.replace(/\n$/, '').split('\n');
  const b = after.replace(/\n$/, '').split('\n');
  if (before === '') a.length = 0;
  const n = a.length;
  const m = b.length;
  // A table of the longest common run from each pair of lines to the end.
  const lcs: number[][] = Array.from({ length: n + 1 }, () => new Array<number>(m + 1).fill(0));
  for (let i = n - 1; i >= 0; i--) for (let j = m - 1; j >= 0; j--) lcs[i][j] = a[i] === b[j] ? lcs[i + 1][j + 1] + 1 : Math.max(lcs[i + 1][j], lcs[i][j + 1]);
  const out: DiffLine[] = [];
  let i = 0;
  let j = 0;
  while (i < n && j < m) {
    if (a[i] === b[j]) (out.push({ op: ' ', text: a[i] }), i++, j++);
    else if (lcs[i + 1][j] >= lcs[i][j + 1]) out.push({ op: '-', text: a[i++] });
    else out.push({ op: '+', text: b[j++] });
  }
  while (i < n) out.push({ op: '-', text: a[i++] });
  while (j < m) out.push({ op: '+', text: b[j++] });
  return out;
}

/** The diff with long runs of unchanged lines folded to the CONTEXT lines either side of a change. */
export function folded(lines: DiffLine[], context = 2): (DiffLine | { skipped: number })[] {
  const near = lines.map((_, k) => lines.slice(Math.max(0, k - context), k + context + 1).some((l) => l.op !== ' '));
  const out: (DiffLine | { skipped: number })[] = [];
  let skipped = 0;
  lines.forEach((l, k) => {
    if (near[k]) {
      if (skipped) out.push({ skipped });
      skipped = 0;
      out.push(l);
    } else skipped++;
  });
  if (skipped) out.push({ skipped });
  return out;
}

/**
 * Where a changed line differs from the line it replaces, by words: what both start and end with,
 * and the middle each has, so a long paragraph shows only the words that changed.
 */
export function wordChange(before: string, after: string): { head: string; was: string; now: string; tail: string } {
  const a = before.split(/(\s+)/);
  const b = after.split(/(\s+)/);
  let i = 0;
  while (i < a.length && i < b.length && a[i] === b[i]) i++;
  let j = 0;
  while (j < a.length - i && j < b.length - i && a[a.length - 1 - j] === b[b.length - 1 - j]) j++;
  return { head: a.slice(0, i).join(''), was: a.slice(i, a.length - j).join(''), now: b.slice(i, b.length - j).join(''), tail: a.slice(a.length - j).join('') };
}
