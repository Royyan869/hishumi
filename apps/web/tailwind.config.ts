import type { Config } from 'tailwindcss';

// Design tokens mirror the verified HiShumi mobile theme
// (apps/mobile/lib/core/src/theme/app_colors.dart + app_theme.dart).
// Semantic surface/ink/outline colors are CSS variables; `dark:` utilities
// follow the selected web mode, including OS preference in system mode.
const config: Config = {
  content: ['./src/**/*.{ts,tsx}'],
  darkMode: 'class',
  theme: {
    extend: {
      colors: {
        brand: {
          primary: '#EF4444',
          secondary: '#3B82F6',
          tertiary: '#8B5CF6',
        },
        status: {
          success: '#059669',
          'success-dark': '#10B981',
          warning: '#D97706',
          'warning-dark': '#F59E0B',
          error: '#DC2626',
          'error-dark': '#EF4444',
          info: '#0284C7',
          'info-dark': '#3B82F6',
        },
        surface: {
          DEFAULT: 'rgb(var(--color-surface) / <alpha-value>)',
          variant: 'rgb(var(--color-surface-variant) / <alpha-value>)',
          raised: 'rgb(var(--color-surface-raised) / <alpha-value>)',
        },
        ink: {
          DEFAULT: 'rgb(var(--color-ink) / <alpha-value>)',
          variant: 'rgb(var(--color-ink-variant) / <alpha-value>)',
        },
        outline: {
          DEFAULT: 'rgb(var(--color-outline) / <alpha-value>)',
          variant: 'rgb(var(--color-outline-variant) / <alpha-value>)',
        },
      },
      borderRadius: {
        container: '12px',
        button: '8px',
        badge: '10px',
        pill: '999px',
      },
      backgroundImage: {
        'brand-gradient': 'linear-gradient(135deg, #EF4444 0%, #EC4899 100%)',
        'brand-gradient-h': 'linear-gradient(90deg, #EF4444 0%, #EC4899 100%)',
      },
      fontFamily: {
        sans: [
          'system-ui',
          '-apple-system',
          'Segoe UI',
          'Roboto',
          'Helvetica Neue',
          'Arial',
          'Noto Sans',
          'sans-serif',
        ],
      },
      maxWidth: {
        content: '1120px',
      },
      keyframes: {
        'fade-in': {
          from: { opacity: '0' },
          to: { opacity: '1' },
        },
      },
      animation: {
        'fade-in': 'fade-in 150ms ease-out',
      },
    },
  },
  plugins: [],
};

export default config;
