import { defineConfig } from 'vitest/config';

export default defineConfig({
  test: {
    coverage: { reportsDirectory: process.env.VITEST_COVERAGE_DIR },
  },
});
