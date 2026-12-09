/**
 * Ranking for the command palette: every word of the query must appear in a
 * command's title or keywords, and matches at the start of the title or of a
 * word rank above matches inside words. Characters can also match as an
 * in-order subsequence ("mrk rd" finds "Mark all as read"), ranked last.
 */

export interface SearchableCommand {
  title: string;
  keywords?: readonly string[];
}

function normalize(text: string): string {
  return text.normalize('NFKC').toLowerCase().trim();
}

function isSubsequence(needle: string, haystack: string): boolean {
  let index = 0;
  for (const char of haystack) {
    if (char === needle[index]) index += 1;
    if (index === needle.length) return true;
  }
  return needle.length === 0;
}

/** Score of one query word against one text; 0 means no match. */
function wordScore(word: string, text: string, weight: number): number {
  const at = text.indexOf(word);
  if (at === 0) return 100 * weight;
  if (at > 0) {
    // Start of a word (after a space or punctuation), or any CJK position.
    const before = text[at - 1];
    const wordStart = /[\s\-_/:·.(（“"]/.test(before) || /[㐀-鿿]/.test(word[0]);
    return (wordStart ? 60 : 30) * weight;
  }
  return isSubsequence(word, text) ? 10 * weight : 0;
}

/**
 * Scores a command for a query; 0 means it does not match. An empty query
 * matches everything equally.
 */
export function scoreCommand(command: SearchableCommand, query: string): number {
  const words = normalize(query).split(/\s+/).filter(Boolean);
  if (words.length === 0) return 1;
  const title = normalize(command.title);
  const keywords = (command.keywords ?? []).map(normalize);
  let total = 0;
  for (const word of words) {
    const best = Math.max(
      wordScore(word, title, 1),
      ...keywords.map((keyword) => wordScore(word, keyword, 0.5))
    );
    if (best === 0) return 0;
    total += best;
  }
  // Shorter titles are more likely the exact command the user means.
  return total + Math.max(0, 20 - title.length / 4);
}

/** Commands matching the query, best first; ties keep their original order. */
export function rankCommands<T extends SearchableCommand>(
  commands: readonly T[],
  query: string
): T[] {
  return commands
    .map((command, index) => ({ command, index, score: scoreCommand(command, query) }))
    .filter((entry) => entry.score > 0)
    .sort((a, b) => b.score - a.score || a.index - b.index)
    .map((entry) => entry.command);
}
