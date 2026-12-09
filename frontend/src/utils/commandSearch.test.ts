import { describe, expect, it } from 'vitest';
import { rankCommands, scoreCommand } from './commandSearch';

const commands = [
  { title: 'Mark all as read' },
  { title: 'Refresh all feeds', keywords: ['update', 'sync'] },
  { title: 'Go to Favorites' },
  { title: 'Feed: The Verge', keywords: ['news'] },
  { title: '打开设置', keywords: ['settings', 'preferences'] },
  { title: 'Open settings' },
];

const titles = (query: string) => rankCommands(commands, query).map((c) => c.title);

describe('rankCommands', () => {
  it('keeps every command, in order, for an empty query', () => {
    expect(titles('')).toEqual(commands.map((c) => c.title));
    expect(titles('   ')).toHaveLength(commands.length);
  });

  it('requires every word to match', () => {
    expect(titles('mark read')).toEqual(['Mark all as read']);
    expect(titles('mark favorites')).toEqual([]);
  });

  it('finds commands by keyword and ranks title matches first', () => {
    expect(titles('settings')).toEqual(['Open settings', '打开设置']);
    expect(titles('sync')).toEqual(['Refresh all feeds']);
  });

  it('prefers matches at the start of words', () => {
    expect(titles('ve')[0]).toBe('Feed: The Verge');
  });

  it('matches abbreviations as subsequences, after real matches', () => {
    expect(titles('mrk rd')).toEqual(['Mark all as read']);
  });

  it('matches Chinese text and ignores case and width', () => {
    expect(titles('设置')).toEqual(['打开设置']);
    expect(titles('ＶＥＲＧＥ')).toEqual(['Feed: The Verge']);
  });

  it('scores non-matches as zero', () => {
    expect(scoreCommand({ title: 'Go to Favorites' }, 'xyz')).toBe(0);
  });
});
