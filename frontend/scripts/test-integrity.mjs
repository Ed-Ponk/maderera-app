import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';

export async function readCases(filename, { expected, suitePath, startedAt }) {
  const report = JSON.parse(await readFile(filename, 'utf8'));
  assert.ok(Number.isFinite(report.startTime) && report.startTime >= startedAt,
    'Test report belongs to a previous run.');
  assert.equal(report.success, true, 'Runner did not report success.');
  assert.ok(Number.isInteger(report.numTotalTests) && report.numTotalTests > 0,
    'At least one test must execute.');
  assert.equal(report.numPassedTests, report.numTotalTests, 'Tests failed or were omitted.');
  for (const count of ['numFailedTests', 'numPendingTests', 'numTodoTests']) {
    assert.equal(report[count] ?? 0, 0, `Unexpected ${count} in report.`);
  }
  assert.ok(expected.length > 0 && Array.isArray(report.testResults));
  assert.deepEqual(report.testResults.map(suite => suitePath(suite.name)).sort(), [...expected].sort(),
    'Reported files must match the discovered specs exactly.');

  const cases = report.testResults.flatMap(suite => {
    assert.equal(suite.status, 'passed', `Suite did not pass: ${suite.name}`);
    assert.ok(suite.assertionResults?.length, `No tests in suite: ${suite.name}`);
    return suite.assertionResults.map(test => {
      assert.equal(test.status, 'passed', `Test did not pass: ${test.title}`);
      assert.ok(typeof test.title === 'string' && Array.isArray(test.ancestorTitles) &&
        test.ancestorTitles.every(title => typeof title === 'string'), 'Invalid test identity.');
      return JSON.stringify([suitePath(suite.name), test.ancestorTitles, test.title, test.status]);
    });
  }).sort();
  assert.equal(cases.length, report.numTotalTests, 'Case count does not match the report.');
  return cases;
}

export function compareCases(vitest, jest) {
  assert.deepEqual(vitest, jest, 'Vitest and Jest must execute the same cases.');
}
