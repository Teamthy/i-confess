import tseslint from 'typescript-eslint'

export default tseslint.config(
  {
    ignores: ['.next/**', 'out/**', 'node_modules/**', 'package-lock.json'],
  },
  ...tseslint.config(
    {
      files: ['**/*.{js,mjs,cjs,ts,tsx,jsx}'],
      extends: tseslint.configs.recommended,
      rules: {
        'no-unused-vars': 'warn',
        'no-console': 'warn',
        'prefer-const': 'error',
        'no-var': 'error',
        'no-eval': 'error',
        'no-implied-eval': 'error',
      },
    },
  ),
)
