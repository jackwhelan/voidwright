/**
 * Spaceports as 3D models, for the shader in town-models.ts: sky docks on gentle worlds, a harbour in the ground on harsh ones.
 * They cover seven hexes and are drawn to the same scale as grand projects. uLevel is the spaceport's level.
 */
export const PORT_KIND = 'spaceport';

/** Where a ship stands: east and north of the middle, its height, and the reach of a ship there, in units of the model. */
export interface Pad {
  x: number;
  y: number;
  z: number;
  r: number;
}

/** The decks of sky docks by row, as their turn from due south, distance, height and size. PORT_MAP has the same. */
const DECKS = [[0.62, 0.74, 0.42, 0.25], [0, 0.66, 1, 0.225], [0.3, 0.5, 1.66, 0.19]];
/** The berths of a harbour by level, in steps of 50 degrees from the north, and how deep its floor is. */
const BERTHS = [[1, -1], [1, -1, 2, -2], [0, 1, -1, 2, -2]];
const FLOOR = [0.22, 0.34, 0.41];

/** The landing pads of a spaceport. The first ones fill first. */
export function portPads(gentle: boolean, level: number): Pad[] {
  const at = Math.max(1, Math.min(3, level));
  if (gentle) return DECKS.slice(0, at).flatMap(([turn, far, z, r]) => [1, -1].map((side) => ({ x: side * Math.cos(turn) * far, y: -Math.sin(turn) * far, z, r: r * 0.9 })));
  return BERTHS[at - 1].map((n) => ({ x: Math.sin(n * 0.8727) * 0.545, y: Math.cos(n * 0.8727) * 0.545, z: 0.04 - FLOOR[at - 1], r: 0.152 }));
}

/** The ground it stands on, or the basin dug into it. */
export const PORT_PAD = `
  #if GENTLE
  ADD(pad,PAD);
  #else
  #define FLOOR (L3?.41:L2?.34:.22)
  { float l=length(p.xy); pad=max(pad,-cyl(p,.80,FLOOR)); if(L3) pad=max(pad,-cyl(p,.285,.95)); ADD(pad, l<.3&&p.z<-.45?PIT:PAD); }
  #endif
`;

export const PORT_MAP = `
  #if GENTLE
  // Sky docks: a tree of landing decks, with a row more for each level.
  { float l=length(p.xy); float H=L3?2.02:L2?1.36:.80; float z=clamp(p.z,0.,H); float r=.10+.17*exp(-z*2.6);
  ADD(cyl(p-vec3(0,0,.05),.62,.045),CON); ADD(torus(p-vec3(0,0,.095),.61,.012),ACC);
  if(L2){ float w=L3?.075:.05; ADD(max(abs(l-.44)-w,abs(p.z-.14)-.09),TOWER); ADD(max(abs(l-.44)-w-.01,abs(p.z-.24)-.012),MARBLE); }
  else { vec3 q=pol(p,6.,0.); ADD(rbox(q-vec3(.44,0,.13),vec3(.05,.09,.07),.01),TOWER); ADD(box(q-vec3(.44,0,.205),vec3(.055,.095,.01)),ROOF); }
  ADD(max(l-r,abs(p.z-H*.5)-H*.5)*.8,TOWER);
  { vec3 f=pol(p,3.,.5236); ADD(max(length(vec2(f.x-r-.006,f.y))-.022,abs(p.z-H*.5)-H*.5)*.8,MARBLE); f=pol(p,3.,.5236+1.0472); ADD(max(length(vec2(f.x-r,f.y))-.010,abs(p.z-H*.5)-H*.5)*.8,ACC); }
  for(int i=0;i<3;i++){ if(float(i)>uLevel-.5) break; float h=i==0?.42:i==1?1.00:1.66, a=i==0?.62:i==1?.0:.30, e=i==0?.74:i==1?.66:.50, w=i==0?.25:i==1?.225:.19; vec3 q=vec3(abs(p.x),p.yz); q.xy=rot(a)*q.xy; vec3 c=q-vec3(e,0,h);
    ADD(cap(q,vec3(.08,0,h-.20),vec3(e-.05,0,h-.045),.026),STEEL); ADD(box(q-vec3(e*.42,0,h-.014),vec3(e*.42,.045,.012)),MARBLE);
    ADD(max(length(c)-w*1.18,max(c.z+.03,-c.z-.085))*.8,MARBLE); ADD(cyl(c-vec3(0,0,-.012),w,.016),DARK); ADD(torus(c-vec3(0,0,.004),w,.010),ACC); ADD(max(abs(length(c.xy)-w*.6)-.005,abs(c.z-.006)-.004),WHITE+.3);
    vec3 d=pol(c,6.,0.); ADD(length(d-vec3(w+.012,0,.0))-.013,WARM); ADD(torus(p-vec3(0,0,h),r+.05,.016),STEEL); }
  { vec3 c=p-vec3(0,0,H+.05); float w=.13+.4*(c.z+.06); ADD(max(length(c.xy)-w,abs(c.z)-.07)*.9,GLASSC); ADD(cyl(c-vec3(0,0,.085),.19,.018),MARBLE); ADD(torus(c-vec3(0,0,.085),.19,.011),ACC); ADD(cap(c,vec3(0,0,.1),vec3(0,0,.38),.008),STEEL); ADD(length(c-vec3(0,0,.39))-.026,REDM); }
  { vec3 q=pol(p,6.,0.); float k=sect(p,6.,0.); if(k<.5||k>2.5&&k<3.5){ vec3 b=q-vec3(.76,0,0.); vec2 o=vec2(clamp(floor(b.x/.075+.5),-1.,1.)*.075,clamp(floor(b.y/.15+.5),-1.,1.)*.15); float n=1.+floor(h2(o*7.+k)*(uLevel-.01)); ADD(box(b-vec3(o,.03+n*.025),vec3(.033,.068,n*.025)),BOXES); } else { tree(q-vec3(.78,.10,.02),.06); tree(q-vec3(.74,-.10,.02),.05); tree(q-vec3(.88,-.02,.02),.045);} } }
  #else
  // Harbour: a round basin in the ground, berths along its wall, and from level 3 a shaft to the halls below.
  { float F=FLOOR, l=length(p.xy); vec3 c=pol(p,12.,0.); float ba=atan(abs(p.x),p.y), bs=.8727; ba-=bs*clamp(floor(ba/bs+.5),L3?0.:1.,L2?2.:1.); vec3 q=vec3(vec2(cos(ba),sin(ba))*l,p.z);
  // The wall is one building, deeper with each level.
  ADD(max(abs(l-.80)-.018,abs(p.z+F*.5-.01)-F*.5-.035),WHITE+.3); ADD(torus(p-vec3(0,0,.055),.80,.022),MARBLE); ADD(torus(p-vec3(0,0,.080),.80,.008),ACC);
  ADD(box(c-vec3(.79,0,.10-F*.83),vec3(.02,.11,F*.22)),WARM2); ADD(box(c-vec3(.79,0,-.06),vec3(.014,.16,.010)),ACC);
  if(L2) ADD(max(abs(l-.755)-.035,abs(p.z+.135)-.010),STEEL);
  // Berths.
  { float w=length(q.xy-vec2(.545,0.)); ADD(max(w-.175,abs(p.z+F-.018)-.016),DARK); ADD(torus(q-vec3(.545,0,.038-F),.172,.010),ACC); ADD(max(abs(w-.10)-.005,abs(p.z+F-.036)-.003),WHITE+.3); ADD(box(q-vec3(.74,.15,.08-F),vec3(.03,.03,.07)),STEEL); }
  if(L3){ ADD(torus(p-vec3(0,0,-.385),.300,.020),MARBLE); ADD(torus(p-vec3(0,0,-.365),.300,.009),ACC); ADD(torus(p-vec3(0,0,-.55),.285,.012),WARM); ADD(torus(p-vec3(0,0,-.72),.285,.012),WARM); ADD(cyl(p-vec3(0,0,-.66),.255,.02),STEEL); ADD(torus(p-vec3(0,0,-.638),.20,.010),ACC); }
  else { vec3 b=p-vec3(0,0,-F); ADD(cyl(b-vec3(0,0,.05),.24,.05),STEEL); ADD(torus(b-vec3(0,0,.10),.235,.010),ACC); ADD(domeS(b-vec3(0,0,.09),L2?.19:.14),DOME); }
  // On the rim: a control tower in the north, halls, and cranes that reach over the edge.
  { float T=L3?.72:L2?.52:.30; vec3 b=p-vec3(0,.90,0.); ADD(cyl(b-vec3(0,0,.09),.10,.09),MARBLE); ADD(cyl(b-vec3(0,0,T*.5+.06),.045,T*.5),WHITE+.3); b.z-=T-.72; float w=.08+.35*(b.z-.76); ADD(max(length(b.xy)-w,abs(b.z-.82)-.06)*.9,GLASSC); ADD(cyl(b-vec3(0,0,.895),.135,.016),MARBLE); ADD(torus(b-vec3(0,0,.895),.135,.010),ACC); ADD(cap(b,vec3(0,0,.9),vec3(0,0,1.18),.007),STEEL); ADD(length(b-vec3(0,0,1.19))-.022,REDM); }
  { float s=sect(p,6.,0.), t=L3?.10:L2?.075:.05; vec3 h=pol(p,6.,0.); if(s>2.5||s<.5){ ADD(rbox(h-vec3(.90,0,t),vec3(.055,.15,t),.012),TOWER); ADD(box(h-vec3(.90,0,t*2.+.005),vec3(.045,.13,.01)),ROOF); } else if(L2){ vec3 d=h-vec3(.89,-.03,0.); ADD(box(d-vec3(0,0,.17),vec3(.018,.018,.17)),13.5); ADD(box(d-vec3(-.13,0,.35),vec3(.21,.014,.016)),13.5); ADD(box(d-vec3(.05,0,.33),vec3(.03,.025,.028)),DARK); ADD(cap(d,vec3(-.28,0,.35),vec3(-.28,0,.12),.005),DARK); ADD(box(d-vec3(-.28,0,.10),vec3(.035,.025,.022)),BOXES); } } }
  #endif
`;
