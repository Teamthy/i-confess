import tseslint from 'typescript-eslint'
import reactHooks from 'eslint-plugin-react-hooks'

// Errors fail CI (the `|| true` that used to hide them is gone). What is a
// warning here is known debt, reported on every run so it can be paid down,
// not a free pass for new code.
export default tseslint.config(
  {
    ignores: ['.next/**', 'out/**', 'node_modules/**', 'package-lock.json', 'next-env.d.ts'],
  },
  ...tseslint.config(
    {
      files: ['**/*.{js,mjs,cjs,ts,tsx,jsx}'],
      extends: tseslint.configs.recommended,
      plugins: { 'react-hooks': reactHooks },
      rules: {
        // The code already carries eslint-disable comments for these, but the
        // plugin was never installed, so the rules never ran and each disable
        // comment was itself an error.
        'react-hooks/rules-of-hooks': 'error',
        'react-hooks/exhaustive-deps': 'warn',
        'no-unused-vars': 'off',
        '@typescript-eslint/no-unused-vars': ['warn', { argsIgnorePattern: '^_', varsIgnorePattern: '^_' }],
        '@typescript-eslint/no-explicit-any': 'warn',
        'no-console': 'warn',
        'prefer-const': 'error',
        'no-var': 'error',
        'no-eval': 'error',
        'no-implied-eval': 'error',
      },
    },
    {
      // Node test scripts run as plain CommonJS.
      files: ['**/*.cjs'],
      rules: { '@typescript-eslint/no-require-imports': 'off' },
    },
  ),
)
