/**
 * The Orbital Berth, a grand project, for the shader in town-models.ts: a hull on the stocks between rows of arms, and the
 * ring that lifts it off the ground. Like other projects it covers seven hexes, and uLevel is 1 for its foundations to 3 when it is done.
 */
export const BERTH_KIND = 'orbital_berth';

export const BERTH_SHAPES = `
const float YAW=.52;
vec3 turned(vec3 p){ p.xy=rot(YAW)*p.xy; return p; }
vec3 SP(vec3 p){ p=turned(p)-vec3(-.06,0,.66); p.xz=rot(-.16)*p.xz; return p/.62; }
vec3 SPN(vec3 n){ n=turned(n); n.xz=rot(-.16)*n.xz; return n; }
`;

export const BERTH_MAP = `
  { vec3 q=turned(p); vec3 m=vec3(q.x,abs(q.y),q.z);
  // The deck, with a lit line to launch along.
  ADD(max(rbox(q-vec3(0,0,.05),vec3(.90,.40,.05),.01),flower(p.xy)+.02),GRAN); ADD(max(max(abs(m.y-.385)-.010,abs(q.z-.104)-.006),abs(q.x)-.86),ACC);
  { float i=clamp(floor(q.x/.11+.5),-7.,7.); ADD(box(q-vec3(i*.11,0,.102),vec3(.028,.012,.006)),ACC); }
  // Arms that hold the hull, in pairs.
  for(int i=0;i<5;i++){ float f=float(i)-2.; if(!L2&&i>1) break; vec3 a=m-vec3(f*.30-.08,0,0.); ADD(rbox(a-vec3(0,.345,.17),vec3(.050,.050,.10),.01),STEEL);
    float H=L3?1.02:L2?.74:.42; ADD(cap(a,vec3(0,.36,.2),vec3(0,.43,min(H,.62)),.030),RIB); if(L2){ ADD(cap(a,vec3(0,.43,.62),vec3(0,.36,H),.026),RIB); ADD(length(a-vec3(0,.43,.62))-.040,DARK); }
    if(L3){ ADD(cap(a,vec3(0,.36,1.02),vec3(0,.19,1.07),.022),RIB); ADD(length(a-vec3(0,.18,1.06))-.030,ACC); } if(L2){ ADD(cap(a,vec3(0,.43,.60),vec3(0,.20,.60),.014),DARK); } }
  #define S3 .62
  if(L3) levi(SP(p),S3);
  else if(L2){ // the keel, and the frames on it
    vec2 was=R; R=vec2(9.,0.); vec3 s=SP(p); levi(s,S3); float cut=min(abs(fract(s.x*6.)-.5)/6.-.022,max(abs(s.y)-.10,s.z+.20)); R.x=max(R.x,cut*S3)*.7; R.y=RIB; if(was.x<R.x) R=was; }
  ADD(rbox(vec3(abs(q.x+.06)-.42,q.y,q.z-.24),vec3(.05,.12,.16),.01),DARK);
  // The ring at the bow.
  if(L2){ vec3 g=q-vec3(.80,0,.62); float l=length(g.yz), open=L3?-1.:g.z-.05; ADD(max(max(abs(l-.47)-.045,abs(g.x)-.050),open),RIB); ADD(max(max(abs(l-.47)-.055,abs(abs(g.x)-.052)-.010),open),ACC); float sg=atan(g.z,g.y)*12./6.2832; ADD(max(max(abs(l-.47)-.065,abs(g.x)-.035),max((abs(fract(sg)-.5)-.12)*.24,open)),DARK); ADD(rbox(vec3(g.x,abs(g.y)-.36,q.z-.17),vec3(.085,.085,.17),.02),STEEL); }
  // Halls on both sides, where parts are made.
  for(int i=0;i<2;i++){ float sd=i==0?1.:-1.; vec3 h=q-vec3(sd*-.14,sd*.66,0.); if(!L2&&i>0) break; ADD(max(max(length(vec2(h.y,h.z-.04))-.17,-h.z),abs(h.x)-.34),STEEL); ADD(max(max(abs(length(vec2(h.y,h.z-.04))-.172)-.010,-h.z),(abs(fract(h.x*6.)-.5)-.07)*.16+step(.34,abs(h.x))),ACC); ADD(max(max(length(vec2(h.y,h.z-.04))-.13,-h.z),abs(abs(h.x)-.34)-.008),WARM); ADD(box(h-vec3(.0,0,.215),vec3(.26,.028,.018)),WARM); }
  { vec3 b=q-vec3(-.70,.52,0.); float t=L3?.56:.22; ADD(rbox(b-vec3(0,0,t),vec3(.065,.065,t),.01),TOWER); if(L3){ ADD(cyl(b-vec3(0,0,1.16),.105,.035),MARBLE); ADD(cyl(b-vec3(0,0,1.16),.108,.014),WARM); ADD(cap(b,vec3(0,0,1.2),vec3(0,0,1.42),.010),STEEL); ADD(length(b-vec3(0,0,1.43))-.022,ACC); } }
  for(int i=0;i<4;i++){ vec2 c=vec2(.40+float(i)*.085,-.62-.03*h1(float(i))); float n=1.+floor(h1(float(i)*3.)*2.9); ADD(box(q-vec3(c,.03+n*.025),vec3(.033,.068,n*.025)),BOXES); }
  if(L3) crane(p-vec3(.36,.62,0.),1.25,3.6); else { crane(p-vec3(-.40,.50,0.),L2?1.3:.8,.3); crane(p-vec3(.52,-.20,0.),L2?1.1:.6,2.6); } }
`;
