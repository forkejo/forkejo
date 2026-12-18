import {vi} from 'vitest';

import {initDropzone} from './common-global.js';

const {POST} = vi.hoisted(() => ({POST: vi.fn()}));

vi.mock('../vendor/jquery.are-you-sure.js', () => ({}));
vi.mock('../htmx.js', () => ({}));
vi.mock('../modules/fetch.js', () => ({request: vi.fn(), POST, GET: vi.fn()}));
vi.mock('../modules/toast.js', () => ({showErrorToast: vi.fn()}));

async function createUploadBox() {
  const el = document.createElement('div');
  el.className = 'dropzone';
  el.setAttribute('data-upload-url', '/attachments');
  el.setAttribute('data-remove-url', '/attachments/remove');
  el.innerHTML = '<div class="files"></div>';
  document.body.append(el);
  await initDropzone(el);
  return el.dropzone;
}

function addFile(dz, name) {
  const file = new File(['content'], name);
  dz.files.push(file);
  dz.emit('addedfile', file);
  return file;
}

test('failed uploads stay in the upload box', async () => {
  const dz = await createUploadBox();
  const file = addFile(dz, 'failed.bin');

  dz.emit('error', file, 'Server responded with 502 code.', {status: 502});
  await vi.waitFor(() => expect(dz.files).toContain(file));

  dz.removeFile(file);
  await new Promise((resolve) => setTimeout(resolve, 0));
  expect(dz.files).not.toContain(file);
  expect(POST).not.toHaveBeenCalled();
});

test('files rejected before uploading are removed', async () => {
  const dz = await createUploadBox();
  const file = addFile(dz, 'too-big.bin');

  dz.emit('error', file, 'File is too big.');
  await new Promise((resolve) => setTimeout(resolve, 0));
  expect(dz.files).not.toContain(file);
  expect(POST).not.toHaveBeenCalled();
});
