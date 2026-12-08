import { describe, expect, it } from 'vitest';
import { imageGridLayout, parseSocialPost } from './socialPost';

describe('parseSocialPost', () => {
  it('moves images out of the body and keeps the text', () => {
    const post = parseSocialPost(
      '<p>Hello <b>world</b></p><p><a href="https://x.com/i"><img src="https://img.example/1.jpg"></a></p>' +
        '<img src="https://img.example/2.jpg"><img src="https://img.example/1.jpg">'
    );
    expect(post.images).toEqual(['https://img.example/1.jpg', 'https://img.example/2.jpg']);
    expect(post.bodyHtml).toBe('<p>Hello <b>world</b></p>');
  });

  it('keeps emoji and icon images inline', () => {
    const post = parseSocialPost(
      '<p>Nice <img class="emoji" src="https://e.example/a.png"> and <img width="20" height="20" src="https://e.example/b.png"></p>'
    );
    expect(post.images).toEqual([]);
    expect(post.bodyHtml).toContain('a.png');
    expect(post.bodyHtml).toContain('b.png');
  });

  it('falls back to the title for image-only posts', () => {
    const post = parseSocialPost('<img src="https://img.example/1.jpg">', 'A <photo> post');
    expect(post.images).toHaveLength(1);
    expect(post.bodyHtml).toBe('<p>A &lt;photo&gt; post</p>');
  });

  it('sanitises the body', () => {
    const post = parseSocialPost('<p onclick="x()">Hi<script>alert(1)</script></p>');
    expect(post.bodyHtml).toBe('<p>Hi</p>');
  });

  it('ignores image sources that are not web URLs', () => {
    expect(parseSocialPost('<p>x</p><img src="javascript:alert(1)">').images).toEqual([]);
  });

  it('trims leftover line breaks', () => {
    expect(parseSocialPost('<br><br>Text<br><img src="https://i/1.jpg"><br>').bodyHtml).toBe(
      'Text'
    );
  });
});

describe('imageGridLayout', () => {
  it('chooses a layout and caps the grid at nine images', () => {
    expect(imageGridLayout(0)).toEqual({ shown: 0, layout: 'none' });
    expect(imageGridLayout(1).layout).toBe('single');
    expect(imageGridLayout(3).layout).toBe('three');
    expect(imageGridLayout(4).layout).toBe('four');
    expect(imageGridLayout(12)).toEqual({ shown: 9, layout: 'nine' });
  });
});
