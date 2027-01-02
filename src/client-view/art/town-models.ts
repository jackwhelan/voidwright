import { MONUMENT_KINDS, MONUMENT_MAP, MONUMENT_SHAPES } from './monument-models';
import { PORT_KIND, PORT_MAP, PORT_PAD } from './port-models';
import { PROJECT_KINDS, PROJECT_MAP, PROJECT_SHAPES } from './project-models';

/**
 * Buildings as 3D models. Each is traced once into a picture, in one of two styles: towers for gentle worlds and domes for harsh ones.
 * The ground is seen from straight above and height goes up the screen, so a model fills its hex exactly.
 */
export const TOWN_KINDS = ['hub', 'habitat', 'generator', 'mine', 'warehouse', 'lab', 'clinic', 'park', 'farm', 'turret', 'storm_shield', 'corner', ...PROJECT_KINDS, ...MONUMENT_KINDS, PORT_KIND];
/** Those that cover seven hexes. */
export const LARGE_KINDS = [...PROJECT_KINDS, PORT_KIND];

/**
 * Turns a model, whose distance and material are in `was`, into its ruin: walls round nothing, broken off at uneven heights, and
 * what fell lying in and around them. So each building's ruin has its own outline and colours.
 */
const RUBBLE = `
  float salt=uSeed*3.7+float(KIND)*1.9;
  float at=noise(p.xy*2.7/WS+salt), nick=noise(p.xy*13./WS+salt);
  float broken=WS*(.07+.85*smoothstep(.42,.74,at)+.13*nick)*(.70+.15*uLevel);
#if KIND==5 || KIND==9
  broken=min(broken,.52); // or dishes and barrels would hang in the air
#endif
  float wall=max(max(was.x,-was.x-.045*WS),p.z-broken);
  ADD(wall*.7,was.y);
  // A heap, highest in the middle, and lumps on it.
  float l=length(p.xy), heap=WS*(.26*smoothstep(.78,.10,l)*noise(p.xy*3.6/WS+salt+9.)-.035+.05*nick);
#if KIND==3
  heap-=smoothstep(pit+.06,pit,length(p.xy-vec2(-.12,-.05))); // a pit stays open
#elif KIND==15 || HARBOUR
  heap-=smoothstep(KIND==15?.58:.84,KIND==15?.52:.78,l);
#endif
  if(p.z<heap+.35*WS&&l<.95){
    ADD(max(p.z-heap,l-.84)*.6,CON);
    for(int k=0;k<2;k++){
      float cell=(k==0?.27:.17)*WS; vec2 c=floor(p.xy/cell+float(k)*.5), o=(c+.5-float(k)*.5)*cell; float luck=h2(c+salt+float(k)*17.);
      if(luck<.52||length(o)>.76) continue;
      vec3 q=p-vec3(o,heap+cell*.08); q.xy=rot(luck*19.)*q.xy; q.xz=rot((luck-.6)*1.7)*q.xz;
      ADD(rbox(q,cell*vec3(.16+.20*fract(luck*7.),.12+.12*fract(luck*13.),.05+.13*fract(luck*23.)),.006)*.7,luck>.90?STEEL:luck>.74?was.y:CON);
    }
  }
  // Girders that came down across it.
  for(int k=0;k<2;k++){ float a=h1(salt+float(k)*5.)*6.2832; vec2 u=vec2(cos(a),sin(a)), o=vec2(-u.y,u.x)*(h1(salt+float(k))-.5)*.7;
    ADD(cap(p,vec3(o-u*.42*(WS+.3),.05*WS),vec3(o+u*.34*(WS+.3),WS*(.12+.30*h1(salt+float(k)*3.))),.016*WS+.004),STEEL); }
`;
const MODELS = `
precision highp float;
uniform vec2 uRes; uniform float uNight, uSeed, uMode;
uniform float uLevel; // 1 to 3, and the Hub's 1 to 4 for a Camp to a City
uniform float uWorn; // 1 for a building that nobody looks after: no light, and grime
uniform vec4 uTint, uCap; // the colour a world lends its buildings, and what lies on their roofs, each with how much
#define L2 (uLevel>1.5)
#define L3 (uLevel>2.5)
const float K = 0.78; // how far a unit of height moves up the screen
#define PORT (KIND==22)
#define HARBOUR (PORT&&GENTLE==0)
#define MONUMENT (KIND>=17&&KIND<22)
#define GREAT (KIND>=12&&KIND<17||PORT)
#define SPACE (MONUMENT&&uLevel>1.5) // a monument that floats
#if GREAT
#define TOP 2.75
#define WS .42
#else
#define TOP 2.05 // nothing is higher
#define WS 1. // the size of windows, which are smaller on things drawn larger
#endif
vec2 R;
#define ADD(d,m) { float _d=(d); if(_d<R.x) R=vec2(_d,m); }
float h1(float n){ return fract(sin(n*127.1+3.7)*43758.5453); }
float h2(vec2 p){ return fract(sin(dot(p,vec2(127.1,311.7)))*43758.5453); }
float noise(vec2 p){ vec2 i=floor(p),f=fract(p); f=f*f*(3.-2.*f); return mix(mix(h2(i),h2(i+vec2(1,0)),f.x),mix(h2(i+vec2(0,1)),h2(i+vec2(1,1)),f.x),f.y); }
mat2 rot(float a){ float c=cos(a),s=sin(a); return mat2(c,s,-s,c); }
float box(vec3 p, vec3 b){ vec3 q=abs(p)-b; return length(max(q,0.))+min(max(q.x,max(q.y,q.z)),0.); }
float rbox(vec3 p, vec3 b, float r){ return box(p,b-r)-r; }
float cyl(vec3 p, float r, float h){ vec2 d=vec2(length(p.xy)-r,abs(p.z)-h); return min(max(d.x,d.y),0.)+length(max(d,0.)); }
float cap(vec3 p, vec3 a, vec3 b, float r){ vec3 pa=p-a,ba=b-a; return length(pa-ba*clamp(dot(pa,ba)/dot(ba,ba),0.,1.))-r; }
float hexa(vec2 p, float r){ p=abs(p); return max(p.x, p.x*.5+p.y*.866)-r*.866; }
float hexp(vec3 p, float r, float h){ vec2 d=vec2(hexa(p.xy,r),abs(p.z)-h); return min(max(d.x,d.y),0.)+length(max(d,0.)); }
float torus(vec3 p, float a, float b){ return length(vec2(length(p.xy)-a,p.z))-b; }
float domeS(vec3 p, float r){ return max(length(p)-r,-p.z); }
// Materials
#define CON 1.
#define WHITE 2.
#define DARK 3.
#define TOWER 4.
#define ACC 5.
#define LEAF 6.
#define ORANGE 7.
#define CROP 8.
#define PAD 9.
#define BOXES 10.
#define DOME 11.
#define WATER 12.
#define REDM 13.
#define STEEL 14.
#define PIT 15.
#define GLASSH 16.
#define ROOF 17.
#define ORE 18.
#define SOIL 19.
#define WARM 20.
#define CROSS 21.
#define LAWN 22.
#define COOL 23.
#define PATH 24.
#define MAGMA 25.
#define GOLD 26.
#define MARBLE 27.
#define SLATE 28.
#define GLASSC 29.5
#define WARM2 20.2
void tree(vec3 p, float s){ if(length(p-vec3(0,0,s))>s*2.4+R.x) return; ADD(cyl(p-vec3(0,0,s*.4),s*.16,s*.5),SOIL); ADD(length(p-vec3(0,0,s*1.25))-s*.78+.018*sin(p.x*60.)*sin(p.y*55.)*sin(p.z*50.),LEAF); }
void house(vec3 p, vec3 b){ ADD(rbox(p-vec3(0,0,b.z),b,.012),TOWER); ADD(box(p-vec3(0,0,b.z*2.),vec3(b.x*.86,b.y*.86,.018)),ROOF); }
void hdome(vec3 p, float r){ ADD(cyl(p-vec3(0,0,.05),r*1.04,.07),STEEL); ADD(domeS(p-vec3(0,0,.1),r),DOME); }

#if GREAT
${PROJECT_SHAPES}
#elif MONUMENT
${MONUMENT_SHAPES}
#endif
vec2 map(vec3 p){
  R=vec2(9.,0.);
#if GREAT
  float pad=max(flower(p.xy),abs(p.z+.6)-.63);
#else
  float pad=hexp(p-vec3(0,0,-.28),.925,.31);
#endif
#if KIND==3
  float pit=.33+.09*uLevel;
  for(int i=0;i<4;i++){ float f=float(i); if(f>uLevel) break; pad=max(pad,-cyl(p-vec3(-.12,-.05,-.1-f*.055+.2),pit-f*.125,.2+f*.055)); }
  ADD(pad, length(p.xy-vec2(-.12,-.05))<pit+.02&&p.z<.022?PIT:PAD);
#elif KIND==11
#elif KIND==15
  { float deep=L3?.95:L2?.55:.2; for(int i=0;i<5;i++){ float f=float(i); pad=max(pad,-cyl(p,.50-f*.065,deep*(.25+f*.1875))); }
  ADD(pad, length(p.xy)<.53&&p.z<.022?PIT:PAD); ADD(cyl(p-vec3(0,0,-deep*.97),.27,.02),MAGMA); ADD(max(abs(length(p.xy)-.52)-.012,abs(p.z-.05)-.03),13.5); }
#elif PORT
${PORT_PAD}
#elif GREAT
  ADD(pad,PAD);
#else
#if MONUMENT
  if(SPACE){ // a disc with a keel below it and lights round its rim
    vec3 q=pol(p,12.,0.); ADD(cyl(p-vec3(0,0,-.05),.84,.05),STEEL); ADD(torus(p-vec3(0,0,-.05),.85,.028),GOLD); ADD(length(q-vec3(.86,0,-.05))-.034,ACC);
    ADD(max(cone(p,vec3(0,0,-.12),vec3(0,0,-.52),.50,.10),p.z+.05)*.8,DARK); ADD(torus(p-vec3(0,0,-.34),.30,.025),ACC); ADD(length(p-vec3(0,0,-.66))-.075,ACC);
  } else {
#else
  {
#endif
  ADD(pad,PAD);
  // A kerb round every plot.
  ADD(max(hexp(p-vec3(0,0,.03),.925,.03),-hexp(p-vec3(0,0,.03),.885,.1)),CON); }
#endif
#if RUIN
  vec2 under=R; R=vec2(9.,0.); vec3 place=p; // some models move p
#endif
#if KIND==0
  #if GENTLE
  ADD(cyl(p-vec3(0,0,.05),.66,.05),CON); ADD(cyl(p-vec3(0,0,.12),.5,.04),WHITE);
  float tall=.28+.18*uLevel;
  { vec3 q=p; q.xy=rot(p.z*.35)*q.xy; float w=.27-.09*p.z; ADD(rbox(q-vec3(0,0,.06+.76*tall),vec3(w,w,.76*tall),.04)*.75,TOWER); }
  if(L3){ ADD(torus(p-vec3(0,0,.95*tall),.36,.055),WHITE); ADD(torus(p-vec3(0,0,.95*tall),.415,.03),ACC); } ADD(torus(p-vec3(0,0,.1),.665,.025),ACC);
  if(L2) for(int i=0;i<4;i++){ float a=float(i)*1.5708+.785; vec3 q=p-vec3(cos(a)*.4,sin(a)*.4,0.); ADD(cyl(q-vec3(0,0,.3),.1,.24),TOWER); ADD(cyl(q-vec3(0,0,.56),.11,.022),ACC); }
  ADD(cap(p,vec3(0,0,1.5*tall),vec3(0,0,1.5*tall+.52),.014),STEEL); ADD(length(p-vec3(0,0,1.5*tall+.28))-.07,ACC);
  for(int i=0;i<6;i++){ float a=float(i)*1.0472+.52; tree(p-vec3(cos(a)*.75,sin(a)*.75,.03),.06); }
  #else
  float big=.28+.08*uLevel;
  ADD(cyl(p-vec3(0,0,.08),big+.12,.09),STEEL); ADD(cyl(p-vec3(0,0,.13),big+.135,.018),ACC);
  ADD(domeS(p-vec3(0,0,.16),big),DOME);
  if(L2){ float a=atan(p.y,p.x); float s=6.2832/8.; a=mod(a+s*.5,s)-s*.5; vec3 q=vec3(cos(a),sin(a),0.)*length(p.xy); q.z=p.z; ADD(rbox(q-vec3(big+.08,0,.14),vec3(.09,.075,.17),.02),CON); }
  { vec3 q=p-vec3(0,0,big-.6); ADD(cyl(q-vec3(0,0,.8),.13,.09),STEEL); ADD(torus(q-vec3(0,0,.84),.15,.022),ACC); ADD(cap(q,vec3(0,0,.85),vec3(0,0,1.45),.018),STEEL); ADD(length(q-vec3(0,0,1.45))-.05,ACC);
  ADD(cap(q,vec3(-.09,0,1.15),vec3(.09,0,1.15),.012),STEEL); }
  #endif
#elif KIND==1
  #if GENTLE
  ADD(max(rbox(p-vec3(0,0,.05),vec3(.66,.6,.06),.03),hexa(p.xy,.84)),CON);
  for(int i=0;i<5;i++){ float f=float(i); if(f+uLevel<2.5) continue; vec2 c=i==0?vec2(-.32,.3):i==1?vec2(.3,.34):i==2?vec2(-.02,.04):i==3?vec2(-.38,-.28):vec2(.36,-.24);
    float t=(.17+.2*h1(uSeed*7.+f*3.)+(i<3?.12:0.))*(L3?1.:L2?.66:.40); vec3 q=p-vec3(c,.1);
    if(h1(uSeed*3.+f)>.72){ ADD(cyl(q-vec3(0,0,t),.155,t),TOWER); ADD(cyl(q-vec3(0,0,t*2.),.13,.02),ROOF); }
    else { float w=.14+.04*h1(f+uSeed); house(q,vec3(w,.13,t)); if(L3&&h1(f*5.+uSeed)>.4) house(q-vec3(0,0,t*2.),vec3(w*.6,.08,.08)); }
  }
  tree(p-vec3(0.,-.5,.09),.07); tree(p-vec3(-.14,-.46,.09),.055); tree(p-vec3(.12,-.42,.09),.05); tree(p-vec3(-.62,.02,.03),.07); tree(p-vec3(.62,.06,.03),.07);
  #else
  { vec3 q=p; q.xy=rot(floor(uSeed*3.)*2.094)*q.xy;
    if(L3){
    ADD(cap(q,vec3(-.32,.24,.1),vec3(.32,.22,.1),.075),STEEL); ADD(cap(q,vec3(-.32,.24,.1),vec3(0,-.34,.1),.075),STEEL); ADD(cap(q,vec3(.32,.22,.1),vec3(0,-.34,.1),.075),STEEL);
    hdome(q-vec3(-.34,.24,0),.29); hdome(q-vec3(.34,.22,0),.27); hdome(q-vec3(0,-.34,0),.31);
    ADD(cyl(q-vec3(0,.02,.2),.09,.2),STEEL); ADD(cyl(q-vec3(0,.02,.41),.1,.018),WARM);
    } else if(L2){ ADD(cap(q,vec3(-.34,.14,.1),vec3(.34,-.14,.1),.075),STEEL); hdome(q-vec3(-.35,.14,0),.32); hdome(q-vec3(.35,-.14,0),.32); ADD(cyl(q-vec3(0,0,.13),.085,.13),STEEL); ADD(cyl(q-vec3(0,0,.27),.095,.018),WARM); }
    else { hdome(p,.40); ADD(rbox(p-vec3(0,-.44,.1),vec3(.1,.1,.1),.02),STEEL); ADD(box(p-vec3(0,-.545,.09),vec3(.05,.01,.07)),WARM); } }
  #endif
#elif KIND==2
  for(int i=0;i<2;i++){ if(float(i)+1.5>uLevel) break; vec3 q=p-vec3(i==0?-.36:.34,i==0?.2:.28,0.); float z=clamp(q.z/.95,0.,1.); float r=.3-.3*z+.2*z*z; float d=max(abs(length(q.xy)-r)-.022,abs(q.z-.46)-.46)*.8; ADD(d,COOL); ADD(cyl(q-vec3(0,0,.84),.17,.01),ACC); }
  if(!L2) p.y-=.36; // a reactor alone stands in the middle
  ADD(cyl(p-vec3(0,-.36,.12),.3,.12),CON); ADD(domeS(p-vec3(0,-.36,.24),.24),WHITE); ADD(torus(p-vec3(0,-.36,.24),.27,.035),ACC); ADD(cyl(p-vec3(0,-.36,.47),.075,.04),ACC);
  if(L2) ADD(cap(p,vec3(-.36,.2,.1),vec3(0,-.36,.1),.05),STEEL); if(L3) ADD(cap(p,vec3(.34,.28,.1),vec3(0,-.36,.1),.05),STEEL);
  ADD(rbox(p-vec3(.55,-.26,.1),vec3(.1,.13,.1),.01),DARK); ADD(rbox(p-vec3(-.55,-.28,.1),vec3(.1,.13,.1),.01),DARK);
  for(int i=0;i<3;i++){ ADD(cyl(p-vec3(.55,-.35+float(i)*.09,.24),.026,.06),ACC); ADD(cyl(p-vec3(-.55,-.37+float(i)*.09,.24),.026,.06),ACC); }
#elif KIND==3
  { float k=.40+.2*uLevel; vec3 q=(p-vec3(-.12,.1,0.))/k; vec2 was=R; R=vec2(9.,0.);
    ADD(cap(q,vec3(-.42,-.3,0),vec3(-.05,0,1.02),.03),ORANGE); ADD(cap(q,vec3(.36,-.3,0),vec3(.05,0,1.02),.03),ORANGE); ADD(cap(q,vec3(-.4,.42,0),vec3(-.05,.04,1.02),.03),ORANGE); ADD(cap(q,vec3(.36,.42,0),vec3(.05,.04,1.02),.03),ORANGE);
    ADD(cap(q,vec3(-.24,-.16,.5),vec3(.21,-.16,.5),.02),ORANGE); ADD(cap(q,vec3(-.32,-.22,.27),vec3(.17,-.13,.6),.014),ORANGE); ADD(cap(q,vec3(.29,-.22,.27),vec3(-.2,-.13,.6),.014),ORANGE);
    vec3 w=(q-vec3(0,-.03,1.06)).xzy; ADD(max(abs(length(w.xy)-.13)-.022,abs(w.z)-.03),DARK); ADD(length(q-vec3(0,-.03,1.06))-.04,ACC);
    ADD(cap(q,vec3(0,-.03,1.),vec3(0,-.14,-.25),.012),DARK); ADD(rbox(q-vec3(0,-.13,.02),vec3(.07,.06,.08),.01),ORANGE); R.x*=k; if(was.x<R.x) R=was; }
  if(L3){ ADD(cap(p,vec3(-.02,-.3,-.1),vec3(.58,-.2,.42),.042),DARK); ADD(rbox(p-vec3(.6,-.2,.2),vec3(.03,.05,.2),.01),ORANGE); }
  { vec3 q=p-vec3(.58,-.42,0.); float d=(length(q.xy)*.8+q.z*.75-.2)*.75; ADD(max(d,-q.z)+.02*noise(p.xy*26.),ORE); }
  if(L2){ vec3 q=p-vec3(.58,.3,0.); ADD(rbox(q-vec3(0,0,.13),vec3(.13,.2,.13),.015),ORANGE); ADD(rbox(q-vec3(0,0,.27),vec3(.14,.21,.02),.01),DARK); }
#elif KIND==4
  if(L2){ vec3 q=p-vec3(-.05,.4,.02); float a=max(length(vec2(q.y*1.05,q.z))-.27,abs(q.x)-.5); a=max(a,-q.z); ADD(a,STEEL); ADD(box(q-vec3(.0,-.25,.07),vec3(.12,.03,.09)),WARM); ADD(box(q-vec3(-.32,-.25,.07),vec3(.1,.03,.09)),WARM); ADD(box(q-vec3(.32,-.25,.07),vec3(.1,.03,.09)),WARM); }
  for(int j=0;j<3;j++) for(int i=0;i<4;i++){ vec2 c=vec2(float(i)*.27-.405,-.06-float(j)*.19); if(abs(c.x)>.5&&j==2) continue; if(!L2&&h2(c*5.+uSeed)>.75) continue; float n=1.+floor(h2(c*9.+uSeed)*(L2?uLevel-.01:1.99)); if(!L2) c.y+=.22; ADD(rbox(p-vec3(c,.02+n*.062),vec3(.122,.062,n*.062),.006),BOXES); }
  if(L3){ ADD(box(p-vec3(-.66,-.16,.36),vec3(.02,.03,.36)),REDM+.5); ADD(box(p-vec3(.66,-.16,.36),vec3(.02,.03,.36)),REDM+.5); ADD(box(p-vec3(0,-.16,.72),vec3(.7,.045,.03)),REDM+.5); ADD(box(p-vec3(.22,-.16,.66),vec3(.06,.06,.04)),DARK); ADD(cap(p,vec3(.22,-.16,.62),vec3(.22,-.16,.45),.008),DARK); }
#elif KIND==5
  { vec3 q=p-(L2?vec3(-.34,.24,0.):vec3(0.,.16,0.)); ADD(cyl(q-vec3(0,0,.17),.3,.17),WHITE); ADD(cyl(q-vec3(0,0,.3),.305,.022),ACC); float d=domeS(q-vec3(0,0,.34),.29); vec3 s=q-vec3(0,0,.34); s.xy=rot(.45)*s.xy; d=max(d,-box(s-vec3(0,-.2,.2),vec3(.055,.24,.24))); ADD(d,WHITE); ADD(cap(q,vec3(0,0,.4),vec3(.1,-.22,.66),.05),ACC); }
  if(L2){ vec3 q=p-vec3(.36,.24,0.); ADD(cyl(q-vec3(0,0,.2),.05,.22),STEEL); vec3 a=normalize(vec3(-.25,-.62,.74)); vec3 c=vec3(0,0,.5)+a*.32; float d=max(abs(length(q-c)-.42)-.014,dot(q-c,a)+.24); ADD(d*.9,WHITE); ADD(cap(q,vec3(0,0,.5)-a*.08,vec3(0,0,.5)+a*.3,.014),STEEL); ADD(length(q-vec3(0,0,.5)-a*.31)-.045,ACC); }
  #if GENTLE
house(p-vec3(L3?-.12:0.,-.38,.02),vec3(L2?.42:.26,.14,L2?.13:.08)); ADD(box(p-vec3(L3?-.12:0.,-.38,L2?.3:.2),vec3(L2?.3:.18,.08,.02)),ACC); if(L3) house(p-vec3(.46,-.3,.02),vec3(.13,.18,.2));
  #else
  for(int i=0;i<3;i++){ if(float(i)>=uLevel) break; vec3 q=p-vec3(.2-.2*uLevel+float(i)*.4-(L3?.02:0.),-.4,.02); float d=max(length(vec2(q.x,q.z))-.17,abs(q.y)-.2); ADD(max(d,-q.z),WHITE); ADD(max(abs(length(vec2(q.x,q.z))-.172)-.008,abs(q.y)-.03),ACC); ADD(box(q-vec3(0,-.2,.06),vec3(.07,.012,.05)),ACC); }
  #endif
#elif KIND==6
  { float k=L3?1.:L2?.86:.72; vec3 q=(p-vec3(0,.12,0.))/k; vec2 was=R; R=vec2(9.,0.); if(!L3) q.z+=L2?.07:.14; float a=rbox(q-vec3(0,0,.2),vec3(.6,.22,.2),.03), b=rbox(q-vec3(0,0,.2),vec3(.22,.56,.2),.03); ADD(min(a,b),WHITE); ADD(rbox(q-vec3(0,0,.42),vec3(.46,.105,.035),.01),CROSS); ADD(rbox(q-vec3(0,0,.42),vec3(.105,.42,.035),.01),CROSS); R.x*=k; if(was.x<R.x) R=was; }
  if(L3){ ADD(cyl(p-vec3(.45,-.38,.05),.21,.03),DARK); ADD(torus(p-vec3(.45,-.38,.08),.18,.014),WARM); ADD(box(p-vec3(.4,-.38,.085),vec3(.016,.09,.006)),WHITE); ADD(box(p-vec3(.5,-.38,.085),vec3(.016,.09,.006)),WHITE); ADD(box(p-vec3(.45,-.38,.085),vec3(.05,.016,.006)),WHITE); }
  if(L2){ ADD(rbox(p-vec3(-.42,-.4,.1),vec3(.13,.07,.07),.02),WHITE); ADD(box(p-vec3(-.42,-.4,.1),vec3(.133,.073,.018)),CROSS); ADD(rbox(p-vec3(-.42,-.4,.18),vec3(.03,.05,.015),.008),CROSS); }
  #if GENTLE
  tree(p-vec3(-.55,.5,.03),.08); tree(p-vec3(.55,.5,.03),.08); tree(p-vec3(-.66,-.18,.03),.06);
  #endif
#elif KIND==7
  { float g=.03+.05*noise(p.xy*3.+uSeed*5.); ADD(max(hexp(p-vec3(0,0,.05),.86,.06),p.z-g-.03)*.8,LAWN); }
  if(L2){ ADD(max(length((p-vec3(.2,-.2,.085)).xy*vec2(1.,1.35))-.27,abs(p.z-.085)-.012),WATER);
  ADD(max(abs(length(p.xy-vec2(.2,-.17))-.42)-.035,abs(p.z-.085)-.012),PATH); } else ADD(max(max(abs(p.x+p.y*.3)-.05,abs(p.z-.085)-.012),hexa(p.xy,.86)),PATH);
  if(L3){ ADD(cyl(p-vec3(.2,-.16,.1),.05,.06),CON); ADD(cap(p,vec3(.2,-.16,.1),vec3(.2,-.16,.3),.018),ACC); }
  for(int i=0;i<13;i++){ float f=float(i); if(!L3&&h1(f*1.7+2.)>(L2?.72:.5)) continue; float a=f*2.399+uSeed; float r=.18+.58*sqrt((f+.5)/13.); vec2 c=vec2(cos(a),sin(a))*r; if((L2?length((c-vec2(.2,-.18))*vec2(1.,1.2))<.42:abs(c.x+c.y*.3)<.17)||hexa(c,.76)>0.) continue; tree(p-vec3(c,.07),.095+.05*h1(f+uSeed)); }
#elif KIND==8
  #if GENTLE
  { float ridge=.028*sin(p.y*62.); vec3 q=p-vec3(-.16,-.2,.05); ADD(max(box(q,vec3(.52,.42,.045)),max(p.z-.07-ridge,hexa(p.xy,.85)))*.7,CROP); }
  if(L2) ADD(max(max(box(p-vec3(-.3,.46,.05),vec3(.3,.18,.045)),p.z-.075-.028*sin(p.x*62.)),hexa(p.xy,.85))*.7,CROP);
  #else
  for(int i=0;i<3;i++){ if(float(i)>=uLevel) break; vec3 q=p-vec3(-.12,-.18+.2*uLevel-float(i)*.4,.02); float d=max(length(vec2(q.y,q.z))-.19,abs(q.x)-.5); ADD(max(d,-q.z),GLASSH); ADD(max(max(abs(length(vec2(q.y,q.z))-.185)-.012,abs(abs(q.x)-.5)-.02),-q.z),STEEL); }
  #endif
  { vec3 q=p-vec3(.58,.24,0.); if(L2){ ADD(cyl(q-vec3(0,0,.3),.12,.3),STEEL); ADD(domeS(q-vec3(0,0,.6),.12),WHITE); } q-=vec3(.0,-.27,0.); ADD(cyl(q-vec3(0,0,.23),.12,.23),STEEL); ADD(domeS(q-vec3(0,0,.46),.12),WHITE); }
  #if GENTLE
  if(L3){ vec3 q=p-vec3(.2,.46,.02); float d=max(abs(q.x)*.7+q.z*.7-.24,max(abs(q.y)-.15,abs(q.x)-.17)); ADD(max(d,-q.z)*.9,GLASSH); }
  { vec3 q=p-vec3(.55,-.36,.02); ADD(rbox(q-vec3(0,0,.07),vec3(.07,.05,.05),.01),ACC); ADD(cyl((q-vec3(-.04,-.06,.05)).xzy,.045,.015),DARK); ADD(cyl((q-vec3(.05,-.06,.04)).xzy,.03,.015),DARK); }
  #endif
#elif KIND==9
  if(L2) ADD(max(hexp(p-vec3(0,0,.12),.84,.13),-hexp(p-vec3(0,0,.2),.7,.2)),CON);
  if(L3){ float a=atan(p.y,p.x); float s=6.2832/6.; a=mod(a+s*.5,s)-s*.5; vec3 q=vec3(cos(a),sin(a),0.)*length(p.xy); q.z=p.z; ADD(rbox(q-vec3(.68,0,.18),vec3(.07,.11,.2),.02),DARK); ADD(box(q-vec3(.68,0,.39),vec3(.03,.07,.012)),REDM); }
  ADD(cyl(p-vec3(0,0,.1),.44,.1),STEEL); ADD(cyl(p-vec3(0,0,.21),.4,.022),REDM); ADD(cyl(p-vec3(0,0,.27),.32,.07),DARK);
  { vec3 q=p-vec3(0,0,.46); q.xy=rot(.62)*q.xy; vec3 b=q; b.xz=rot(-.0)*b.xz; ADD(rbox(b-vec3(.04,0,0),vec3(.25,.23,.14),.05),STEEL); ADD(rbox(b-vec3(.06,0,.14),vec3(.16,.08,.05),.02),REDM);
    for(int i=0;i<2;i++){ if(!L2&&i>0) break; float y=!L2?0.:i==0?.12:-.12; vec3 e=vec3(-.84,y,.36); ADD(cap(b,vec3(-.1,y,.03),e,.05),DARK); ADD(cap(b,vec3(-.18,y,.065),vec3(-.44,y,.182),.072),STEEL); ADD(cap(b,e,e+vec3(-.07,0,.032),.068),DARK); ADD(length(b-e-vec3(-.13,0,.055))-.04,REDM); } }
#elif KIND==10
  ADD(cyl(p-vec3(0,0,.06),.6,.06),CON); ADD(torus(p-vec3(0,0,.12),.55,.022),ACC);
  for(int i=0;i<3;i++){ float a=float(i)*2.0944+.52; vec3 b=vec3(cos(a),sin(a),0.); ADD(cap(p,b*.42+vec3(0,0,.05),b*.08+vec3(0,0,.95),.045),STEEL); ADD(rbox(p-b*.45-vec3(0,0,.14),vec3(.1,.1,.12),.03),DARK); ADD(cyl(p-b*.45-vec3(0,0,.28),.06,.03),ACC); }
  for(int i=0;i<3;i++){ float f=float(i); if(f>=uLevel) break; ADD(torus(p-vec3(0,0,.42+f*.2),.27-f*.05,.028),ACC); }
  ADD(cyl(p-vec3(0,0,.98),.1,.05),STEEL); ADD(length(p-vec3(0,0,1.14))-.07-.02*uLevel,ACC);
#elif KIND==11
  #if GENTLE
  ADD(cyl(p-vec3(0,0,.02),.2,.03),LAWN); tree(p-vec3(-.06,.05,.02),.1); tree(p-vec3(.09,-.05,.02),.075);
  ADD(cap(p,vec3(.02,-.15,0),vec3(.02,-.15,.36),.012),DARK); ADD(length(p-vec3(.02,-.15,.38))-.035,WARM);
  #else
  ADD(cyl(p-vec3(-.04,.02,.12),.12,.13),STEEL); ADD(domeS(p-vec3(-.04,.02,.25),.12),STEEL); ADD(cap(p,vec3(.05,-.05,.08),vec3(.2,-.12,.02),.035),ORANGE);
  ADD(cap(p,vec3(.12,.12,0),vec3(.12,.12,.4),.013),DARK); ADD(length(p-vec3(.12,.12,.42))-.035,WARM);
  #endif
${PROJECT_MAP}${MONUMENT_MAP}#elif PORT
${PORT_MAP}#endif
#if RUIN
  { vec2 was=R; R=under; p=place; ${RUBBLE} }
#endif
  return R;
}
vec3 normal(vec3 p){ vec2 e=vec2(.003,-.003); return normalize(e.xyy*map(p+e.xyy).x+e.yyx*map(p+e.yyx).x+e.yxy*map(p+e.yxy).x+e.xxx*map(p+e.xxx).x); }
const vec3 SUN=vec3(-.62,-.34,.71);
float shadow(vec3 p){ float r=1.,t=.02; for(int i=0;i<34;i++){ float d=map(p+SUN*t).x; r=min(r,9.*d/t); t+=clamp(d,.012,.12); if(r<.02||t>2.4) break; } return clamp(r,0.,1.); }
vec3 accent(){
#if KIND==0
  return vec3(.25,1.,.6);
#elif KIND==2
  return vec3(1.,.8,.16);
#elif KIND==3
  return vec3(1.,.5,.14);
#elif KIND==5
  return vec3(.2,.68,1.);
#elif KIND==7
  return vec3(.5,.9,1.);
#elif KIND==8
  return vec3(.95,.7,.12);
#elif KIND==10 || KIND==16
  return vec3(.66,.42,1.);
#elif KIND==12
  return vec3(.35,1.,.95);
#elif KIND==14
  return vec3(.2,.68,1.);
#elif KIND==15
  return vec3(1.,.36,.10);
#elif KIND==17
  return vec3(1.,.86,.45);
#elif KIND==18
  return vec3(.55,.92,1.);
#elif KIND==19
  return vec3(.30,.85,1.);
#elif KIND==20
  return vec3(.75,.50,1.);
#elif PORT
  return vec3(1.,.34,.55);
#elif KIND==21
  return vec3(.35,.75,1.);
#else
  return vec3(1.,.75,.4);
#endif
}
void paint(vec3 p, vec3 n, float m, out vec3 a, out vec3 e, out float gloss){
  a=vec3(.6); e=vec3(0.); gloss=.1; float g=noise(p.xy*23.+p.z*17.);
  vec3 lit=vec3(1.,.66,.28);
#if GENTLE
  vec3 wall=vec3(.80,.84,.87), padc=vec3(.44,.46,.47), con=vec3(.62,.63,.62), steel=vec3(.62,.68,.73);
#else
  vec3 wall=vec3(.74,.71,.66), padc=vec3(.36,.32,.29), con=vec3(.47,.43,.39), steel=vec3(.47,.50,.54);
#endif
  if(m<1.5){ a=con*(.88+.2*g); }
  else if(m<2.5){ a=wall*(.94+.1*g); gloss=.35; if(abs(n.z)<.35){ float s=smoothstep(.45,.5,abs(fract(p.z/(.13*WS))-.5)); a*=1.-.3*s; float u=abs(n.x)>abs(n.y)?p.y:p.x; vec2 c=vec2(floor(u/(.06*WS)),floor(p.z/(.13*WS))); vec2 f=vec2(fract(u/(.06*WS)),fract(p.z/(.13*WS))); if(f.x>.25&&f.x<.8&&f.y>.35&&f.y<.75){ a=vec3(.12,.17,.22); if(h2(c+uSeed)>.4) e=lit*.9; } } }
  else if(m<3.5){ a=vec3(.13,.15,.18)*(.9+.3*g); gloss=.4; }
  else if(m<4.5){ // glass towers
    float ang=atan(n.y,n.x); float u=abs(n.x)>abs(n.y)?p.y:p.x; vec2 cs=vec2(.052,.068)*WS; vec2 c=floor(vec2(u,p.z)/cs), f=fract(vec2(u,p.z)/cs);
    vec3 tint=mix(vec3(.22,.38,.50),vec3(.34,.50,.55),h1(uSeed+floor(p.x*2.5)));
    if(n.z>.6) a=vec3(.55,.6,.63); else { float fr=step(f.x,.14)+step(f.y,.24); a=fr>.5?wall*.9:tint*(.75+.5*h2(c)); gloss=fr>.5?.2:.9; if(fr<.5&&h2(c+uSeed*3.+floor(ang*2.))>.42) e=mix(lit,vec3(.65,.86,1.),step(.8,h2(c*1.7+4.)))*(.65+.5*h2(c+9.)); }
  }
  else if(m<5.5){ a=accent()*.8; e=accent()*.8; gloss=.5; }
  else if(m<6.5){ a=mix(vec3(.13,.36,.12),vec3(.36,.60,.20),noise(p.xy*38.+p.z*31.))*(.6+.5*n.z); }
  else if(m<7.5){ a=vec3(.93,.47,.12)*(.85+.2*g); gloss=.3; if(fract((p.x+p.y+p.z)*9.)>.86) a*=.35; }
  else if(m<8.5){ float s=floor((p.x+.7)/.35); float k=h1(s+(p.y>.27?7.:2.)); a=k<.34?vec3(.42,.66,.18):k<.67?vec3(.86,.72,.22):vec3(.24,.52,.2); a*=.75+.5*noise(p.xy*50.); if(n.z<.86) a=mix(a,vec3(.30,.20,.12),.35); }
  else if(m<9.5){ a=padc*(.85+.25*noise(p.xy*9.)); vec2 q=abs(fract(p.xy*5.)-.5); if(max(q.x,q.y)>.475) a*=.8; if(n.z<.5) a*=.6; }
  else if(m<10.5){ vec3 c=floor(vec3((p.x+.54)/(.27*WS),(p.y+.535)/(.19*WS),(p.z-.02)/(.124*WS))+vec3(0,0,-.001)); float k=h1(c.x*3.1+c.y*7.7+c.z*13.+uSeed); a=k<.22?vec3(.10,.42,.72):k<.42?vec3(.92,.62,.12):k<.6?vec3(.13,.55,.48):k<.78?vec3(.78,.80,.82):vec3(.72,.30,.16); float rib=fract((abs(n.y)>.5||n.z>.5?p.x:p.y)*34.); a*=.78+.3*step(.4,rib); }
  else if(m<11.5){ // glazed domes with ribs, warm inside
    float la=atan(p.y,p.x);
  #if KIND==0
    vec3 q=p-vec3(0,0,.16); float r=.6; 
  #else
    vec3 q=n; float r=1.; 
  #endif
    vec3 d=normalize(q); float el=asin(clamp(d.z,-1.,1.)); float az=atan(d.y,d.x); float rib=min(abs(fract(az*12./6.2832)-.5)*2.*cos(el)*.52, abs(fract(el*3.2+.5)-.5)*.62); float fr=smoothstep(.055,.03,rib);
    vec3 glass=mix(vec3(.34,.50,.56),vec3(.60,.74,.77),d.z); a=mix(glass,wall,fr); gloss=mix(1.,.2,fr);
    float pane=h2(vec2(floor(az*12./6.2832),floor(el*3.2+.5))+uSeed); e=(1.-fr)*(pane>.25?1.:.3)*(KIND==0?vec3(.75,.95,.55):lit)*(.45+.5*(1.-d.z));
  }
  else if(m<12.5){ a=vec3(.12,.42,.60)+.08*noise(p.xy*30.); gloss=1.; e=vec3(.02,.14,.2); }
  else if(m<13.2){ a=vec3(.86,.13,.10); e=vec3(1.,.16,.1)*.75; }
  else if(m<13.8){ a=vec3(.95,.72,.10)*(.9+.15*g); gloss=.3; }
  else if(m<14.5){ a=steel*(.9+.18*g); gloss=.55; float s=abs(fract(p.z/.1)-.5); if(s>.46) a*=.75; }
  else if(m<15.5){ float k=noise(p.xy*14.+p.z*9.); a=mix(vec3(.30,.18,.11),vec3(.52,.33,.19),k); if(n.z<.5) a*=.72; if(h2(floor(p.xy*22.))>.94) { a=vec3(.35,.75,.85); e=vec3(.1,.4,.5); } }
  else if(m<16.5){ // greenhouses, crops showing through
    float k=fract(p.x*7.); float bed=1.; a=mix(vec3(.16,.30,.12),mix(vec3(.34,.70,.20),vec3(.62,.82,.26),h1(floor(p.x*3.5)+floor(p.y*2.5)*5.)),bed); a*=(.65+.7*noise(p.xy*34.))*(.18+1.0*n.z*n.z); float sky=smoothstep(.8,1.,n.z)*(1.-uNight); a=mix(a,vec3(.78,.92,.92),.04+.4*sky); bool fr=k<.13; if(fr) a=wall*.9; gloss=fr?.2:1.; e=fr?vec3(0.):a*vec3(.85,.9,.5)*.95; }
  else if(m<17.5){ a=h1(floor(p.x*3.1)+floor(p.y*3.3)+uSeed)>.6?vec3(.30,.46,.24)*(.8+.4*g):vec3(.60,.64,.67); }
  else if(m<18.5){ a=mix(vec3(.45,.28,.17),vec3(.88,.55,.24),noise(p.xy*34.+p.z*20.)); gloss=.4; }
  else if(m<19.5) a=vec3(.32,.21,.13);
  else if(m<20.5){ a=vec3(.95,.78,.45); e=lit*1.1; }
  else if(m<21.5){ a=vec3(.05,.62,.30); e=vec3(.08,.95,.42)*.8; }
  else if(m<22.5){ a=mix(vec3(.24,.44,.15),vec3(.42,.60,.24),noise(p.xy*12.)); }
  else if(m<23.5){ a=con*1.12*(.92+.12*g); if(p.z>.66&&p.z<.76) a=vec3(.95,.72,.12); if(p.z<.12) a*=.7; }
  else if(m<24.5) a=vec3(.76,.70,.56);
  else if(m<25.5){ float k=noise(p.xy*11.); a=vec3(.9,.25,.05); e=mix(vec3(1.,.22,.03),vec3(1.,.78,.28),k)*1.25; }
  else if(m<26.5){ float s=abs(fract(atan(p.y,p.x)*16./6.2832)-.5); a=vec3(1.,.74,.26)*(.86+.2*g); if(s>.45) a*=.6; gloss=.9; e=vec3(.22,.13,.03); }
  else if(m<27.5){ a=mix(wall,vec3(.92,.92,.90),.45)*(.92+.12*g); gloss=.3; }
  else if(m>29.){ float u=atan(p.y,p.x)*16./6.2832; a=vec3(.16,.30,.38); gloss=1.; e=vec3(1.,.80,.46)*.85; if(abs(fract(u)-.5)>.42){ a=wall; e=vec3(0.);} }
  else { a=vec3(.20,.27,.38)*(.85+.3*g); gloss=.45; if(fract(p.z*46.)>.8) a*=.75; }
#if KIND==15
  if(m>14.5&&m<15.5) e+=vec3(1.,.34,.07)*smoothstep(-.12,-.85,p.z)*.95; // lit from below
#elif PORT
  if(m>14.5&&m<15.5) e+=vec3(1.,.62,.30)*smoothstep(-.3,-.95,p.z)*.95;
#elif KIND==16
  if(m>2.5&&m<3.5) a=vec3(.17,.16,.24)*(.9+.3*g);
#endif
  // What the world does to it. Accents, plants and goods keep their colours, or the buildings would be hard to tell apart.
  if(m<2.5||(m>3.5&&m<4.5)||(m>8.5&&m<9.5)||(m>13.8&&m<14.5)||(m>16.5&&m<17.5)||(m>22.5&&m<24.5)||(m>26.5&&m<27.5)) a=mix(a,uTint.rgb*(.18+dot(a,vec3(.68))),uTint.a);
  if(m<4.5||(m>8.5&&m<14.5)||(m>16.5&&m<17.5)||(m>22.5&&m<24.5)||m>25.5) a=mix(a,uCap.rgb*(.85+.25*g),uCap.a*(m>1.5&&m<2.5?.25:1.)*smoothstep(.55,.95,n.z)*smoothstep(.12,.70,noise(p.xy*4.+p.z*3.)+.30*g));
#if KIND==18
  if(m>26.2&&m<26.4){ a=vec3(.86,.60,.30)*(.82+.3*g); e=vec3(.12,.07,.02); }
  if(m>25.2&&m<25.8){ a=vec3(.42,.10,.13)*(.8+.3*g); e=vec3(0.); gloss=.2; } // the coat
#elif KIND==19
  if(m>27.2&&m<27.8){ float k=noise(p.xz*9.)*.6+noise(p.xz*21.)*.4; a=mix(vec3(.08,.32,.55),vec3(.32,.62,.30),smoothstep(.48,.58,k)); a=mix(a,vec3(.95),smoothstep(.62,.72,noise(p.xz*vec2(6.,17.)+4.))); e=a*.35; gloss=.6; }
#endif
#if RUIN
  // Plants have died. Over time the world covers what lies flat: with sand or snow, moss on green worlds, or ash.
  if(m>5.5&&m<6.5||m>21.5&&m<22.5) a=mix(vec3(.34,.27,.16),vec3(.52,.44,.27),g)*(.6+.5*n.z);
  { vec3 cover=uCap.a>.01?uCap.rgb:GENTLE==1?vec3(.27,.38,.17):vec3(.25,.23,.23); a=mix(a,cover*(.8+.35*g),.65*smoothstep(.45,.9,n.z)*smoothstep(.42,.66,noise(p.xy*5.+11.)+.25*g)); }
  a=mix(vec3(dot(a,vec3(.3,.59,.11))),a,.62)*(.52+.3*noise(p.xy*6.+p.z*5.)); e=vec3(0.); gloss*=.2;
#else
  if(uWorn>.5){ float grime=noise(p.xy*8.+p.z*6.); a=mix(vec3(dot(a,vec3(.3,.59,.11))),a,.42)*(.38+.34*grime); a=mix(a,vec3(.23,.15,.10),smoothstep(.55,.8,grime)*.55); e=vec3(0.); gloss*=.15; }
#endif
}
void main(){
  vec2 uv=(gl_FragCoord.xy/uRes*2.-1.)*1.6; uv.y+=.4;
  vec3 rd=normalize(vec3(0.,K,-1.)); vec3 ro=vec3(uv.x,uv.y-K*TOP,TOP);
  // The front faces of a plot reach below the ground, so stop there.
  float t=0.; vec2 h; bool hit=false; float tg=TOP/-rd.z; bool deep=KIND==3&&length(uv-vec2(-.12,-.05))<.6||KIND==15&&length(uv)<.52||HARBOUR&&length(uv)<.80; float far=SPACE?(TOP+.8)/-rd.z:deep?(TOP+(KIND==15||HARBOUR?1.:.65))/-rd.z:tg;
  for(int i=0;i<(KIND>=12?220:150);i++){ h=map(ro+rd*t); if(h.x<.0018){ hit=true; break; } t+=h.x*.86; if(t>far) break; }
  vec4 o=vec4(0.);
  vec3 day=vec3(1.06,1.0,.92)*1.18*(1.-uNight)+vec3(.24,.28,.44)*uNight*.7;
  vec3 sky=mix(vec3(.40,.47,.57),vec3(.13,.155,.23),uNight);
  if(hit){
    vec3 p=ro+rd*t, n=normal(p); float gloss; vec3 a,e; paint(p,n,h.y,a,e,gloss);
    float occ=0.; for(int i=1;i<5;i++){ float f=float(i)*.045; occ+=(f-map(p+n*f).x)*(1.1/float(i)); } occ=clamp(1.-occ*4.2,.25,1.);
    float s=shadow(p+n*.006);
    a=a*a; // to light
    vec3 l=a*(day*2.1*max(dot(n,SUN),0.)*s + sky*(.62+.38*n.z)*occ + vec3(.10,.09,.08)*max(-n.y,0.)*occ*(1.-uNight*.7));
    vec3 r=reflect(rd,n); float fr=pow(clamp(1.-dot(n,-rd),0.,1.),3.);
    l+=gloss*(day*pow(max(dot(r,SUN),0.),26.)*s*.9 + sky*fr*.55 + sky*max(r.z,0.)*.10);
    l+=e*e*mix(.06,1.35,uNight)*(.7+.3*occ);
    vec3 c=l/(l+.74)*1.40; c=pow(max(c,0.),vec3(.5)); c=mix(vec3(dot(c,vec3(.3,.59,.11))),c,1.12);
    o=vec4(c,1.);
#if RUIN
    { // The plot's edge crumbles, and the ground comes back through it.
#if GREAT
    float in_=-flower(p.xy);
#else
    float in_=-hexa(p.xy,.94);
#endif
    o.a=mix(1.,smoothstep(.16,.42,noise(p.xy*5./WS+uSeed*9.)+in_*3./WS-.42),smoothstep(.12*WS,.05*WS,p.z)); }
#endif
    if(uMode>.5){ o=vec4(pow(e,vec3(1.2)),max(e.x,max(e.y,e.z))); o.rgb*=1.; }
  } else if(uMode<.5&&!SPACE){ vec3 p=ro+rd*tg; float s=shadow(p+vec3(0,0,.01)); float edge=smoothstep(1.35,1.,length(p.xy)); o=vec4(vec3(.01,.02,.04)*.0,(1.-s)*.5*(1.-uNight*.5)*edge); }
#if (KIND==10 && !RUIN) || (KIND==7 && !GENTLE) || KIND==13
  { // a bubble over the whole plot
    #if KIND==10
    vec3 c=vec3(0,0,.02); float r=.71+.05*uLevel; vec3 tint=vec3(.62,.40,1.);
    #elif KIND==13
    vec3 c=vec3(0,0,.10); float r=.855; vec3 tint=vec3(.72,.92,1.);
    #else
    vec3 c=vec3(0,0,.02); float r=.80; vec3 tint=vec3(.75,.90,.95);
    #endif
    vec3 q=ro-c; float b=dot(q,rd), d=b*b-dot(q,q)+r*r;
    if(d>0.){ float tt=-b-sqrt(d); vec3 p=ro+rd*tt; if(p.z>(KIND==13?.12:0.)&&(!hit||tt<t)){ vec3 n=(p-c)/r; float f=pow(clamp(1.-dot(n,-rd),0.,1.),2.2); float el=asin(clamp(n.z,-1.,1.)), az=atan(n.y,n.x);
      #if KIND==10
      vec2 hx=vec2(az*2.6,el*4.2); float cell=abs(fract(hx.x+floor(hx.y)*.5)-.5); float w=max(smoothstep(.45,.5,cell),smoothstep(.44,.5,abs(fract(hx.y)-.5))); float al=.05+.5*f+.16*w; vec3 col=tint*(.8+.5*f);
      if(uMode>.5) al*=.5; if(uWorn>.5) al=0.;
      #elif KIND==13
      // Panes between the folds of an icosahedron, each split once more.
      vec3 v=n; vec3 nc=vec3(-.5,-.809017,.309017); for(int i=0;i<5;i++){ v.xy=abs(v.xy); v-=2.*min(0.,dot(v,nc))*nc; }
      float w=smoothstep(.016,.007,min(min(v.x,v.y),dot(v,nc))); w=max(w,.75*smoothstep(.010,.004,abs(dot(v,normalize(vec3(.42,.68,-.55)))-.02)));
      float sp=pow(max(dot(reflect(rd,n),SUN),0.),40.)*(1.-uNight); float al=.05+.30*f+.75*w+.7*sp; vec3 col=mix(tint,vec3(1.),w*.6+sp)*mix(.95,.55,uNight);
      if(!L3){ al=w*.8; if(!L2||p.z>.12+.40*(.8+.4*h1(floor(az*3.)))) al=0.; }
      if(uWorn>.5) col*=.45;
      if(uMode>.5) al=0.;
      #else
      float w=max(smoothstep(.465,.49,abs(fract(az*12./6.2832)-.5)+.05*(1.-cos(el))),smoothstep(.46,.485,abs(fract(el*2.6)-.5))); float sp=pow(max(dot(reflect(rd,n),SUN),0.),30.)*(1.-uNight); float al=.07+.34*f+.55*w+.6*sp; vec3 col=mix(tint,vec3(1.),w*.4+sp)*mix(.92,.42,uNight);
      if(uMode>.5) al=0.;
      #endif
      #if RUIN
      // Only shards of the glass are left, above a ragged edge.
      al*=step(p.z,.10+.55*noise(vec2(az*2.2+4.,1.))*noise(vec2(az*7.,3.))*2.); col*=.6;
      #endif
      al=clamp(al,0.,.9); o.rgb=mix(o.rgb,col,al); o.a=o.a+(1.-o.a)*al; } }
  }
#endif
  gl_FragColor=vec4(o.rgb*o.a,o.a);
}`;

/** `kind` counts the kinds in the harsh style, then again in the gentle one, and then both once more as ruins. */
export const townSource = (kind: number): string => {
  const style = Math.floor(kind / TOWN_KINDS.length);
  return `#define KIND ${kind % TOWN_KINDS.length}\n#define GENTLE ${style % 2}\n#define RUIN ${style > 1 ? 1 : 0}\n${MODELS}`;
};
