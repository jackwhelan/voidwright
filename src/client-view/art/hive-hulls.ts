/**
 * The Hive: bred, not built. Each is one piece of wet flesh, with claws of bone, wings of skin, and a burning heart that shines through its veins.
 * Each has a shape of its own, and takes the same inputs as the other objects in shaders.ts.
 * Nose along +x, and none reaches further than 1.5 units from its middle.
 */

import { HUNTER_KINDS, HUNTERS, scarShape, type HunterKind, type HunterLook } from './hunter-hulls';

/** Also for the pictures of strongholds, which scripts/strongholds draws. */
export const HELPERS = `
// A body is (distance, bone, light inside, skin), and its parts grow into each other.
vec4 S(vec4 a,vec4 b,float k){float h=clamp(.5+.5*(b.x-a.x)/k,0.,1.);return vec4(mix(b.x,a.x,h)-k*h*(1.-h),mix(b.yzw,a.yzw,h));}
float hn(vec3 p,vec3 a,vec3 b,float r,float s){p-=a;b-=a;float t=clamp(dot(p,b)/dot(b,b),0.,1.);return length(p-b*t)-mix(r,s,t);}
// A limb: part of a ring around c from angle a to b, v.xy thick and v.zw high at its ends, with n swellings.
float lm(vec3 p,vec2 c,float r,float a,float b,vec4 v,float n){vec2 q=p.xy-c;float m=(a+b)*.5,h=(b-a)*.5;q=mat2(cos(m),-sin(m),sin(m),cos(m))*q;float t=clamp(atan(q.y,q.x)/h,-1.,1.),g=t*h;t=t*.5+.5;
return (length(vec3(q-r*vec2(cos(g),sin(g)),p.z-mix(v.z,v.w,t)))-mix(v.x,v.y,t)*(1.+.22*sin(t*n*6.28)))*.85;}
// A body in soft folds from x0 to x1.
float bd(vec3 p,float x0,float x1,float w,float h,float e,float n,float k){float t=clamp((p.x-x0)/(x1-x0),0.,1.),s=pow(t,e),r=sqrt(max(4.*s*(1.-s),.0004)),f=fract((p.x+p.y*p.y*.6/w)/n+.35*n3(p*3.));r*=1.-k*smoothstep(0.,1.,f)*smoothstep(1.,.86,f);
return max((length(p.yz/vec2(w,h))-r)*min(w,h)*.7,max(x0-p.x,p.x-x1));}
// Skin stretched over n fingers from c, between the angles a and b, as far as r.
float wg(vec3 p,vec2 c,float r,float a,float b,float n,float z){vec2 q=p.xy-c;float l=length(q),g=atan(q.y,q.x);g=g<0.?g+6.2832:g;float t=(g-a)/(b-a),s=abs(fract(t*n)-.5)*2.;
float d=max(l-r*(.80+.20*s*s)*(1.-.30*t),max(a-g,g-b)*l);float y=p.z-z-.05*sin(t*n*6.2832)*l-.10*l*(1.-l);float rib=.030*(1.-.6*l/r)*smoothstep(.55,1.,s);return max(d,abs(y)-.007-rib)*.6;}
// The parts of a body, each with how far it grows into the rest: F flesh, G flesh that turns to bone where b is 1, L a sac of light, X skin, Y an eye, and E a large one with a slit.
#define F(d,k) m=S(m,vec4(d,0.,0.,0.),k);
#define G(d,b,k) m=S(m,vec4(d,b,0.,0.),k);
#define L(d,k) m=S(m,vec4(d,0.,1.,0.),k);
#define X(d,s,k) m=S(m,vec4(d,0.,0.,s),k);
#define PUP(c,r) m=S(m,vec4(el(p-c-vec3(0.,0.,r*.84),vec3(r*.66,r*.24,r*.34)),0.,-1.5,0.),.004);
#define Y(c,r) m=S(m,vec4(length(p-c)-r,0.,1.,0.),.007);
#define E(c,r) Y(c,r)PUP(c,r)
`;

/** The eyes with slits on the bases: x, y, height and size. HiveMotion turns them to the pilot. */
export const EYES: Record<'nest' | 'comb' | 'crown' | 'husk', [number, number, number, number][]> = {
  nest: [[0.56, 0.26, 0.405, 0.1], [-0.5, 0.36, 0.395, 0.08], [-0.28, -0.6, 0.355, 0.09]],
  comb: [[0.1, 0.6, 0.325, 0.085], [-0.13, -0.63, 0.3, 0.07], [0.3, 0.38, 0.375, 0.044], [-0.35, 0.34, 0.37, 0.05], [-0.28, -0.4, 0.36, 0.036], [0.16, -0.52, 0.345, 0.042], [0.36, -0.36, 0.365, 0.03], [-0.06, 0.74, 0.255, 0.036]],
  crown: [[0.16, 0.545, 0.175, 0.06], [-0.17, -0.54, 0.175, 0.06], [-0.13, 0.57, 0.165, 0.038], [0.15, -0.57, 0.165, 0.038], [0.5, 0.27, 0.175, 0.042], [-0.5, -0.27, 0.175, 0.042], [-0.48, 0.27, 0.175, 0.03], [0.49, -0.28, 0.175, 0.03]],
  husk: [[0.1, 0.47, 0.505, 0.075], [-0.2, -0.43, 0.5, 0.064], [0.4, -0.24, 0.5, 0.048], [-0.41, 0.24, 0.5, 0.052], [-0.08, 0.46, 0.51, 0.034], [0.02, -0.48, 0.5, 0.036]],
};
export const vec3 = (...v: number[]): string => `vec3(${v.map((n) => n.toFixed(3)).join(',')})`;

/** Where something of a crooked body shows in its picture. It undoes the first line of `map`. */
export function warped(x: number, y: number): [number, number] {
  let [wx, wy] = [x, y];
  for (let i = 0; i < 6; i++) [wx, wy] = [x - 0.03 * Math.sin(wy * 5 + wx * 2 + 1), y - 0.034 * Math.sin(wx * 4.3 + 0.6) - 0.012 * Math.sin(wx * 11)];
  return [wx, wy];
}

interface Body {
  /** Adds to m, the body so far. p is mirrored and a little crooked, and o is the same without the mirror. */
  shape: string;
  /** Where its heart is, which lights the veins around it, and how fast that light fades. It is mirrored. */
  heart: [string, number];
  /** Size of the veins and folds. Finer ones make a bigger creature. */
  scale: number;
  /** The colour of its light, bright and dim, if it is not fire. It tells at a glance what the creature is for. */
  light?: [string, string];
}

const HIVE = {
  scout: {
    shape: `m=vec4(bd(p,-.95,.34,.20,.20,.60,.19,.20),0,0,0);F(hn(p,vec3(-.78,0,.0),vec3(-1.34,0,.06),.085,.008),.10)
F(el(p-vec3(.10,.07,.0),vec3(.34,.24,.20)),.12)F(el(p-vec3(.52,0,.0),vec3(.30,.16,.13)),.12)G(hn(p,vec3(.58,.07,.06),vec3(.20,.24,.20),.065,.012),.9,.07)
L(length(p-vec3(.06,0,.13))-.135,.05)L(length(p-vec3(-.16,.05,.13))-.065,.04)
Y(vec3(.63,.095,.105),.040)Y(vec3(.545,.125,.100),.028)
G(lm(p,vec2(.78,-.05),.22,2.2,.25,vec4(.055,.008,-.01,-.03),1.),smoothstep(.72,.86,p.x),.05)
X(wg(p,vec2(.10,.10),1.02,1.75,2.85,4.,.03),1.,.05)
G(lm(p,vec2(-.56,.02),.92,.25,1.62,vec4(.085,.012,.05,.04),1.5),smoothstep(-.35,-.62,p.x),.06)
F(lm(p,vec2(-.62,.52),.46,5.2,3.6,vec4(.050,.006,-.06,-.03),2.),.07)
L(length((p-vec3(-.60,.19,-.02))*vec3(.6,1.,1.))-.055,.05)`,
    heart: ['.06,0.,.18', 3.6],
    scale: 1,
  },
  swarm: {
    shape: `m=vec4(bd(p,-.80,.34,.19,.18,.62,.20,.20),0.,0.,0.);F(hn(p,vec3(-.66,0,.0),vec3(-1.12,0,.05),.080,.008),.10)F(el(p-vec3(.16,0,.0),vec3(.34,.22,.19)),.12)
L(length(p-vec3(.34,0,.09))-.150,.03)G(hn(p,vec3(.42,0,-.05),vec3(1.14,0,.0),.085,.007),smoothstep(.50,.64,p.x),.08)G(lm(p,vec2(.58,.02),.22,2.2,.45,vec4(.050,.007,-.03,-.03),1.),smoothstep(.50,.66,p.x),.05)
X(wg(p,vec2(.10,.06),1.04,2.02,2.92,3.,.02),1.,.05)G(lm(p,vec2(-.66,.0),.84,.15,1.45,vec4(.085,.010,.03,.0),1.5),smoothstep(-.30,-.55,p.x),.07)L(length((p-vec3(-.48,.13,.03))*vec3(.6,1.,1.))-.060,.05)`,
    heart: ['.30,0.,.20', 3.6],
    scale: 0.85,
  },
  marksman: {
    shape: `m=vec4(bd(p,-1.12,-.02,.20,.19,.62,.17,.18),0.,0.,0.);F(hn(p,vec3(-.95,0,.0),vec3(-1.36,0,.04),.065,.007),.09)F(el(p-vec3(-.10,0,.0),vec3(.32,.23,.20)),.11)F(hn(p,vec3(.08,0,.04),vec3(.62,0,.05),.135,.070),.10)
{vec3 q=vec3(w.x,abs(w.y),w.z);G(hn(q,vec3(.45,0,.05),vec3(1.36,0,.05),.075,.042)+.010*sin(q.x*34.),smoothstep(.58,.78,q.x),.06)L(length((q-vec3(.34,0,.15))*vec3(.6,1.,1.))-.060,.04)L(length((q-vec3(.60,0,.115))*vec3(.6,1.,1.))-.048,.03)L(length((q-vec3(.84,0,.095))*vec3(.5,1.,1.))-.038,.02)L(length((q-vec3(1.07,0,.085))*vec3(.5,1.,1.))-.032,.02)L(length(q-vec3(1.37,0,.05))-.060,.03)}
L(length(p-vec3(-.12,0,.13))-.105,.05)Y(vec3(.10,.125,.125),.036)Y(vec3(.02,.160,.120),.024)
F(lm(p,vec2(.36,.62),.50,4.2,2.2,vec4(.062,.007,-.02,-.05),2.),.08)F(lm(p,vec2(-.06,.60),.46,4.3,2.5,vec4(.056,.006,-.03,-.06),2.),.08)
X(wg(p,vec2(-.16,.08),.80,2.35,2.98,2.,.0),1.,.05)L(length((p-vec3(-.72,.13,.02))*vec3(.6,1.,1.))-.045,.05)`,
    heart: ['-.12,0.,.18', 3.6],
    scale: 1.1,
  },
  mender: {
    shape: `m=vec4(bd(p,-1.10,.20,.26,.18,.70,.18,.16),0.,0.,0.);F(el(p-vec3(-.10,0,-.02),vec3(.60,.50,.25))-.016*sin(atan(p.y,p.x+.10)*8.),.12)F(el(p-vec3(.52,0,.0),vec3(.26,.17,.14)),.12)
{vec2 q=abs(p.xy-vec2(-.10,0));if(q.y>q.x)q=q.yx;L(length(vec3(q-vec2(.265,0.),p.z-.155))-.112,.018)L(length(vec3(q,p.z-.175))-.118,.018)}Y(vec3(.64,.095,.105),.038)Y(vec3(.55,.130,.105),.026)
F(lm(p,vec2(.56,.22),.43,2.9,.25,vec4(.095,.034,-.02,.0),2.),.10)L(length(p-vec3(.97,.33,.0))-.090,.05)F(lm(p,vec2(.12,.46),.44,3.1,.45,vec4(.090,.030,-.06,.0),2.),.10)L(length(p-vec3(.52,.65,.0))-.072,.05)
F(lm(p,vec2(-.56,.72),.44,5.0,3.3,vec4(.075,.007,-.06,-.03),2.),.09)F(lm(p,vec2(-.86,.50),.40,5.1,3.3,vec4(.060,.006,-.04,-.02),2.),.08)F(hn(p,vec3(-.90,.05,.0),vec3(-1.34,.10,.04),.065,.006),.08)`,
    heart: ['-.10,0.,.22', 4.5],
    scale: 1,
    light: ['.26,1.,.30', '.03,.60,.20'],
  },
  minelayer: {
    shape: `m=vec4(el(p-vec3(-.46,0,.0),vec3(.56,.47,.27)),0.,0.,0.);F(el(p-vec3(.14,0,.0),vec3(.34,.21,.18)),.14)F(el(p-vec3(.48,0,.0),vec3(.25,.17,.14)),.10)
{vec3 q=p-vec3(-.46,0,.17);L(length(q-vec3(.27,.13,-.01))-.105,.016)L(length(q-vec3(.03,.26,-.05))-.125,.016)L(length(q-vec3(-.27,.18,-.04))-.115,.016)L(length(q-vec3(-.02,0,.05))-.135,.016)L(length(q-vec3(-.42,.0,-.06))-.075,.016)L(length(q-vec3(.22,.33,-.10))-.060,.016)}
Y(vec3(.60,.095,.105),.040)Y(vec3(.51,.130,.105),.028)G(lm(p,vec2(.70,-.04),.24,2.2,.35,vec4(.060,.008,-.02,-.03),1.),smoothstep(.62,.78,p.x),.06)
F(lm(p,vec2(.52,.60),.46,4.2,2.0,vec4(.066,.007,-.01,-.06),2.),.08)F(lm(p,vec2(.10,.68),.50,4.5,2.5,vec4(.066,.007,-.02,-.06),2.),.08)F(lm(p,vec2(-.38,.66),.48,5.1,3.0,vec4(.066,.007,-.02,-.06),2.),.09)
G(hn(p,vec3(-.90,.14,.0),vec3(-1.30,.26,.04),.080,.007),smoothstep(-.98,-1.14,p.x),.09)`,
    heart: ['-.46,0.,.24', 3.6],
    scale: 1.1,
  },
  snare: {
    shape: `{vec2 c=vec2(-.06,0.),q=p.xy-c;float a=atan(q.y,q.x),l=length(q),g=.3927,i=clamp(floor(a/g),1.,7.),b=a-(i+.5)*g,r;vec3 v=vec3(l*cos(b),l*sin(b),p.z);
m=vec4(lm(p,c,.84,.60,3.3,vec4(.150,.190,.0,.0),3.),0.,0.,0.);L(max(length(vec3(v.xy-vec2(.76,0.),v.z-.13))-.090-.022*sin(i*2.7),.72-a),.04)G(hn(v,vec3(.92,0,.0),vec3(1.24+.07*sin(i*2.1),.05,.05),.075,.006),smoothstep(1.02,1.14,l),.07)
F(el(p-vec3(-.06,0,.0),vec3(.25,.22,.19)),.06)r=.040-.018*sin(clamp((l-.15)/.6,0.,1.)*3.1416);F((length(vec2(v.y-.05*sin(l*11.+i*2.),v.z+.04))-r)*.8+max(max(l-.80,.60-a),0.),.08)}
L(length(p-vec3(-.06,0,.13))-.140,.05)G(lm(p,vec2(.62,.04),.54,1.85,.06,vec4(.150,.008,.0,.0),1.),smoothstep(.82,1.02,p.x),.10)G(lm(p,vec2(.58,.14),.32,1.7,.0,vec4(.070,.007,.05,.02),1.),smoothstep(.70,.86,p.x),.06)
Y(vec3(.52,.72,.150),.042)Y(vec3(.40,.80,.150),.030)`,
    heart: ['-.06,0.,.20', 1.9],
    scale: 1.15,
    light: ['.70,.28,1.', '.40,.05,.95'],
  },
  warden: {
    shape: `p.x+=.06;{float l=length(p.xy*vec2(.94,1.)),a=atan(p.y,p.x),g=.5236,i=floor(a/g),b=a-(i+.5)*g,f=fract(l*4.4+.25*n3(p*3.));vec3 v=vec3(length(p.xy)*cos(b),length(p.xy)*sin(b),p.z);
m=vec4(el(p-vec3(0,0,-.08),vec3(.92,.80,.40))+.030*smoothstep(0.,1.,f)*smoothstep(1.,.88,f)*smoothstep(.30,.38,l)-.018*cos(a*12.)*l,0.,0.,0.);
G(hn(v,vec3(.74,0,-.06),vec3(1.10+.08*sin(i*2.4+1.),.10,-.04),.115,.008),smoothstep(.96,1.08,v.x),.09)L(length(v-vec3(.60,0,.19))-.062-.018*sin(i*3.1),.035)G(hn(v,vec3(.46,0,.24),vec3(.20,0,.44),.050,.008),smoothstep(.42,.28,v.x),.05)}
L(length(p-vec3(0,0,.17))-.215,.06)F(el(p-vec3(.94,0,-.03),vec3(.27,.18,.14)),.10)Y(vec3(1.08,.095,.065),.038)Y(vec3(1.00,.130,.065),.026)G(lm(p,vec2(1.18,-.04),.20,2.2,.3,vec4(.055,.007,-.04,-.05),1.),smoothstep(1.10,1.22,p.x),.05)`,
    heart: ['0.,0.,.28', 2],
    scale: 1.3,
    light: ['.20,.52,1.', '.05,.20,1.'],
  },
  sentinel: {
    shape: `m=vec4(bd(p,-1.12,.34,.27,.24,.62,.16,.18),0.,0.,0.);F(el(p-vec3(.06,.12,.0),vec3(.42,.29,.24)),.14)F(el(p-vec3(.56,0,.02),vec3(.33,.19,.16)),.12)G(hn(p,vec3(.58,.08,.08),vec3(.12,.34,.27),.080,.010),.9,.08)
G(hn(p,vec3(.62,0,.04),vec3(1.42,0,.03),.125,.022),smoothstep(.74,.90,p.x),.08)L(length((p-vec3(.86,0,.115))*vec3(.38,1.,1.))-.046,.025)L(length(p-vec3(.06,0,.14))-.170,.06)L(length(p-vec3(-.28,.10,.14))-.085,.045)L(length(p-vec3(-.50,.07,.13))-.062,.04)
Y(vec3(.70,.115,.125),.040)Y(vec3(.61,.150,.125),.030)Y(vec3(.53,.175,.120),.022)
X(wg(p,vec2(.06,.14),1.16,1.78,2.92,5.,.02),1.,.05)G(lm(p,vec2(-.54,.06),.98,.28,1.68,vec4(.105,.012,.05,.04),2.),smoothstep(-.36,-.66,p.x),.08)
F(lm(p,vec2(.44,.52),.38,3.6,1.8,vec4(.095,.060,-.02,.04),1.),.09)G(lm(p,vec2(.46,.44),.46,1.65,.10,vec4(.064,.007,.04,.0),1.),smoothstep(.62,.84,p.x),.06)
F(lm(p,vec2(-.70,.56),.48,5.1,3.4,vec4(.064,.007,-.05,-.02),2.5),.09)F(hn(p,vec3(-.95,.05,.0),vec3(-1.40,.12,.05),.075,.007),.09)
{float i=clamp(floor((p.x+.60)/.19+.5),-2.,1.);vec3 q=p-vec3(-.60+.19*i,0,.17);G(hn(q,vec3(.04,0,-.02),vec3(-.09,0,.12),.038,.005),.95,.05)}`,
    heart: ['.06,0.,.20', 2.8],
    scale: 1.5,
  },
  carrier: {
    shape: `m=vec4(bd(p,-1.10,.50,.40,.28,.60,.15,.14),0,0,0);F(el(p-vec3(.10,.16,.0),vec3(.52,.34,.26)),.16)
F(el(p-vec3(.72,0,.0),vec3(.36,.20,.17)),.14)G(hn(p,vec3(.80,.08,.08),vec3(.34,.34,.28),.085,.012),.9,.08)G(hn(p,vec3(.70,.0,.12),vec3(.40,.0,.30),.06,.010),.9,.07)
L(length(p-vec3(.04,0,.14))-.205,.07){vec3 q=p-vec3(-.34,.17,.17);L(length(q)-.115,.05)L(length(q-vec3(-.24,.02,-.03))-.095,.05)L(length(q-vec3(-.43,-.02,-.05))-.072,.05)L(length(q-vec3(-.10,.13,-.06))-.062,.045)L(length(q-vec3(.62,.12,-.02))-.060,.045)}
Y(vec3(.86,.11,.125),.036)Y(vec3(.78,.150,.13),.030)Y(vec3(.70,.175,.13),.024)
G(lm(p,vec2(1.02,-.05),.25,2.2,.2,vec4(.065,.008,-.02,-.04),1.),smoothstep(.96,1.12,p.x),.06)G(lm(p,vec2(.90,-.02),.16,1.9,.3,vec4(.04,.006,-.07,-.07),1.),.8,.05)
X(wg(p,vec2(.06,.20),1.10,1.72,2.90,5.,.02),1.,.06)G(lm(p,vec2(-.50,.10),.98,.30,1.72,vec4(.110,.014,.05,.04),2.),smoothstep(-.30,-.62,p.x),.08)
F(lm(p,vec2(.50,.58),.44,3.5,1.75,vec4(.10,.060,-.02,.05),1.),.10)G(lm(p,vec2(.52,.52),.50,1.60,.15,vec4(.062,.007,.05,.0),1.),smoothstep(.66,.88,p.x),.06)
F(lm(p,vec2(-.72,.66),.50,5.1,3.5,vec4(.075,.008,-.05,-.02),2.5),.10)F(lm(p,vec2(-1.14,-.20),.46,1.35,2.6,vec4(.060,.006,-.03,.0),2.),.09)
{float i=clamp(floor((p.x+.55)/.19+.5),-2.,2.);vec3 q=p-vec3(-.55+.19*i,0,.20);G(hn(q,vec3(.04,0,-.02),vec3(-.09,0,.14-.015*abs(i)),.040,.005),.95,.05)}`,
    heart: ['.02,0.,.24', 2.4],
    scale: 2,
  },
  mine: {
    shape: `p=o;float l=length(p.xy),a=atan(p.y,p.x),g=.7854,i=floor(a/g),b=a-(i+.5)*g;vec3 v=vec3(l*cos(b),l*sin(b),p.z);m=vec4(length(p)-.50,0.,0.,0.);
L(length(p-vec3(0,0,.24))-.36,.08)G(hn(v,vec3(.40,0,.0),vec3(1.05+.12*sin(i*2.3),.08,.08),.150,.010),smoothstep(.62,.84,l),.10)G(hn(v,vec3(.52,0,.16),vec3(.20,0,.60),.090,.014),smoothstep(.50,.34,l),.08)`,
    heart: ['0.,0.,.5', 1.6],
    scale: 1,
    light: ['C*C*1.1', 'C*C*C*.8'],
  },
  nest: {
    shape: `p=o;float l=length(p.xy),a=atan(p.y,p.x),g,b;vec3 q;m=vec4((length(p*vec3(1.,1.,1.5))-.72-.10*sin(a*3.+1.)-.07*sin(a*5.)-.12*n3(p*3.4+2.))*.6,0.,0.,0.);
m.x=max(m.x,-(length((p-vec3(.02,0,.50))*vec3(1.,1.1,1.))-.37)*.9);
L(length(p-vec3(0,0,.0))-.24,.06)F(length(vec2(length((p.xy-vec2(.02,0.))*vec2(1.,1.1))-.39,p.z-.33))-.060-.014*sin(a*9.),.08)
g=.3696;for(int k=0;k<2;k++){float f=float(k),i=floor(a/g+.5*f);b=a+.5*f*g-(i+.5)*g;q=vec3(l*cos(b),l*sin(b),p.z);G(hn(q,vec3(.40-.07*f,0,.34-.10*f),vec3(.15+.05*sin(i*2.6)-.02*f,.02,.40-.16*f),.042,.006),smoothstep(.36,.27,l),.03)}
for(int k=0;k<2;k++){float f=float(k),g=.6283,t=a+(.62-.10*f)*max(l-.55,0.)+.16*sin(l*8.+f*.6)*smoothstep(.6,1.,l)+f*.3142,i=floor(t/g),z=1.24+.22*h1(i+3.+f*9.);b=t-(i+.5)*g;float o=clamp((l-.5)/(z-.5),0.,1.);
F((length(vec2(l*sin(b),p.z+.02+.12*f-.10*o))-mix(.130,.009,pow(o,.8))*(1.+.10*sin(l*40.)))*.55+max(l-z,0.)*.8,.08)}
${EYES.nest.map(([x, y, z, r]) => `E(${vec3(x, y, z)},${r.toFixed(3)})`).join('')}Y(vec3(0.66,0.06,0.375),.045)Y(vec3(-0.64,0.18,0.355),.048)Y(vec3(-0.08,-0.66,0.345),.042)Y(vec3(0.40,0.50,0.395),.040)Y(vec3(0.10,0.60,0.405),.055)
L(length(p-vec3(.48,-.44,.22))-.140,.05)L(length(p-vec3(.66,-.30,.16))-.090,.05)L(length(p-vec3(.30,-.58,.20))-.085,.05)L(length(p-vec3(-.62,-.22,.20))-.120,.05)L(length(p-vec3(-.62,-.42,.13))-.080,.05)L(length(p-vec3(-.20,.62,.22))-.100,.05)`,
    heart: ['0.,0.,.30', 1.6],
    scale: 2.2,
  },
} satisfies Record<string, Body>;

export type HiveKind = keyof typeof HIVE | HunterKind;

/** A hunter is a common creature with more to it. */
function bodyOf(kind: HiveKind): Body {
  if (kind in HIVE) return HIVE[kind as keyof typeof HIVE];
  const [, look, scar] = kind.split('_') as [string, HunterLook, string?];
  const { like, more, light, scar: at } = HUNTERS[look];
  return { ...HIVE[like], shape: HIVE[like].shape + more + (scar ? scarShape(at) : ''), scale: 1.9, light };
}

export const SURFACE = `
float ve(vec3 p){return 1.-abs(2.*n3(p+.5*n3(p*2.1))-1.);}
float hg(vec3 p){float a=n3(p*vec3(13.,20.,20.)*DS),b=ve(p*5.5*DS);return .012*smoothstep(.75,1.,b)-.008*a-.004*n3(p*46.*DS)-.010*(1.-abs(2.*n3(p*vec3(5.,15.,11.)*DS+7.)-1.));}
void main(){vec2 u=(gl_FragCoord.xy*2.-R)/R.y*Q;float ca=cos(V.x),sa=sin(V.x),ct=cos(V.y),st=sin(V.y);mat3 M=mat3(ca,-sa,0,sa,ca,0,0,0,1)*mat3(1,0,0,0,ct,st,0,-st,ct);
vec3 ro=M*vec3(u,3.),rd=M*vec3(0,0,-1),L=M*normalize(vec3(-.55,.62,.50)),L2=M*normalize(vec3(.75,-.55,.25));
float far=3.7+1.4*abs(st),t=3.-.85-1.4*abs(st),mn=9.,px=FW,gh=0.;vec4 m;bool hit=false;for(int i=0;i<90;i++){m=map(ro+rd*t);mn=min(mn,m.x);gh=max(gh,m.z*exp(-max(m.x,0.)*12.));if(m.x<.003){hit=true;break;}t+=m.x*.9;if(t>far)break;}
if(!hit){float k=gh*.45*smoothstep(Q,Q*.8,length(u)),a=smoothstep(px*1.3,0.,mn)*.8;gl_FragColor=mix(vec4(mix(RED,HOT,k)*k,k*.3),vec4(.26,.04,.06,1.),a);return;}
vec3 p=ro+rd*t,n,q=vec3(p.x,abs(p.y),p.z);{vec2 k=vec2(1,-1)*max(.004,px*.35);n=normalize(k.xyy*map(p+k.xyy).x+k.yyx*map(p+k.yyx).x+k.yxy*map(p+k.yxy).x+k.xxx*map(p+k.xxx).x);}
float ao=clamp(.15+.85*(map(p+n*.07).x*6.5+map(p+n*.22).x*2.4),0.,1.),thin=1.-clamp(-map(p-n*.10).x*11.,0.,1.);
float sh=1.,s=.03;vec3 so=p+n*.015;if(dot(n,L)>0.)for(int i=0;i<14;i++){float d=map(so+L*s).x;sh=min(sh,d*9./s);s+=clamp(d,.025,.11);if(sh<.02||so.z+L.z*s>.75)break;}sh=clamp(sh,0.,1.);
float fine=smoothstep(.040,.014,px),nv0=max(dot(n,-rd),0.),bone=smoothstep(.35,.8,m.y),glow=smoothstep(.45,.95,m.z),skin=smoothstep(.4,.9,m.w),core=1./(1.+pow(distance(q,CORE)*CR,2.));
{float k=max(.004,px*.5),h=hg(p);vec3 d=vec3(hg(p+vec3(k,0,0)),hg(p+vec3(0,k,0)),hg(p+vec3(0,0,k)))-h;d-=n*dot(d,n);n=normalize(n-d/k*.75*fine*(1.-.7*bone)*(1.-glow)*(1.-.5*skin));}
float mo=fd(p*vec3(2.6,3.6,3.)+5.),vf=ve(p*5.5*DS),vn=smoothstep(.80,.97,vf),vg=smoothstep(.91,.985,vf)+.35*smoothstep(.70,.95,vf),v2=smoothstep(.86,.98,ve(p*11.*DS+3.)),nv=max(dot(n,-rd),0.);
vec3 b=mix(vec3(.016,.007,.016),vec3(.092,.013,.018),smoothstep(.30,.68,mo));b=mix(b,vec3(.085,.035,.060),smoothstep(.55,.75,fd(p*3.1+20.))*.6);b*=.75+.5*n3(p*30.*DS);b=mix(b,vec3(.055,.012,.040),vn*.6);
b=mix(b,mix(vec3(.030,.008,.018),vec3(.105,.014,.016),mo),skin);b=mix(b,mix(vec3(.05,.028,.028),vec3(.25,.185,.135),n3(p*vec3(8.,24.,24.))*.5+.5*mo),bone);
vec3 e=mix(RED,HOT,core)*(vg*1.15+v2*.18)*smoothstep(.14,.75,core)*(1.-bone);
e+=(1.-skin*.0)*glow*mix(RED*.45,HOT*mix(HOT,vec3(1.),.35)*1.35,smoothstep(.30,.62,fd(p*7.)))*(.25+.85*nv0)*(1.-.55*v2);e+=skin*RED*(.015+.14*vn);b=mix(b,vec3(.07,.02,.02),glow);
{float slit=smoothstep(-.1,-.6,m.z);b*=1.-.97*slit;e*=1.-slit;glow=max(glow,slit);}
float d=max(dot(n,L),0.)*sh,wr=max(dot(n,L)*.6+.4,0.)*mix(1.,sh,.6),d2=max(dot(n,L2),0.);vec3 H=normalize(L-rd);
vec3 c=b*(d*vec3(2.8,2.5,2.3)+vec3(.50,.44,.60)*(.35+.65*nv)*ao*.95+d2*vec3(.95,.45,.85)*ao*1.4);
c+=vec3(.40,.030,.020)*thin*wr*ao*(1.-bone)*(1.-glow)*(.16+.20*skin);
c+=(pow(max(dot(n,H),0.),70.)*.55+pow(max(dot(n,H),0.),14.)*.07)*d*(1.-.4*bone)*vec3(1.,.88,.85);
c+=b*HOT*core*ao*3.*(1.-glow)+pow(1.-nv,3.)*vec3(.24,.06,.13)*ao*(.3+.7*max(dot(n,L)+.35,0.));
gl_FragColor=vec4(tone(c+e),1.)*mix(1.,.90,skin);}
`;

export const isHive = (kind: string): kind is HiveKind => kind in HIVE || HUNTER_KINDS.includes(kind as HunterKind);

/** The shape and surface of a creature of the Hive, to follow the object shader's helpers. */
export function hiveSource(kind: HiveKind): string {
  const body = bodyOf(kind);
  const [hot, red] = body.light ?? ['1.,.30,.05', '1.,.08,.05'];
  return `#define HOT vec3(${hot})
#define RED vec3(${red})
#define CORE vec3(${body.heart[0]})
#define CR ${body.heart[1].toFixed(2)}
#define DS ${body.scale.toFixed(2)}
#define FW (2.*Q/R.y)
${HELPERS}vec4 map(vec3 p){vec3 w=p;p+=vec3(.030*sin(w.y*5.+w.x*2.+1.),.034*sin(w.x*4.3+.6)+.012*sin(w.x*11.),.02*sin(w.x*7.+w.y*4.));vec3 o=p;p.y=abs(p.y);vec4 m;
${body.shape}
return m;}
${SURFACE}`;
}
