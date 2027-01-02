import { HULL_SHAPES } from './hull-model';

/**
 * Monuments as 3D models, for the shader in town-models.ts. Each fits one hex. uLevel is 1 for one that stands in a
 * colony, and 2 for one that floats in space, which only the Great Beacon and the Halo Ring do.
 */
export const MONUMENT_KINDS = ['beacon', 'colossus', 'halo', 'obelisk', 'flagship'];

/** Shapes that only monuments use. */
export const MONUMENT_SHAPES = `
vec3 pol(vec3 p, float n, float off){ float s=6.2832/n, a=atan(p.y,p.x)-off; a=mod(a+s*.5,s)-s*.5; return vec3(vec2(cos(a),sin(a))*length(p.xy),p.z); }
float smin(float a, float b, float k){ float h=max(k-abs(a-b),0.)/k; return min(a,b)-h*h*k*.25; }
float cone(vec3 p, vec3 a, vec3 b, float r1, float r2){ vec3 pa=p-a,ba=b-a; float h=clamp(dot(pa,ba)/dot(ba,ba),0.,1.); return length(pa-ba*h)-mix(r1,r2,h); }
float ell(vec3 p, vec3 r){ float k=length(p/r); return k*(k-1.)/max(length(p/(r*r)),1e-4); }
#if KIND==18
#define BRONZE 31.
#define STONE 32.
#define GRAN 34.
// Folds of cloth, n of them around a figure and a deep.
float fold(vec3 q,float n,float a){ return a*sin(atan(q.y,q.x)*n+1.3*sin(q.z*5.)); }
#elif KIND==21
${HULL_SHAPES}
vec3 SP(vec3 p){ p-=vec3(0,.10,.42); p.yz=rot(-.10)*p.yz; return vec3(p.z,p.x,-p.y)/1.06; }
vec3 SPN(vec3 p){ return vec3(p.z,p.x,-p.y); }
#endif
`;

/** Follows the branches for buildings in map(). */
export const MONUMENT_MAP = `
#elif MONUMENT
  #if KIND==17
  if(SPACE){ // the lamp at the heart of a spindle, with nothing below it
    vec3 q=p-vec3(0,0,.513); q.xz=rot(.20)*q.xz; float z=abs(q.z); vec3 g=pol(q,6.,0.), g3=pol(q,3.,.5236);
    float w=.095*pow(clamp(1.-(z-.26)/.84,0.,1.),.7)+.010; ADD(max(length(q.xy)-w+.006*cos(atan(q.y,q.x)*8.),abs(z-.68)-.42)*.6,MARBLE); ADD(length(vec3(q.xy,z-1.13))-.030,ACC);
    for(int i=0;i<3;i++){ float h=.40+float(i)*.20; ADD(torus(vec3(q.xy,z-h),.095*pow(1.-(h-.26)/.84,.7)+.014,.013),i==1?ACC:GOLD); }
    ADD(length(q)-.185,ACC); ADD(torus(q,.235,.012),STEEL);
    ADD(max(abs(length(vec2(g.x+.06,g.z))-.40)-.022,max(abs(g.y)-.020,.10-g.x))*.9,GOLD); // ribs that hold it
    ADD(max(abs(length(q.xy)-.60)-.030,abs(q.z)-.026),STEEL); ADD(torus(q-vec3(0,0,.03),.60,.011),ACC); ADD(cap(g3,vec3(.33,0,0),vec3(.60,0,0),.014),STEEL); ADD(rbox(g3-vec3(.62,0,0),vec3(.045,.085,.05),.012),MARBLE); ADD(box(g3-vec3(.62,0,.052),vec3(.02,.06,.006)),WARM);
    return R; }
  #elif KIND==19
  if(SPACE){ // a ring that people live in: land on the inside, plates on the outside
    vec3 q=p-vec3(0,0,.513); q.xy=rot(.50)*q.xy; q.yz=rot(.62)*q.yz; float l=length(q.xy); float a=atan(q.y,q.x), sg=abs(fract(a*24./6.2832)-.5);
    ADD(max(abs(l-.86)-.030,abs(q.z)-.150),STEEL); ADD(max(abs(l-.826)-.010,abs(q.z)-.125),27.5); ADD(max(abs(l-.845)-.050,abs(abs(q.z)-.150)-.016),MARBLE); ADD(max(abs(l-.893)-.012,max(abs(q.z)-.13,(sg-.10)*.2)),GOLD); ADD(torus(vec3(q.xy,abs(q.z)-.168),.86,.009),ACC);
    vec3 g=pol(q,3.,0.); ADD(cap(g,vec3(.16,0,0),vec3(.82,0,0),.014),STEEL); ADD(rbox(g-vec3(.80,0,0),vec3(.035,.05,.10),.01),MARBLE);
    ADD(length(q)-.125,WARM); ADD(torus(q,.185,.014),GOLD); ADD(torus(q.xzy,.185,.010),GOLD);
    return R; }
  #endif
  #if KIND==17||KIND==19||KIND==20
  // Steps for three of them to stand on, with the corners lit.
  { vec3 q=pol(p,8.,.3927); float o=q.x; ADD(max(o-.62,abs(p.z-.05)-.05),MARBLE); ADD(max(o-.52,abs(p.z-.12)-.05),MARBLE); ADD(max(o-.42,abs(p.z-.19)-.05),SLATE); ADD(max(abs(o-.60)-.012,abs(p.z-.102)-.010),ACC);
    vec3 c=pol(p,4.,.7854); ADD(cyl(c-vec3(.72,0,.12),.05,.12),MARBLE); ADD(length(c-vec3(.72,0,.29))-.055,ACC); }
  #endif
  #if KIND==17
  // Great Beacon: a fluted tower, and a lamp between fins that is seen across the system.
  { float z=clamp(p.z,.2,1.42), r=.115+.17*exp(-(z-.2)*2.4); vec3 q=pol(p,8.,0.); ADD(max(length(p.xy)-r+.012*cos(atan(p.y,p.x)*8.),abs(p.z-.81)-.61)*.75,MARBLE);
    for(int i=0;i<3;i++){ float h=.55+float(i)*.30; float w=.115+.17*exp(-(h-.2)*2.4); ADD(torus(p-vec3(0,0,h),w+.012,.020),GOLD); }
    ADD(cyl(p-vec3(0,0,1.44),.23,.030),GOLD); vec3 g=pol(p,4.,.7854); ADD(max(length(g.xz-vec2(-.02,1.72))-.36,max(-(length(g.xz-vec2(-.02,1.74))-.285),max(abs(g.y)-.022,max(1.45-g.z,.05-g.x)))),GOLD);
    ADD(length(p-vec3(0,0,1.72))-.17,ACC); ADD(torus(p-vec3(0,0,1.72),.215,.014),STEEL); }
  #elif KIND==18
  // Colossus: a hooded guard of stone, with hands on a glowing sword.
  { vec3 o=pol(p,8.,.3927); ADD(max(o.x-.70,abs(p.z-.03)-.05),GRAN); ADD(max(abs(o.x-.66)-.010,abs(p.z-.082)-.006),ACC); ADD(max(o.x-.50,abs(p.z-.11)-.04),GRAN); ADD(max(o.x-.38,abs(p.z-.18)-.07),STONE); vec3 c=pol(p,8.,0.); ADD(cyl(c-vec3(.60,0,.12),.022,.05),GRAN); ADD(length(c-vec3(.60,0,.19))-.022,WARM); ADD(box(p-vec3(0,-.383,.18),vec3(.10,.004,.022)),WARM); }
  { vec3 q=p-vec3(0,.03,.24); float x=abs(q.x), z=q.z; vec3 m=vec3(x,q.yz);
    float r=mix(.255,.125,smoothstep(0.,.95,z)); float b=(length(q.xy*vec2(1.,1.18))-r+fold(q,11.,.016*(1.-z*.75)))*.7; b=max(b,max(z-1.0,-z));
    b=smin(b,cone(q,vec3(0,.0,.88),vec3(0,.01,1.18),.125,.160),.08); b=smin(b,ell(m-vec3(.145,.01,1.24),vec3(.100,.095,.085)),.07);
    b=smin(b,cone(m,vec3(.205,.0,1.20),vec3(.225,-.07,.97),.068,.058),.04); b=smin(b,cone(m,vec3(.225,-.07,.97),vec3(.035,-.225,.92),.060,.040),.035);
    float k=(length(vec2(q.x,(q.y-.05)*1.2))-mix(.33,.19,smoothstep(0.,1.2,z))+fold(q-vec3(0,.05,0),15.,.014))*.6; k=max(max(k,-k-.03),max(z-1.25,max(-z,.02-q.y))); b=smin(b,k,.03);
    float h=ell(q-vec3(0,.015,1.45),vec3(.095,.115,.130)); h=smin(h,cone(q,vec3(0,.05,1.22),vec3(0,.03,1.40),.125,.075),.06); h=max(h,-ell(q-vec3(0,-.10,1.43),vec3(.058,.085,.088))); b=smin(b,h,.03);
    ADD(b,STONE); ADD(ell(q-vec3(0,-.035,1.43),vec3(.055,.05,.08)),DARK); ADD(box(vec3(x,q.y+.088,z-1.44),vec3(.030,.006,.0035)),ACC);
    ADD(length(m-vec3(.022,-.245,.93))-.036,STONE); vec3 s=q-vec3(0,-.25,0.); ADD(max(max(abs(s.x)-.032-.008*smoothstep(0.,.9,z),abs(s.y)+abs(s.x)*.3-.016),abs(z-.44)-.44)*.8,STEEL); ADD(box(s-vec3(0,-.010,.45),vec3(.006,.010,.38)),ACC); ADD(rbox(s-vec3(0,0,.885),vec3(.115,.020,.018),.006),BRONZE); ADD(cap(s,vec3(0,0,.9),vec3(0,0,1.02),.014),BRONZE); ADD(length(s-vec3(0,0,1.04))-.024,BRONZE);
    ADD(torus(q*vec3(1.,1.18,1.)-vec3(0,0,.90),.132,.014),BRONZE); }
  #elif KIND==19
  // Halo Ring: a great ring on its edge, with a small world in the middle.
  { vec3 q=(p-vec3(0,0,1.08)).xzy; float l=length(q.xy); float sg=abs(fract(atan(q.y,q.x)*24./6.2832)-.5); ADD(max(abs(l-.70)-.075,abs(q.z)-.085),MARBLE); ADD(max(abs(l-.70)-.088,max(abs(q.z)-.10,(sg-.09)*.18)),GOLD); ADD(torus(q,.622,.020),ACC); ADD(torus(q-vec3(0,0,-.088),.70,.014),ACC);
    vec3 m=vec3(abs(p.x),p.yz); ADD(cone(m,vec3(.40,0,.20),vec3(.47,0,.52),.085,.055),GOLD); ADD(rbox(p-vec3(0,0,.26),vec3(.46,.12,.07),.02),MARBLE);
    ADD(length(q)-.20,27.5); vec3 o=q; o.xz=rot(.5)*o.xz; ADD(torus(o.xzy,.31,.014),GOLD); ADD(length(o.xzy-vec3(.31,0,0))-.04,ACC); }
  #elif KIND==20
  // Star Obelisk: black stone with writing that shines, a gold tip, and four small ones beside it.
  { float w=.205-.075*clamp((p.z-.24)/1.36,0.,1.); vec2 a=abs(p.xy); ADD(max(max(a.x,a.y)-w,abs(p.z-.92)-.68)*.95,DARK); float tip=max(a.x,a.y)*.93+(p.z-1.60)*.40-.121; ADD(max(tip,1.60-p.z)*.9,GOLD); ADD(length(p-vec3(0,0,1.90))-.035,ACC);
    vec2 f=a.x>a.y?vec2(p.y,p.z):vec2(p.x,p.z); float row=floor(f.y/.115); vec2 c=vec2(f.x,mod(f.y,.115)-.0575); float k=h1(row*3.7+1.); float gl=k<.35?max(abs(length(c)-.030)-.007,-.01):k<.65?min(box(vec3(c-vec2(0,.02),0.),vec3(.052,.007,1.)),box(vec3(c+vec2(.02,.018),0.),vec3(.03,.007,1.))):min(box(vec3(c,0.),vec3(.007,.036,1.)),box(vec3(rot(.785)*c,0.),vec3(.028,.007,1.)));
    ADD(max(max(gl,abs(max(a.x,a.y)-w)-.006),abs(p.z-.92)-.60)*.8,ACC); ADD(max(max(a.x,a.y)-.25,abs(p.z-.28)-.05),GOLD);
    vec3 s=pol(p,4.,0.)-vec3(.42,0,0.); float v=.062-.02*clamp((s.z-.1)/.5,0.,1.); ADD(max(max(abs(s.x),abs(s.y))-v,abs(s.z-.38)-.24)*.95,DARK); ADD(max(max(abs(s.x),abs(s.y))*.93+(s.z-.62)*.5-.040,.62-s.z)*.9,GOLD); }
  #else
  // Flagship Memorial: the Leviathan, set upright in the ground like a cathedral.
  { vec3 o=pol(p,8.,.3927); ADD(max(o.x-.84,abs(p.z-.03)-.03),GRAN); ADD(max(abs(o.x-.80)-.012,abs(p.z-.062)-.008),ACC); 
    vec2 was=R; R=vec2(9.,0.); levi(SP(p),1.06); R.x=max(R.x,-p.z); if(was.x<R.x) R=was;
    for(int i=0;i<9;i++){ float a=float(i)*.698+.2, r=.66+.10*h1(float(i)); vec3 b=p-vec3(cos(a)*r,sin(a)*r,.05); b.xy=rot(a*3.)*b.xy; b.xz=rot(.5*h1(a))*b.xz; ADD(box(b,vec3(.09,.06,.05+.06*h1(a*2.))),GRAN); }
    vec3 c=p-vec3(0,-.60,0.); ADD(box(c-vec3(0,0,.07),vec3(.34,.05,.06)),GRAN); ADD(box(c-vec3(0,-.052,.07),vec3(.30,.004,.030)),WARM); }
  #endif
`;

/** Old bronze and stone, for the Colossus. */
export const STATUE_PAINT = `
  if(m>30.5){ e=vec3(0.); float f=noise(p.xy*9.+p.z*7.), ff=noise(p.xz*31.+p.y*23.);
   if(m<31.5){ float up=clamp(n.z,0.,1.); a=vec3(.40,.30,.20)*(.85+.25*ff); float pat=smoothstep(.50,1.0,f*.55+ff*.30+.22*up); a=mix(a,vec3(.27,.43,.39),pat*.6); gloss=.40*(1.-pat*.6); }
   else if(m<32.5){ float st=noise(vec2(p.z*26.,p.x*2.+p.y*2.)); a=vec3(.56,.54,.50)*(.72+.22*st+.16*ff); a=mix(a,vec3(.40,.39,.35),.55*smoothstep(.5,.85,noise(p.xy*14.+vec2(0,p.z*3.)))); gloss=.08; }
   else { a=vec3(.17,.18,.21)*(.8+.5*ff); gloss=.55;  } }
`;
