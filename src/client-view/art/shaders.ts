/** The game's pictures, as shaders. Each draws one thing from code, so there are no image files. K picks the thing. */

import { townSource } from './town-models';
import { isShip, shipSource } from './ship-hulls';

const COMMON = `precision highp float;
uniform vec2 R;   // size in pixels
uniform float Q;  // half the height, in the thing's own units
uniform float T;  // seconds
uniform vec3 C;   // accent colour, or the seed of a planet or sky
uniform vec2 V;   // heading and tilt, or the way to the star
float h1(float n){return fract(sin(n)*43758.5453);}
float h2(vec2 p){p=fract(p*vec2(123.34,456.21));p+=dot(p,p+45.32);return fract(p.x*p.y);}
float h3(vec3 p){p=fract(p*.3183099+.1);p*=17.;return fract(p.x*p.y*p.z*(p.x+p.y+p.z));}
float n3(vec3 x){vec3 i=floor(x),f=fract(x);f=f*f*(3.-2.*f);
return mix(mix(mix(h3(i),h3(i+vec3(1,0,0)),f.x),mix(h3(i+vec3(0,1,0)),h3(i+vec3(1,1,0)),f.x),f.y),mix(mix(h3(i+vec3(0,0,1)),h3(i+vec3(1,0,1)),f.x),mix(h3(i+vec3(0,1,1)),h3(i+vec3(1,1,1)),f.x),f.y),f.z);}
float fb(vec3 p){float a=.5,s=0.;for(int i=0;i<3;i++){s+=a*n3(p);p=p*2.03+1.7;a*=.5;}return s/.875;}
float fd(vec3 p){float a=.5,s=0.;for(int i=0;i<6;i++){s+=a*n3(p);p=p*2.03+1.7;a*=.52;}return s/1.02;}
float rid(vec3 p){float a=.5,s=0.;for(int i=0;i<4;i++){s+=a*(1.-abs(2.*n3(p)-1.));p=p*2.1+3.1;a*=.5;}return s/.94;}
vec3 tone(vec3 c){c=max(c,0.);return pow(clamp(c*(2.51*c+.03)/(c*(2.43*c+.59)+.14),0.,1.),vec3(1./2.2));}
`;

/** Planet classes in the order of K. */
export const PLANET_KINDS = [
  'Rocky Barren',
  'Silicate Rim',
  'Cryo-Crust',
  'Gas Dwarf',
  'Iron Core',
  'Tidal Arid',
  'Garden World',
  'Volcanic World',
  'Ocean World',
  'Precursor World',
];

/** V points from the planet to its star. RING is 1 for planets with rings. */
const PLANET = `
float crater(vec3 p){vec3 i=floor(p),f=fract(p);float r=0.;for(int x=-1;x<=1;x++)for(int y=-1;y<=1;y++)for(int z=-1;z<=1;z++){
vec3 g=vec3(float(x),float(y),float(z));vec3 o=vec3(h3(i+g),h3(i+g+7.3),h3(i+g+3.9));float s=.18+.3*h3(i+g+11.);float d=length(g+o*.8-f)/s;
r+=smoothstep(1.25,1.,d)*smoothstep(.75,1.,d)*.6-smoothstep(1.,.3,d)*.55;}return r;}
void surf(vec3 q,out vec3 c,out vec3 e,out float h,out float sp){e=vec3(0);sp=0.;h=0.;float y=q.y;vec3 p=q+C;
#if K==0
float n=fd(p*2.6);h=n*.5+crater(p*3.)*.35+crater(p*8.)*.14;c=mix(vec3(.30,.26,.24),vec3(.66,.60,.53),clamp(h+.25,0.,1.));
#elif K==1
float n=fd(p*2.2),v=rid(p*2.4+n);h=n*.6+v*.3;c=mix(vec3(.20,.38,.40),vec3(.66,.78,.70),n);c=mix(c,vec3(.55,.95,.92),smoothstep(.80,.92,v));sp=.35*smoothstep(.8,.9,v);e=vec3(.1,.5,.5)*smoothstep(.84,.93,v)*.35;
#elif K==2
float n=fd(p*2.),v=rid(p*2.2+n*.8);h=n*.4-smoothstep(.82,.95,v)*.3;c=mix(vec3(.55,.74,.90),vec3(.93,.97,1.),n);c=mix(c,vec3(.12,.36,.60),smoothstep(.80,.94,v));sp=.4;
#elif K==3
float w=fd(vec3(p.x*1.6,p.y*3.,p.z*1.6)+3.);float b=y*7.+w*1.5+.4*sin(y*21.)+C.x;vec3 sv=q-normalize(vec3(.75,-.28,.6));float d=length(sv*vec3(1.,1.9,1.));b+=smoothstep(.38,.0,d)*4.;
float s=.5+.5*sin(b*2.1);vec3 lo=mix(vec3(.52,.36,.52),vec3(.30,.44,.58),step(5.,C.y)),hi=mix(vec3(.96,.80,.66),vec3(.80,.90,.88),step(5.,C.y));c=mix(lo,hi,s);c=mix(c,vec3(.98,.55,.42),smoothstep(.3,.12,d)*.8);c=mix(c,lo*.75,smoothstep(.55,1.,abs(y)));
#elif K==4
float n=fd(p*3.);h=n*.7+crater(p*2.6)*.25;c=mix(vec3(.19,.15,.15),vec3(.60,.33,.21),n*1.1);c=mix(c,vec3(.75,.70,.66),smoothstep(.62,.8,n));sp=.75*n;
#elif K==5
float n=fd(p*2.),d=sin((y*24.+n*9.+q.x*5.));h=n*.6+d*.035;c=mix(vec3(.62,.36,.20),vec3(.93,.74,.45),n+.1*d);c=mix(c,vec3(.36,.24,.24),smoothstep(.56,.72,fd(p*1.3+8.)));
#elif K==6||K==8
float lv=K==6?.50:.62;float n=fd(p*1.7+2.);h=max(n-lv,0.)*2.2;c=mix(vec3(.03,.13,.33),vec3(.08,.42,.55),smoothstep(lv-.1,lv,n));sp=1.;
if(n>lv){sp=0.;c=mix(vec3(.74,.68,.46),vec3(.17,.36,.18),smoothstep(lv,lv+.03,n));c=mix(c,vec3(.45,.38,.28),smoothstep(lv+.08,lv+.18,n));c=mix(c,vec3(.95),smoothstep(lv+.22,lv+.27,n));}
float ice=smoothstep(.80,.86,abs(y)+.12*(n-.5));c=mix(c,vec3(.93,.97,1.),ice);sp*=1.-ice;
#elif K==7
float n=fd(p*2.2),v=rid(p*2.+n*1.1);h=n*.8-smoothstep(.8,.95,v)*.35;c=mix(vec3(.10,.08,.09),vec3(.34,.25,.23),n);float l=smoothstep(.80,.95,v)*smoothstep(.36,.6,fd(p*1.4+5.)+.1);e=mix(vec3(1.,.18,.02),vec3(1.,.75,.25),l)*l*1.6;
#else
float n=fd(p*2.4);h=n*.4;c=mix(vec3(.20,.19,.24),vec3(.50,.46,.44),n);vec2 g=vec2(atan(q.z,q.x)*3.8197,asin(clamp(y,-1.,1.))*4.4563);vec2 id=floor(g),f=abs(fract(g)-.5);float lat=smoothstep(.72,.6,abs(y));
float on=step(.45,h2(id+3.+C.x))*lat,ln=smoothstep(.40,.46,max(f.x,f.y))*on,ins=smoothstep(.05,.0,abs(max(f.x,f.y)-.24))*step(.75,h2(id+9.+C.x))*lat;e=vec3(1.,.74,.30)*(ln*.8+ins);h-=ln*.3;
#endif
}
void main(){vec2 u=(gl_FragCoord.xy*2.-R)/R.y*Q;float r=length(u);vec3 L=normalize(vec3(V*.82,.56));vec4 o=vec4(0);
vec3 at=vec3(.5,.6,.7);float as=.3;
#if K==1
at=vec3(.5,.95,.9);as=.5;
#elif K==2
at=vec3(.6,.85,1.);as=.7;
#elif K==3
at=vec3(1.,.74,.62);as=.7;
#elif K==5
at=vec3(1.,.7,.45);as=.55;
#elif K==6||K==8
at=vec3(.35,.68,1.);as=1.;
#elif K==7
at=vec3(1.,.4,.2);as=.7;
#elif K==9
at=vec3(1.,.78,.45);as=.45;
#endif
float px=2.*Q/R.y;
if(r<1.+px){vec3 N=r>1.?normalize(vec3(u,0.)):vec3(u,sqrt(1.-r*r));float a=T,tl=.32;mat2 tilt=mat2(cos(tl),sin(tl),-sin(tl),cos(tl)),spin=mat2(cos(a),sin(a),-sin(a),cos(a));vec3 p=N;p.xy=tilt*p.xy;p.xz=spin*p.xz;
vec3 c,e,c2,e2;float h,sp,hx,hy,s2;surf(p,c,e,h,sp);vec3 t=normalize(cross(vec3(0,1,0),p)+1e-4),b=cross(p,t);surf(p+t*.012,c2,e2,hx,s2);surf(p+b*.012,c2,e2,hy,s2);
vec3 n=normalize(p-(t*(hx-h)+b*(hy-h))*5.);n.xz=n.xz*spin;n.xy=n.xy*tilt;float d=dot(n,L),D=dot(N,L);
float cl=0.,cs=0.;
#if K==6||K==8||K==5||K==2
float cv=K==6?.52:K==8?.48:.62;vec3 cp=(p+C)*vec3(2.,3.2,2.);cp.xz+=T*.35;float wr=fd(cp*.7+4.)*1.2;cl=smoothstep(cv,cv+.2,fd(cp+wr));cs=smoothstep(cv,cv+.2,fd(cp+vec3(.12,-.1,0.)+wr));
#endif
float fr=pow(1.-max(N.z,0.),3.);vec3 H=normalize(L+vec3(0,0,1));
c=mix(vec3(dot(c,vec3(.33))),c,.92);c=c*c*.86;c*=1.-cs*.45;c*=smoothstep(-.12,.35,D)*max(d*.85+.15,0.)*1.95*mix(vec3(1.,.55,.35),vec3(1.),smoothstep(-.05,.4,D));
c+=sp*pow(max(dot(n,H),0.),50.)*vec3(1.,.92,.8)*1.6*step(0.,D);c=mix(c,vec3(1.)*max(D+.1,0.)*1.2,cl*.85);
c+=at*fr*as*1.5*smoothstep(-.25,.6,D)+at*fr*.05;c+=e*e*1.6;o=vec4(tone(c*.92),smoothstep(1.+px,1.-px,r));o.rgb*=o.a;}
if(r>1.-px){float g=(exp(-(r-1.)*20.)*.5+exp(-(r-1.)*7.)*.22)*(.25+as);g*=smoothstep(-.8,.7,dot(normalize(u),L.xy))*smoothstep(min(Q,1.32),1.05,r);o.rgb+=at*g*(1.-o.a);o.a=max(o.a,g*.35);}
#if RING==1
{vec2 q=mat2(cos(.35),-sin(.35),sin(.35),cos(.35))*u;q.y/=.30;float rr=length(q);if(rr>1.3&&rr<2.05&&(q.y<0.||r>1.)){float x=(rr-1.3)/.75;
float dn=(.35+.65*n3(vec3(rr*26.,2.,C.x)))*(.6+.4*n3(vec3(rr*70.,5.,C.x)))*smoothstep(0.,.04,x)*smoothstep(1.,.94,x)*step(.05,abs(x-.62));
float sd=dot(q,L.xy)<0.&&abs(q.x*L.y-q.y*L.x)*1.2<1.?.18:1.;float al=dn*.8;o.rgb=o.rgb*(1.-al)+vec3(.86,.72,.60)*sd*al;o.a=max(o.a,al);}}
#endif
gl_FragColor=o;}
`;

/** Things built from solid shapes, in the order of K. */
export const OBJECT_KINDS = [
  'vesper', 'kestrel', 'aegis', 'meridian',
  'scout', 'swarm', 'marksman', 'warden', 'mender', 'minelayer', 'sentinel', 'carrier',
  'station', 'freighter', 'derelict', 'wreck', 'mine', 'nest',
  'ferrite', 'silicate', 'deuterium', 'helion3', 'aetherite', 'relic', 'hive_core',
  // The tiles of a player's station, two units wide, and the gun that turns on a turret tile.
  'st_core', 'st_reactor', 'st_relay', 'st_vault', 'st_market', 'st_shield', 'st_turret', 'st_shipyard', 'st_lab', 'st_gun',
  'carbon', 'titanite', 'cobalt', 'iridium', 'thorium', 'st_refinery', 'st_assembly',
  'halberd', 'auger',
  'voidglass', 'chronite', 'neutronium',
  // A cruiser, and a battery of its, which turns by itself.
  'rampart', 'battery',
  'caravan', 'st_dry_dock',
  'monolith', 'haven', 'st_great_slip',
  'leviathan',
  'snare',
] as const;
export type ObjectKind = (typeof OBJECT_KINDS)[number];

// Materials: 0 light plates, 1 dark plates, 2 accent light, 3 engine, 4 rock, 5 crystal, 6 gold, 7 glass, 8 red light,
// 9 lit windows, 10 drone plates, 11 drone metal, 12 ore metal, 13 ice, 14 dark rock, 15 hive shell
const OBJECT_HELPERS = `
vec2 U(vec2 a,vec2 b){return a.x<b.x?a:b;}
float el(vec3 p,vec3 r){float k=length(p/r),j=length(p/(r*r));return k*(k-1.)/j;}
float bx(vec3 p,vec3 b,float r){vec3 q=abs(p)-b+r;return length(max(q,0.))+min(max(q.x,max(q.y,q.z)),0.)-r;}
float cap(vec3 p,vec3 a,vec3 b,float r){p-=a;b-=a;return length(p-b*clamp(dot(p,b)/dot(b,b),0.,1.))-r;}
float cx(vec3 p,float r,float h){vec2 d=vec2(length(p.yz)-r,abs(p.x)-h);return min(max(d.x,d.y),0.)+length(max(d,0.));}
float cz(vec3 p,float r,float h){return cx(p.zxy,r,h);}
float ex(float d,float z,float h){vec2 w=vec2(d,abs(z)-h);return min(max(w.x,w.y),0.)+length(max(w,0.));}
void E(vec2 p,vec2 i,vec2 j,inout float d,inout float s){vec2 e=j-i,w=p-i,b=w-e*clamp(dot(w,e)/dot(e,e),0.,1.);d=min(d,dot(b,b));bvec3 c=bvec3(p.y>=i.y,p.y<j.y,e.x*w.y>e.y*w.x);if(all(c)||(!c.x&&!c.y&&!c.z))s=-s;}
void Z(vec2 p,vec2 i,vec2 j,inout float s){float d=9.;E(p,i,j,d,s);}
float q4(vec2 p,vec2 a,vec2 b,vec2 c,vec2 e){float d=9.,s=1.;E(p,a,b,d,s);E(p,b,c,d,s);E(p,c,e,d,s);E(p,e,a,d,s);return s*sqrt(d);}
float poly(vec3 p,float sd,float r){float m=-9.;for(int i=0;i<18;i++){float f=float(i)+sd*19.;vec3 d=normalize(vec3(h1(f*1.3),h1(f*2.1+4.),h1(f*3.7+8.))-.5);m=max(m,dot(p,d)-r*(.80+.28*h1(f*5.)));}return max(m,length(p)-r*1.18);}
float cry(vec3 p,vec3 b,vec3 d,float l,float r){d=normalize(d);p-=b;float t=dot(p,d);vec3 u=normalize(cross(d,vec3(.3,1.,.2))),v=cross(d,u);vec2 q=abs(vec2(dot(p,u),dot(p,v)));float w=r-max(t-l*.62,0.)*r/(l*.38);float hx=max(q.x*.866+q.y*.5,q.y);return max((hx-w)*.75,max(t-l,-t-.1));}
vec2 eng(vec3 p,vec3 o,float r){p-=o;vec2 m=vec2(max(cx(p,r,.13),-cx(p+vec3(.12,0,0),r*.72,.1)),1.);return U(m,vec2(cx(p+vec3(.02,0,0),r*.7,.03),3.));}
vec2 eye(vec2 m,vec3 p,vec3 o,float r){return U(m,vec2(length(p-o)-r,8.));}
`;

/** Every object but the ships, which are in ship-hulls.ts. */
const THINGS = `
vec2 map(vec3 p){vec2 m=vec2(9.,0.);
#if K>=25&&K<34
{vec2 q=abs(p.xy);float o=max(max(q.x,q.y)-.93,(q.x+q.y-1.62)*.707);m=vec2(ex(o,p.z+.34,.12)-.02,1.);m=U(m,vec2(ex(abs(o+.05)-.035,p.z+.20,.03),0.));}
#endif
#if K<12
p.y=abs(p.y);
#endif
#if K>=4&&K<=11
float d=9.,s=1.,th=.2;
#define P2(a,b) E(p.xy,a,b,d,s);
#if K==4
vec2 a=vec2(1.,0),b=vec2(-.64,.72),c=vec2(-.36,0);P2(a,b)P2(b,c)Z(p.xy,c,a,s);
#elif K==5
vec2 a=vec2(1.05,0),b=vec2(-.62,.60),c=vec2(-.62,0);P2(a,b)P2(b,c)Z(p.xy,c,a,s);
#elif K==6
vec2 a=vec2(.55,0),b=vec2(.30,.24),c=vec2(-.42,.64),e=vec2(-.78,.36),f=vec2(-.78,0);P2(a,b)P2(b,c)P2(c,e)P2(e,f)Z(p.xy,f,a,s);
#elif K==7
vec2 a=vec2(.93,0),b=vec2(.93,.36),c=vec2(.36,.93),e=vec2(-.36,.93),f=vec2(-.93,.36),g=vec2(-.93,0);P2(a,b)P2(b,c)P2(c,e)P2(e,f)P2(f,g)Z(p.xy,g,a,s);th=.26;
#elif K==8
vec2 a=vec2(.86,0),b=vec2(.86,.36),c=vec2(0.,.86),e=vec2(-.86,.36),f=vec2(-.86,0);P2(a,b)P2(b,c)P2(c,e)P2(e,f)Z(p.xy,f,a,s);
#elif K==9
vec2 a=vec2(.93,0),b=vec2(.14,.57),c=vec2(-.86,.79),e=vec2(-.57,0);P2(a,b)P2(b,c)P2(c,e)Z(p.xy,e,a,s);
#elif K==10
vec2 a=vec2(1.05,0),b=vec2(.14,.42),c=vec2(-.5,.92),e=vec2(-.86,.64),f=vec2(-.5,0);P2(a,b)P2(b,c)P2(c,e)P2(e,f)Z(p.xy,f,a,s);
#else
vec2 a=vec2(1.1,0),b=vec2(1.1,.2),c=vec2(.62,.34),e=vec2(.41,.9),f=vec2(-.07,.62),g=vec2(-.41,1.03),i=vec2(-.96,.76),j=vec2(-.69,.28),k=vec2(-1.03,0);P2(a,b)P2(b,c)P2(c,e)P2(e,f)P2(f,g)P2(g,i)P2(i,j)P2(j,k)Z(p.xy,k,a,s);th=.26;
#endif
d=s*sqrt(d);m=vec2(ex(d+abs(p.z)*.75,p.z,th)*.8,10.);
#if K==4
m=eye(m,p,vec3(.22,0,.15),.12);m=U(m,vec2(ex(abs(d+.17)-.018,p.z-.10,.03),8.));
#elif K==5
m=eye(m,p,vec3(.1,0,.17),.16);
#elif K==6
m=U(m,vec2(cap(p,vec3(.1,0,.10),vec3(1.45,0,.06),.07),11.));m=U(m,vec2(cx(p-vec3(1.42,0,.06),.10,.10),8.));m=eye(m,p,vec3(-.32,0,.17),.15);
#elif K==7
m=U(m,vec2(length(vec2(length(p.xy)-.52,p.z-.2))-.06,11.));m=U(m,vec2(length(p-vec3(0,0,.18))-.24,5.));m=U(m,vec2(length(p-vec3(.0,.72,.14))-.07,8.));m=U(m,vec2(length(p-vec3(.70,.12,.14))-.07,8.));
#elif K==8
m=U(m,vec2(min(bx(p-vec3(0,0,.2),vec3(.42,.10,.06),.02),bx(p-vec3(0,0,.2),vec3(.10,.42,.06),.02)),5.));m=U(m,vec2(cap(p,vec3(.45,.5,.05),vec3(.95,.42,.02),.05),11.));
#elif K==9
m=eye(m,p,vec3(.35,0,.16),.12);m=U(m,vec2(length(p-vec3(-.12,.26,.12))-.14,11.));m=U(m,vec2(length(p-vec3(-.48,.42,.1))-.13,11.));m=eye(m,p,vec3(-.12,.26,.22),.06);m=eye(m,p,vec3(-.48,.42,.2),.055);
#elif K==10
m=eye(m,p,vec3(.1,0,.17),.17);m=U(m,vec2(cap(p,vec3(.3,0,.12),vec3(1.1,0,.06),.055),11.));m=U(m,vec2(ex(abs(d+.17)-.014,p.z-.12,.03),8.));m=eye(m,p,vec3(-.55,.62,.12),.08);
#else
m=eye(m,p,vec3(0,0,.16),.24);m=U(m,vec2(length(vec2(length(p.xy)-.36,p.z-.23))-.05,11.));m=U(m,vec2(cap(p,vec3(.35,.09,.2),vec3(1.12,.09,.08),.05),11.));
m=eye(m,p,vec3(-.45,.52,.2),.10);m=eye(m,p,vec3(.32,.55,.16),.07);m=eye(m,p,vec3(-.72,.18,.2),.07);m=U(m,vec2(ex(abs(d+.15)-.012,p.z-.13,.03),8.));
#endif
#elif K==12
float st=1.0472,a=mod(atan(p.y,p.x)+st*.5,st)-st*.5;vec3 q=vec3(length(p.xy)*vec2(cos(a),sin(a)),p.z);
m=vec2(cz(p,.30,.40),0.);m=U(m,vec2(cz(p-vec3(0,0,.44),.2,.1),1.));m=U(m,vec2(el(p-vec3(0,0,.52),vec3(.17)),2.));
vec2 t=vec2(length(p.xy)-1.02,p.z);m=U(m,vec2(length(max(abs(t)-vec2(.10,.07),0.))-.03,9.));m=U(m,vec2(length(t-vec2(0.,.115))-.02,2.));
m=U(m,vec2(bx(q-vec3(.6,0,0),vec3(.4,.05,.05),.02),1.));m=U(m,vec2(bx(q-vec3(1.22,0,0),vec3(.12,.17,.11),.03),0.));m=U(m,vec2(bx(q-vec3(1.37,0,0),vec3(.05,.07,.05),.01),2.));m=U(m,vec2(bx(q-vec3(.62,0,.1),vec3(.12,.12,.06),.02),9.));
#elif K==14
float a=atan(p.y,p.x);vec2 t=vec2(length(p.xy)-.92,p.z);float rg=length(max(abs(t)-vec2(.15,.10),0.))-.03;rg=max(rg,-(abs(a-2.1)-.42)*.8);rg=max(rg,.12*(n3(p*5.)-.35)-(abs(a+.9)-.25)*.6);m=vec2(rg*.7,14.);
m=U(m,vec2(bx(p-vec3(.05,0,0),vec3(.82,.10,.09),.02)*.9,14.));m=U(m,vec2(max(length(p)-.34,-length(p-vec3(.2,.1,.35))+.26)*.8,14.));m=U(m,vec2(length(p-vec3(.05,.0,.08))-.15,5.));m=U(m,vec2(length(vec2(length(p.xy)-.92,p.z-.13))-.018+max(0.,.04-abs(sin(a*7.))*.08),5.));
#elif K==15
m=vec2(poly((p-vec3(.1,.1,0.))*vec3(1.,1.,1.6),4.,.42)*.6,1.);m=U(m,vec2(ex(q4(p.xy,vec2(-.2,.3),vec2(-.95,.62),vec2(-.8,-.05),vec2(-.3,-.1)),p.z+.05,.05),0.));m=U(m,vec2(ex(q4(p.xy,vec2(.3,-.2),vec2(.9,-.75),vec2(.45,-.85),vec2(.0,-.35)),p.z,.05),0.));m=U(m,vec2(bx(p-vec3(.1,.1,.24),vec3(.17,.17,.08),.03),5.));m=U(m,vec2(poly(p-vec3(.7,.6,0.),7.,.14),1.));m=U(m,vec2(poly(p-vec3(-.55,-.7,0.),9.,.12),1.));
#elif K==16
m=vec2(length(p)-.55,11.);for(int i=0;i<8;i++){float a=float(i)*.7854;m=U(m,vec2(cap(p,vec3(0),vec3(cos(a),sin(a),.15)*.92,.07),11.));}m=U(m,vec2(length(p-vec3(0,0,.42))-.24,8.));
#elif K==17
for(int i=0;i<7;i++){float a=float(i)*1.0472+.5236;vec2 o=i==6?vec2(0):vec2(cos(a),sin(a))*.70;vec2 q=abs(p.xy-o);float hx=max(q.x*.866+q.y*.5,q.y)-.36;m=U(m,vec2(max(ex(hx+abs(p.z)*.25,p.z,.26),-(length(p-vec3(o,.36))-.27))*.8,15.));m=U(m,vec2(length(p-vec3(o,.06))-.18,5.));}
#elif K==18
m=vec2(poly(p,1.,.82)*.9,4.);for(int i=0;i<7;i++){float f=float(i);vec3 d=normalize(vec3(h1(f+1.),h1(f+5.),h1(f+9.)*.9+.25)-.5);m=U(m,vec2(poly(p-d*.66,f+3.,.20)*.9,12.));}
#elif K==19
m=vec2(poly((p+vec3(0,0,.35))*vec3(1,1,1.5),2.,.72)*.6,4.);m=U(m,vec2(cry(p,vec3(0,0,-.2),vec3(.1,.05,1.),1.25,.25),5.));m=U(m,vec2(cry(p,vec3(.2,.1,-.2),vec3(.8,.3,.8),1.05,.17),5.));m=U(m,vec2(cry(p,vec3(-.2,.1,-.2),vec3(-.7,.5,.9),1.05,.18),5.));m=U(m,vec2(cry(p,vec3(0,-.2,-.2),vec3(-.4,-.9,.7),.98,.16),5.));m=U(m,vec2(cry(p,vec3(.2,-.2,-.2),vec3(.7,-.7,.7),.85,.12),5.));
#elif K==20
m=vec2(max(poly(p,6.,.86),-poly(p-vec3(.5,.3,.6),8.,.35))*.9,13.);m=U(m,vec2(poly(p-vec3(-.75,-.55,.1),9.,.26)*.9,13.));
#elif K==21
float r=poly(p,3.,.86),g=9.;for(int i=0;i<6;i++){float f=float(i);vec3 d=normalize(vec3(h1(f+21.),h1(f+25.),h1(f+29.)*.8+.35)-.5);r=max(r,.26-length(p-d*.86));g=min(g,length(p-d*.74)-.17);}m=U(vec2(r*.8,4.),vec2(g,5.));
#elif K==22
m=vec2(poly((p+vec3(0,0,.2))*vec3(1,1,1.2),5.,.62)*.75,14.);for(int i=0;i<8;i++){float f=float(i);vec3 d=vec3(cos(f*2.4),sin(f*2.4),.25+h1(f+2.)*1.1);m=U(m,vec2(cry(p,d*.15,d,.85+.3*h1(f),.10+.05*h1(f+7.)),5.));}
#elif K==23
vec3 q=p;q.yz=mat2(.878,.479,-.479,.878)*q.yz;m=vec2(length(max(abs(vec2(length(q.xy)-.86,q.z))-vec2(.035,.085),0.))-.02,6.);q=p;q.xz=mat2(.622,.783,-.783,.622)*q.xz;m=U(m,vec2(length(max(abs(vec2(length(q.xy)-.64,q.z))-vec2(.03,.065),0.))-.02,6.));q=abs(p);m=U(m,vec2((q.x+q.y+q.z*.62-.36)*.55,5.));
#elif K==24
m=vec2(length(p)-.62,5.);float c=9.;for(int i=0;i<20;i++){float f=float(i);float z=1.-(2.*f+1.)/20.,a=f*2.39996;c=min(c,length(p-vec3(sqrt(1.-z*z)*vec2(cos(a),sin(a)),z)*.86)-.25);}m=U(m,vec2(max(abs(length(p)-.74)-.10,-c)*.8,15.));
#elif K==25
m=U(m,vec2(cz(p-vec3(0,0,.08),.60,.30)-.03,0.));m=U(m,vec2(cz(p-vec3(0,0,.14),.655,.09),9.));m=U(m,vec2(cz(p-vec3(0,0,.44),.40,.10)-.02,1.));m=U(m,vec2(el(p-vec3(0,0,.52),vec3(.27,.27,.24)),2.));vec3 q=p;q.xy=abs(q.xy);if(q.y>q.x)q.xy=q.yx;m=U(m,vec2(bx(q-vec3(.80,0,-.06),vec3(.16,.17,.15),.03),0.));m=U(m,vec2(bx(q-vec3(.80,0,.10),vec3(.10,.05,.03),.01),2.));
#elif K==26
m=U(m,vec2(length(p-vec3(0,0,.20))-.42,2.));vec3 q=p-vec3(0,0,.20);m=U(m,vec2(length(vec2(length(q.xy)-.52,q.z))-.075,0.));q.xy=abs(q.xy);if(q.y>q.x)q.xy=q.yx;m=U(m,vec2(cap(q,vec3(.74,0,-.4),vec3(.50,0,.34),.10),1.));m=U(m,vec2(cap(q,vec3(.50,0,.34),vec3(.16,0,.50),.07),0.));
#elif K==27
vec3 q=p-vec3(0,0,.10);m=U(m,vec2(length(max(abs(vec2(length(q.xy)-.68,q.z))-vec2(.09,.13),0.))-.03,0.));m=U(m,vec2(length(vec2(length(q.xy)-.56,q.z-.08))-.05,2.));q.xy=abs(q.xy);if(q.y>q.x)q.xy=q.yx;m=U(m,vec2(bx(q-vec3(.70,0,.12),vec3(.15,.12,.14),.03),1.));m=U(m,vec2(bx(q-vec3(.70,0,.27),vec3(.08,.05,.03),.01),2.));m=U(m,vec2(cry(p,vec3(0,0,-.2),vec3(0,.01,1.),.62,.15),5.));
#elif K==28
vec3 q=p;float s=step(0.,p.x);q.x=abs(p.x)-.42;float rb=abs(fract(p.y*5.5)-.5);m=U(m,vec2(bx(q-vec3(0,0,.04),vec3(.34,.76,.24)-.018*smoothstep(.32,.42,rb),.03),s>.5?0.:12.));m=U(m,vec2(bx(vec3(q.x,abs(p.y)-.40,p.z-.29),vec3(.20,.05,.02),.01),2.));if(p.x>0.)m=U(m,vec2(bx(q-vec3(0,-.34,.40),vec3(.27,.30,.13)-.014*smoothstep(.32,.42,rb),.03),12.));
#elif K==29
m=U(m,vec2(el(p-vec3(-.18,.16,-.05),vec3(.58,.58,.50)),0.));m=U(m,vec2(cz(p-vec3(-.18,.16,.02),.60,.08),9.));m=U(m,vec2(cz(p-vec3(-.18,.16,.46),.16,.05),2.));vec2 k=p.xy-vec2(.56,-.52);m=U(m,vec2(cz(p-vec3(.56,-.52,-.16),.32,.04),1.));m=U(m,vec2(length(vec2(length(k)-.25,p.z+.11))-.025,2.));m=U(m,vec2(bx(p-vec3(.60,.52,.02),vec3(.17,.30,.22),.03),0.));m=U(m,vec2(bx(p-vec3(.60,.52,.25),vec3(.09,.20,.02),.01),2.));m=U(m,vec2(bx(p-vec3(-.45,-.64,-.05),vec3(.30,.16,.14),.03),12.));
#elif K==30
float z=p.z+.2;m=U(m,vec2(max((length(p.xy)-(.46-.34*clamp(z,0.,.9)))*.85,abs(z-.36)-.36),0.));for(int i=0;i<3;i++){float f=float(i);m=U(m,vec2(length(vec2(length(p.xy)-(.60-.13*f),p.z+.04-.24*f))-.045,f==1.?1.:2.));}m=U(m,vec2(length(p-vec3(0,0,.68))-.19,5.));vec3 q=p;q.xy=abs(q.xy);m=U(m,vec2(bx(q-vec3(.64,.64,-.10),vec3(.11,.11,.12),.02),1.));
#elif K==31
m=U(m,vec2(cz(p-vec3(0,0,-.10),.70,.10)-.03,0.));m=U(m,vec2(cz(p-vec3(0,0,.02),.52,.07),1.));m=U(m,vec2(length(vec2(length(p.xy)-.60,p.z-.04))-.025,2.));
#elif K==32
vec3 q=p;q.y=abs(p.y)-.70;m=U(m,vec2(bx(q-vec3(0,0,.02),vec3(.86,.12,.22),.03),0.));m=U(m,vec2(bx(q-vec3(0,0,.25),vec3(.70,.03,.02),.01),2.));m=U(m,vec2(ex(q4(p.xy,vec2(.62,0.),vec2(-.45,.36),vec2(-.30,0.),vec2(-.45,-.36)),p.z+.02,.09)-.02,1.));m=U(m,vec2(el(p-vec3(.05,0,.10),vec3(.30,.11,.09)),7.));q=p;q.x=abs(p.x+.05)-.42;m=U(m,vec2(bx(q-vec3(0,0,.46),vec3(.055,.74,.05),.01),6.));m=U(m,vec2(bx(vec3(q.x,abs(p.y)-.70,p.z-.32),vec3(.055,.05,.16),.01),6.));
#elif K==33
m=U(m,vec2(el(p-vec3(-.38,.34,-.12),vec3(.42,.42,.44)),7.));m=U(m,vec2(length(vec2(length(p.xy-vec2(-.38,.34))-.43,p.z+.12))-.06,0.));m=U(m,vec2(bx(p-vec3(.40,.36,.0),vec3(.34,.38,.20),.04),0.));m=U(m,vec2(bx(p-vec3(.40,.36,.22),vec3(.20,.05,.02),.01),2.));m=U(m,vec2(bx(p-vec3(-.42,-.52,-.04),vec3(.34,.24,.16),.03),12.));vec3 q=p-vec3(.38,-.44,.22);q.yz=mat2(.85,.53,-.53,.85)*q.yz;m=U(m,vec2(max(abs(length(q-vec3(0,0,.42))-.52)-.025,q.z-.10)*.9,0.));m=U(m,vec2(cap(q,vec3(0),vec3(0,0,.26),.03),2.));m=U(m,vec2(cap(p,vec3(.38,-.44,-.2),vec3(.38,-.44,.14),.08),1.));
#elif K==34
m=vec2(cz(p-vec3(0,0,.16),.30,.12)-.03,1.);m=U(m,vec2(bx(p-vec3(.02,0,.30),vec3(.34,.26,.14),.05),0.));m=U(m,vec2(bx(p-vec3(-.10,0,.45),vec3(.10,.10,.02),.01),2.));vec3 q=p;q.y=abs(p.y)-.15;m=U(m,vec2(cx(q-vec3(.68,0,.32),.055,.42),1.));m=U(m,vec2(cx(q-vec3(1.06,0,.32),.085,.07),0.));m=U(m,vec2(cx(q-vec3(1.14,0,.32),.05,.02),2.));
#elif K==35
m=vec2(max(poly(p*vec3(1.,1.,1.2),11.,.84),-poly(p-vec3(-.5,.45,.55),12.,.38))*.8,14.);m=U(m,vec2(poly(p-vec3(.55,-.45,.25),13.,.36)*.9,14.));m=U(m,vec2(poly(p-vec3(.25,.6,.2),14.,.24)*.9,14.));
#elif K==36
m=vec2(poly(p,15.,.78)*.9,4.);for(int i=0;i<4;i++){float f=float(i);vec3 q=p-vec3(.05,-.51+.34*f,.30+.10*h1(f));q.xz=mat2(.92,.39,-.39,.92)*q.xz;m=U(m,vec2(bx(q,vec3(.58-.12*abs(f-1.5),.10,.34),.02),13.));}
#elif K==37
m=vec2(poly(p,16.,.76)*.9,4.);for(int i=0;i<7;i++){float f=float(i);vec3 d=normalize(vec3(h1(f+31.),h1(f+35.),h1(f+39.)*.8+.4)-.5),q=p-d*.70;q.xy=mat2(cos(f),sin(f),-sin(f),cos(f))*q.xy;q.yz=mat2(.8,.6,-.6,.8)*q.yz;m=U(m,vec2(bx(q,vec3(.15+.08*h1(f+3.)),.01),5.));}
#elif K==38
m=vec2(poly((p+vec3(0,0,.2))*vec3(1,1,1.3),17.,.74)*.7,14.);for(int i=0;i<7;i++){float f=float(i);vec3 d=normalize(vec3(h1(f+41.),h1(f+45.),h1(f+49.)*.7+.55)-.5);m.x=min(m.x,9.);m=U(m,vec2(length(p-d*(.60+.1*h1(f)))-.17-.09*h1(f+6.),13.));}
#elif K==39
float r=poly(p,18.,.84),g=9.;for(int i=0;i<9;i++){float f=float(i);vec3 d=normalize(vec3(h1(f+51.),h1(f+55.),h1(f+59.)*.8+.35)-.5);r=max(r,.17-length(p-d*.82));g=min(g,length(p-d*.75)-.115);}m=U(vec2(r*.8,14.),vec2(g,2.));
#elif K==40
vec3 q=p-vec3(-.30,.28,.05);m=U(m,vec2(cz(q,.42,.42)-.03,0.));m=U(m,vec2(length(vec2(length(q.xy)-.45,q.z-.10))-.04,2.));m=U(m,vec2(cz(q-vec3(0,0,.44),.22,.06),1.));m=U(m,vec2(cz(q-vec3(0,0,.50),.13,.03),2.));q=p-vec3(.50,.36,.0);m=U(m,vec2(cz(q,.24,.34)-.02,12.));q=p-vec3(.48,-.42,.0);m=U(m,vec2(bx(q,vec3(.32,.30,.24),.03),1.));m=U(m,vec2(bx(q-vec3(0,0,.25),vec3(.20,.05,.02),.01),2.));m=U(m,vec2(cap(p,vec3(-.62,-.62,.12),vec3(.30,-.62,.12),.07),1.));m=U(m,vec2(cap(p,vec3(-.62,-.44,.12),vec3(.30,-.44,.12),.07),0.));
#elif K==41
m=U(m,vec2(bx(p-vec3(0,.30,.04),vec3(.78,.38,.24),.03),0.));float i=clamp(floor(p.x/.5+.5),-1.,1.);m=U(m,vec2(bx(p-vec3(i*.5,.30,.30),vec3(.14,.26,.05),.02),9.));m=U(m,vec2(bx(p-vec3(0,-.46,-.10),vec3(.80,.22,.08),.02),1.));m=U(m,vec2(bx(vec3(p.x,abs(p.y+.46)-.20,p.z),vec3(.76,.02,.02),.01),2.));m=U(m,vec2(bx(p-vec3(i*.5,-.46,.06),vec3(.13,.13,.09),.02),12.));m=U(m,vec2(cap(p,vec3(.25,.05,.34),vec3(.25,-.30,.52),.05),7.));m=U(m,vec2(cap(p,vec3(.25,-.30,.52),vec3(.25,-.46,.28),.04),0.));
#elif K==44
m=vec2(poly((p+vec3(0,0,.35))*vec3(1,1,1.5),21.,.68)*.6,14.);for(int i=0;i<5;i++){float f=float(i);vec3 q=p-vec3(cos(f*1.2566)*.34,sin(f*1.2566)*.34,.12);q.xy=mat2(cos(f*1.2566),sin(f*1.2566),-sin(f*1.2566),cos(f*1.2566))*q.xy;q.xz=mat2(.90,.44,-.44,.90)*q.xz;m=U(m,vec2(bx(q,vec3(.07,.24+.08*h1(f+3.),.62+.16*h1(f)),.01)*.9,7.));}
#elif K==45
m=vec2(poly(p,23.,.52)*.9,14.);for(int i=0;i<3;i++){float f=float(i),r=.90-.17*f;vec3 q=p;q.yz=mat2(cos(f*1.1+.3),sin(f*1.1+.3),-sin(f*1.1+.3),cos(f*1.1+.3))*q.yz;q.xz=mat2(cos(f*.9),sin(f*.9),-sin(f*.9),cos(f*.9))*q.xz;m=U(m,vec2(bx(vec3(length(q.xy)-r,q.z,0.),vec3(.035,.07,.1),.01),12.));}for(int i=0;i<4;i++){float f=float(i);vec3 d=vec3(cos(f*1.57+.4),sin(f*1.57+.4),.7);m=U(m,vec2(cry(p,d*.2,d,.52,.13),5.));}
#elif K==46
m=vec2(length(p)-.42,12.);float c=9.;for(int i=0;i<6;i++){float f=float(i);vec3 d=normalize(vec3(h1(f+61.),h1(f+65.),h1(f+69.)*.8+.35)-.5);c=min(c,length(p-d*.80)-.34);}m=U(m,vec2(max(max(poly(p,25.,.86),.50-length(p)),-c)*.8,14.));m=U(m,vec2(length(vec2(length(p.xy)-.55,p.z))-.02,2.));
#elif K==50
vec3 q=p;q.y=abs(p.y)-.80;m=U(m,vec2(bx(q,vec3(.92,.10,.16),.03),0.));m=U(m,vec2(bx(q-vec3(0,0,.18),vec3(.80,.03,.02),.01),2.));q=p;q.x=abs(abs(p.x)-.36)-.30;m=U(m,vec2(bx(q-vec3(0,0,.44),vec3(.05,.86,.05),.01),6.));m=U(m,vec2(bx(vec3(q.x,abs(p.y)-.80,p.z-.28),vec3(.05,.05,.18),.01),6.));m=U(m,vec2(cx(p-vec3(0,0,.02),.07,.74),12.));q=p;q.x=mod(p.x+.09,.18)-.09;m=U(m,vec2(max(bx(vec3(q.x,p.yz),vec3(.025,.40,.10),.01),abs(p.x)-.66),1.));m=U(m,vec2(bx(p-vec3(-.10,0,.06),vec3(.28,.30,.12),.04),10.));
#elif K==53
vec3 q=p;q.y=abs(p.y)-.88;m=U(m,vec2(bx(q,vec3(.96,.07,.22),.03),0.));m=U(m,vec2(bx(q-vec3(0,0,.24),vec3(.88,.025,.02),.01),2.));q=p;q.x=p.x-clamp(floor(p.x/.62+.5),-1.,1.)*.62;m=U(m,vec2(bx(q-vec3(0,0,.56),vec3(.05,.92,.05),.01),6.));m=U(m,vec2(bx(vec3(q.x,abs(p.y)-.88,p.z-.38),vec3(.05,.05,.20),.01),6.));m=U(m,vec2(cx(p-vec3(0,0,.02),.10,.90),12.));q=p;q.x=p.x-clamp(floor(p.x/.15+.5),-5.,5.)*.15;m=U(m,vec2(bx(q,vec3(.022,.60-.16*smoothstep(.1,.9,p.x),.13),.01),1.));m=U(m,vec2(bx(p-vec3(-.34,0,.08),vec3(.44,.44,.16),.05),10.));m=U(m,vec2(bx(p-vec3(-.34,0,.28),vec3(.20,.18,.10),.03),9.));
#elif K==55
float a=atan(p.y,p.x),l=length(p.xy);m=vec2(max(length(vec2(l-.78,p.z))-.17,.62-abs(a)),10.);m=U(m,vec2(max(length(vec2(l-.78,p.z-.15))-.06,.7-abs(a)),8.));m=U(m,vec2(length(p)-.28,11.));m=eye(m,p,vec3(0,0,.2),.17);
vec3 q=vec3(p.x,abs(p.y),p.z);m=U(m,vec2(cap(q,vec3(.62,.46,0),vec3(1.1,.34,.05),.08),11.));m=eye(m,q,vec3(1.1,.34,.05),.09);m=U(m,vec2(cap(q,vec3(-.1,.15,0),vec3(-.5,.55,0),.08),11.));
#endif
return m;}
vec3 nrm(vec3 p){vec2 k=vec2(1,-1)*.004;return normalize(k.xyy*map(p+k.xyy).x+k.yyx*map(p+k.yyx).x+k.yxy*map(p+k.yxy).x+k.xxx*map(p+k.xxx).x);}
void main(){vec2 u=(gl_FragCoord.xy*2.-R)/R.y*Q;float ca=cos(V.x),sa=sin(V.x),ct=cos(V.y),st=sin(V.y);mat3 M=mat3(ca,-sa,0,sa,ca,0,0,0,1)*mat3(1,0,0,0,ct,st,0,-st,ct);
vec3 ro=M*vec3(u,3.),rd=M*vec3(0,0,-1),L=M*normalize(vec3(-.55,.62,.62));
float t=0.,mn=9.;vec2 m;bool hit=false;float px=2.*Q/R.y;for(int i=0;i<90;i++){m=map(ro+rd*t);mn=min(mn,m.x);if(m.x<.0025){hit=true;break;}t+=m.x*.85;if(t>6.)break;}
float id=m.y;vec3 gl=C;
#if K>=4&&K<=11||K==55
gl=vec3(1.,.27,.22);
#endif
if(!hit){float k=exp(-mn*9.)*.28*smoothstep(Q,Q*.8,length(u));gl_FragColor=mix(vec4(gl*k,k*.2),vec4(gl*.9,1.),smoothstep(px*1.2,0.,mn)*.5);return;}
vec3 p=ro+rd*t,n=nrm(p),b,e=vec3(0);float d=dot(n,L),nv=max(dot(n,-rd),0.),rg=.5;
float ao=clamp(.35+.65*(map(p+n*.08).x*6.25+map(p+n*.22).x*2.27),0.,1.);
// Edges stay about a pixel wide, however small the thing is.
float cw=max(.028,px*1.1),cv;{vec2 k=vec2(cw,0);cv=(map(p+k.xyy).x+map(p-k.xyy).x+map(p+k.yxy).x+map(p-k.yxy).x+map(p+k.yyx).x+map(p-k.yyx).x-6.*map(p).x)/cw;}
if(id==0.){b=vec3(.72,.76,.80);rg=.38;}else if(id==1.){b=vec3(.27,.31,.37);rg=.45;}else if(id==2.){b=C*.7;e=gl;}else if(id==3.){b=vec3(.2);e=vec3(.6,1.,.97)*1.3;}
else if(id==4.){b=mix(vec3(.36,.33,.31),C,.16);rg=.95;}else if(id==5.){b=C;rg=.12;}else if(id==6.){b=vec3(.90,.66,.30);rg=.25;}else if(id==7.){b=vec3(.05,.14,.2);rg=.06;e=C*.35;}
else if(id==8.){b=vec3(.5,.08,.06);e=vec3(1.,.25,.18)*1.1;}else if(id==9.){b=vec3(.56,.60,.65);}else if(id==10.){b=vec3(.60,.20,.18);rg=.38;}else if(id==11.){b=vec3(.18,.13,.15);rg=.3;}
else if(id==12.){b=C*1.05;rg=.28;}else if(id==13.){b=mix(C,vec3(.85,.95,1.),.45);rg=.08;}else if(id==14.){b=vec3(.24,.21,.22);rg=.4;}else{b=vec3(.33,.13,.25);rg=.3;}
if(id==9.){float a=atan(p.y,p.x)*30.;vec2 w=vec2(fract(a),p.z*9.),g=vec2(floor(a),0.);if(length(p.xy)<.9){w=vec2(fract(p.x*14.),fract(p.y*14.)-.5);g=floor(p.xy*14.);}e=vec3(1.,.82,.5)*1.1*step(.35,h2(g+2.))*step(.3,w.x)*step(w.x,.7)*step(abs(w.y),.28);}
float pl=0.;
#if K<16||K>=25
if(id==0.||id==1.||id==10.||id==9.){vec2 g=p.xy*vec2(3.2,4.4);g.x+=.37*floor(g.y);vec2 f=abs(fract(g)-.5);pl=smoothstep(0.,.02,max(f.x-.47,f.y-.465))*smoothstep(.06,.025,px);b*=1.+(h2(floor(g)+float(K))*.22-.11)*.6;if(id==0.&&h2(floor(g)+5.)>.86)b=mix(b,C*.55,.75);}
#endif
float spc=max(dot(n,normalize(L-rd)),0.),l=smoothstep(-.1,.9,d);vec3 dk=b*b*.62+vec3(.012,.03,.05);vec3 c=mix(dk*.55,b*.78+dk*.2,l*.75);c*=(.55+.45*ao)*(1.-pl*.35);c+=pow(spc,40.)*.45*(1.-rg);
if(id==5.||id==13.)c=mix(b*.35,b*1.05,l)+b*pow(1.-nv,2.)*.9;
vec3 ec=(id==4.||id==14.)?mix(C,vec3(1.),.15)*.85:id==10.||id==11.?vec3(1.,.42,.35):id==15.?C*1.1:vec3(.86,.96,1.);
c=mix(c,ec,smoothstep(.5,1.35,cv)*.72)+ec*pow(1.-nv,3.)*.42+e*.95;gl_FragColor=vec4(c,1.);}
`;

/** Gas clouds behind a system. V.x is 0 in the Core, 1 in the Frontier and 2 in the Deep Void. */
const SKY = `
void main(){vec2 u=(gl_FragCoord.xy-R*.5)/R.y;vec3 p=vec3(u*1.35+C.xy,C.z),w=vec3(fd(p*1.3),fd(p*1.3+5.),0.);
float n=fd(p*1.25+w*1.9),m=fd(p*1.8-w*1.5+9.),k=fd(p*2.8+w*2.6+20.),a=smoothstep(.44,.86,n),b=smoothstep(.47,.88,m);
vec3 x=vec3(.02,.17,.22),y=vec3(.17,.06,.25);if(V.x>.5){x=vec3(.05,.13,.24);y=vec3(.24,.11,.05);}if(V.x>1.5){x=vec3(.13,.04,.20);y=vec3(.25,.04,.07);}
vec3 c=vec3(.016,.022,.036)+x*a+y*b*.8+(x+y)*a*b*.7;c*=1.-smoothstep(.45,.72,k)*.55;gl_FragColor=vec4(c,1.);}
`;

/** A star's disc and light. C is its colour. */
const SUN = `
void main(){vec2 u=(gl_FragCoord.xy*2.-R)/R.y*Q;float r=length(u),a=atan(u.y,u.x);vec3 o=vec3(0);float al=0.;
if(r<1.02){float z=sqrt(max(1.-r*r,0.));vec3 p=vec3(u,z);float g=fd(p*5.+vec3(0,0,T*.06)),v=rid(p*2.6+g+T*.03);float li=.55+.45*pow(z,.5);
o=mix(C*C,mix(C,vec3(1.,.98,.92),.62),clamp(li*.65+g*.55-smoothstep(.72,.95,1.-v)*.4,0.,1.))*(.85+.35*li);al=smoothstep(1.02,.99,r);o*=al;}
float f=n3(vec3(cos(a)*2.2,sin(a)*2.2,T*.05))*.6+n3(vec3(cos(a)*7.,sin(a)*7.,T*.08))*.4;float e=max(r-1.,0.),g=exp(-e*(7.-3.5*f))*.75+exp(-e*1.55)*.34;g*=smoothstep(Q,Q*.45,r);
o+=mix(C,vec3(1.),.25*exp(-e*6.))*g*(1.-al);gl_FragColor=vec4(o,max(al,g*.25));}
`;

/** Gas and star dust around a cluster on the map, to be added as light. C is its colour, V.x its seed. */
const CLOUD = `
void main(){vec2 u=(gl_FragCoord.xy*2.-R)/R.y;float r=length(u);vec3 p=vec3(u*1.1+V.x*7.,V.x*3.);vec3 w=vec3(fd(p*1.6),fd(p*1.6+4.),0.);
float a=atan(u.y,u.x)+r*2.6,n=fd(p*1.5+w*1.7),m=fd(p*2.6-w*1.4+7.),arm=.5+.5*cos(a*2.+V.x*5.+n*3.);
float f=exp(-r*r*2.6)*smoothstep(1.,.55,r),d=f*(smoothstep(.34,.80,n)*.75+.16)*(.55+.45*arm);d*=1.-smoothstep(.50,.75,m)*.45;
vec3 c=mix(C*C*1.2,C,n)*d+mix(C,vec3(1.),.45)*exp(-r*r*26.)*.20;
vec2 g=floor(u*46.);float s=step(.965-.05*arm*f,h2(g+V.x*90.))*smoothstep(.5,.05,length(fract(u*46.)-.5));c+=mix(C,vec3(1.),.6)*s*f*.75*(1.-V.y);gl_FragColor=vec4(c,0.);}
`;

/** Streaks of light around the way ahead of a jump, drawn over itself at growing sizes. C is its colour. */
const TUNNEL = `
void main(){vec2 u=(gl_FragCoord.xy*2.-R)/R.y;float r=length(u),a=atan(u.y,u.x),l=log(max(r,.01));vec2 k=vec2(cos(a+l*.35),sin(a+l*.35));
float n=fd(vec3(k*2.2,l*1.3)),s=fd(vec3(k*9.,l*.8+4.)),t=fd(vec3(k*24.,l*.5+9.));
float f=smoothstep(.10,.42,r)*smoothstep(1.,.62,r);float d=smoothstep(.40,.80,n)*.55+smoothstep(.52,.80,s)*.65+smoothstep(.60,.82,t)*.45;
gl_FragColor=vec4((mix(C*C,C,s)+vec3(1.)*smoothstep(.66,.86,t)*.35)*d*f,0.);}
`;

/**
 * One hex of ground from above, with soft edges that spill over its neighbours. K is the terrain in the
 * order of planets.json, then low and high ground seen only from orbit. C is its colour, V.x the variant.
 */
const LAND = `
float hexd(vec2 p){p=abs(p);return max(p.x*1.1547,p.x*.57735+p.y);}
vec2 cell(vec2 p){vec2 i=floor(p),f=fract(p);float a=9.,b=0.;for(int y=-1;y<=1;y++)for(int x=-1;x<=1;x++){vec2 g=vec2(float(x),float(y));vec2 o=vec2(h2(i+g),h2(i+g+17.3))*.7+.15;float d=length(g+o-f);if(d<a){a=d;b=h2(i+g+5.1);}}return vec2(a,b);}
// Turned out of line with the noise's own grid, which would show as squares.
vec3 at(vec2 u){return vec3(u.x*.80+u.y*.36,u.y*.74-u.x*.42,u.x*.42+u.y*.56)*1.3+vec3(V.x*7.31+2.,V.x*3.17,V.x*5.7);}
float hgt(vec2 u){vec3 p=at(u);float in1=smoothstep(1.3,.35,length(u));
#if K==0
return fd(p*1.6)*.35;
#elif K==1
vec2 c=cell(u*1.7+V.x*3.1);return fd(p*2.)*.5-smoothstep(.34,.0,c.x)*.22*step(.55,c.y)+smoothstep(.12,.0,abs(c.x-.36))*.07*step(.55,c.y);
#elif K==2
float n=n3(p*1.2)*2.6;float s=fract((u.x*.45+u.y)*2.6+n);return (s<.72?s/.72:(1.-s)/.28)*.22+fd(p*3.)*.06;
#elif K==3
return fd(p*1.2)*.25-smoothstep(.80,.95,rid(p*1.3))*.12;
#elif K==4
vec2 c=cell(u*3.4+V.x*2.3+vec2(n3(p*2.),n3(p*2.+9.))*.35);return sqrt(max(0.,.36-c.x*c.x))*.5*(.45+.55*c.y)+fd(p)*.2;
#elif K==5
return n3(p*2.1)*.62*smoothstep(1.6,.8,length(u))+fd(p*4.)*.16;
#elif K==6
return (rid(p*1.05+fd(p*2.)*.3)*1.05+n3(p*1.9)*.55)*smoothstep(1.55,.75,length(u))+fd(p*5.)*.10;
#elif K==7
return fd(vec3(u*vec2(2.2,4.2),V.x*5.))*.10;
#elif K==8
return fd(p*2.4)*.3-smoothstep(.72,.92,rid(p*1.5))*.25;
#elif K==9
return fd(vec3(u.x*1.1,u.y*2.,V.x*3.+fd(p)*1.2))*.5;
#elif K==10
return fd(vec3(u.x*1.6,u.y*2.2,V.x*3.+fd(p*1.4)*2.))*1.1;
#elif K==11
return fd(p*.8)*.12;
#else
return fd(p*1.)*.45*in1;
#endif
}
void main(){vec2 u=(gl_FragCoord.xy*2.-R)/R.y*Q;vec3 p=at(u);float d=hexd(u)-clamp((fd(p*1.9+9.)-.42)*1.5,0.,.34);
float a=smoothstep(1.16,1.03,d);if(a<=0.){gl_FragColor=vec4(0);return;}
float e=.02,h=hgt(u),hx=hgt(u+vec2(e,0.)),hy=hgt(u+vec2(0.,e));vec3 n=normalize(vec3(h-hx,h-hy,e*1.6)),L=normalize(vec3(-.55,.6,.62));float l=max(dot(n,L),0.);
vec3 c=C*C;float m=fd(p*2.1),g=0.;vec3 em=vec3(0);
#if K==0
c*=.75+.6*m;c=mix(c,c*vec3(1.25,1.12,.7),smoothstep(.5,.7,fd(p*.9+4.)));c*=.9+.2*h2(floor(u*26.));
#elif K==1
c*=.6+.85*m;
#elif K==2
c*=.8+.4*m;c=mix(c,c*vec3(1.2,1.08,.85),smoothstep(.1,.22,h));
#elif K==3
c*=.85+.35*m;c=mix(c,vec3(.10,.34,.55),smoothstep(.80,.95,rid(p*1.3))*.7);g=.35;
#elif K==4
vec2 q=cell(u*3.4+V.x*2.3+vec2(n3(p*2.),n3(p*2.+9.))*.35);c*=.35+1.1*smoothstep(.62,.05,q.x);c=mix(c,c*vec3(.8,1.15,1.35),q.y);em=vec3(.12,.75,.6)*smoothstep(.10,.0,q.x)*step(.72,q.y)*.5;
#elif K==5
c*=.6+.7*m;c=mix(c,c*1.25,smoothstep(.6,1.,h));
#elif K==6
c*=.55+.6*m;c=mix(c,vec3(.78,.83,.9),smoothstep(1.22,1.42,h+m*.2)*.8);c*=.42+.75*smoothstep(.25,1.15,h);
#elif K==7
c*=.72+.5*fd(p*.7);g=.9;
#elif K==8
c=mix(vec3(.05,.035,.03),vec3(.16,.09,.07),m);{float v=smoothstep(.70,.93,rid(p*1.5));em=mix(vec3(.9,.14,.02),vec3(1.,.72,.22),v)*v*1.25;}
#elif K==9
c*=.75+.7*h;
#elif K==10
c*=.45+.9*h;em=vec3(.35,.3,.8)*smoothstep(.72,.95,rid(p*1.2+3.))*.30;
#else
c*=.8+.35*m;
#endif
#if K==9||K==10
l=.62+.3*l;
#endif
c*=.30+1.15*l;c+=g*pow(max(dot(n,normalize(L+vec3(0,0,1))),0.),40.)*vec3(.8,.9,1.)*.5;c+=em*em;
gl_FragColor=vec4(pow(clamp(c,0.,1.),vec3(1./2.05)),1.)*a;}
`;

export type ShaderName = 'land' | 'town' | 'planet' | 'object' | 'sky' | 'sun' | 'cloud' | 'tunnel';
const BODY: Record<Exclude<ShaderName, 'town'>, string> = { planet: PLANET, object: OBJECT_HELPERS + THINGS, sky: SKY, sun: SUN, cloud: CLOUD, tunnel: TUNNEL, land: LAND };

export function shaderSource(name: ShaderName, kind: number, ring = false): string {
  if (name === 'town') return townSource(kind);
  const thing = OBJECT_KINDS[kind] ?? '';
  return `#define K ${kind}\n#define RING ${ring ? 1 : 0}\n${COMMON}${isShip(thing) && name === 'object' ? OBJECT_HELPERS + shipSource(thing) : BODY[name]}`;
}
