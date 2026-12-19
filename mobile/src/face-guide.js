import base64 from 'base64-js';

// The front camera preview is mirrored. The detector sees the original image.
const steps = [
  ['Yüzünü ortala ve karşıya bak.', yaw => Math.abs(yaw) <= 9],
  ['Başını hafifçe sağa çevir.', yaw => yaw <= -16 && yaw >= -36],
  ['Tekrar karşıya bak.', yaw => Math.abs(yaw) <= 9],
  ['Başını hafifçe sola çevir.', yaw => yaw >= 16 && yaw <= 36],
  ['Son kez karşıya bak.', yaw => Math.abs(yaw) <= 9],
];

export function createGuide() {
  const frames = [];
  let consecutive = 0;
  let track;
  let lastTime;
  return function observe(face, now) {
    let hint;
    const switched = track != null && face.track != null && track !== face.track;
    if (switched || face.count > 1) {
      frames.length = 0;
      track = undefined;
    }
    if (face.count > 1) hint = 'Kadrajda yalnız sen olmalısın.';
    else if (face.count !== 1 || !face.jpeg) hint = 'Yüzünü ovalin içine getir.';
    else if (face.width < 0.29) hint = 'Telefonu biraz yaklaştır.';
    else if (face.width > 0.72) hint = 'Telefonu biraz uzaklaştır.';
    else if (Math.abs(face.x - 0.5) > 0.16 || Math.abs(face.y - 0.5) > 0.18) hint = 'Yüzünü ortala.';
    else if (Math.abs(face.roll) > 14) hint = 'Başını dik tut.';

    if (now - lastTime > 700 || switched) consecutive = 0;
    lastTime = now;
    if (!hint) track = face.track;
    const [, matches] = steps[frames.length];
    if (hint || !matches(face.yaw)) consecutive = 0;
    else if (++consecutive >= 3) {
      frames.push(face.jpeg);
      consecutive = 0;
      if (frames.length === steps.length) return { frames };
    }
    const instruction = hint || (consecutive ? 'Bu konumda kal.' : steps[frames.length][0]);
    return { instruction, completed: frames.length };
  };
}

// Send the exact multipart contract as bytes, without temporary file URIs.
export function scanPayload(revision, frames) {
  const boundary = 'BarberScan' + Date.now().toString(36);
  const ascii = text => Uint8Array.from(text.split('').map(character => character.charCodeAt(0)));
  const chunks = [ascii(`--${boundary}\r\nContent-Disposition: form-data; name="revision"\r\n\r\n${revision}\r\n`)];
  for (const jpeg of frames) {
    chunks.push(ascii(`--${boundary}\r\nContent-Disposition: form-data; name="frame"; filename="face.jpg"\r\nContent-Type: image/jpeg\r\n\r\n`),
      base64.toByteArray(jpeg), ascii('\r\n'));
  }
  chunks.push(ascii(`--${boundary}--\r\n`));
  const bytes = new Uint8Array(chunks.reduce((size, chunk) => size + chunk.length, 0));
  let offset = 0;
  for (const chunk of chunks) {
    bytes.set(chunk, offset);
    offset += chunk.length;
  }
  return { bytes, contentType: 'multipart/form-data; boundary=' + boundary };
}

export async function uploadScan(api, prefix, revision, frames, signal) {
  const path = prefix + '/employees/me';
  const payload = scanPayload(revision, frames);
  for (let attempt = 0; attempt < 2; attempt++) {
    try {
      return await api(path + '/face-scan', { method: 'POST', scan: payload, signal });
    } catch (error) {
      if (signal.aborted || (!error.uncertain && ![502, 503, 504].includes(error.status))) throw error;
      const state = await api(path + '/face-status', { signal });
      if (state.revision !== revision) {
        if (state.status === 'ready') return state;
        throw new Error('Yüz kaydı değişti. Güncel durumu kontrol et.');
      }
      if (attempt || error.code) {
        if (error.code) throw error;
        throw new Error('Tarama sunucuya ulaşamadı. Mobil bağlantıyı ve HTTPS adresini kontrol et.');
      }
    }
  }
}
