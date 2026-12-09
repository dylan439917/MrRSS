/** @type {import('tailwindcss').Config} */
export default {
  darkMode: ['class', '.dark-mode'],
  content: ['./index.html', './src/**/*.{vue,js,ts,jsx,tsx}'],
  theme: {
    extend: {
      fontFamily: {
        sans: ['Inter', 'Noto Sans CJK SC', 'system-ui', 'sans-serif'],
      },
      fontSize: {
        xs: [
          'calc(0.75rem * var(--ui-font-scale, 1))',
          { lineHeight: 'calc(1rem * var(--ui-font-scale, 1))' },
        ],
        sm: [
          'calc(0.875rem * var(--ui-font-scale, 1))',
          { lineHeight: 'calc(1.25rem * var(--ui-font-scale, 1))' },
        ],
        base: [
          'calc(1rem * var(--ui-font-scale, 1))',
          { lineHeight: 'calc(1.5rem * var(--ui-font-scale, 1))' },
        ],
        lg: [
          'calc(1.125rem * var(--ui-font-scale, 1))',
          { lineHeight: 'calc(1.75rem * var(--ui-font-scale, 1))' },
        ],
        xl: [
          'calc(1.25rem * var(--ui-font-scale, 1))',
          { lineHeight: 'calc(1.75rem * var(--ui-font-scale, 1))' },
        ],
        '2xl': [
          'calc(1.5rem * var(--ui-font-scale, 1))',
          { lineHeight: 'calc(2rem * var(--ui-font-scale, 1))' },
        ],
      },
      colors: {
        bg: {
          primary: 'var(--bg-primary)',
          secondary: 'var(--bg-secondary)',
          tertiary: 'var(--bg-tertiary)',
        },
        text: {
          primary: 'var(--text-primary)',
          secondary: 'var(--text-secondary)',
          tertiary: 'var(--text-tertiary)',
        },
        accent: {
          DEFAULT: 'var(--accent-color)',
          hover: 'var(--accent-hover)',
        },
        border: 'var(--border-color)',
        // Semantic design tokens (src/styles/tokens.css).
        surface: {
          canvas: 'var(--surface-canvas)',
          sidebar: 'var(--surface-sidebar)',
          raised: 'var(--surface-raised)',
          sunken: 'var(--surface-sunken)',
          hover: 'var(--surface-hover)',
          active: 'var(--surface-active)',
          selected: 'var(--surface-selected)',
          'selected-strong': 'var(--surface-selected-strong)',
        },
        line: {
          subtle: 'var(--line-subtle)',
          strong: 'var(--line-strong)',
        },
      },
      textColor: {
        quaternary: 'var(--text-quaternary)',
        'on-accent': 'var(--text-on-accent)',
      },
      borderRadius: {
        'token-xs': 'var(--radius-xs)',
        'token-sm': 'var(--radius-sm)',
        'token-md': 'var(--radius-md)',
        'token-lg': 'var(--radius-lg)',
        'token-xl': 'var(--radius-xl)',
      },
      boxShadow: {
        'token-xs': 'var(--shadow-xs)',
        'token-sm': 'var(--shadow-sm)',
        'token-md': 'var(--shadow-md)',
        'token-lg': 'var(--shadow-lg)',
      },
      transitionTimingFunction: {
        standard: 'var(--ease-standard)',
        emphasized: 'var(--ease-emphasized)',
        exit: 'var(--ease-exit)',
      },
      transitionDuration: {
        fast: 'var(--duration-fast)',
        normal: 'var(--duration-normal)',
        slow: 'var(--duration-slow)',
      },
      maxWidth: {
        reading: 'var(--reading-measure)',
        'reading-wide': 'var(--reading-measure-wide)',
      },
    },
  },
  plugins: [],
};
