import js from '@eslint/js'
import tseslint from 'typescript-eslint'
import reactPlugin from 'eslint-plugin-react'
import reactHooksPlugin from 'eslint-plugin-react-hooks'

export default tseslint.config(
  js.configs.recommended,
  ...tseslint.configs.recommended,
  {
    files: ['**/*.{ts,tsx}'],
    plugins: {
      react: reactPlugin,
      'react-hooks': reactHooksPlugin,
    },
    languageOptions: {
      parserOptions: {
        ecmaFeatures: {
          jsx: true,
        },
        ecmaVersion: 2022,
        sourceType: 'module',
      },
      globals: {
        browser: true,
        es2022: true,
        node: true,
        React: 'writable',
        JSX: 'writable',
      },
    },
    settings: {
      react: {
        version: '18.3',
      },
    },
    rules: {
      'react/react-in-jsx-scope': 'off',
      'react/prop-types': 'off',
      'react-hooks/rules-of-hooks': 'error',
      'react-hooks/exhaustive-deps': 'warn',
      '@typescript-eslint/no-unused-vars': ['error', { argsIgnorePattern: '^_' }],
      '@typescript-eslint/no-explicit-any': 'warn',
      'no-console': ['warn', { allow: ['warn', 'error'] }],
    },
  },
  {
    // Node-Skripte für E2E-Tests und Live-Entwicklung
    files: ['scripts/**/*.mjs'],
    languageOptions: {
      globals: Object.fromEntries(['Buffer', 'URL', 'WebSocket', 'clearTimeout', 'console', 'fetch', 'process', 'setTimeout'].map((n) => [n, 'readonly'])),
    },
  },
  {
    ignores: ['dist/', 'node_modules/', '*.config.*', '*.d.ts'],
  }
)