import nextVitals from 'eslint-config-next/core-web-vitals';
import nextTypescript from 'eslint-config-next/typescript';

const eslintConfig = [
  ...nextVitals,
  ...nextTypescript,
  {
    ignores: ['.next/**', 'node_modules/**', 'next-env.d.ts'],
  },
  {
    rules: {
      // Media URLs are rendered verbatim from the backend (CloudFront /
      // presigned S3 hosts vary), so next/image optimization is not used.
      '@next/next/no-img-element': 'off',
    },
  },
];

export default eslintConfig;
