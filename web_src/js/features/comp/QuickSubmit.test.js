// Copyright 2026 The Forgejo Authors
// SPDX-License-Identifier: GPL-3.0-or-later

import {expect, test, vi} from 'vitest';
import {handleGlobalEnterQuickSubmit} from './QuickSubmit.js';

function quickSubmit(buttons) {
  document.body.innerHTML = `<form><textarea></textarea>${buttons}</form>`;
  const onSubmit = vi.fn((e) => e.preventDefault());
  document.querySelector('form').addEventListener('submit', onSubmit);
  handleGlobalEnterQuickSubmit(document.querySelector('textarea'));
  expect(onSubmit).toHaveBeenCalledOnce();
  return onSubmit.mock.calls[0][0].submitter;
}

test('quick submit uses the button marked for it', () => {
  expect(quickSubmit('<button data-quick-submit name="draft">Save draft</button><button>Publish</button>').name).toBe('draft');
});

test('quick submit has no submitter without a marked button', () => {
  expect(quickSubmit('<button>Save</button>')).toBeNull();
});
