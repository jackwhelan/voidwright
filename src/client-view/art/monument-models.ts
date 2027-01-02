/**
 * Monuments as 3D models, for the shader in town-models.ts. Each fits one hex. uLevel is 1 for one that stands in a
 * city, and 2 for one that floats in space on a platform of its own.
 */
export const MONUMENT_KINDS = ['beacon', 'colossus', 'halo', 'obelisk', 'flagship'];

/** Shapes that only monuments use. */
export const MONUMENT_SHAPES = `
vec3 pol(vec3 p, float n, float off){ float s=6.2832/n, a=atan(p.y,p.x)-off; a=mod(a+s*.5,s)-s*.5; return vec3(vec2(cos(a),sin(a))*length(p.xy),p.z); }
float smin(float a, float b, float k){ float h=max(k-abs(a-b),0.)/k; return min(a,b)-h*h*k*.25; }
float cone(vec3 p, vec3 a, vec3 b, float r1, float r2){ vec3 pa=p-a,ba=b-a; float h=clamp(dot(pa,ba)/dot(ba,ba),0.,1.); return length(pa-ba*h)-mix(r1,r2,h); }
float ell(vec3 p, vec3 r){ float k=length(p/r); return k*(k-1.)/max(length(p/(r*r)),1e-4); }
float star(vec3 p, float r){ p=abs(p); float s=length(p)-r*.42; s=smin(s,(p.x+(p.y+p.z)*3.2-r)*.22,r*.25); s=smin(s,(p.y+(p.x+p.z)*3.2-r)*.22,r*.25); return smin(s,(p.z+(p.y+p.x)*3.2-r)*.22,r*.25); }
`;

/** Follows the branches for buildings in map(). */
export const MONUMENT_MAP = `
#elif MONUMENT
  // Steps for all of them to stand on, with the corners lit.
  { vec3 q=pol(p,8.,.3927); float o=q.x; ADD(max(o-.62,abs(p.z-.05)-.05),MARBLE); ADD(max(o-.52,abs(p.z-.12)-.05),MARBLE); ADD(max(o-.42,abs(p.z-.19)-.05),SLATE); ADD(max(abs(o-.60)-.012,abs(p.z-.102)-.010),ACC);
    vec3 c=pol(p,4.,.7854); ADD(cyl(c-vec3(.72,0,.12),.05,.12),MARBLE); ADD(length(c-vec3(.72,0,.29))-.055,ACC); }
  #if KIND==17
  // Great Beacon: a fluted tower, and a lamp between fins that is seen across the system.
  { float z=clamp(p.z,.2,1.42), r=.115+.17*exp(-(z-.2)*2.4); vec3 q=pol(p,8.,0.); ADD(max(length(p.xy)-r+.012*cos(atan(p.y,p.x)*8.),abs(p.z-.81)-.61)*.75,MARBLE);
    for(int i=0;i<3;i++){ float h=.55+float(i)*.30; float w=.115+.17*exp(-(h-.2)*2.4); ADD(torus(p-vec3(0,0,h),w+.012,.020),GOLD); }
    ADD(cyl(p-vec3(0,0,1.44),.23,.030),GOLD); vec3 g=pol(p,4.,.7854); ADD(max(length(g.xz-vec2(-.02,1.72))-.36,max(-(length(g.xz-vec2(-.02,1.74))-.285),max(abs(g.y)-.022,max(1.45-g.z,.05-g.x)))),GOLD);
    ADD(length(p-vec3(0,0,1.72))-.17,ACC); ADD(torus(p-vec3(0,0,1.72),.215,.014),STEEL); }
  #elif KIND==18
  // Colossus: a pilot in a long coat who holds up a star.
  { vec3 q=p-vec3(0,0,.24); float x=abs(q.x);
    float b=cone(vec3(x,q.yz),vec3(.095,.01,.02),vec3(.065,.0,.55),.058,.078); b=smin(b,ell(vec3(x,q.yz)-vec3(.10,-.05,.03),vec3(.062,.11,.045)),.04);
    b=smin(b,cone(q,vec3(0,0,.60),vec3(0,.0,.93),.115,.150),.09); b=smin(b,cap(vec3(x,q.yz),vec3(.05,0,.98),vec3(.155,0,.97),.070),.06);
    b=smin(b,cone(q,vec3(.18,0,.97),vec3(.265,-.02,1.22),.056,.046),.05); b=smin(b,cone(q,vec3(.265,-.02,1.22),vec3(.15,-.05,1.47),.044,.036),.03);
    b=smin(b,cone(q,vec3(-.18,0,.96),vec3(-.265,-.01,.74),.056,.046),.05); b=smin(b,cone(q,vec3(-.265,-.01,.74),vec3(-.15,-.07,.62),.044,.036),.03);
    ADD(b*.85,q.z<.24||q.x>.13&&q.z>1.30||q.z>.74&&x<.165&&q.z<1.04||x>.13&&q.z<.70&&q.z>.5?GOLD+.3:MARBLE);
    ADD(torus(q*vec3(1.,1.1,1.)-vec3(0,0,1.0),.105,.030),GOLD+.3); ADD(ell(vec3(x,q.yz)-vec3(.185,0,.99),vec3(.085,.085,.055)),GOLD+.3); ADD(torus(vec3(x,q.yz)-vec3(.074,0,.235),.072,.018),GOLD+.3); ADD(rbox(q-vec3(0,-.15,.86),vec3(.045,.02,.035),.008),ACC); ADD(rbox(q-vec3(0,.14,.86),vec3(.10,.05,.13),.02),STEEL);
    float k=cone(q,vec3(0,.10,.98),vec3(0,.21,.16),.12,.30); k=max(max(k,abs(length(vec2(q.x*.9,q.y+.22))-.33-.05*(1.-q.z)-.012*sin(q.x*42.))-.022),max(q.z-1.0,.06-q.z)); k=max(k,-q.y+.05); ADD(k*.6,25.5);
    ADD(torus(q-vec3(0,0,.60),.125,.018),SLATE); ADD(length(q-vec3(0,-.005,1.17))-.098,GOLD+.3); ADD(max(length((q-vec3(0,-.03,1.175))*vec3(1.,1.,1.25))-.092,q.y+.02),ACC); ADD(cyl(q-vec3(0,0,1.045),.055,.05),GOLD+.3);
    ADD(star(q-vec3(.12,-.05,1.66),.25),ACC); }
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
  // Flagship Memorial: a ship that climbs away on a curl of its own light.
  { float z=clamp((p.z-.2)/.95,0.,1.); vec2 c=vec2(-.34+.36*z*z,.0); ADD(max(length(p.xy-c)-mix(.13,.035,sqrt(z)),abs(p.z-.68)-.48)*.6,STEEL); vec2 c2=c+vec2(cos(p.z*7.),sin(p.z*7.))*mix(.19,.07,z); ADD(max(length(p.xy-c2)-.018,abs(p.z-.66)-.46)*.5,ACC);
    vec3 q=(p-vec3(.10,0,1.36))/1.06; q.xz=rot(-.72)*q.xz; q.yz=rot(.10)*q.yz; float y=abs(q.y);
    float h=ell(q,vec3(.62,.105,.085)); h=smin(h,ell(q-vec3(-.22,0,.0),vec3(.30,.15,.105)),.08); ADD(h*.8,27.);
    float wing=max(max(abs(q.z+.01)-.016,(q.x+.02+y*.95)-.20),max(-(q.x+.50+y*.22),y-.47)); ADD(wing*.7,GOLD); ADD(max(max(abs(q.y)-.014,q.x+q.z*1.0+.12),max(-(q.x+.52),abs(q.z-.12)-.14))*.7,GOLD);
    ADD(cap(vec3(q.x,y,q.z),vec3(-.46,.20,0),vec3(-.12,.20,0),.050),STEEL); ADD(length(vec3(q.x,y,q.z)-vec3(-.52,.20,0))-.052,ACC); ADD(length(q-vec3(-.56,0,0))-.062,ACC); ADD(ell(q-vec3(.20,0,.065),vec3(.13,.048,.045)),WATER); }
  #endif
`;
