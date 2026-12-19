import test from 'node:test';
import assert from 'node:assert/strict';
import { createGuide, uploadScan } from './face-guide.js';
import { request } from './api.js';

const face = { count: 1, track: 1, x: .5, y: .5, width: .46, roll: 0, yaw: 0, jpeg: '/9j/2Q==' };

function scanner() {
  const observe = createGuide();
  let now = 0;
  return (yaw, patch = {}, count = 3) => {
    let result;
    for (let i = 0; i < count; i++) {
      now += 160;
      result = observe({ ...face, yaw, ...patch }, now);
    }
    return result;
  };
}

test('live guide waits for each correct pose and ignores brief turns', () => {
  const scan = scanner();
  assert.equal(scan(0, {}, 30).completed, 1);
  assert.equal(scan(21).completed, 1);
  assert.equal(scan(-20, {}, 2).completed, 1);
  assert.equal(scan(0).completed, 1);
  assert.equal(scan(-21).completed, 2);
  assert.equal(scan(22).completed, 2);
  assert.equal(scan(0).completed, 3);
  assert.equal(scan(23).completed, 4);
  assert.equal(scan(0).frames.length, 5);
});

test('bad framing pauses, multiple faces and track changes restart the scan', () => {
  const scan = scanner();
  for (const patch of [{ x: .1 }, { width: .1 }, { roll: 30 }, { count: 0 }]) {
    assert.equal(scan(0, patch).completed, 0);
  }
  scan(0);
  assert.equal(scan(-22, { track: 2 }).completed, 0);
  scan(0, { track: 2 });
  assert.equal(scan(-22, { count: 2 }).completed, 0);
});

test('HTTPS upload contains the revision and five in-memory JPEG parts', async t => {
  const api = (path, options) => request(path, { ...options, server: 'https://example.test' });
  t.mock.method(globalThis, 'fetch', async (_, options) => {
    const data = await new Response(options.body, { headers: options.headers }).formData();
    assert.equal(data.get('revision'), '7');
    assert.equal(data.getAll('frame').length, 5);
    for (const file of data.getAll('frame')) {
      assert.equal(file.type, 'image/jpeg');
      assert.equal(Buffer.from(await file.arrayBuffer()).toString('base64'), face.jpeg);
    }
    return Response.json({ status: 'ready', revision: 8 });
  });
  const state = await uploadScan(api, '/businesses/1', 7, Array(5).fill(face.jpeg), new AbortController().signal);
  assert.equal(state.revision, 8);
});

test('a lost response is checked before retrying the same revision', async () => {
  for (const committed of [true, false]) {
    let posts = 0;
    const api = async (path, options) => {
      if (path.endsWith('face-status')) return { status: 'ready', revision: committed ? 8 : 7 };
      assert.equal(options.method, 'POST');
      if (++posts === 1) throw Object.assign(new Error(), { uncertain: true });
      return { status: 'ready', revision: 8 };
    };
    const result = await uploadScan(api, '/businesses/1', 7, Array(5).fill(face.jpeg), new AbortController().signal);
    assert.equal(result.revision, 8);
    assert.equal(posts, committed ? 1 : 2);
  }
});
