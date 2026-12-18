// @watch start
// templates/repo/home.tmpl
// web_src/js/features/repo-home.js
// web_src/js/modules/tom-select.ts
// @watch end

import {expect} from '@playwright/test';
import {test} from './utils_e2e.ts';

test.use({
  user: 'user2',
  launchOptions: {
    firefoxUserPrefs: {
      'javascript.options.blinterp': false,
      'javascript.options.baselinejit': false,
      'javascript.options.ion': false,
    },
  },
});

test('Topic search stays responsive without JIT', async ({page}, workerInfo) => {
  test.skip(workerInfo.project.name !== 'firefox', 'Only Firefox can turn off its JIT for one test');

  await page.goto('/user2/repo1');
  await page.locator('#manage_topic').click();
  await page.locator('#topic_edit .ts-control input').pressSequentially('topic');
  await expect(page.locator('#topic_edit .ts-dropdown .option').first()).toBeVisible({timeout: 5000});
});
