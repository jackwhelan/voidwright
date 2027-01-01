/**
 * The ships, called Ironclads: thick sloped armour in rising steps, with a split bow and a citadel.
 * Each has a shape and a surface of its own, and takes the same inputs as the other objects in shaders.ts.
 * Nose along +x, about 2.6 units long.
 */
import { HULLS, MODULES } from '../../sim-core/catalog';
import type { HullId } from '../../sim-core/types';

export type ShipKind = 'vesper' | 'kestrel' | 'aegis' | 'meridian' | 'freighter' | 'halberd' | 'auger' | 'rampart' | 'caravan' | 'monolith' | 'haven' | 'leviathan';

// Materials: 0 armour, 1 dark underlayer, 3 engine, 5 decks with windows (5.5 has none), 6 cargo in the accent colour, 7 closed hatch, 8 tank, 9 fitted armour
/** B is a tapered block from x0 to x1 with chamfered edges, k cuts a corner off it, RB is one with round corners (e) and edges (r). */
const HELPERS = `
float B(vec3 p,float x0,float x1,float w0,float w1,float z0,float z1,float c){float s=(w1-w0)/(x1-x0),d=(abs(p.y)-w0-s*(p.x-x0))/sqrt(1.+s*s);d=max(d,max(p.x-x1,x0-p.x));float v=max(p.z-z1,z0-p.z);return max(max(d,v),(d+v+c)*.7071);}
float RB(vec3 p,float x0,float x1,float w0,float w1,float h,float e,float r){float s=(w1-w0)/(x1-x0);vec2 a=vec2(abs(p.x-(x0+x1)*.5)-(x1-x0)*.5,(abs(p.y)-w0-s*(p.x-x0))/sqrt(1.+s*s))+e;float d=length(max(a,0.))+min(max(a.x,a.y),0.)-e;a=vec2(d,abs(p.z)-h)+r;return length(max(a,0.))+min(max(a.x,a.y),0.)-r;}
float k(float d,vec3 p,vec2 a,vec2 b,float z1,float c){vec2 e=normalize(b-a);float h=dot(vec2(p.x,abs(p.y))-a,vec2(e.y,-e.x));return max(max(d,h),(h+p.z-z1+c)*.7071);}
vec2 noz(vec2 m,vec3 p,float x,float w,float h){m=U(m,vec2(B(p,x,x+.3,w,w+.03,-h,h,.05),1.));return U(m,vec2(B(p,x-.012,x+.1,w-.04,w-.04,-h+.04,h-.04,.03),3.));}
// What each mount (FM) and bay (FB) carries, from MOUNT_LOOKS and BAY_LOOKS. Shapes are mirrored, so S picks a side: port first.
// Everything that differs comes in as numbers, because choices in here would cost time for every step of every pixel.
uniform vec4 FM[NM];uniform vec4 FB[NB];
#define S(a,b) (w.y>0.?a:b)
// A mount of size s: a ring, and on it a turret with one or two barrels, t.x apart, t.y and t.z wide and t.w long. A negative t.z makes the tip glow, and no length leaves the ring empty.
vec2 mnt(vec2 m,vec3 p,float s,vec4 t){p/=s;float r=length(p.xy),no=step(t.w,0.)*9.;m=U(m,vec2(max(abs(r-.118)-.02,abs(p.z)-.022)*s,5.5));m=U(m,vec2(max(r-.10,abs(p.z)-.008)*s,1.));
m=U(m,vec2(B(p,-.13,.11,.105,.075,-.1,.095,.045)*s+no,5.5));p.y=abs(p.y)-t.x;float l=abs(t.z);
m=U(m,vec2(B(p,.05,t.w,t.y,l,.0,.035+t.y,.012)*s+no,1.));return U(m,vec2(B(p,t.w-.01,t.w+.02,.026,.026,.015,.055,.0)*s+no+step(0.,t.z)*9.,3.));}
// A bay of half size a: a hatch in a frame, and in it a block of material t.x, with corners t.y and edges t.z, t.w of h high.
vec2 bay(vec2 m,vec3 p,vec2 a,float h,vec4 t){float d=B(p,-a.x,a.x,a.y,a.y,-.03,.016,.008);m=U(m,vec2(max(d,-B(p,-a.x+.022,a.x-.022,a.y-.022,a.y-.022,-1.,1.,0.)),5.5));a-=.026;h*=t.w;
return U(m,vec2(RB(p,-a.x,a.x,a.y,a.y,h,min(a.x,a.y)*t.y,min(h,t.z)),t.x));}
`;

/** For the big ships: mini is a small ship parked on a deck, bat is a battery, whose barrels take the same numbers as a mount's, and hou is a row of small deck houses from x0 to x1. */
const HEAVY_HELPERS = `
vec2 mini(vec2 m,vec3 p,float s){p/=s;p.y=abs(p.y);float d=B(p,-1.,1.1,.42,.16,.02,.24,.08);d=min(d,B(p,-.9,.3,.66,.50,.02,.16,.06));m=U(m,vec2(d*s,9.));m=U(m,vec2(B(p,-.6,.1,.18,.12,.2,.36,.05)*s,5.));return U(m,vec2(B(p,-1.15,-.98,.34,.34,.05,.2,.02)*s,3.));}
vec2 bat(vec2 m,vec3 p,float s,vec4 t){p/=s;float r=length(p.xy)-.150,no=step(t.w,0.)*9.;m=U(m,vec2(max(max(r,abs(p.z)-.03),-r-.045)*s,5.5));m=U(m,vec2(max(r,abs(p.z)-.012)*s,1.));
m=U(m,vec2(B(p,-.135,.125,.125,.080,.0,.115,.045)*s+no,9.));m=U(m,vec2(B(p,-.10,.0,.05,.04,.1,.145,.02)*s+no,5.5));
p.y=abs(p.y);p.y=min(p.y,abs(p.y-t.x*1.24));float l=abs(t.z)*.8;
m=U(m,vec2(B(p,.08,t.w+.05,t.y*.8,l,.040,.075+t.y*.5,.008)*s+no,1.));return U(m,vec2(B(p,t.w+.04,t.w+.07,.028,.028,.045,.085,.0)*s+no+step(0.,t.z)*9.,3.));}
vec2 hou(vec2 m,vec3 p,float x0,float x1,float pitch,float w,float h){float i=clamp(floor((p.x-x0)/pitch),0.,floor((x1-x0)/pitch)-1.),r=h1(i*7.3+x0*31.);p.x-=x0+(i+.5)*pitch;return U(m,vec2(B(p,-pitch*.36,pitch*.36,w*(.6+.4*r),w*(.6+.4*r),-.05,h*(.45+.55*h1(i*3.1+x0)),.012),5.));}
`;

/** What the shader below draws. A battery is no ship, but it is made of the same plates. */
type DrawnKind = ShipKind | 'battery';

interface Hull {
  shape: string;
  /** Sets ac (accent paint), mk (pale markings), wi (windows) and lt (running lights) at q, which is mirrored. */
  paint: string;
  /** Where an engine is, for its light. It is mirrored too. */
  engine: string;
  /** Size of the plates. Finer plates make a bigger ship. */
  scale: number;
  /** Windows in a unit of length, 30 unless given. */
  windows?: number;
  /** Uses the helpers for big ships. */
  heavy?: boolean;
}

const SHIPS: Record<DrawnKind, Hull> = {
  vesper: {
    shape: `float z=.16-.07*max(p.x-.2,0.),d=B(p,-.95,1.10,.38,.25,-.22,z,.10);d=k(d,p,vec2(1.10,.17),vec2(.96,.27),z,.09);d=max(d,-B(p,.66,1.4,.06,.09,-1.,1.,0.));m=vec2(d,0.);m=U(m,vec2(B(p,.4,.92,.13,.13,-.14,.02,.02),1.));
d=B(p,-.86,.42,.58,.55,-.19,.08,.08);d=k(d,p,vec2(.42,.28),vec2(.06,.56),.08,.08);m=U(m,vec2(d,0.));d=B(p,-.72,.16,.45,.40,0.,.19,.07);m=U(m,vec2(d,0.));
m=U(m,vec2(B(p,-1.10,-.74,.40,.47,-.24,.22,.08),0.));m=U(m,vec2(B(p,-.62,.30,.23,.14,.05,.28,.06),0.));m=U(m,vec2(B(p,-.50,-.08,.15,.11,.2,.40,.05),5.));m=noz(m,p-vec3(0,.235,0),-1.25,.20,.16);
m=mnt(m,w-vec3(.50,0.,.142),.85,FM[0]);m=mnt(m,w-vec3(-.92,0.,.22),.85,FM[1]);m=bay(m,p-vec3(-.30,.325,.19),vec2(.25,.085),.05,S(FB[0],FB[1]));`,
    paint: `ac=bd(q.x+q.y*.4,.58,.67);wi=max(ws(q,-.55,.45,.31),ws(q,-.7,.0,.49));mk=bd(q.x,-1.0,-.82)*bd(q.y,.30,.33);lt=li(q,vec2(.0,.53))+li(q,vec2(1.02,.17));`,
    engine: 'vec3(-1.22,.21,0.)',
    scale: 1,
  },
  aegis: {
    shape: `float z=.20-.10*max(p.x-.4,0.),d=B(p,-1.0,1.08,.46,.36,-.26,z,.11);d=k(d,p,vec2(1.08,.24),vec2(.88,.40),z,.10);d=max(d,-B(p,.60,1.4,.10,.15,-1.,1.,0.));m=vec2(d,0.);m=U(m,vec2(B(p,.3,.88,.2,.2,-.18,.03,.02),1.));
d=B(p,-.62,.72,.86,.80,-.21,.10,.09);d=k(d,p,vec2(.72,.38),vec2(.30,.82),.10,.09);d=k(d,p,vec2(-.38,.86),vec2(-.62,.62),.10,.09);m=U(m,vec2(d,0.));d=B(p,-.50,.46,.68,.62,0.,.20,.07);d=k(d,p,vec2(.46,.34),vec2(.20,.62),.20,.07);m=U(m,vec2(d,0.));
m=U(m,vec2(B(p,-1.14,-.72,.58,.64,-.24,.23,.09),0.));m=U(m,vec2(B(p,-.80,.34,.31,.22,.1,.32,.07),0.));m=U(m,vec2(B(p,-.62,-.14,.20,.14,.25,.45,.05),5.));m=U(m,vec2(B(p,-.50,-.28,.10,.08,.4,.55,.03),5.));
m=noz(m,p-vec3(0,.38,0),-1.24,.19,.15);m=noz(m,p,-1.22,.13,.15);
m=mnt(m,p-vec3(.17,.49,.20),1.05,S(FM[0],FM[1]));m=mnt(m,p-vec3(-.93,.40,.23),.9,S(FM[2],FM[3]));m=bay(m,p-vec3(-.25,.49,.20),vec2(.20,.13),.06,S(FB[0],FB[1]));m=bay(m,w-vec3(-.96,0.,.23),vec2(.15,.20),.06,FB[2]);`,
    paint: `ac=bd(q.x+q.y*.95,.99,1.07)*step(.36,q.y);wi=max(ws(q,-.75,.3,.38),ws(q,-.45,.1,.75));mk=bd(q.x,-.28,-.08)*bd(q.y,.56,.60);lt=li(q,vec2(.24,.77))+li(q,vec2(1.0,.24))+li(q,vec2(-.50,.70));`,
    engine: 'vec3(-1.22,.40,0.)',
    scale: 1.35,
  },
  kestrel: {
    shape: `float d=B(p,-1.0,.60,.74,.72,-.26,.15,.10);d=k(d,p,vec2(.60,.56),vec2(.42,.74),.15,.10);m=vec2(d,0.);vec3 q=p-vec3(0,.43,0);d=B(q,.10,1.10,.25,.19,-.24,.22-.12*max(p.x-.5,0.),.09);d=k(d,q,vec2(1.10,.02),vec2(.86,.215),.17,.08);d=max(d,dot(p.xy-vec2(1.10,.32),normalize(vec2(.7,-1.))));m=U(m,vec2(d,0.));
m=U(m,vec2(B(p,.3,.86,.3,.3,-.22,-.04,.02),1.));m=U(m,vec2(B(p,.60,.64,.17,.17,-.1,.0,.01),3.));q=p-vec3(0,.50,0);d=B(q,-.84,.06,.17,.17,0.,.23,.07);m=U(m,vec2(d,0.));
m=U(m,vec2(B(p,-.86,.34,.26,.22,.0,.27,.06),0.));m=U(m,vec2(B(p,.0,.32,.20,.15,.2,.41,.05),5.));m=U(m,vec2(B(p,-1.12,-.86,.50,.56,-.23,.22,.07),0.));m=noz(m,p-vec3(0,.26,0),-1.21,.19,.14);
m=mnt(m,p-vec3(.56,.43,.213),.95,S(FM[0],FM[1]));m=mnt(m,w-vec3(-.28,0.,.27),.95,FM[2]);m=bay(m,p-vec3(-.60,.50,.23),vec2(.19,.135),.07,S(FB[2],FB[3]));m=bay(m,p-vec3(-.19,.50,.23),vec2(.19,.135),.07,S(FB[0],FB[1]));m=bay(m,w-vec3(-.70,0.,.27),vec2(.14,.18),.05,FB[4]);`,
    paint: `ac=bd(q.x,.70,.78)*step(.2,q.y);wi=max(ws(q,-.75,.2,.30),ws(q,-.8,.3,.68));mk=0.;lt=li(q,vec2(1.03,.44))+li(q,vec2(-.90,.66));`,
    engine: 'vec3(-1.22,.26,0.)',
    scale: 1.1,
  },
  meridian: {
    shape: `float z=.13-.04*max(p.x-.3,0.),d=B(p,-1.0,1.36,.22,.16,-.24,z,.07);d=k(d,p,vec2(1.36,.09),vec2(1.24,.18),z,.07);d=max(d,-B(p,1.06,1.5,.035,.05,-1.,1.,0.));m=vec2(d,0.);m=U(m,vec2(B(p,.9,1.26,.08,.08,-.14,.0,.02),1.));
d=B(p,-1.0,.66,.33,.28,-.22,.10,.07);d=k(d,p,vec2(.66,.20),vec2(.50,.30),.10,.07);m=U(m,vec2(d,0.));d=B(p,-1.0,.06,.44,.38,-.20,.13,.08);d=k(d,p,vec2(.06,.28),vec2(-.10,.41),.13,.08);m=U(m,vec2(d,0.));
m=U(m,vec2(B(p,-1.16,-.70,.44,.50,-.25,.20,.08),0.));m=U(m,vec2(B(p,-.86,.86,.17,.10,.05,.22,.05),0.));m=U(m,vec2(B(p,-.74,-.14,.14,.10,.2,.35,.05),5.));m=U(m,vec2(B(p,-.62,-.36,.08,.06,.3,.45,.03),5.));m=U(m,vec2(B(p,.40,.72,.085,.06,.2,.31,.03),5.));m=noz(m,p-vec3(0,.22,0),-1.25,.17,.13);
m=mnt(m,w-vec3(.98,0.,.103),.75,FM[0]);m=mnt(m,p-vec3(-.92,.34,.20),.75,S(FM[1],FM[2]));m=bay(m,p-vec3(.32,.235,.10),vec2(.22,.06),.06,S(FB[0],FB[1]));m=bay(m,p-vec3(-.36,.285,.13),vec2(.26,.085),.06,S(FB[2],FB[3]));m=bay(m,w-vec3(-.98,0.,.20),vec2(.13,.16),.05,FB[4]);`,
    paint: `ac=bd(q.x,.88,.95)+bd(q.x,-.68,-.62)*step(.24,q.y);wi=max(max(ws(q,-.6,1.05,.185),ws(q,-.6,.42,.30)),ws(q,-.65,-.15,.405));mk=bd(q.x,-1.08,-.9)*bd(q.y,.30,.33);lt=li(q,vec2(1.28,.10))+li(q,vec2(-.02,.36));`,
    engine: 'vec3(-1.25,.22,0.)',
    scale: 1.45,
  },
  freighter: {
    shape: `float d=B(p,-1.0,.98,.44,.44,-.24,.10,.08);m=vec2(d,1.);float i=clamp(floor((p.x+.68)/.41+.5),0.,3.),x=p.x+.68-i*.41;d=B(vec3(x,p.y,p.z),-.19,.19,.50,.50,-.22,.21,.10);d=max(d,-B(p,-2.,2.,.05,.05,.15,1.,0.));m=U(m,vec2(d,0.));
m=bay(m,vec3(x,p.y-.26,p.z-.21),vec2(.135,.155),.07,i>2.?S(FB[0],FB[1]):i>1.?S(FB[2],FB[3]):i>0.?S(FB[4],FB[5]):S(FB[6],FB[7]));d=B(p,.80,1.30,.46,.30,-.24,.24-.12*max(p.x-.95,0.),.10);d=k(d,p,vec2(1.30,.16),vec2(1.08,.38),.2,.08);m=U(m,vec2(d,0.));m=U(m,vec2(B(p,.86,1.08,.24,.18,.15,.36,.05),5.));
m=U(m,vec2(B(p,-1.24,-.88,.40,.48,-.24,.24,.08),0.));m=noz(m,p-vec3(0,.20,0),-1.33,.15,.14);
m=mnt(m,p-vec3(-1.05,.29,.24),.95,S(FM[0],FM[1]));`,
    paint: `ac=bd(q.x,1.12,1.17);wi=0.;mk=0.;lt=li(q,vec2(1.2,.24))+li(q,vec2(-1.,.44));`,
    engine: 'vec3(-1.33,.20,0.)',
    scale: 1.2,
  },
  halberd: {
    shape: `float d=B(p,-1.0,.40,.32,.30,-.23,.15,.08);m=vec2(d,0.);
vec3 q=p-vec3(0,.185,0);d=B(q,.0,1.34,.155,.075,-.20,.15-.07*max(p.x-.5,0.),.07);d=k(d,q,vec2(1.34,-.03),vec2(1.12,.10),.12,.07);m=U(m,vec2(d,0.));
m=U(m,vec2(B(p,.3,1.02,.06,.05,-.10,.03,.02),1.));m=U(m,vec2(B(p,.98,1.02,.03,.03,-.06,.0,.01),3.));
d=B(p,-.30,.62,.60,.66,-.17,.09,.08);d=k(d,p,vec2(.62,.36),vec2(.44,.68),.09,.08);d=k(d,p,vec2(-.02,.62),vec2(-.30,.34),.09,.08);m=U(m,vec2(d,0.));
d=B(p,-.12,.44,.46,.50,.0,.18,.06);d=k(d,p,vec2(.44,.30),vec2(.32,.50),.18,.06);m=U(m,vec2(d,0.));
m=U(m,vec2(B(p,-1.14,-.62,.44,.50,-.25,.20,.08),0.));m=U(m,vec2(B(p,-.80,.26,.20,.14,.1,.27,.05),0.));m=U(m,vec2(B(p,-.52,-.04,.13,.09,.2,.40,.05),5.));m=U(m,vec2(B(p,-.42,-.20,.07,.05,.35,.48,.03),5.));
m=noz(m,p-vec3(0,.34,0),-1.26,.11,.15);m=noz(m,p-vec3(0,.09,0),-1.24,.09,.12);
m=mnt(m,p-vec3(.80,.19,.128),.72,S(FM[0],FM[1]));m=mnt(m,p-vec3(.20,.37,.18),.85,S(FM[2],FM[3]));m=mnt(m,w-vec3(-.71,0.,.27),.8,FM[4]);
m=bay(m,p-vec3(-.40,.27,.15),vec2(.14,.055),.05,S(FB[0],FB[1]));m=bay(m,p-vec3(-.86,.34,.20),vec2(.17,.09),.05,S(FB[2],FB[3]));m=bay(m,w-vec3(-1.02,0.,.20),vec2(.10,.14),.05,FB[4]);`,
    paint: `ac=bd(q.x-q.y*.5,.24,.30)*step(.30,q.y)*step(q.x,.62)+bd(q.x,1.08,1.13);wi=max(ws(q,-.5,.9,.265),ws(q,-.7,.2,.165));mk=bd(q.x,-.62,-.56)*bd(q.y,.16,.46);lt=li(q,vec2(1.27,.17))+li(q,vec2(.46,.62))+li(q,vec2(-1.05,.42));`,
    engine: 'vec3(-1.27,.25,0.)',
    scale: 1.7,
    windows: 42,
  },
  auger: {
    shape: `float d=B(p,-1.0,.50,.40,.34,-.25,.17,.10);d=k(d,p,vec2(.50,.16),vec2(.30,.36),.17,.09);m=vec2(d,0.);
m=U(m,vec2(B(p,-.72,.02,.62,.58,-.18,.10,.07),0.));m=U(m,vec2(B(p,-.46,-.10,.60,.60,-.1,.17,.04),0.));
vec3 q=p-vec3(0,.60,0);d=B(q,-.62,.62,.17,.15,-.17,.17,.07);m=U(m,vec2(d,0.));m=U(m,vec2(B(q,.52,.72,.12,.12,-.12,.12,.04),1.));
q.x-=.72;float r=length(q.yz),a=atan(q.z,q.y),R0=.165*(1.-clamp(q.x/.60,0.,1.));d=max((r-R0-.020*sin(a*2.+q.x*46.)*step(.0,q.x))*.55,-q.x);d=max(d,q.x-.60);m=U(m,vec2(d,9.));
m=U(m,vec2(max(abs(q.x+.03)-.018,abs(r-.150)-.03),3.));
m=U(m,vec2(B(p,.32,.60,.10,.08,-.12,.06,.03),1.));m=U(m,vec2(B(p,-.02,.36,.22,.15,.1,.32,.06),5.));m=U(m,vec2(B(p,.06,.22,.12,.09,.3,.41,.03),5.));
m=U(m,vec2(B(p,-1.13,-.80,.46,.52,-.25,.21,.08),0.));m=noz(m,p-vec3(0,.31,0),-1.26,.13,.15);m=noz(m,p-vec3(0,.06,0),-1.22,.07,.1);
m=mnt(m,p-vec3(.28,.60,.17),.85,S(FM[0],FM[1]));m=mnt(m,p-vec3(-.30,.60,.17),.80,S(FM[2],FM[3]));
m=bay(m,p-vec3(-.20,.17,.17),vec2(.16,.13),.09,S(FB[0],FB[1]));m=bay(m,p-vec3(-.56,.17,.17),vec2(.16,.13),.09,S(FB[2],FB[3]));m=bay(m,p-vec3(-.93,.22,.21),vec2(.13,.15),.07,S(FB[4],FB[5]));`,
    paint: `ac=bd(q.x,.44,.52)*step(.40,q.y)+bd(q.x,-.60,-.55)*step(.45,q.y);wi=max(ws(q,-.7,.3,.365),ws(q,-.55,.5,.70));mk=bd(fract((q.x+q.y)*9.),.0,.5)*bd(q.x,.02,.09)*step(.46,q.y);lt=li(q,vec2(.42,.12))+li(q,vec2(-1.0,.42))+li(q,vec2(-.55,.70));`,
    engine: 'vec3(-1.27,.24,0.)',
    scale: 1.7,
    windows: 42,
  },
  rampart: {
    shape: `float d=B(p,-1.05,.70,.40,.46,-.26,.16,.09);m=vec2(d,0.);
d=B(p,.36,1.16,.86,.70,-.30,.15,.12);d=k(d,p,vec2(1.16,.34),vec2(.86,.82),.15,.12);d=k(d,p,vec2(.60,.90),vec2(.36,.60),.15,.10);m=U(m,vec2(d,0.));
d=B(p,.50,1.04,.70,.56,.0,.23,.08);d=k(d,p,vec2(1.04,.26),vec2(.80,.64),.23,.08);d=max(d,-B(p,.4,1.3,.012,.012,.17,1.,0.));m=U(m,vec2(d,9.));
d=B(p,1.10,1.25,.36,.27,-.20,.05,.05);m=U(m,vec2(d,0.));
m=U(m,vec2(B(p,-.72,.30,.58,.50,-.20,.08,.07),0.));m=U(m,vec2(B(p,-1.17,-.70,.56,.62,-.27,.21,.09),0.));
m=U(m,vec2(B(p,-.98,.42,.25,.22,.1,.24,.05),0.));m=U(m,vec2(B(p,-.62,-.06,.19,.15,.2,.36,.04),5.));m=U(m,vec2(B(p,-.52,-.20,.12,.09,.32,.46,.03),5.));m=U(m,vec2(B(p,-.44,-.32,.07,.05,.44,.54,.02),5.));
m=hou(m,p-vec3(0,.50,.08),-.66,.30,.10,.045,.07);
m=noz(m,p-vec3(0,.43,0),-1.28,.13,.16);m=noz(m,p-vec3(0,.14,0),-1.27,.11,.16);
m=bat(m,w-vec3(.72,0.,.23),1.15,FM[0]);m=bat(m,w-vec3(.24,0.,.24),1.05,FM[1]);
m=bay(m,p-vec3(.16,.34,.16),vec2(.13,.07),.05,S(FB[0],FB[1]));m=bay(m,p-vec3(-.46,.33,.16),vec2(.15,.07),.05,S(FB[2],FB[3]));m=bay(m,p-vec3(-.94,.38,.21),vec2(.15,.12),.06,S(FB[4],FB[5]));`,
    paint: `ac=bd(q.x+q.y*.55,1.10,1.16)*step(.30,q.y)+bd(q.x,-.70,-.66)*step(.25,q.y);wi=max(max(ws(q,-.9,.35,.235),ws(q,-.65,.3,.43)),ws(q,.42,.62,.78));mk=bd(q.x,.44,.47)*bd(q.y,.30,.72);lt=li(q,vec2(1.02,.52))+li(q,vec2(.62,.82))+li(q,vec2(-1.08,.52))+li(q,vec2(-.68,.53));`,
    engine: 'vec3(-1.29,.30,0.)',
    scale: 2.5,
    windows: 70,
    heavy: true,
  },
  caravan: {
    shape: `float d=B(p,-1.0,.92,.16,.16,-.20,.16,.05);m=vec2(d,0.);m=U(m,vec2(B(p,-.86,.70,.44,.44,-.16,-.06,.03),1.));
float j=clamp(floor((p.x+.985)/.31+.5),0.,5.);vec3 q=vec3(p.x+.985-j*.31,p.y,p.z);m=U(m,vec2(B(q,-.022,.022,.51,.51,-.17,.10,.02),0.));m=U(m,vec2(B(p-vec3(0,.50,0),-1.0,.62,.022,.022,-.08,.05,.015),0.));
m=bay(m,p-vec3(.41,.335,-.02),vec2(.132,.150),.13,S(FB[0],FB[1]));m=bay(m,p-vec3(.10,.335,-.02),vec2(.132,.150),.13,S(FB[2],FB[3]));m=bay(m,p-vec3(-.21,.335,-.02),vec2(.132,.150),.13,S(FB[4],FB[5]));
m=bay(m,p-vec3(-.52,.335,-.02),vec2(.132,.150),.13,S(FB[6],FB[7]));m=bay(m,p-vec3(-.83,.335,-.02),vec2(.132,.150),.13,S(FB[8],FB[9]));
d=B(p,.66,1.20,.50,.36,-.25,.18-.08*max(p.x-.85,0.),.09);d=k(d,p,vec2(1.20,.16),vec2(1.00,.42),.18,.08);m=U(m,vec2(d,0.));m=U(m,vec2(B(p,1.12,1.28,.12,.09,-.12,.02,.03),1.));
m=U(m,vec2(B(p,.72,1.0,.30,.22,.1,.28,.04),5.));m=U(m,vec2(B(p,.78,.92,.18,.13,.25,.37,.03),5.));m=U(m,vec2(B(p,-.90,.50,.075,.075,.1,.215,.03),0.));m=hou(m,p-vec3(0,0,.21),-.55,.45,.10,.055,.06);
m=U(m,vec2(B(p,-1.19,-.96,.50,.56,-.25,.20,.08),0.));m=noz(m,p-vec3(0,.34,0),-1.29,.13,.15);m=noz(m,p-vec3(0,.09,0),-1.27,.09,.14);
m=bat(m,w-vec3(-1.04,0.,.20),.9,FM[0]);`,
    paint: `ac=bd(q.x,1.03,1.08)+bd(q.x,-1.12,-1.08)*step(.2,q.y);wi=max(ws(q,.7,1.02,.38),ws(q,-.95,.6,.12));mk=bd(q.x,.68,.705)*bd(q.y,.1,.44);lt=li(q,vec2(1.12,.26))+li(q,vec2(-1.02,.50))+li(q,vec2(.70,.46));`,
    engine: 'vec3(-1.30,.22,0.)',
    scale: 2.5,
    windows: 70,
    heavy: true,
  },
  monolith: {
    shape: `float d=B(p,-1.08,1.22,.44,.27,-.28,.11,.08);d=k(d,p,vec2(1.22,.12),vec2(1.02,.30),.11,.07);d=max(d,-B(p,1.02,1.5,.03,.05,-1.,1.,0.));m=vec2(d,0.);
m=U(m,vec2(B(p,1.0,1.32,.075,.05,-.20,-.02,.03),1.));
d=B(p,-.94,.82,.52,.36,-.20,.03,.05);m=U(m,vec2(d,0.));d=B(p,-.80,.30,.60,.52,-.16,.0,.04);d=k(d,p,vec2(.30,.40),vec2(.18,.54),.0,.04);m=U(m,vec2(d,0.));
m=U(m,vec2(B(p,-1.0,.92,.33,.19,.05,.17,.05),0.));m=U(m,vec2(B(p,-.80,.46,.27,.20,.1,.235,.04),0.));
d=B(p,-.46,.16,.24,.24,.15,.43,.03);d=max(d,-B(p,-.40,.10,.018,.018,.38,1.,0.));m=U(m,vec2(d,5.));m=U(m,vec2(B(p,-.52,.22,.13,.13,.15,.33,.03),5.));m=U(m,vec2(B(p,-.36,.06,.16,.16,.4,.52,.02),5.));m=U(m,vec2(B(p,-.24,-.08,.09,.09,.5,.60,.015),5.));
m=hou(m,p-vec3(0,.465,.02),-.84,.42,.075,.030,.06);m=hou(m,p-vec3(0,.555,.0),-.72,.14,.06,.018,.035);
m=U(m,vec2(B(p,-1.20,-.88,.50,.56,-.29,.16,.07),0.));m=noz(m,p-vec3(0,.43,0),-1.29,.085,.17);m=noz(m,p-vec3(0,.24,0),-1.30,.085,.17);m=noz(m,p-vec3(0,.05,0),-1.29,.075,.17);
m=bat(m,w-vec3(.76,0.,.17),.78,FM[0]);m=bat(m,w-vec3(.38,0.,.235),.78,FM[1]);vec3 q=w-vec3(-.68,0.,.235);q.x=-q.x;m=bat(m,q,.78,FM[2]);
q=p-vec3(0,.325,0);m=U(m,vec2(B(q,-.84,.70,.085,.085,-.1,.12,.03),0.));m=bay(m,q-vec3(.57,0.,.12),vec2(.11,.065),.05,S(FB[0],FB[1]));m=bay(m,q-vec3(.22,0.,.12),vec2(.11,.065),.05,S(FB[2],FB[3]));
m=bay(m,q-vec3(-.72,0.,.15),vec2(.12,.075),.05,S(FB[4],FB[5]));m=bay(m,q-vec3(-1.04,0.,.16),vec2(.11,.11),.06,S(FB[6],FB[7]));`,
    paint: `ac=bd(q.x,.96,.99)+bd(q.x+q.y*.4,-.60,-.57)*step(.34,q.y);wi=max(max(ws(q,-.95,.9,.345),ws(q,-.8,.7,.495)),ws(q,.1,1.05,.215));mk=bd(q.x,-.86,-.845)*bd(q.y,.30,.54);lt=li(q,vec2(1.13,.18))+li(q,vec2(.24,.44))+li(q,vec2(-.77,.57))+li(q,vec2(-1.14,.46))+li(q,vec2(.72,.35));`,
    engine: 'vec3(-1.30,.25,0.)',
    scale: 4,
    windows: 110,
    heavy: true,
  },
  haven: {
    shape: `vec3 q=p-vec3(0,.56,0);float d=B(q,-1.12,1.16,.22,.15,-.27,.14,.07);d=k(d,q,vec2(1.16,.02),vec2(.94,.16),.14,.07);m=vec2(d,0.);
m=U(m,vec2(B(q,1.05,1.30,.05,.04,-.15,-.03,.02),1.));m=U(m,vec2(B(q,-.86,.60,.27,.23,-.18,.04,.05),0.));m=U(m,vec2(B(q,-.90,.96,.14,.11,.1,.18,.04),0.));
m=U(m,vec2(B(p,-1.0,.74,.40,.40,-.20,-.02,.02),4.));m=U(m,vec2(B(p,.70,.90,.40,.30,-.18,-.05,.03),1.));
m=U(m,vec2(B(p,-1.12,-.74,.45,.45,-.25,.12,.06),0.));m=U(m,vec2(B(p,-1.04,-.82,.26,.22,.1,.24,.04),5.));m=U(m,vec2(B(p,-.80,-.725,.30,.30,-.02,.075,.01),1.));m=U(m,vec2(B(p,-.735,-.722,.28,.28,.055,.07,.0),3.));
m=U(m,vec2(B(q,-.60,-.26,.10,.09,.15,.32,.03),5.));m=hou(m,q-vec3(0,.215,.04),-.78,.50,.06,.016,.045);
d=w.y>0.?0.:9.;m=U(m,vec2(B(q,-.54,-.32,.075,.065,.3,.43,.025)+d,5.));m=U(m,vec2(B(q,-.48,-.38,.045,.04,.4,.52,.015)+d,5.));
m=noz(m,q,-1.29,.13,.17);m=noz(m,p-vec3(0,.12,0),-1.25,.09,.13);
m=mini(m,w-vec3(.46,.19,-.02),.165);m=mini(m,w-vec3(.02,-.18,-.02),.165);m=mini(m,w-vec3(-.42,.16,-.02),.165);
m=bat(m,w-vec3(-.93,0.,.24),.72,FM[0]);
m=bay(m,q-vec3(.84,0.,.17),vec2(.12,.075),.05,S(FB[0],FB[1]));m=bay(m,q-vec3(.52,0.,.18),vec2(.13,.085),.06,S(FB[2],FB[3]));m=bay(m,q-vec3(.20,0.,.18),vec2(.13,.09),.06,S(FB[4],FB[5]));
m=bay(m,q-vec3(-.12,0.,.18),vec2(.12,.09),.06,S(FB[6],FB[7]));m=bay(m,q-vec3(-.74,0.,.18),vec2(.12,.095),.06,S(FB[8],FB[9]));m=bay(m,q-vec3(-1.04,0.,.14),vec2(.11,.13),.06,S(FB[10],FB[11]));`,
    paint: `ac=bd(q.x,.99,1.015)*step(.35,q.y)+bd(q.x,-.915,-.90)*step(.4,q.y);wi=max(ws(q,-.95,.85,.395),ws(q,-.9,.9,.72));mk=0.;if(id==4.){ac=0.;wi=0.;b=METAL*.8;mk=max(bd(q.y,.352,.362),bd(q.y,.0,.006)*step(.5,fract(q.x*12.)));mk=max(mk,bd(abs(length(p.xy-vec2(.46,.19))-.13),.0,.007));mk=max(mk,bd(abs(length(p.xy-vec2(.02,-.18))-.13),.0,.007));mk=max(mk,bd(abs(length(p.xy-vec2(-.42,.16))-.13),.0,.007));mk=max(mk,bd(q.x,.70,.715));float g=fract(q.x*8.+.25);lt=smoothstep(.022,.008,length(vec2((g-.5)/8.,q.y-.385)))*1.6;}else lt=li(q,vec2(1.08,.58))+li(q,vec2(.62,.77))+li(q,vec2(-1.06,.74));`,
    engine: 'vec3(-1.30,.56,0.)',
    scale: 4,
    windows: 110,
    heavy: true,
  },
  leviathan: {
    shape: `float d=B(p,-1.10,1.26,.27,.15,-.30,.15,.07);d=k(d,p,vec2(1.26,.06),vec2(1.06,.165),.15,.06);d=max(d,-B(p,1.10,1.5,.018,.03,-1.,1.,0.));m=vec2(d,0.);m=U(m,vec2(B(p,1.1,1.36,.045,.03,-.2,-.03,.02),1.));
m=U(m,vec2(B(p,-.98,.70,.315,.235,-.20,.05,.04),0.));m=U(m,vec2(B(p,-1.02,1.0,.19,.10,.1,.21,.035),0.));m=U(m,vec2(B(p,-.86,.50,.15,.12,.18,.27,.03),0.));
vec3 q=p-vec3(0,.66,0);d=B(q,-1.14,.70,.175,.11,-.24,.10,.06);d=k(d,q,vec2(.70,.0),vec2(.48,.12),.10,.05);m=U(m,vec2(d,0.));m=U(m,vec2(B(q,.6,.84,.032,.025,-.15,-.04,.02),1.));m=U(m,vec2(B(q,-.96,.26,.215,.18,-.16,.01,.04),0.));m=U(m,vec2(B(q,-1.0,.46,.10,.07,.05,.155,.03),0.));
d=min(min(B(p,-.98,-.62,.60,.60,-.18,.02,.04),B(p,-.38,-.14,.60,.60,-.16,.0,.04)),B(p,.10,.26,.60,.60,-.14,-.02,.03));m=U(m,vec2(d,0.));d=min(B(p,-.88,-.72,.56,.56,-.05,.07,.02),B(p,-.31,-.21,.56,.56,-.05,.045,.02));m=U(m,vec2(d,5.));
m=U(m,vec2(B(p,-.70,-.02,.135,.11,.2,.40,.03),5.));m=U(m,vec2(B(p,-.62,-.18,.10,.075,.38,.49,.02),5.));m=U(m,vec2(B(p,-.54,-.32,.065,.05,.47,.56,.015),5.));m=U(m,vec2(B(p,-.47,-.41,.03,.03,.54,.61,.01),5.));m=U(m,vec2(B(p,-.52,-.36,.17,.15,.2,.33,.02),5.));
m=hou(m,p-vec3(0,.275,.05),-.92,.62,.055,.022,.05);m=hou(m,p-vec3(0,.165,.21),-.95,.05,.05,.018,.05);m=hou(m,q-vec3(0,.165,.01),-.9,.2,.045,.016,.035);
m=U(m,vec2(B(p,-1.22,-.92,.29,.33,-.31,.19,.06),0.));m=U(m,vec2(B(q,-1.22,-1.0,.19,.22,-.25,.13,.05),0.));
m=noz(m,p-vec3(0,.235,0),-1.32,.07,.19);m=noz(m,p-vec3(0,.075,0),-1.33,.07,.19);m=noz(m,q-vec3(0,.095,0),-1.31,.07,.15);m=noz(m,q+vec3(0,.095,0),-1.31,.07,.15);
m=bat(m,w-vec3(.88,0.,.21),.60,FM[0]);m=bat(m,w-vec3(.57,0.,.21),.60,FM[1]);m=bat(m,p-vec3(.235,.70,.155),.60,S(FM[2],FM[3]));vec3 r=w-vec3(-.88,0.,.27);r.x=-r.x;m=bat(m,r,.60,FM[4]);
m=bay(m,q-vec3(.55,.04,.10),vec2(.095,.065),.05,S(FB[0],FB[1]));m=bay(m,q-vec3(-.08,.04,.155),vec2(.10,.068),.05,S(FB[2],FB[3]));m=bay(m,p-vec3(-.26,.39,.045),vec2(.085,.09),.05,S(FB[4],FB[5]));m=bay(m,q-vec3(-.39,.04,.155),vec2(.10,.072),.05,S(FB[6],FB[7]));
m=bay(m,q-vec3(-.70,.04,.155),vec2(.10,.075),.05,S(FB[8],FB[9]));m=bay(m,p-vec3(-.80,.39,.07),vec2(.10,.09),.05,S(FB[10],FB[11]));m=bay(m,q-vec3(-1.01,.04,.155),vec2(.10,.08),.05,S(FB[12],FB[13]));`,
    paint: `ac=bd(q.x,1.02,1.04)*step(q.y,.3)+bd(q.x,.40,.42)*step(.4,q.y)+bd(q.x,-1.06,-1.045);wi=max(max(ws(q,-.95,1.0,.205),ws(q,-.95,.6,.30)),max(ws(q,-1.,.5,.55),ws(q,-1.,.45,.775)));mk=bd(q.x,-.90,-.89)*bd(q.y,.5,.85);lt=li(q,vec2(1.18,.09))+li(q,vec2(.62,.70))+li(q,vec2(-.90,.85))+li(q,vec2(-.26,.42))+li(q,vec2(-.80,.42))+li(q,vec2(.18,.42))+li(q,vec2(-1.17,.25));`,
    engine: 'vec3(-1.33,.09,0.)',
    scale: 5.5,
    windows: 150,
    heavy: true,
  },
  battery: {
    shape: 'm=bat(vec2(9.,0.),w,2.,FM[0]);',
    paint: '',
    engine: 'vec3(-9.,0.,0.)',
    scale: 1.2,
    heavy: true,
  },
};

const SURFACE = `
float bd(float v,float a,float b){float s=max(.004,FW);return smoothstep(a-s,a+s,v)*smoothstep(b+s,b-s,v);}
float ws(vec3 q,float a,float b,float y){float w=max(.010,FW*.6);return step(a,q.x)*step(q.x,b)*smoothstep(w*1.5,w*.6,abs(q.y-y))*step(.35,h1(floor(q.x*WS)*3.1+y))*smoothstep(.1,.2,fract(q.x*WS))*smoothstep(.8,.7,fract(q.x*WS));}
float li(vec3 q,vec2 a){float d=length(q.xy-a)*WS/30.;return smoothstep(.026,.012,d)*1.5+exp(-d*26.)*.5;}
// Plates of many sizes: a cell is cut again and again. Gives the way to the nearest seam, and a number for the plate.
vec2 pan(vec2 u){vec2 c=vec2(1.05,1.55)*DS;u*=c;u.x+=.37*floor(u.y);vec2 g=floor(u),f=u-g,lo=vec2(0),hi=vec2(1);float id=h2(g+.7);
for(int i=0;i<5;i++){if(i>0&&id>.66)break;vec2 s=(hi-lo)/c;float t=.28+.44*h1(id*57.);id=h1(id*91.7+float(i));if(s.x>s.y*1.25){float x=mix(lo.x,hi.x,t);if(f.x<x)hi.x=x;else{lo.x=x;id=fract(id+.37);}}else{float y=mix(lo.y,hi.y,t);if(f.y<y)hi.y=y;else{lo.y=y;id=fract(id+.37);}}}
vec2 e=min(f-lo,hi-f)/c;return vec2(min(e.x,e.y),id);}
float hgt(vec2 u){vec2 a=pan(u);float h=smoothstep(0.,.010,a.x)*.007+a.y*.006;if(a.y>.93)h-=.006*step(.014,a.x)*step(.5,fract(u.x*38.));else if(a.y<.13)h-=.007*smoothstep(.016,.022,a.x);return h;}
void main(){vec2 u=(gl_FragCoord.xy*2.-R)/R.y*Q;float ca=cos(V.x),sa=sin(V.x),ct=cos(V.y),st=sin(V.y);mat3 M=mat3(ca,-sa,0,sa,ca,0,0,0,1)*mat3(1,0,0,0,ct,st,0,-st,ct);
vec3 ro=M*vec3(u,3.),rd=M*vec3(0,0,-1),L=M*normalize(vec3(-.55,.62,.50)),L2=M*normalize(vec3(.75,-.55,.25));
float far=3.36+1.4*abs(st),t=3.-.62-1.4*abs(st),mn=9.,px=FW;vec2 m;bool hit=false;for(int i=0;i<64;i++){m=map(ro+rd*t);mn=min(mn,m.x);if(m.x<.003){hit=true;break;}t+=m.x;if(t>far)break;}
vec3 EP=ENGINE,E2=EP*vec3(1,-1,1);float g1=length(cross(EP-ro,rd)),g2=length(cross(E2-ro,rd)),gk=exp(-g1*9.)+exp(-g2*9.);
if(!hit){float k=min(gk*.75*smoothstep(Q,Q*.8,length(u)),1.),a=smoothstep(px*1.3,0.,mn)*.75;gl_FragColor=mix(vec4(mix(C,vec3(1.),k*.4)*k,k*.3),vec4(METAL*2.2,1.),a);return;}
float id=m.y;vec3 p=ro+rd*t,n,q=vec3(p.x,abs(p.y),p.z);{vec2 k=vec2(1,-1)*max(.003,px*.35);n=normalize(k.xyy*map(p+k.xyy).x+k.yyx*map(p+k.yyx).x+k.yxy*map(p+k.yxy).x+k.xxx*map(p+k.xxx).x);}
float ao=clamp(.25+.75*(map(p+n*.06).x*7.+map(p+n*.20).x*2.6),0.,1.),cv,cw=max(.018,px*.8);{vec2 k=vec2(cw,0);cv=(map(p+k.xyy).x+map(p-k.xyy).x+map(p+k.yxy).x+map(p-k.yxy).x+map(p+k.yyx).x+map(p-k.yyx).x-6.*map(p).x)/cw;}
float sh=1.,s=.03;vec3 so=p+n*.01;if(dot(n,L)>0.)for(int i=0;i<9;i++){float d=map(so+L*s).x;sh=min(sh,d*11./s);s+=clamp(d,.03,.14);if(sh<.02||so.z+L.z*s>.6)break;}sh=clamp(sh,0.,1.);
float fine=smoothstep(.034,.012,px),ac=0.,mk=0.,wi=0.,lt=0.,top=step(.45,n.z);vec2 uv=n.z>.45?q.xy:abs(n.y)>abs(n.x)?q.xz:q.yz;if(id==1.)uv*=2.3;vec2 pn=pan(uv);
vec3 b=METAL,e=vec3(0);float rg=.45,wear=fd(p*vec3(3.,7.,5.)+3.),dirt=fd(p*vec3(1.6,6.,4.)+11.);
PAINT
if(id==1.){b=vec3(.022,.025,.030);rg=.6;ac=mk=wi=0.;}else if(id>=5.&&id<6.){b=METAL*1.6;ac=mk=0.;lt=0.;}else if(id==7.){b=METAL*.55*(.75+.5*step(.5,fract(p.x*24.)));ac=mk=wi=lt=0.;}else if(id==8.){b=vec3(.13,.135,.13);rg=.25;ac=mk=wi=lt=0.;}else if(id==9.){b=METAL*2.1*(1.-.6*smoothstep(.40,.46,abs(fract(p.x*8.)-.5)));rg=.35;ac=mk=wi=lt=0.;}else if(id>9.5){float r=abs(fract((id>10.5?p.y:p.x)*13.)-.5);b=METAL*.8;ac=mk=wi=lt=0.;e=mix(C,vec3(1.),.3)*smoothstep(.36,.44,r)*(id>10.5?1.:.6);}else if(id==6.){b=mix(C*C,vec3(dot(C*C,vec3(.33))),.45)*.20;ac=mk=wi=0.;float r=abs(fract(p.x*17.)-.5);b*=.72+.4*smoothstep(.12,.3,r);}
if(id!=3.&&id<7.){vec2 k=vec2(max(.004,px*.5),0);float h=hgt(uv),hx=hgt(uv+k.xy)-h,hy=hgt(uv+k.yx)-h;vec3 d=n.z>.45?vec3(hx,hy*sign(p.y),0):abs(n.y)>abs(n.x)?vec3(hx,0,hy):vec3(0,hx*sign(p.y),hy);n=normalize(n-d/k.x*(id==6.?0.:id==1.?.9:.55)*fine);
b*=1.+(pn.y-.5)*mix(.30,.42,fine);b*=1.-smoothstep(.009,.003,pn.x)*.42*fine;if(pn.y<.13)b*=.62;}
b=mix(b,mix(C*C,vec3(dot(C*C,vec3(.33))),.25)*.30,clamp(ac,0.,1.)*top*smoothstep(.34,.42,wear));b=mix(b,vec3(.30,.32,.33),mk*top*smoothstep(.38,.46,wear)*.8);b*=mix(.62,1.12,dirt);
float edge=smoothstep(.35,1.3,cv);if(id!=3.)b=mix(b,b*2.1+vec3(.03),edge*smoothstep(.35,.6,wear)*.75);
if(id>=5.&&id<5.4&&n.z<.93){float a=(abs(n.y)>abs(n.x)?q.x:q.y)*WS*1.13,z=p.z*WS;wi=step(.3,h2(vec2(floor(a),floor(z))+id))*step(.22,fract(a))*step(fract(a),.78)*step(.3,fract(z))*step(fract(z),.75);wi=mix(.30,wi,fine);}
e+=vec3(1.,.80,.48)*wi*mix(.8,1.15,fine)*(id==1.?0.:1.);e+=mix(C,vec3(1.),.25)*lt*top;if(id==3.){b=vec3(.1);e=mix(C,vec3(1.),.55)*1.6;}
e+=C*C*(1./(1.+pow(distance(q,EP)*7.,2.)))*.16*step(id,.5);
float sc=0.;if(T>0.){float w=fd(p*2.3+7.),k=mix(.66,.45,T);sc=smoothstep(k,k+.05,w)*(id==3.?.4:1.);b=mix(b,vec3(.018,.016,.014),sc*.9);rg=mix(rg,.95,sc);e*=1.-sc;e+=mix(vec3(1.,.16,.02),vec3(1.,.62,.22),smoothstep(k+.20,k+.28,w))*smoothstep(k+.13,k+.21,w)*T*T*1.5;}
float d=max(dot(n,L),0.)*sh,d2=max(dot(n,L2),0.),nv=max(dot(n,-rd),0.);vec3 H=normalize(L-rd);
vec3 c=b*(d*vec3(2.7,2.55,2.35)+vec3(.40,.50,.64)*(.35+.65*nv)*ao*.95+d2*vec3(.40,.75,1.)*ao*1.5);c+=pow(max(dot(n,H),0.),mix(70.,14.,rg))*(1.-rg)*d*.55;c+=edge*vec3(.55,.68,.80)*(.05+.16*d)*(1.-sc)*step(id,2.9)+pow(1.-nv,4.)*vec3(.10,.15,.20)*ao;
gl_FragColor=vec4(tone(c+e),1.);}
`;

/** A ship's shape and surface, to follow the object shader's helpers. */
export function shipSource(kind: DrawnKind): string {
  const hull = SHIPS[kind];
  return `#define METAL vec3(.062,.072,.086)
#define ENGINE ${hull.engine}
#define NM ${USUAL_LOOKS[kind].indexOf('|')}
#define NB ${USUAL_LOOKS[kind].length - USUAL_LOOKS[kind].indexOf('|') - 1}
#define DS ${hull.scale.toFixed(2)}
#define WS ${(hull.windows ?? 30).toFixed(1)}
#define FW (2.*Q/R.y)
${HELPERS}${hull.heavy ? HEAVY_HELPERS : ''}vec2 map(vec3 p){vec3 w=p;p.y=abs(p.y);vec2 m;
${hull.shape}
return m;}
${SURFACE.replace('PAINT', () => hull.paint)}`;
}

export const isShip = (kind: string): kind is DrawnKind => kind in SHIPS;

type Shape = [number, number, number, number];

/** What a mount can carry, as the shape of its barrels in `mnt`. The place in the list is its digit in a look. */
const MOUNT_LOOKS: [string, Shape][] = [
  ['', [0, 0, 0, 0]],
  ['autocannon', [0.042, 0.02, 0.02, 0.36]],
  ['railgun', [0, 0.034, 0.026, 0.5]],
  ['lance', [0, 0.07, -0.03, 0.25]],
  ['missiles', [0.056, 0.05, 0.05, 0.17]],
  ['mining', [0, 0.05, -0.035, 0.27]],
];
/** What a bay can carry, as the block in `bay`. */
const BAY_LOOKS: [string, Shape][] = [
  ['', [7, 0.02, 0.002, 0.08]],
  ['hold', [6, 0.12, 0.015, 1]],
  ['tank', [8, 0.9, 0.05, 1]],
  ['armour', [9, 0.2, 0.035, 1]],
  ['booster', [10, 0.45, 0.04, 1]],
  ['thrusters', [11, 0.12, 0.03, 1]],
  ['ward', [2, 0.9, 0.05, 0.8]],
];

/** Looks of ships that are nobody's in particular, such as on icons and for automated ships. */
const USUAL_LOOKS: Record<DrawnKind, string> = { vesper: '11|22', kestrel: '551|11112', aegis: '1111|332', meridian: '111|22112', freighter: '11|11111221', halberd: '22112|34343', auger: '5511|111134', rampart: '12|334433', caravan: '1|2222222222', monolith: '222|33443322', haven: '1|123411341122', leviathan: '22222|34123434342134', battery: '1|0' };

/** How a ship's parts look, in a few letters: a digit for each mount, then one for each bay. Tiers look alike. */
export function lookOf(ship: { mounts: readonly string[]; bays: readonly string[] }): string {
  const digits = (ids: readonly string[], looks: [string, Shape][]) =>
    ids.map((id) => Math.max(0, looks.findIndex(([name]) => name === (MODULES[id]?.weaponType ?? MODULES[id]?.slot ?? '')))).join('');
  return `${digits(ship.mounts, MOUNT_LOOKS)}|${digits(ship.bays, BAY_LOOKS)}`;
}

/** The numbers of a look, for the shader. */
export function lookNumbers(kind: DrawnKind, look: string): { mounts: number[]; bays: number[] } {
  const [mounts, bays] = (look || USUAL_LOOKS[kind]).split('|');
  // As many as the shader has room for, which is few on old phones.
  const usual = USUAL_LOOKS[kind].split('|');
  const shapes = (digits: string, looks: [string, Shape][], n: number) => Array.from({ length: n }, (_, i) => looks[Number(digits[i] ?? 0)][1]).flat();
  return { mounts: shapes(mounts, MOUNT_LOOKS, usual[0].length), bays: shapes(bays, BAY_LOOKS, usual[1].length) };
}

type Spot = [number, number];

/**
 * Where a pilot's ships carry their parts, seen from above: x to the bow and y to starboard. Mounts and bays go from the
 * bow to the stern, port side first, and lie where the shapes above have them. The core ones are free to choose.
 */
export const PART_SPOTS: Record<ShipKind, { drive: Spot; shield: Spot; scanner: Spot; mounts: Spot[]; bays: Spot[] }> = {
  vesper: { drive: [-1.25, 0], shield: [0.06, 0], scanner: [0.9, 0], mounts: [[0.5, 0], [-0.92, 0]], bays: [[-0.3, -0.325], [-0.3, 0.325]] },
  kestrel: { drive: [-1.12, 0], shield: [0.12, 0], scanner: [0.56, 0], mounts: [[0.56, -0.43], [0.56, 0.43], [-0.28, 0]], bays: [[-0.19, -0.5], [-0.19, 0.5], [-0.6, -0.5], [-0.6, 0.5], [-0.7, 0]] },
  aegis: { drive: [-1.3, 0], shield: [-0.1, 0], scanner: [0.6, 0], mounts: [[0.17, -0.49], [0.17, 0.49], [-0.93, -0.4], [-0.93, 0.4]], bays: [[-0.25, -0.49], [-0.25, 0.49], [-0.96, 0]] },
  meridian: { drive: [-1.32, 0], shield: [-0.02, 0], scanner: [0.65, 0], mounts: [[0.98, 0], [-0.92, -0.34], [-0.92, 0.34]], bays: [[0.32, -0.235], [0.32, 0.235], [-0.36, -0.285], [-0.36, 0.285], [-0.98, 0]] },
  freighter: { drive: [-1.36, 0], shield: [0.86, 0], scanner: [1.18, 0], mounts: [[-1.05, -0.29], [-1.05, 0.29]], bays: [[0.55, -0.26], [0.55, 0.26], [0.14, -0.26], [0.14, 0.26], [-0.27, -0.26], [-0.27, 0.26], [-0.68, -0.26], [-0.68, 0.26]] },
  halberd: { drive: [-1.33, 0], shield: [0, 0], scanner: [1.15, 0], mounts: [[0.8, -0.19], [0.8, 0.19], [0.2, -0.37], [0.2, 0.37], [-0.71, 0]], bays: [[-0.4, -0.27], [-0.4, 0.27], [-0.86, -0.34], [-0.86, 0.34], [-1.02, 0]] },
  rampart: { drive: [-1.35, 0], shield: [-0.35, 0], scanner: [1.12, 0], mounts: [[0.72, 0], [0.24, 0]], bays: [[0.16, -0.34], [0.16, 0.34], [-0.46, -0.33], [-0.46, 0.33], [-0.94, -0.38], [-0.94, 0.38]] },
  caravan: { drive: [-1.35, 0], shield: [-0.4, 0], scanner: [1.15, 0], mounts: [[-1.04, 0]], bays: [0.41, 0.1, -0.21, -0.52, -0.83].flatMap((x): Spot[] => [[x, -0.335], [x, 0.335]]) },
  monolith: { drive: [-1.35, 0], shield: [-0.15, 0], scanner: [1.15, 0], mounts: [[0.76, 0], [0.38, 0], [-0.68, 0]], bays: [0.57, 0.22, -0.72, -1.04].flatMap((x): Spot[] => [[x, -0.325], [x, 0.325]]) },
  haven: { drive: [-1.28, 0], shield: [-0.3, 0], scanner: [0.6, 0], mounts: [[-0.93, 0]], bays: [0.84, 0.52, 0.2, -0.12, -0.74, -1.05].flatMap((x): Spot[] => [[x, -0.56], [x, 0.56]]) },
  leviathan: { drive: [-1.38, 0], shield: [-0.4, 0], scanner: [1.2, 0], mounts: [[0.88, 0], [0.57, 0], [0.235, -0.7], [0.235, 0.7], [-0.88, 0]], bays: ([[0.55, 0.7], [-0.08, 0.7], [-0.26, 0.39], [-0.39, 0.7], [-0.7, 0.7], [-0.8, 0.39], [-1.01, 0.7]] as Spot[]).flatMap(([x, y]): Spot[] => [[x, -y], [x, y]]) },
  auger: { drive: [-1.29, 0], shield: [0.15, 0], scanner: [0.47, 0], mounts: [[0.28, -0.6], [0.28, 0.6], [-0.3, -0.6], [-0.3, 0.6]], bays: [[-0.2, -0.17], [-0.2, 0.17], [-0.56, -0.17], [-0.56, 0.17], [-0.93, -0.22], [-0.93, 0.22]] },
};

/** Half of each ship's outline from above, from the bow to the stern. */
const OUTLINES: Record<ShipKind, [number, number][]> = {
  vesper: [[0.66, 0.06], [1.1, 0.09], [1.1, 0.17], [0.96, 0.27], [0.42, 0.29], [0.06, 0.56], [-0.86, 0.58], [-1.1, 0.4], [-1.25, 0.4]],
  kestrel: [[0.6, 0.18], [1.1, 0.32], [1.1, 0.45], [0.86, 0.64], [0.42, 0.74], [-1, 0.74], [-1.12, 0.5], [-1.21, 0.45], [-1.21, 0.07], [-1.12, 0.07]],
  aegis: [[0.6, 0.1], [1.08, 0.14], [1.08, 0.24], [0.88, 0.4], [0.72, 0.4], [0.3, 0.82], [-0.38, 0.86], [-0.62, 0.62], [-1.14, 0.58], [-1.24, 0.57], [-1.24, 0]],
  meridian: [[1.06, 0.035], [1.36, 0.05], [1.36, 0.09], [1.24, 0.17], [0.66, 0.2], [0.5, 0.29], [0.06, 0.29], [-0.1, 0.4], [-0.7, 0.5], [-1.16, 0.44], [-1.25, 0.39]],
  freighter: [[1.3, 0.16], [1.08, 0.38], [0.76, 0.5], [-0.88, 0.5], [-1.24, 0.4], [-1.33, 0.35]],
  halberd: [[0.42, 0.03], [1.34, 0.1], [1.34, 0.22], [0.62, 0.32], [0.62, 0.4], [0.44, 0.66], [-0.02, 0.62], [-0.3, 0.45], [-0.62, 0.5], [-1.14, 0.44], [-1.27, 0.45], [-1.27, 0]],
  rampart: [[1.25, 0.27], [1.1, 0.4], [0.86, 0.82], [0.6, 0.88], [0.36, 0.62], [-0.7, 0.6], [-1.17, 0.56], [-1.28, 0.56]],
  caravan: [[1.28, 0.09], [1.2, 0.16], [1, 0.42], [0.66, 0.5], [-0.96, 0.52], [-1.19, 0.5], [-1.29, 0.45]],
  monolith: [[1.32, 0.05], [1.22, 0.12], [1.02, 0.3], [0.82, 0.36], [0.3, 0.41], [0.18, 0.54], [-0.8, 0.6], [-0.88, 0.56], [-1.2, 0.5], [-1.3, 0.5]],
  haven: [[0.9, 0.3], [0.9, 0.4], [1.16, 0.54], [1.3, 0.52], [1.3, 0.6], [1.16, 0.58], [0.94, 0.72], [0.6, 0.79], [-0.86, 0.83], [-1.12, 0.78], [-1.29, 0.7], [-1.29, 0.42], [-1.12, 0.42], [-1.12, 0.21], [-1.25, 0.21], [-1.25, 0]],
  leviathan: [[1.36, 0.03], [1.26, 0.06], [1.06, 0.165], [0.7, 0.23], [0.26, 0.3], [0.26, 0.54], [0.48, 0.55], [0.7, 0.64], [0.84, 0.64], [0.84, 0.68], [0.7, 0.68], [0.48, 0.78], [0.26, 0.84], [-0.96, 0.875], [-1, 0.88], [-1.31, 0.83], [-1.31, 0.49], [-1, 0.44], [-0.98, 0.33], [-1.33, 0.3]],
  auger: [[0.5, 0.16], [0.36, 0.43], [0.72, 0.45], [1.32, 0.6], [0.72, 0.76], [-0.62, 0.77], [-0.72, 0.52], [-1.13, 0.46], [-1.26, 0.46], [-1.26, 0]],
};

/** How long a ship is, against the 39 of the small ones. A newer server may know ships that this version does not. */
export const sizeOf = (hullId: HullId): number => (HULLS[hullId]?.length ?? 39) / 39;

/** How large the batteries of a big ship are, from the bow, against their picture. */
export const BATTERY_SIZES: Partial<Record<ShipKind, number[]>> = { rampart: [1.15 / 2, 1.05 / 2], caravan: [0.9 / 2], monolith: [0.78 / 2, 0.78 / 2, 0.78 / 2], haven: [0.72 / 2], leviathan: [0.3, 0.3, 0.3, 0.3, 0.3] };

/** A big ship's look without its batteries, which turn by themselves, and the look of each of those. */
export function apart(look: string): [string, string[]] {
  const [mounts, bays] = look.split('|');
  return [`${mounts.replace(/./g, '0')}|${bays}`, [...mounts].map((digit) => `${digit}|0`)];
}

/** How far a ship reaches ahead of its middle, and behind it. */
export function shipLength(kind: ShipKind): [number, number] {
  const xs = OUTLINES[kind].map(([x]) => x);
  return [Math.max(...xs), -Math.min(...xs)];
}

/** Adds a ship's outline to the path, for devices that cannot draw its picture. */
export function traceShip(ctx: CanvasRenderingContext2D, kind: ShipKind, unit: number): void {
  const half = OUTLINES[kind];
  for (const [x, y] of half) ctx.lineTo(x * unit, -y * unit);
  for (const [x, y] of [...half].reverse()) ctx.lineTo(x * unit, y * unit);
  ctx.closePath();
}
