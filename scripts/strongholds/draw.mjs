// Draws the pictures in src/client-view/art/strongholds, which are too much work for a phone to draw itself.
// node scripts/strongholds/draw.mjs [size in pixels] [look] takes some minutes without a graphics chip.
import fs from 'node:fs';
import { chromium } from 'playwright-core';
import { strongholdShader } from './shader.js';

const LOOKS = ['comb', 'crown', 'husk'];
/** Where the pictures go, if not into the game. */
const out = process.env.OUT ? new URL(`file://${process.env.OUT}/`) : new URL('../../src/client-view/art/strongholds/', import.meta.url);
const size = Number(process.argv[2] ?? 1024);
const browser = await chromium.launch({
  executablePath: process.env.CHROMIUM ?? (fs.existsSync('/opt/pw-browsers/chromium') ? '/opt/pw-browsers/chromium' : undefined),
  args: ['--use-gl=angle', '--use-angle=swiftshader', '--enable-unsafe-swiftshader', '--ignore-gpu-blocklist'],
});

/** Draws at twice the size, and returns it at half of that as WebP. */
function draw({ source, size, reach }) {
  const px = size * 2;
  const canvas = Object.assign(document.createElement('canvas'), { width: px, height: px });
  const gl = canvas.getContext('webgl', { premultipliedAlpha: true, preserveDrawingBuffer: true, antialias: false });
  const program = gl.createProgram();
  for (const [type, text] of [[gl.VERTEX_SHADER, 'attribute vec2 a;void main(){gl_Position=vec4(a,0.,1.);}'], [gl.FRAGMENT_SHADER, source]]) {
    const shader = gl.createShader(type);
    gl.shaderSource(shader, text);
    gl.compileShader(shader);
    if (!gl.getShaderParameter(shader, gl.COMPILE_STATUS)) throw Error(gl.getShaderInfoLog(shader));
    gl.attachShader(program, shader);
  }
  gl.linkProgram(program);
  gl.useProgram(program);
  gl.bindBuffer(gl.ARRAY_BUFFER, gl.createBuffer());
  gl.bufferData(gl.ARRAY_BUFFER, new Float32Array([-1, -1, 3, -1, -1, 3]), gl.STATIC_DRAW);
  gl.enableVertexAttribArray(0);
  gl.vertexAttribPointer(0, 2, gl.FLOAT, false, 0, 0);
  gl.viewport(0, 0, px, px);
  gl.uniform2f(gl.getUniformLocation(program, 'R'), px, px);
  gl.uniform1f(gl.getUniformLocation(program, 'Q'), reach);
  // In strips, so that no single one takes too long.
  gl.enable(gl.SCISSOR_TEST);
  for (let y = 0; y < px; y += 32) {
    gl.scissor(0, y, px, 32);
    gl.drawArrays(gl.TRIANGLES, 0, 3);
    gl.finish();
  }
  const small = Object.assign(document.createElement('canvas'), { width: size, height: size });
  const ctx = small.getContext('2d');
  ctx.imageSmoothingQuality = 'high';
  ctx.drawImage(canvas, 0, 0, size, size);
  return small.toDataURL('image/webp', 0.82).split(',')[1];
}

await Promise.all(
  LOOKS.filter((look) => !process.argv[3] || look === process.argv[3]).map(async (look) => {
    for (const dead of [0, 1]) {
      const page = await browser.newPage();
      page.setDefaultTimeout(0);
      const webp = await page.evaluate(draw, { source: strongholdShader(look, dead), size, reach: 1.3 });
      const file = new URL(`${look}${dead ? '-ruin' : ''}.webp`, out);
      fs.writeFileSync(file, Buffer.from(webp, 'base64'));
      console.log(file.pathname);
      await page.close();
    }
  }),
);
await browser.close();
