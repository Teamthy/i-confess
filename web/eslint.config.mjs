export default [
  {
    ignores: ['.next/**', 'out/**', 'node_modules/**', 'package-lock.json', 'tests/**/*.test.cjs'],
  },
  {
    files: ['**/*.{js,mjs,cjs,ts,tsx,jsx}'],
    rules: {
      'no-unused-vars': 'warn',
      'no-console': 'warn',
      'prefer-const': 'error',
      'no-var': 'error',
      'no-eval': 'error',
      'no-implied-eval': 'error',
    },
  },
]
