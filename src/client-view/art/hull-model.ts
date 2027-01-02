/**
 * A big ship as a model among buildings, for the shader in town-models.ts: the Leviathan as a memorial, and its middle hull
 * alone on the stocks of an Orbital Berth. The shape follows `leviathan` in ship-hulls.ts, nose along +x.
 * A model that uses it has SP(p), which turns a place into the ship's own, and SPN(n) for directions.
 */
export const HULL_SHAPES = `
#define HULL 33.
#define DECK 33.5
#define GRAN 34.
#define RIB 34.7
#define POOL 35.5
float Bx(vec3 p,float x0,float x1,float w0,float w1,float z0,float z1,float c){float s=(w1-w0)/(x1-x0),d=(abs(p.y)-w0-s*(p.x-x0))/sqrt(1.+s*s);d=max(d,max(p.x-x1,x0-p.x));float v=max(p.z-z1,z0-p.z);return max(max(d,v),(d+v+c)*.7071);}
float kx(float d,vec3 p,vec2 a,vec2 b,float z1,float c){vec2 e=normalize(b-a);float h=dot(vec2(p.x,abs(p.y))-a,vec2(e.y,-e.x));return max(max(d,h),(h+p.z-z1+c)*.7071);}
float hou(vec3 p,float x0,float x1,float pitch,float w,float h){float i=clamp(floor((p.x-x0)/pitch),0.,floor((x1-x0)/pitch)-1.),r=h1(i*7.3+x0*31.);p.x-=x0+(i+.5)*pitch;return Bx(p,-pitch*.36,pitch*.36,w*(.6+.4*r),w*(.6+.4*r),-.05,h*(.45+.55*h1(i*3.1+x0)),.012);}
void gun(vec3 p,float s,float S){ p/=s; ADD((max(length(p.xy)-.15,abs(p.z)-.03))*s*S,DARK); ADD(Bx(p,-.135,.125,.125,.080,.0,.115,.045)*s*S,HULL); p.y=abs(p.y)-.045; ADD(Bx(p,.08,.42,.022,.022,.04,.085,.01)*s*S,DARK); }
// The Leviathan, as it is flown, S times smaller.
void levi(vec3 w, float S){ vec3 p=w; p.y=abs(p.y); if(length(w*vec3(.6,1.,1.))>1.15) { ADD((length(w*vec3(.6,1.,1.))-1.0)*S,HULL); return; }
 float d=Bx(p,-1.10,1.26,.27,.15,-.30,.15,.07);d=kx(d,p,vec2(1.26,.06),vec2(1.06,.165),.15,.06);d=max(d,-Bx(p,1.10,1.5,.018,.03,-1.,1.,0.)); ADD(d*S,HULL); ADD(Bx(p,1.1,1.36,.045,.03,-.2,-.03,.02)*S,DARK);
 ADD(Bx(p,-.98,.70,.315,.235,-.20,.05,.04)*S,HULL); ADD(Bx(p,-1.02,1.0,.19,.10,.1,.21,.035)*S,HULL); ADD(Bx(p,-.86,.50,.15,.12,.18,.27,.03)*S,HULL);
 vec3 q=p-vec3(0,.66,0);
#if KIND!=23
 d=Bx(q,-1.14,.70,.175,.11,-.24,.10,.06);d=kx(d,q,vec2(.70,.0),vec2(.48,.12),.10,.05); ADD(d*S,HULL); ADD(Bx(q,.6,.84,.032,.025,-.15,-.04,.02)*S,DARK); ADD(Bx(q,-.96,.26,.215,.18,-.16,.01,.04)*S,HULL); ADD(Bx(q,-1.0,.46,.10,.07,.05,.155,.03)*S,HULL);
 d=min(min(Bx(p,-.98,-.62,.60,.60,-.18,.02,.04),Bx(p,-.38,-.14,.60,.60,-.16,.0,.04)),Bx(p,.10,.26,.60,.60,-.14,-.02,.03)); ADD(d*S,HULL);
#endif
 ADD(Bx(p,-.70,-.02,.135,.11,.2,.40,.03)*S,DECK); ADD(Bx(p,-.62,-.18,.10,.075,.38,.49,.02)*S,DECK); ADD(Bx(p,-.54,-.32,.065,.05,.47,.56,.015)*S,DECK); ADD(Bx(p,-.47,-.41,.03,.03,.54,.61,.01)*S,DECK);
 ADD(hou(p-vec3(0,.275,.05),-.92,.62,.055,.022,.05)*S,DECK);
#if KIND!=23
 ADD(hou(q-vec3(0,0,.155),-.9,.2,.06,.03,.05)*S,DECK);
#endif
 ADD(Bx(p,-1.22,-.92,.29,.33,-.31,.19,.06)*S,HULL);
 ADD(Bx(p,-1.34,-1.2,.25,.25,-.22,.12,.03)*S,DARK);
 ADD(Bx(p-vec3(0,.13,-.04),-1.352,-1.3,.08,.08,-.12,.12,.02)*S,ACC);
 gun(w-vec3(.88,0.,.21),.60,S); gun(w-vec3(.57,0.,.21),.60,S);
#if KIND!=23
 ADD(Bx(q,-1.22,-1.0,.19,.22,-.25,.13,.05)*S,HULL); ADD(Bx(q,-1.33,-1.2,.15,.15,-.18,.08,.03)*S,DARK); ADD(Bx(q-vec3(0,0,-.04),-1.342,-1.3,.10,.10,-.09,.09,.02)*S,ACC); gun(p-vec3(.235,.70,.155),.60,S);
#endif
}
`;

/** The surface of its plates, and of the stone and steel around it. */
export const HULL_PAINT = `
  if(m>32.5){ e=vec3(0.); float f=noise(p.xy*9.+p.z*7.), ff=noise(p.xz*31.+p.y*23.);
   if(m<33.7){ vec3 q=SP(p), nn=SPN(n); vec2 u=abs(nn.z)>.6?q.xy:abs(nn.y)>.6?q.xz:q.yz; u.x+=.0; vec2 c=u*vec2(4.2,8.); c.x+=h1(floor(c.y))*3.; vec2 g=floor(c), fr=c-g; float id=h2(g+.7); vec2 sz=vec2(.24,.125); for(int i=0;i<3;i++){ if(id<.35) break; if(i==1){ fr.x=fr.x*2.; id=fract(id*7.3+floor(fr.x)*.37); fr.x=fract(fr.x); sz.x*=.5; } else { fr.y=fr.y*2.; id=fract(id*5.1+floor(fr.y)*.43); fr.y=fract(fr.y); sz.y*=.5; } } float seam=min(min(fr.x,1.-fr.x)*sz.x,min(fr.y,1.-fr.y)*sz.y); a=vec3(.36,.43,.51)*(.72+.40*id); a*=mix(.66,1.,smoothstep(.001,.006,seam)); gloss=.5;
     if(m>33.3){ a=vec3(.50,.56,.63)*(.85+.2*id); vec2 w=fract(u*vec2(44.,44.)); if(abs(nn.z)<.6&&w.x>.3&&w.x<.75&&w.y>.3&&w.y<.75&&h2(floor(u*44.))>.35){ a=vec3(.9,.75,.5); e=vec3(1.,.82,.5); } }
     else if(abs(nn.z)<.6&&abs(u.y-.0+.02)<.008&&fract(u.x*40.)>.45&&h1(floor(u.x*40.))>.3) e=vec3(1.,.85,.6); }
   else if(m<34.5){ a=vec3(.17,.18,.21)*(.8+.5*ff); gloss=.55; }
   else if(m<35.){ a=vec3(.44,.49,.55)*(.8+.3*f); gloss=.7; if(fract(p.z*9.)<.05) a*=.6; }
   else { a=vec3(.05,.13,.18)+.03*noise(p.xy*26.); gloss=1.; } }
`;
