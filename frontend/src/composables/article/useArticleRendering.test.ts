import { describe, it, expect, beforeEach, afterEach, vi } from 'vitest';
import { useArticleRendering } from './useArticleRendering';

// Mock KaTeX
vi.mock('katex', () => ({
  default: {
    render: vi.fn((formula, element) => {
      element.innerHTML = `<span class="katex">${formula}</span>`;
    }),
  },
}));

describe('useArticleRendering', () => {
  let container: HTMLElement;

  beforeEach(() => {
    // Create a fresh container for each test
    container = document.createElement('div');
    container.className = 'prose-content';
    document.body.appendChild(container);
  });

  afterEach(() => {
    // Clean up
    document.body.removeChild(container);
  });

  describe('renderMathFormulas', () => {
    it('should render inline math formulas', () => {
      const { renderMathFormulas } = useArticleRendering();

      container.innerHTML = '<p>The formula is $E = mc^2$ here.</p>';
      renderMathFormulas(container);

      expect(container.innerHTML).toContain('katex-inline');
      expect(container.innerHTML).toContain('E = mc^2');
    });

    it('should render display math formulas', () => {
      const { renderMathFormulas } = useArticleRendering();

      container.innerHTML = '<p>$$\\int_{0}^{\\infty} e^{-x} dx$$</p>';
      renderMathFormulas(container);

      expect(container.innerHTML).toContain('katex-display');
    });

    it('should not render math inside code blocks', () => {
      const { renderMathFormulas } = useArticleRendering();

      container.innerHTML = '<pre><code>$E = mc^2$</code></pre>';
      const originalHTML = container.innerHTML;
      renderMathFormulas(container);

      // HTML should remain unchanged
      expect(container.innerHTML).toBe(originalHTML);
    });

    it('should handle text without math formulas', () => {
      const { renderMathFormulas } = useArticleRendering();

      container.innerHTML = '<p>This is just plain text.</p>';
      const originalHTML = container.innerHTML;
      renderMathFormulas(container);

      // HTML should remain unchanged
      expect(container.innerHTML).toBe(originalHTML);
    });

    it('should handle mixed content with both inline and display math', () => {
      const { renderMathFormulas } = useArticleRendering();

      container.innerHTML = '<p>Inline $a = b$ and display $$c = d$$</p>';
      renderMathFormulas(container);

      expect(container.innerHTML).toContain('katex-inline');
      expect(container.innerHTML).toContain('katex-display');
    });

    it('should not crash on empty container', () => {
      const { renderMathFormulas } = useArticleRendering();

      container.innerHTML = '';
      expect(() => renderMathFormulas(container)).not.toThrow();
    });

    it('should skip math in script tags', () => {
      const { renderMathFormulas } = useArticleRendering();

      container.innerHTML = '<script>var x = "$E = mc^2$";</script><p>Normal text</p>';
      const scriptContent = container.querySelector('script')?.textContent;

      renderMathFormulas(container);

      // Script content should remain unchanged
      expect(container.querySelector('script')?.textContent).toBe(scriptContent);
    });
  });

  describe('enhanceRendering', () => {
    it('should enhance rendering for the specified container', async () => {
      const { enhanceRendering } = useArticleRendering();

      container.innerHTML = '<p>The equation is $E = mc^2$.</p>';
      await enhanceRendering('.prose-content');

      expect(container.innerHTML).toContain('katex');
    });

    it('should handle non-existent container gracefully', async () => {
      const { enhanceRendering } = useArticleRendering();

      // Should not throw error
      await expect(enhanceRendering('.non-existent')).resolves.not.toThrow();
    });
  });

  describe('code block frames', () => {
    const labels = { copy: () => 'Copy', copied: () => 'Copied', copyFailed: () => 'Failed' };

    it('wraps each block once with its language and a copy button', async () => {
      const copyText = vi.fn().mockResolvedValue(true);
      const { enhanceRendering, decorateCodeBlocks } = useArticleRendering({
        codeBlockLabels: labels,
        copyText,
      });
      container.innerHTML = '<pre><code class="language-go">fmt.Println("hi")</code></pre>';
      await enhanceRendering('.prose-content');
      decorateCodeBlocks(container);

      const frames = container.querySelectorAll('.code-block');
      expect(frames).toHaveLength(1);
      expect(frames[0].querySelector('.code-block__lang')?.textContent).toBe('go');
      const pre = frames[0].querySelector('pre')!;
      expect(pre.textContent).toBe('fmt.Println("hi")');
      expect(pre.textContent).not.toContain('Copy');

      const button = frames[0].querySelector<HTMLButtonElement>('.code-block__copy')!;
      button.click();
      await vi.waitFor(() => expect(button.textContent).toBe('Copied'));
      expect(copyText).toHaveBeenCalledWith('fmt.Println("hi")');
    });

    it('reports a failed copy', async () => {
      const { decorateCodeBlocks } = useArticleRendering({
        codeBlockLabels: labels,
        copyText: vi.fn().mockResolvedValue(false),
      });
      container.innerHTML = '<pre>plain</pre>';
      decorateCodeBlocks(container);
      const button = container.querySelector<HTMLButtonElement>('.code-block__copy')!;
      button.click();
      await vi.waitFor(() => expect(button.dataset.state).toBe('failed'));
      expect(button.textContent).toBe('Failed');
    });

    it('adds no button without labels', () => {
      const { decorateCodeBlocks } = useArticleRendering();
      container.innerHTML = '<pre>plain</pre>';
      decorateCodeBlocks(container);
      expect(container.querySelector('.code-block')).not.toBeNull();
      expect(container.querySelector('.code-block__copy')).toBeNull();
    });
  });

  describe('wrapTables', () => {
    it('puts each table in one focusable scroll container', () => {
      const { wrapTables } = useArticleRendering();
      container.innerHTML = '<table><tr><td>a</td></tr></table><p>after</p>';
      wrapTables(container);
      wrapTables(container);
      const wrappers = container.querySelectorAll('.table-scroll');
      expect(wrappers).toHaveLength(1);
      expect(wrappers[0].querySelector('table')).not.toBeNull();
      expect((wrappers[0] as HTMLElement).tabIndex).toBe(0);
      expect(container.lastElementChild?.tagName).toBe('P');
    });
  });
});
