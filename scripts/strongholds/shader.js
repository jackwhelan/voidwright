// The three looks of a Hive stronghold, each as a ray-marched model: 0 the comb, 1 the crown, 2 the husk.
// One unit is ENCOUNTERS.stronghold.size in the game. With `dead` its pylons and hangars are burnt out.
export const strongholdShader = (v, dead) => `precision highp float;
#define VAR ${v}
#define DEAD ${dead}
uniform vec2 R;uniform float Q;uniform vec2 V;uniform vec2 O;
float h1(float n){return fract(sin(n)*43758.5453);}
float h2(vec2 p){p=fract(p*vec2(123.34,456.21));p+=dot(p,p+45.32);return fract(p.x*p.y);}
float h3(vec3 p){p=fract(p*.3183099+.1);p*=17.;return fract(p.x*p.y*p.z*(p.x+p.y+p.z));}
float n3(vec3 x){vec3 i=floor(x),f=fract(x);f=f*f*(3.-2.*f);
return mix(mix(mix(h3(i),h3(i+vec3(1,0,0)),f.x),mix(h3(i+vec3(0,1,0)),h3(i+vec3(1,1,0)),f.x),f.y),mix(mix(h3(i+vec3(0,0,1)),h3(i+vec3(1,0,1)),f.x),mix(h3(i+vec3(0,1,1)),h3(i+vec3(1,1,1)),f.x),f.y),f.z);}
float fb(vec3 p){float a=.5,s=0.;for(int i=0;i<4;i++){s+=a*n3(p);p=p*2.03+1.7;a*=.5;}return s/.94;}
// material: 1 shell, 2 dark metal, 3 red plates, 4 hot glow, 5 rock, 6 pink cell light, 7 pylon crystal
float CL;
vec2 U(vec2 a,vec2 b){return a.x<b.x?a:b;}
float smin(float a,float b,float k){float h=max(k-abs(a-b),0.)/k;return min(a,b)-h*h*k*.25;}
float cap(vec3 p,vec3 a,vec3 b,float r,float s){p-=a;b-=a;float t=clamp(dot(p,b)/dot(b,b),0.,1.);return length(p-b*t)-mix(r,s,t);}
float bx(vec3 p,vec3 b,float r){vec3 q=abs(p)-b+r;return length(max(q,0.))+min(max(q.x,max(q.y,q.z)),0.)-r;}
vec4 hexc(vec2 p){const vec2 s=vec2(1,1.7320508);vec4 c=floor(vec4(p,p-vec2(.5,.8660254))/s.xyxy)+.5;vec4 h=vec4(p-c.xy*s,p-(c.zw+.5)*s);return dot(h.xy,h.xy)<dot(h.zw,h.zw)?vec4(h.xy,c.xy):vec4(h.zw,c.zw+.5);}
float hexd(vec2 p){p=abs(p);return max(dot(p,vec2(.5,.8660254)),p.x);}
float prism(vec2 p,float z,float r,float h){vec2 w=vec2(hexd(p)-r,abs(z)-h);return min(max(w.x,w.y),0.)+length(max(w,0.));}
mat2 rot(float a){float c=cos(a),s=sin(a);return mat2(c,s,-s,c);}
const vec2 HG=vec2(.60,0.);
vec2 pyl(int i){float s=i==0||i==3?1.:-1.;return vec2(i<2?.44:-.44,(i==0||i==2)?.60:-.60);}
// What is left of a destroyed part: a broken stump.
float stump(vec3 p,float z,float r){return max(p.z-z,length(p.xy)-r)-.07*(n3(p*16.)-.5)-.03*(n3(p*45.)-.5);}
vec2 broken(vec2 m,vec3 p,float z,float r){
#if DEAD
m.x=max(m.x,stump(p,z,r));if(m.y==4.||m.y==7.)m.y=2.;
#endif
return m;}
// The heart: a burning core behind a cage of cells.
vec2 heart(vec3 p,float r){vec3 q=p/r;vec2 m=vec2(length(q)-.80-.03*sin(q.x*9.)*sin(q.y*9.)*sin(q.z*9.),4.);
float c=9.;for(int i=0;i<26;i++){float f=float(i);float z=1.-(2.*f+1.)/26.,a=f*2.39996;c=min(c,length(q-vec3(sqrt(1.-z*z)*vec2(cos(a),sin(a)),z)*1.)-.225);}
m=U(m,vec2(max(abs(length(q)-.96)-.07,-c)*.8,1.));return m*vec2(r,1.);}
#if VAR==0
// A city of cells, grown layer on layer.
float HT(vec2 c,vec2 id,out float open){open=0.;float r=length(c),a=atan(c.y,c.x),e=.93+.10*sin(a*6.)*.6+.16*(n3(vec3(c*3.2,4.))-.5);
if(r>e)return -1.;float h=.10+.40*smoothstep(e,.34,r)+.10*floor(h2(id+.1)*3.)*.35;h+=.10*step(.86,h2(id+7.3));
h=mix(h,.10,smoothstep(.37,.33,r));if(r<.30)h=.05;
for(int s=-1;s<=1;s+=2){float d=hexd(c-HG*float(s));if(d<.20)h=.14;else if(d<.265)h=.46;}
for(int i=0;i<4;i++){float d=length(c-pyl(i));if(d<.15)h=.16+.30*smoothstep(.15,.04,d);}
open=step(.60,h2(id+3.7))*step(.37,r);return h;}
vec2 map(vec3 p){CL=9.;float S=.058;vec4 h=hexc(p.xy/S);vec2 c=p.xy-h.xy*S,id=floor(h.zw*2.+.5)+40.;float op;float H=HT(c,id,op);float ed=(.5-hexd(h.xy))*S;
vec2 m=vec2(9.,1.);if(H>0.){float low=-.10-.28*smoothstep(1.,.2,length(c))*(.6+.6*h2(id+5.2));float mid=(H+low)*.5,hh=(H-low)*.5;float d=prism(h.xy*S,p.z-mid,.46*S,hh)-.0015;
if(op>.5){float b=prism(h.xy*S,p.z-H,.34*S,.045);d=max(d,-b);m=U(m,vec2(max(prism(h.xy*S,p.z-H+.024,.36*S,.008),-9.),6.));}m=U(m,vec2(d,1.));}
CL=max(ed,0.)+.008;
if(H>0.)m=U(m,vec2(max(length(p.xy)-.9,abs(p.z+.02)-.07),2.));
m=U(m,heart(p-vec3(0,0,.16),.27));
{vec2 q=vec2(atan(p.y,p.x),length(p.xy));float k=6.2831853/12.;float a=mod(q.x+k*.5,k)-k*.5;vec3 w=vec3(q.y*cos(a),q.y*sin(a),p.z);m=U(m,vec2(cap(w,vec3(.37,0,.28),vec3(.20,0,.47),.030,.012),2.));}
{vec2 P=vec2(9.,1.);for(int s=-1;s<=1;s+=2){vec3 q=p-vec3(HG*float(s),.17);P=U(P,vec2(max(abs(hexd(q.xy)-.205)-.014,abs(q.z-.16)-.16),3.));P=U(P,vec2(prism(q.xy,q.z+.01,.19,.012),4.));
vec3 w=q;w.y=abs(w.y);P=U(P,vec2(bx(w-vec3(0,.10,.12),vec3(.17,.028,.03),.006),3.));P=U(P,vec2(bx(w-vec3(0,.0,.12),vec3(.17,.022,.03),.006),2.));}
m=U(m,broken(P,p,.27,9.));}{vec2 P=vec2(9.,1.);for(int i=0;i<4;i++){vec2 b=pyl(i);vec3 q=p-vec3(b,0.);float w=.075*(1.-.78*smoothstep(.30,1.02,q.z));vec3 k=q;k.xy=rot(q.z*2.2)*k.xy;P=U(P,vec2((prism(k.xy,q.z-.60,w,.42))*.7,3.));P=U(P,vec2(length(q-vec3(0,0,1.08))-.055,7.));
float a=atan(q.y,q.x);float g=6.2831853/6.;a=mod(a,g)-g*.5;vec3 z=vec3(length(q.xy)*cos(a),length(q.xy)*sin(a),q.z);P=U(P,vec2(cap(z,vec3(.17,0,.30),vec3(.06,0,.80),.022,.006),2.));}m=U(m,broken(P,p,.36,9.));}
return m;}
#elif VAR==1
// A crown of blades around the heart.
vec2 map(vec3 p){CL=9.;vec2 m=vec2(9.,1.);float r=length(p.xy),a=atan(p.y,p.x);
{float n=36.,k=6.2831853/n;float id=floor(a/k);float b=(fract(a/k)-.5)*k*r;vec2 q=vec2(r-.52,p.z);float st=.016*step(.5,h1(id+3.))+.02*h1(id);float d=length(max(abs(q)-vec2(.125+st,.10+st),0.))-.03;d=max(d,abs(b)-k*r*.5+.004);m=U(m,vec2(d*.8,1.));
m=U(m,vec2(length(vec2(r-.52,p.z))-.115,2.));m=U(m,vec2(length(vec2(r-.52,p.z-.145))-.022,6.));m=U(m,vec2(length(vec2(r-.345,p.z-.02))-.02,4.));}
{float n=24.,k=6.2831853/n;float id=floor(a/k+.5);float aa=a-id*k;vec3 q=vec3(r*cos(aa),r*sin(aa),p.z);float lg=mod(id+48.,2.)<.5?1.:.62;bool hang=abs(sin(float(id)*k))<.20;bool py=abs(abs(sin(id*k))-.7071)<.02;
if(!hang){float L=py?1.18:lg;
// out and up, then a hooked tip
vec3 A=vec3(.58,0,.02),B=vec3(.58+.27*L,0,.05+.03*L),C=vec3(.58+.42*L,0,.24*L+.02),D=vec3(.58+.34*L,0,.50*L);
float w=py?.055:.036;vec3 e=q;e.y*=1.5;float d=cap(e,A,B,w*1.25,w);d=smin(d,cap(e,B,C,w,w*.62),.03);d=smin(d,cap(e,C,D,w*.62,.004),.02);m=U(m,py?broken(vec2(d*.62,3.),p,9.,.74):vec2(d*.62,1.));
if(py){m=U(m,broken(vec2(length(q-vec3(.58+.30*L,0,.53*L))-.052,7.),p,9.,.74));}}
// inner ribs over the heart
float d2=cap(q,vec3(.44,0,.12),vec3(.30,0,.34),.020,.014);d2=smin(d2,cap(q,vec3(.30,0,.34),vec3(.13,0,.42),.014,.004),.015);m=U(m,vec2(d2*.85,2.));}
m=U(m,heart(p-vec3(0,0,.06),.25));
{float k=6.2831853/8.;float aa=mod(a+k*.5,k)-k*.5;vec3 q=vec3(r*cos(aa),r*sin(aa),p.z);m=U(m,vec2(cap(q,vec3(.22,0,.0),vec3(.42,0,.0),.035,.05),2.));}
{vec2 P=vec2(9.,1.);{vec3 q=p;q.x=abs(q.x)-.68;P=U(P,vec2(bx(q,vec3(.21,.155-.10*clamp(q.x+.05,0.,.3),.12),.02),3.));vec3 w=q-vec3(.20,0,.0);P.x=max(P.x,-bx(w,vec3(.17,.095,.055),.01));P=U(P,vec2(bx(q-vec3(.10,0,0),vec3(.02,.09,.05),.0),4.));P=U(P,vec2(bx(vec3(abs(q.x)-.08,abs(q.y)-.07,q.z-.125),vec3(.05,.03,.02),.005),2.));P=U(P,vec2(bx(q-vec3(0.,0,.125),vec3(.17,.012,.012),.003),4.));
P=U(P,vec2(cap(vec3(q.x,abs(q.y),q.z),vec3(.08,.16,.0),vec3(.44,.21,.05),.045,.006),1.));}m=U(m,broken(P,p,9.,.72));}
return m;}
#else
// A dead moon that the Hive has dug into.
float rock(vec3 p){vec3 q=p*vec3(1.,1.06,1.35);float n=fb(p*2.6+3.);float d=length(q)-.80-.28*(n-.5)-.06*(fb(p*9.)-.5);
d=max(d,-(length(p-vec3(0.,0.,.66))-.40));
d=max(d,-(length((p-vec3(.95,-.72,.3)))-.42));return d;}
float vein(vec3 p){return abs(n3(p*2.1+7.)-.5)+.25*abs(n3(p*5.+2.)-.5);}
vec2 map(vec3 p){CL=9.;vec2 m=vec2(9.,5.);float d=rock(p);float S=.050;
float v=vein(vec3(p.xy,p.z*.5));
m=vec2(d*.62,5.);
if(d>=.22)CL=d-.2;if(d<.22){vec4 h=hexc(p.xy/S);vec2 c=p.xy-h.xy*S,id=floor(h.zw*2.+.5)+40.;float vv=vein(vec3(c,.22));float r=length(c);float on=step(vv,.075)+step(r,.50)*step(.30,r);if(r<.74&&on>.5){
 float z=.0;float lo=-.2,hi=.95;for(int i=0;i<7;i++){z=(lo+hi)*.5;if(rock(vec3(c,z))>0.)hi=z;else lo=z;}
 float H=lo+.03+.085*h2(id+.1)+.10*step(.88,h2(id+7.3));float op=step(.5,h2(id+3.7));float e=prism(h.xy*S,p.z-H+.2,.455*S,.2);if(op>.5){e=max(e,-prism(h.xy*S,p.z-H,.33*S,.03));m=U(m,vec2(prism(h.xy*S,p.z-H+.020,.36*S,.006),6.));}m=U(m,vec2(e*.8,1.));}
 CL=max((.5-hexd(h.xy))*S,0.)+.008;}
m=U(m,heart(p-vec3(0,0,.50),.25));
{float r=length(p.xy),a=atan(p.y,p.x),k=6.2831853/10.;a=mod(a+k*.5,k)-k*.5;vec3 q=vec3(r*cos(a),r*sin(a),p.z);float e=cap(q,vec3(.46,0,.52),vec3(.37,0,.80),.040,.022);e=smin(e,cap(q,vec3(.37,0,.80),vec3(.16,0,.88),.022,.005),.02);m=U(m,vec2(e*.85,2.));}
{vec2 P=vec2(9.,1.);for(int s=-1;s<=1;s+=2){vec3 q=p-vec3(.70*float(s),.06*float(s),.30);q.xz=rot(-.62*float(s))*q.xz;P=U(P,vec2(max(abs(hexd(q.xy)-.17)-.022,abs(q.z-.02)-.16),3.));P=U(P,vec2(prism(q.xy,q.z-.04,.155,.012),4.));vec3 w=q;w.y=abs(w.y);P=U(P,vec2(bx(w-vec3(0,.065,.14),vec3(.15,.016,.02),.004),2.));}
m=U(m,broken(P,p,.30,9.));}{vec2 P=vec2(9.,1.);for(int i=0;i<4;i++){vec2 b=pyl(i)*vec2(.98,.98);vec3 q=p-vec3(b,.12);q.xy-=normalize(b)*q.z*.28;float w=.062*(1.-.82*smoothstep(.1,.85,q.z));vec3 k=q;k.xy=rot(q.z*3.)*k.xy;P=U(P,vec2(prism(k.xy,q.z-.40,w,.42)*.7,3.));P=U(P,vec2(length(q-vec3(0,0,.88))-.052,7.));
 float a=atan(q.y,q.x),g=6.2831853/5.;a=mod(a,g)-g*.5;vec3 z=vec3(length(q.xy)*cos(a),length(q.xy)*sin(a),q.z);P=U(P,vec2(cap(z,vec3(.17,0,.14),vec3(.045,0,.60),.026,.006),1.));}m=U(m,broken(P,p,.28,9.));}
return m;}
#endif
vec3 nrm(vec3 p){vec2 k=vec2(1,-1)*.0016;return normalize(k.xyy*map(p+k.xyy).x+k.yyx*map(p+k.yyx).x+k.yxy*map(p+k.yxy).x+k.xxx*map(p+k.xxx).x);}
float shade(vec3 o,vec3 d){float s=1.,t=.02;for(int i=0;i<90;i++){float h=map(o+d*t).x;s=min(s,10.*h/t);t+=clamp(min(h,CL),.008,.07);if(s<.01||t>1.5)break;}return clamp(s,0.,1.);}
vec3 tone(vec3 c){c=max(c,0.);return pow(clamp(c*(2.51*c+.03)/(c*(2.43*c+.59)+.14),0.,1.),vec3(1./2.2));}
#if VAR==0
#define SPREAD 1.
#define HX .60
#elif VAR==1
#define SPREAD vec2(1.36,1.)
#define HX .74
#else
#define SPREAD 1.1
#define HX .72
#endif
const vec3 PINK=vec3(1.,.20,.50),HOT=vec3(1.,.34,.10);
void main(){vec2 u=(gl_FragCoord.xy*2.-R)/R.y*Q+O;float ca=cos(V.x),sa=sin(V.x),ct=cos(V.y),st=sin(V.y);mat3 M=mat3(ca,-sa,0,sa,ca,0,0,0,1)*mat3(1,0,0,0,ct,st,0,-st,ct);
vec3 ro=M*vec3(u,3.),rd=M*vec3(0,0,-1),L=normalize(M*normalize(vec3(-.62,.60,.50)));
float t=0.,mn=9.,gh=0.;vec2 m;bool hit=false;for(int i=0;i<260;i++){m=map(ro+rd*t);mn=min(mn,m.x);if(m.y==4.)gh+=.0022/(.004+m.x*m.x*14.)*.03;if(m.y==7.)gh+=.0022/(.004+m.x*m.x*14.)*.02;if(m.x<.0011){hit=true;break;}t+=min(m.x*.9,CL);if(t>6.)break;}
vec3 glow=mix(HOT,PINK,.55)*gh*.55;
if(!hit){float a=clamp(max(glow.r,glow.b),0.,1.);gl_FragColor=vec4(tone(glow),a*.5);return;}
vec3 p=ro+rd*t,n=nrm(p);float id=m.y;vec3 b=vec3(.1),e=vec3(0);float rg=.5;
float grime=fb(p*7.),fine=n3(p*60.);
if(id==1.){b=mix(vec3(.034,.020,.042),vec3(.100,.040,.074),grime);rg=.35;float st=smoothstep(.42,.5,abs(fract(p.z*26.)-.5));b*=1.-.35*st*step(n.z,.6);}
else if(id==2.){b=mix(vec3(.045,.042,.055),vec3(.10,.09,.11),grime);rg=.3;}
else if(id==3.){b=mix(vec3(.13,.016,.022),vec3(.26,.040,.035),grime);rg=.35;b*=1.-.4*smoothstep(.40,.48,abs(fract(p.z*16.)-.5));}
else if(id==4.){float k=fb(p*13.);b=vec3(.2,.05,.02);e=mix(HOT*1.3,vec3(1.,.78,.42)*2.3,smoothstep(.42,.70,k));}
else if(id==5.){b=mix(vec3(.10,.085,.085),vec3(.30,.255,.235),fb(p*4.+1.));b*=.7+.5*fine*.6;rg=.9;n=normalize(n+.35*(vec3(n3(p*34.),n3(p*34.+9.),n3(p*34.+18.))-.5));}
else if(id==6.){float f=h3(floor(p*19.));b=vec3(.2,.03,.08);e=mix(PINK,HOT,f*.7)*(.35+1.15*f);}
else {b=vec3(.5,.1,.3);e=mix(PINK,vec3(1.),.12)*1.05;}
#if DEAD
{float q=9.;for(int i=0;i<4;i++)q=min(q,length(p.xy-pyl(i)*SPREAD)-.02);q=min(q,length(vec2(abs(p.x)-HX,p.y))-.05);float burnt=smoothstep(.26,.02,q+.12*(grime-.5));b*=1.-.82*burnt;if(id==6.)e*=1.-burnt;
e+=HOT*1.6*burnt*smoothstep(.62,.80,n3(p*23.))*smoothstep(.4,.7,n3(p*7.+4.));}
#endif
float d=max(dot(n,L),0.),sh=d>0.?shade(p+n*.004,L):0.;
float ao=clamp(.2+.8*(map(p+n*.03).x*12.+map(p+n*.09).x*4.4+map(p+n*.22).x*1.4)/3.,0.,1.);
vec3 H=normalize(L-rd);float sp=pow(max(dot(n,H),0.),mix(90.,8.,rg))*(1.-rg)*1.5;
vec3 c=b*(vec3(1.,.93,.86)*3.4*d*sh+vec3(.20,.26,.42)*(.55+.45*n.z)*ao*1.25)+sp*sh*vec3(1.,.92,.85)*.7;
// light that the heart and the lamps throw on their surroundings
#if VAR==0
vec3 HP=vec3(0,0,.34);
#elif VAR==1
vec3 HP=vec3(0,0,.22);
#else
vec3 HP=vec3(0,0,.66);
#endif
vec3 w=HP-p;float wl=length(w);c+=b*HOT*max(dot(n,w/wl),0.)*ao*1.15/(.02+wl*wl*3.);
#if !DEAD
for(int i=0;i<4;i++){vec3 k=vec3(pyl(i),1.)-p;float l=length(k);c+=b*PINK*max(dot(n,k/l),0.)*.35/(.04+l*l*3.);}
#endif
float fr=pow(1.-max(dot(n,-rd),0.),3.);c+=fr*ao*vec3(.55,.35,.62)*.20*(.4+.6*max(dot(n,L)+.3,0.));
c+=e+glow;gl_FragColor=vec4(tone(c*1.05),1.);}
`;
