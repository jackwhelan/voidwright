/**
 * Grand projects as 3D models, for the shader in town-models.ts. Each covers a hex and the six around it, and is traced
 * into one picture that is PROJECT_SCALE times as big as a building's. uLevel is 1 for its foundations, 2 half way and 3 when it is done.
 */
export const PROJECT_KINDS = ['space_elevator', 'great_dome', 'university', 'deep_core', 'aegis_spire'];

/** One unit of a project's model in hex sizes: the reach of seven hexes. */
export const PROJECT_SCALE = Math.sqrt(7);

/** Shapes that only projects use. */
export const PROJECT_SHAPES = `
const float U=.37796; // the size of a hex here
vec3 pol(vec3 p, float n, float off){ float s=6.2832/n, a=atan(p.y,p.x)-off; a=mod(a+s*.5,s)-s*.5; return vec3(vec2(cos(a),sin(a))*length(p.xy),p.z); }
float sect(vec3 p, float n, float off){ float s=6.2832/n; return mod(floor((atan(p.y,p.x)-off)/s+.5),n); }
float flower(vec2 p){ vec3 q=pol(vec3(p,0.),6.,0.); return min(hexa(p,U*1.01),hexa(q.xy-vec2(U*1.7321,0.),U*.955)); }
void crane(vec3 p, float h, float a){ if(length(p.xy)>.5+R.x) return; p.xy=rot(a)*p.xy; ADD(box(p-vec3(0,0,h*.5),vec3(.014,.014,h*.5)),13.5); ADD(box(p-vec3(.12,0,h),vec3(.25,.012,.014)),13.5); ADD(box(p-vec3(-.1,0,h-.02),vec3(.035,.025,.03)),DARK); ADD(cap(p,vec3(0,0,h+.09),vec3(.3,0,h+.01),.005),DARK); ADD(cap(p,vec3(.27,0,h),vec3(.27,0,h-.22),.005),DARK); ADD(box(p-vec3(.27,0,h-.24),vec3(.03,.02,.018)),STEEL); }
`;

/** Follows the branches for buildings in map(). `pad` is the ground they stand on. */
export const PROJECT_MAP = `
#elif KIND==12
  // Space Elevator: a tower of six legs, and a cable that leaves the picture.
  { float H=L3?1.72:L2?1.0:.40;
  ADD(cyl(p-vec3(0,0,.06),.56,.05),CON); ADD(torus(p-vec3(0,0,.11),.555,.014),ACC);
  ADD(cyl(p-vec3(0,0,.17),.40,.09),TOWER); ADD(cyl(p-vec3(0,0,.27),.43,.014),MARBLE); ADD(torus(p-vec3(0,0,.285),.42,.010),ACC);
  float z=clamp(p.z,.2,H), r=.075+.30*exp(-(z-.2)*2.3); vec3 q=pol(p,6.,.5236);
  ADD(max(length(vec2(q.x-r,q.y))-.024,abs(p.z-(H+.2)*.5)-(H-.2)*.5)*.7,MARBLE);
  ADD(cyl(p-vec3(0,0,H*.5),.045,H*.5),STEEL);
  for(int i=0;i<5;i++){ float h=.5+float(i)*.27; if(h>H) break; float w=.075+.30*exp(-(h-.2)*2.3); ADD(torus(p-vec3(0,0,h),w,.013),STEEL); ADD(torus(p-vec3(0,0,h+.02),w+.012,.007),ACC); }
  if(L3){ ADD(cyl(p-vec3(0,0,1.72),.17,.022),MARBLE); ADD(torus(p-vec3(0,0,1.74),.175,.012),ACC); ADD(cyl(p-vec3(0,0,1.80),.085,.06),TOWER);
    ADD(cyl(p-vec3(0,0,2.4),.013,.62),ACC); for(int i=0;i<3;i++){ float a=float(i)*2.0944+.5; ADD(cyl(p-vec3(cos(a)*.05,sin(a)*.05,2.4),.004,.62),STEEL); }
    ADD(rbox(p-vec3(0,0,2.12),vec3(.055,.055,.075),.02),MARBLE); ADD(box(p-vec3(0,0,2.12),vec3(.058,.058,.02)),WARM); }
  // On the hexes around it, by turns: halls, and stacks of what goes up.
  vec3 s=pol(p,6.,0.); float k=sect(p,6.,0.);
  ADD(cap(s,vec3(.38,0,.2),vec3(.6,0,.13),.022),STEEL);
  if(mod(k,2.)<.5){ ADD(rbox(s-vec3(.67,0,.11),vec3(.10,.17,.09),.012),TOWER); ADD(box(s-vec3(.67,0,.205),vec3(.085,.15,.012)),ROOF); ADD(box(s-vec3(.74,0,.22),vec3(.02,.05,.03)),MARBLE); }
  else { vec3 b=s-vec3(.68,0,0.); vec2 c=vec2(clamp(floor(b.x/.075+.5),-1.,1.)*.075,clamp(floor(b.y/.15+.5),-1.,1.)*.15); float n=1.+floor(h2(c*7.+k)*2.99); ADD(box(b-vec3(c,.03+n*.025),vec3(.033,.068,n*.025)),BOXES); }
  if(!L3){ crane(p-vec3(-.42,.34,0.),L2?1.3:.8,.5); crane(p-vec3(.46,-.12,0.),L2?1.15:.65,2.6); } }
#elif KIND==13
  // Great Dome: a garden with one giant tree, under glass that main() lays over it.
  { float l=length(p.xy); float w=max(abs(l-.86)-.03,abs(p.z-.06)-.08); ADD(w,MARBLE); ADD(torus(p-vec3(0,0,.145),.86,.012),ACC);
  vec3 q=pol(p,6.,.5236); ADD(rbox(q-vec3(.875,0,.08),vec3(.045,.075,.11),.015),MARBLE); ADD(box(q-vec3(.92,0,.06),vec3(.006,.04,.055)),WARM);
  if(L2){ ADD(max(l-.83,p.z-.045-.03*noise(p.xy*4.))*.8,LAWN);
  ADD(max(length((p.xy-vec2(.28,-.30))*vec2(1.,1.5))-.27,abs(p.z-.07)-.012),WATER);
  ADD(max(abs(l-.42)-.02,abs(p.z-.066)-.012),PATH);
  for(int i=0;i<7;i++){ float f=float(i); if(!L3&&f>3.5) break; float a=f*.8976+.9; vec2 c=vec2(cos(a),sin(a))*(.60+.05*h1(f)); if(length((c-vec2(.28,-.30))*vec2(1.,1.5))<.33) continue; float t=.07+.09*h1(f*3.1); ADD(cyl(p-vec3(c,.05+t),.055,t),TOWER); ADD(cyl(p-vec3(c,.06+t*2.),.06,.01),LAWN); } }
  if(L3){ ADD(cap(p,vec3(-.10,.12,.03),vec3(-.08,.12,.42),.045-.02*clamp(p.z*2.,0.,1.)),SOIL);
    vec3 t=p-vec3(-.08,.12,.52); float b=.018*sin(p.x*38.)*sin(p.y*35.)*sin(p.z*36.); ADD((min(length(t*vec3(1.,1.,1.35))-.23,min(length(t-vec3(.18,-.05,-.06))-.13,length(t-vec3(-.17,-.07,-.08))-.12))+b)*.8,LEAF);
    for(int i=0;i<15;i++){ float f=float(i); float a=f*2.399+.4, r=.2+.58*sqrt((f+.5)/15.); vec2 c=vec2(cos(a),sin(a))*r; if(length((c-vec2(.28,-.30))*vec2(1.,1.5))<.32||length(c-vec2(-.08,.12))<.16||abs(r-.42)<.05) continue; tree(p-vec3(c,.05),.045+.025*h1(f)); } }
  else { crane(p-vec3(-.55,.30,0.),L2?1.25:.7,.4); crane(p-vec3(.50,-.2,0.),L2?1.0:.55,2.5); if(!L2) for(int i=0;i<5;i++){ float a=float(i)*1.2566+.4; ADD(box(p-vec3(cos(a)*.45,sin(a)*.45,.05),vec3(.10,.06,.03)),i<3?CON:STEEL); } } }
#elif KIND==14
  // University: a rotunda with a gold dome, a bell tower behind it, and halls round a court.
  { float l=length(p.xy); vec3 q=pol(p,6.,0.);
  ADD(max(l-.60,abs(p.z-.035)-.02),LAWN); ADD(max(min(abs(q.y)-.03,abs(l-.45)-.022),max(l-.62,abs(p.z-.05)-.015)),PATH);
  ADD(cyl(p-vec3(0,0,.05),.40,.04),MARBLE); ADD(cyl(p-vec3(0,0,.09),.365,.03),MARBLE);
  float H=L3?.36:L2?.22:.05; vec3 c=pol(p,16.,0.);
  ADD(cyl(p-vec3(0,0,.12+H*.5),.25,H*.5),WHITE); if(L2) ADD(length(vec2(c.x-.325,c.y))>.4?9.:max(length(vec2(c.x-.325,c.y))-.018,abs(p.z-.12-H*.5)-H*.5),MARBLE);
  if(L3){ ADD(cyl(p-vec3(0,0,.505),.355,.026),MARBLE); ADD(torus(p-vec3(0,0,.505),.357,.010),ACC); ADD(cyl(p-vec3(0,0,.56),.265,.04),MARBLE); ADD(domeS(p-vec3(0,0,.59),.255),GOLD); ADD(cyl(p-vec3(0,0,.88),.045,.05),MARBLE); ADD(cyl(p-vec3(0,0,.885),.05,.018),WARM); ADD(cap(p,vec3(0,0,.92),vec3(0,0,1.04),.010),GOLD); }
  // The halls, open to the south, with a tower on each hex.
  float g=L3?.085:L2?.06:.02; float gate=(p.y<0.&&abs(p.x)<.13)?1.:-1.;
  ADD(max(max(abs(l-.70)-.065,abs(p.z-g-.03)-g),gate*.05+(gate>0.?.13-abs(p.x):0.)),TOWER); if(L2) ADD(max(max(abs(l-.70)-.072,abs(p.z-g*2.-.035)-.010),gate>0.?.18-abs(p.x):-1.),ROOF);
  if(L2){ float t=(L3?.26:.13)+(mod(sect(p,6.,0.),2.)<.5?.07:0.); ADD(rbox(q-vec3(.72,0,t),vec3(.065,.065,t),.008),TOWER); if(L3){ vec3 r=q-vec3(.72,0,t*2.); float s=max(max(abs(r.x),abs(r.y))*.93+r.z*.42-.075,-r.z); ADD(s*.85,SLATE); ADD(length(r-vec3(0,0,.2))-.014,ACC); } }
  { vec3 b=p-vec3(0,.44,0.); float t=L3?.66:L2?.36:.06; ADD(rbox(b-vec3(0,0,t),vec3(.088,.088,t),.01),TOWER); if(L3){ ADD(box(b-vec3(0,0,1.33),vec3(.105,.105,.016)),MARBLE); ADD(box(b-vec3(0,0,1.40),vec3(.06,.06,.06)),WARM); vec3 e=vec3(abs(b.xy)-.08,b.z-1.40); ADD(box(e,vec3(.014,.014,.07)),MARBLE); ADD(box(b-vec3(0,0,1.475),vec3(.105,.105,.014)),MARBLE); vec3 r=b-vec3(0,0,1.49); ADD(max(max(abs(r.x),abs(r.y))*.93+r.z*.34-.098,-r.z)*.85,SLATE); ADD(length(r-vec3(0,0,.31))-.028,ACC); ADD(cyl((b-vec3(0,-.092,1.18)).xzy,.055,.008),WARM); } }
  for(int i=0;i<10;i++){ float a=float(i)*.6283+.3; if(!L2&&i>3) break; if(abs(cos(a)*.54)<.1&&sin(a)>0.) continue; tree(p-vec3(cos(a)*.535,sin(a)*.535,.05),.045); }
  if(!L3){ crane(p-vec3(-.36,.36,0.),L2?1.1:.6,.4); crane(p-vec3(.45,.05,0.),L2?.85:.5,2.4); } }
#elif KIND==15
  // Deep Core: a drill on four legs over a shaft that glows from below.
  { float H=L3?1.32:L2?.80:.0; vec3 q=pol(p,4.,.7854); float top=.17, foot=.62;
  if(L2){ vec3 f=vec3(foot,0,.02), t=vec3(mix(foot,top,H/1.32),0,H); ADD(cap(q,f,t,.036),ORANGE); ADD(rbox(q-vec3(foot,0,.03),vec3(.075,.075,.045),.012),CON);
    for(int i=0;i<3;i++){ float h=.32+float(i)*.36; if(h>H-.05) break; float w=mix(foot,top,h/1.32)*.7071; vec3 b=vec3(abs(p.xy),p.z-h); float o=max(b.x,b.y), n=min(b.x,b.y); ADD(max(max(abs(o-w),abs(b.z))-.014,n-w),ORANGE); float w2=mix(foot,top,(h+.32)/1.32)*.7071; if(h+.32<H){ vec3 e=b.x>b.y?vec3(p.y,b.x,b.z):vec3(p.x,b.y,b.z); ADD(cap(e,vec3(-w,w,0),vec3(w2,w2,.32),.010),ORANGE); ADD(cap(e,vec3(w,w,0),vec3(-w2,w2,.32),.010),ORANGE); } } }
  if(L3){ ADD(rbox(p-vec3(0,0,1.36),vec3(.22,.22,.035),.01),DARK); ADD(cyl(p-vec3(0,0,1.50),.15,.11),STEEL); ADD(torus(p-vec3(0,0,1.44),.155,.016),ACC); ADD(torus(p-vec3(0,0,1.56),.155,.016),ACC); ADD(domeS(p-vec3(0,0,1.61),.13),DARK); ADD(cap(p,vec3(.17,.15,1.38),vec3(.17,.15,1.82),.022),STEEL); ADD(cap(p,vec3(-.17,.15,1.38),vec3(-.17,.15,1.72),.022),STEEL); ADD(cyl(p-vec3(.17,.15,1.8),.026,.02),REDM);
    float tw=.012*sin(atan(p.y,p.x)*3.+p.z*42.); ADD(max(length(p.xy)-.052-tw,abs(p.z-.25)-1.1)*.7,STEEL); ADD(torus(p-vec3(0,0,.42),.085,.018),ACC); ADD(torus(p-vec3(0,0,.82),.085,.018),ACC); }
  // Around it: silos fed by belts, a mill, and what came up.
  for(int i=0;i<3;i++){ float a=float(i)*2.0944+1.5708; vec3 s=p-vec3(cos(a)*.76,sin(a)*.76,0.); if(!L2&&i>0) break; ADD(cyl(s-vec3(0,0,.17),.075,.17),STEEL); ADD(domeS(s-vec3(0,0,.34),.075),MARBLE); ADD(cyl(s-vec3(0,0,.27),.078,.012),ACC); vec3 s2=s-vec3(-sin(a)*.16,cos(a)*.16,0.); ADD(cyl(s2-vec3(0,0,.13),.065,.13),STEEL); ADD(domeS(s2-vec3(0,0,.26),.065),MARBLE); if(L3) ADD(cap(p,vec3(cos(a)*.44,sin(a)*.44,-.12),vec3(cos(a)*.74,sin(a)*.74,.38),.022),DARK); }
  { vec3 s=p-vec3(-.70,-.28,0.); ADD(rbox(s-vec3(0,0,.09),vec3(.12,.09,.08),.01),ORANGE); ADD(box(s-vec3(0,0,.18),vec3(.10,.07,.014)),DARK); ADD(box(s-vec3(0,-.095,.06),vec3(.07,.006,.03)),WARM); }
  for(int i=0;i<3;i++){ vec3 s=p-(i==0?vec3(.68,-.34,0.):i==1?vec3(.80,-.12,0.):vec3(.56,-.50,0.)); ADD(max((length(s.xy)*.8+s.z*.75-.09)*.75,-s.z)+.012*noise(p.xy*40.),ORE); }
  if(!L3){ crane(p-vec3(-.55,.42,0.),L2?1.2:.7,.3); crane(p-vec3(.60,.05,0.),L2?.9:.55,2.7); } }
#elif KIND==16
  // Aegis Spire: a dark blade with light in its edges, in a fortress of six emitters.
  { float f=flower(p.xy); ADD(max(abs(f+.055)-.022,abs(p.z-.06)-.075),CON); ADD(max(abs(f+.055)-.008,abs(p.z-.138)-.006),ACC);
  vec3 q=pol(p,6.,0.);
  if(L2){ ADD(cap(q,vec3(.80,0,.03),vec3(.66,0,.40),.030),DARK); ADD(rbox(q-vec3(.78,0,.06),vec3(.08,.07,.06),.015),STEEL); if(L3){ ADD(length(q-vec3(.65,0,.45))-.042,ACC); } }
  ADD(cyl(p-vec3(0,0,.06),.44,.05),STEEL); ADD(torus(p-vec3(0,0,.11),.43,.012),ACC); ADD(cyl(p-vec3(0,0,.14),.33,.05),DARK);
  float H=L3?2.12:L2?1.05:.34; float z=clamp(p.z,0.,H), r=.21*pow(1.-z/2.3,.75)+.012; vec3 t=p; t.xy=rot(z*.55)*t.xy; vec3 b=pol(t,3.,.5236);
  float body=max(b.x-r*.62,abs(p.z-H*.5)-H*.5); ADD(body*.75,DARK+.0);
  { vec3 e=pol(t,3.,.5236+1.0472); ADD(max(length(vec2(e.x-r*1.20,e.y))-.013,abs(p.z-H*.5-.05)-H*.5+.05)*.75,ACC); }
  for(int i=0;i<9;i++){ float h=.3+float(i)*.2; if(h>H-.1) break; float w=.21*pow(1.-h/2.3,.75)+.012; ADD(max(b.x-w*.62-.006,abs(p.z-h)-.008)*.8,i==2||i==5?WARM:STEEL); }
  if(L3){ for(int i=0;i<3;i++){ float g=float(i); vec3 o=p-vec3(0,0,.72+g*.42); o.yz=rot(.14-.12*g)*o.yz; float w=.40-.09*g; ADD(max(abs(length(o.xy)-w)-.020,abs(o.z)-.026),STEEL); ADD(torus(o,w+.021,.009),ACC); }
    ADD(length(p-vec3(0,0,2.20))-.075,ACC); ADD(torus(p-vec3(0,0,2.20),.13,.010),STEEL); }
  else { crane(p-vec3(-.36,.30,0.),L2?1.35:.7,.4); crane(p-vec3(.40,-.05,0.),L2?1.05:.55,2.6); } }
`;
