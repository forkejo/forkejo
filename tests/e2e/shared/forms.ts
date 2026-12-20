import {expect, type Locator, type Page} from '@playwright/test';
import {accessibilityCheck} from './accessibility.ts';

export async function validate_form({page}: {page: Page}, scope: 'form' | 'fieldset' = 'form') {
  const excludedElements = [
    // exclude automated tooltips from accessibility scan, remove when fixed
    'span[data-tooltip-content',
    // exclude weird non-semantic HTML disabled content
    '.disabled',
    // legacy dropdowns don't use semantic HTML yet,
    // avoid using these where possible
    '.ui.dropdown',
    // for some reason we use h1 to h5 for form sections,
    // and it usually makes no sense semantically
    '.ui.top.attached.header',
  ];
  await accessibilityCheck({page}, [scope], excludedElements, []);

  // assert CSS properties that needed to be overridden for forms (ensure they remain active)
  const boxes = page.getByRole('checkbox').or(page.getByRole('radio'));
  for (const b of await boxes.all()) {
    await expect(b).toHaveCSS('margin-left', '0px');
    await expect(b).toHaveCSS('margin-top', '0px');
  }

  // assert no (trailing) colon is used in labels
  // might be necessary to adjust in case colons are strictly necessary in help text
  for (const l of await page.locator('label').all()) {
    const str = await l.textContent();
    expect(str.split('\n')[0]).not.toContain(':');
  }

  // check that multiple help texts are correctly aligned to each other
  // used for example to separate read/write permissions in team permission matrix
  for (const l of await page.locator('label:has(.help + .help)').all()) {
    const helpLabels = await l.locator('.help').all();
    const boxes = await Promise.all(helpLabels.map((help) => help.boundingBox()));
    for (let i = 1; i < boxes.length; i++) {
      // help texts vertically aligned on top of each other
      expect(boxes[i].x).toBe(boxes[0].x);
      // help texts don't horizontally intersect each other
      expect(boxes[i].y + boxes[i].height).toBeGreaterThanOrEqual(boxes[i - 1].y + boxes[i - 1].height);
    }
  }
}

// assert that the help text of each checkbox or radio button starts below the text of its option, all with the same gap
export async function validate_help_gaps(inputs: Locator) {
  const gaps = await inputs.evaluateAll((elements) => elements.map((input) => {
    const label = input.closest('label') ?? document.querySelector(`label[for="${input.id}"]`);
    const help = label.querySelector('.help') ?? input.closest('.field').querySelector('.help');
    const range = document.createRange();
    let textBottom = -Infinity;
    for (const node of label.childNodes) {
      if (node.nodeType !== Node.TEXT_NODE || !node.textContent.trim()) continue;
      range.selectNodeContents(node);
      textBottom = Math.max(textBottom, range.getBoundingClientRect().bottom);
    }
    return help.getBoundingClientRect().top - textBottom;
  }));
  for (const gap of gaps) {
    expect(gap, `gaps: ${gaps.join(', ')}`).toBeGreaterThan(0);
  }
  expect(new Set(gaps.map(Math.round)).size, `gaps: ${gaps.join(', ')}`).toBe(1);
}
