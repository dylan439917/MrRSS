/**
 * Turns a social post's feed description into body HTML and an image list,
 * so a timeline can show the text inline and the pictures as a grid.
 */
import { sanitizeArticleHTML } from './articleHtml';

export interface SocialPost {
  /** Sanitised body without the extracted images; empty when there is no text. */
  bodyHtml: string;
  /** Image URLs in order of appearance, without duplicates. */
  images: string[];
}

/** Images at most this size (in either dimension) are inline icons or emoji. */
const ICON_MAX_PX = 32;

function isIcon(img: HTMLImageElement): boolean {
  if (img.classList.contains('emoji') || img.classList.contains('icon')) return true;
  const width = Number(img.getAttribute('width'));
  const height = Number(img.getAttribute('height'));
  return (width > 0 && width <= ICON_MAX_PX) || (height > 0 && height <= ICON_MAX_PX);
}

function imageSource(img: HTMLImageElement): string {
  return (
    img.getAttribute('data-original') ||
    img.getAttribute('data-src') ||
    img.getAttribute('src') ||
    ''
  ).trim();
}

/** Removes elements left empty once their image is gone (links, figures, breaks). */
function pruneEmpty(root: ParentNode): void {
  const candidates = root.querySelectorAll('a, p, div, figure, picture, span');
  // Deepest first, so a parent emptied by its child's removal is pruned too.
  Array.from(candidates)
    .reverse()
    .forEach((el) => {
      const hasMedia = el.querySelector('img, video, audio, iframe');
      if (!hasMedia && !el.textContent?.trim()) el.remove();
    });
  // Collapse runs of <br> left at the start or end of the body.
  const trimBreaks = (pick: () => ChildNode | null) => {
    for (let node = pick(); node; node = pick()) {
      const isBreak = node.nodeName === 'BR';
      const isBlank = node.nodeType === Node.TEXT_NODE && !node.textContent?.trim();
      if (!isBreak && !isBlank) break;
      node.remove();
    }
  };
  if (root instanceof Element || root instanceof DocumentFragment) {
    trimBreaks(() => root.firstChild);
    trimBreaks(() => root.lastChild);
  }
}

function escapeHTML(text: string): string {
  return text
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;');
}

/**
 * Splits a post into body and images. When the description has no text, the
 * title (which many bridges fill with the post text) becomes the body.
 */
export function parseSocialPost(description: string | undefined, title = ''): SocialPost {
  const template = document.createElement('template');
  template.innerHTML = sanitizeArticleHTML(description || '');
  const root = template.content;

  const images: string[] = [];
  root.querySelectorAll('img').forEach((img) => {
    if (isIcon(img)) return;
    const src = imageSource(img);
    if (src && /^(https?:|\/)/i.test(src) && !images.includes(src)) images.push(src);
    img.remove();
  });
  pruneEmpty(root);

  const container = document.createElement('div');
  container.appendChild(root);
  const hasContent = Boolean(
    container.textContent?.trim() || container.querySelector('video, iframe, audio')
  );
  let bodyHtml = hasContent ? container.innerHTML.trim() : '';
  if (!bodyHtml && title.trim()) bodyHtml = `<p>${escapeHTML(title.trim())}</p>`;
  return { bodyHtml, images };
}

/** Grid layout for a post's images: how many to show and how to arrange them. */
export function imageGridLayout(count: number): { shown: number; layout: string } {
  if (count <= 0) return { shown: 0, layout: 'none' };
  if (count === 1) return { shown: 1, layout: 'single' };
  if (count === 2) return { shown: 2, layout: 'two' };
  if (count === 3) return { shown: 3, layout: 'three' };
  if (count === 4) return { shown: 4, layout: 'four' };
  return { shown: Math.min(count, 9), layout: 'nine' };
}
