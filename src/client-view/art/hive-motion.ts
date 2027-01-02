import { isImitation } from './art';
import { EYES, warped } from './hive-hulls';

/**
 * Makes a base of the Hive move: its arms wave, its mouths chew, light runs through its veins and its eyes follow the pilot.
 * It bends the still picture a little differently for each frame, which takes the graphics chip far less work than drawing a new one.
 */

export type HiveBase = keyof typeof EYES;

/** In units of the picture, with y up. */
interface Build {
  /** How far the picture reaches from its middle. */
  reach: number;
  /** Where the arms begin, how far they swing in radians, and how much the flesh in between heaves. */
  edge: number;
  swing: number;
  soft: number;
  /** The mouth in the middle: x, y and size. */
  mouth: [number, number, number];
}

const BUILDS: Record<HiveBase, Build> = {
  nest: { reach: 1.55, edge: 0.72, swing: 0.15, soft: 1, mouth: [0, 0, 0.46] },
  comb: { reach: 1.3, edge: 0.84, swing: 0.15, soft: 0.45, mouth: [0, 0, 0.42] },
  // Dead rock does not heave, and spines of bone hardly bend.
  husk: { reach: 1.3, edge: 0.72, swing: 0.15, soft: 0.2, mouth: [0, 0, 0.4] },
  crown: { reach: 1.3, edge: 0.7, swing: 0.035, soft: 0.6, mouth: [0, 0, 0.4] },
};
const HANGAR_MOUTH = 0.21;
const MOST_EYES = 8;

/** Most pixels across, and least milliseconds between two frames. */
const RULES = { medium: { px: 512, ms: 30 }, high: { px: 768, ms: 0 } };

/** Where the eyes are in the picture: x, y and size. */
export const eyesOf = (base: HiveBase): [number, number, number][] =>
  EYES[base].map(([x, y, , r]) => {
    const [wx, wy] = base === 'nest' ? warped(x, y) : [x, y];
    return [wx, wy, r];
  });

/** Where an eye at x, y looks to see something at tx, ty, as a share of its size. What is close above it needs no turning. */
export function gaze(x: number, y: number, tx: number, ty: number): [number, number] {
  const [dx, dy] = [tx - x, ty - y];
  const turn = 0.3 / Math.max(0.5, Math.hypot(dx, dy));
  return [dx * turn, dy * turn];
}

/** How far an eye is open, from 0 to 1. Each blinks in its own time. */
export function lid(eye: number, seconds: number): number {
  const every = 4.3 + ((eye * 1.7) % 3);
  const into = (seconds + eye * 2.9) % every;
  return into < 0.3 ? Math.abs(into / 0.15 - 1) : 1;
}

const SHADER = `#ifdef GL_FRAGMENT_PRECISION_HIGH
precision highp float;
#else
precision mediump float;
#endif
uniform sampler2D P;uniform vec2 S;uniform float Q,A,B;uniform vec3 K;uniform vec2 Y;uniform vec4 M[3],E[${MOST_EYES}];uniform vec2 G[${MOST_EYES}];
vec4 at(vec2 u){return texture2D(P,u/Q*.5+.5);}
void main(){vec2 u=(gl_FragCoord.xy/S*2.-1.)*Q,o=u;float l=length(u),a=atan(u.y,u.x),still=1.;
for(int i=0;i<${MOST_EYES};i++)if(E[i].z>0.)still=min(still,smoothstep(1.,1.7,length(o-E[i].xy)/E[i].z));
// The pylons and hangars stay where shots hit them.
float held=Y.x>0.?smoothstep(.15,.34,length(abs(u)-Y)):1.;for(int i=1;i<3;i++)if(M[i].z>0.)held=min(held,smoothstep(.24,.42,length(u-M[i].xy)));
float s=smoothstep(K.x,K.x+.42,l)*held,t=K.y*B*s*(.62*sin(A*1.1+a*3.-l*3.6)+.38*sin(A*.73-a*4.+1.7-l*5.));
u=mat2(cos(t),sin(t),-sin(t),cos(t))*u*(1.+.018*s*B*sin(A*.9+a*5.));
u+=K.z*.009*B*still*held*vec2(sin(o.y*7.+A*1.3),sin(o.x*8.-A*1.1));
for(int i=0;i<3;i++)if(M[i].z>0.){vec2 d=u-M[i].xy;float q=length(d)/M[i].z;if(q<1.)u=M[i].xy+d*(1.+M[i].w*(1.-q)*(1.-q));}
vec4 c=at(u);
float hot=smoothstep(.25,.75,c.r-1.6*c.b);c.rgb*=mix(vec3(1.),mix(vec3(.86,.66,.60),vec3(1.12,1.16,1.10),.5+.5*sin(l*8.-A*2.4)),hot);
for(int i=0;i<${MOST_EYES};i++){float r=E[i].z;if(r<=0.)continue;vec2 d=(o-E[i].xy)/r;float n=length(d);if(n>=1.)continue;
// The picture's own slit is left out: what is above and below it is stretched until both meet.
float y=abs(d.y),far=mix(.42,1.,y);vec4 b=mix(at(E[i].xy+r*vec2(d.x*.96,-far)),at(E[i].xy+r*vec2(d.x*.96,far)),smoothstep(-.45,.45,d.y));
float z=sqrt(1.-n*n);vec2 e=d-G[i];e.x/=.60-.5*abs(G[i].x);e.y/=.25;b.rgb=mix(b.rgb,vec3(.025,.008,.012),smoothstep(1.,.80,length(e)));
b.rgb+=.55*smoothstep(.16,.04,length(d-vec2(-.34,.40)));
float shut=smoothstep(-.05,.05,y-E[i].w*1.1);vec3 skin=vec3(.47,.085,.12)*(.45+.75*max(dot(vec3(d,z),vec3(-.5,.58,.64)),0.))+.16*smoothstep(.14,.0,abs(y-E[i].w*1.1-.05));
b.rgb=mix(b.rgb,skin,shut);c=mix(c,vec4(b.rgb,1.),smoothstep(1.,.90,n)*c.a);}
gl_FragColor=vec4(min(c.rgb,vec3(c.a)),c.a);}`;

export interface Pose {
  /** The still picture, and what tells it from the last one. */
  picture: TexImageSource;
  key: string;
  /** Where its pylons and hangars are, in units of the picture with y down. Hangars that are gone no longer chew. */
  parts: readonly { at: [number, number]; pylon: boolean; stands: boolean }[];
  /** In a fight it moves faster and further. */
  awake: boolean;
  /** Where the pilot is, in the same units. */
  pilot: [number, number];
}

export class HiveMotion {
  private readonly surface = document.createElement('canvas');
  private gl: WebGLRenderingContext | null = null;
  private tried = false;
  private uniforms: Record<string, WebGLUniformLocation | null> = {};
  private key = '';
  private drawnAt = 0;
  /** How far its movement has come. It goes on faster in a fight, and must not jump when one begins. */
  private phase = 0;
  private stir = 0;
  private looks: [number, number][] = [];

  private start(): void {
    this.tried = true;
    const gl = this.surface.getContext('webgl', { failIfMajorPerformanceCaveat: true, antialias: false, depth: false, premultipliedAlpha: true, preserveDrawingBuffer: true });
    if (!gl || isImitation(gl)) return;
    this.surface.addEventListener('webglcontextlost', (e) => {
      e.preventDefault();
      this.gl = null;
    });
    this.surface.addEventListener('webglcontextrestored', () => this.prepare(gl));
    this.prepare(gl);
  }

  private prepare(gl: WebGLRenderingContext): void {
    const program = gl.createProgram();
    if (!program) return;
    for (const [type, source] of [[gl.VERTEX_SHADER, 'attribute vec2 a;void main(){gl_Position=vec4(a,0.,1.);}'], [gl.FRAGMENT_SHADER, SHADER]] as const) {
      const shader = gl.createShader(type);
      if (!shader) return;
      gl.shaderSource(shader, source);
      gl.compileShader(shader);
      gl.attachShader(program, shader);
    }
    gl.bindAttribLocation(program, 0, 'a');
    gl.linkProgram(program);
    if (!gl.getProgramParameter(program, gl.LINK_STATUS)) {
      console.warn('The shader that moves the Hive failed', gl.getProgramInfoLog(program));
      return;
    }
    gl.useProgram(program);
    gl.bindBuffer(gl.ARRAY_BUFFER, gl.createBuffer());
    gl.bufferData(gl.ARRAY_BUFFER, new Float32Array([-1, -1, 3, -1, -1, 3]), gl.STATIC_DRAW);
    gl.enableVertexAttribArray(0);
    gl.vertexAttribPointer(0, 2, gl.FLOAT, false, 0, 0);
    gl.bindTexture(gl.TEXTURE_2D, gl.createTexture());
    gl.pixelStorei(gl.UNPACK_FLIP_Y_WEBGL, true);
    gl.pixelStorei(gl.UNPACK_PREMULTIPLY_ALPHA_WEBGL, true);
    gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_S, gl.CLAMP_TO_EDGE);
    gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_T, gl.CLAMP_TO_EDGE);
    gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_MIN_FILTER, gl.LINEAR);
    for (const name of ['S', 'Q', 'A', 'B', 'K', 'Y', 'M', 'E', 'G']) this.uniforms[name] = gl.getUniformLocation(program, name);
    this.key = '';
    this.gl = gl;
  }

  /** Draws one at x, y, `half` from its middle to the edge of its picture. Returns false if it can't, and the still picture has to do. */
  draw(ctx: CanvasRenderingContext2D, base: HiveBase, pose: Pose, x: number, y: number, half: number, quality: 'medium' | 'high', now = performance.now()): boolean {
    if (!this.tried) this.start();
    const gl = this.gl;
    if (!gl) return false;
    const m = ctx.getTransform();
    const scale = Math.hypot(m.a, m.b);
    const [sx, sy, far] = [m.a * x + m.c * y + m.e, m.b * x + m.d * y + m.f, half * scale];
    if (sx < -far || sy < -far || sx > ctx.canvas.width + far || sy > ctx.canvas.height + far) return true;
    const rule = RULES[quality];
    if (this.key !== pose.key || now - this.drawnAt >= rule.ms) this.frame(gl, base, pose, Math.min(rule.px, Math.ceil((far * 2) / 64) * 64), now);
    if (gl.isContextLost()) return false;
    ctx.drawImage(this.surface, x - half, y - half, half * 2, half * 2);
    return true;
  }

  private frame(gl: WebGLRenderingContext, base: HiveBase, pose: Pose, px: number, now: number): void {
    const { reach, edge, swing, soft, mouth } = BUILDS[base];
    const sec = Math.min(0.1, (now - this.drawnAt) / 1000);
    this.drawnAt = now;
    this.stir += ((pose.awake ? 1 : 0) - this.stir) * Math.min(1, sec * 1.5);
    this.phase += sec * (1 + 0.9 * this.stir);
    if (this.key !== pose.key) {
      gl.texImage2D(gl.TEXTURE_2D, 0, gl.RGBA, gl.RGBA, gl.UNSIGNED_BYTE, pose.picture);
      this.key = pose.key;
    }
    if (this.surface.width !== px) this.surface.width = this.surface.height = px;
    const u = this.uniforms;
    const t = this.phase;
    gl.viewport(0, 0, px, px);
    gl.uniform2f(u.S, px, px);
    gl.uniform1f(u.Q, reach);
    gl.uniform1f(u.A, t);
    gl.uniform1f(u.B, 1 + 0.35 * this.stir);
    gl.uniform3f(u.K, edge, swing, soft);
    const pylon = pose.parts.find((p) => p.pylon);
    gl.uniform2f(u.Y, Math.abs(pylon?.at[0] ?? 0), Math.abs(pylon?.at[1] ?? 0));
    const chew = (i: number) => (0.16 + 0.14 * this.stir) * Math.sin(t * 1.5 + i * 2.1);
    const mouths = [...mouth, chew(0)];
    for (const [i, p] of pose.parts.filter((p) => !p.pylon).slice(0, 2).entries()) mouths.push(p.at[0], -p.at[1], HANGAR_MOUTH, p.stands ? chew(i + 1) : 0);
    while (mouths.length < 12) mouths.push(0);
    gl.uniform4fv(u.M, mouths);
    const eyes: number[] = [];
    const looks: number[] = [];
    for (const [i, [ex, ey, r]] of eyesOf(base).entries()) {
      const want = gaze(ex, ey, pose.pilot[0], -pose.pilot[1]);
      const look = (this.looks[i] ??= [0, 0]);
      for (const k of [0, 1] as const) look[k] += (want[k] - look[k]) * Math.min(1, sec * (4 + (i % 3)));
      eyes.push(ex, ey, r, lid(i, now / 1000));
      looks.push(...look);
    }
    gl.uniform4fv(u.E, [...eyes, ...Array<number>(MOST_EYES * 4 - eyes.length).fill(0)]);
    gl.uniform2fv(u.G, [...looks, ...Array<number>(MOST_EYES * 2 - looks.length).fill(0)]);
    gl.drawArrays(gl.TRIANGLES, 0, 3);
  }
}
