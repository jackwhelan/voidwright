// The three looks of a Hive stronghold: the comb, the crown and the husk. They are made of the same flesh as the
// Hive's ships, in src/client-view/art/hive-hulls.ts, with far more detail than a phone could draw by itself.
// One unit is ENCOUNTERS.stronghold.size in the game. With `dead` its pylons and hangars are burnt out.
import { HELPERS, SURFACE } from '../../src/client-view/art/hive-hulls.ts';

const NOISE = `precision highp float;
uniform vec2 R;uniform float Q;uniform vec2 V;
float h1(float n){return fract(sin(n)*43758.5453);}
float h2(vec2 p){p=fract(p*vec2(123.34,456.21));p+=dot(p,p+45.32);return fract(p.x*p.y);}
float h3(vec3 p){p=fract(p*.3183099+.1);p*=17.;return fract(p.x*p.y*p.z*(p.x+p.y+p.z));}
float n3(vec3 x){vec3 i=floor(x),f=fract(x);f=f*f*(3.-2.*f);
return mix(mix(mix(h3(i),h3(i+vec3(1,0,0)),f.x),mix(h3(i+vec3(0,1,0)),h3(i+vec3(1,1,0)),f.x),f.y),mix(mix(h3(i+vec3(0,0,1)),h3(i+vec3(1,0,1)),f.x),mix(h3(i+vec3(0,1,1)),h3(i+vec3(1,1,1)),f.x),f.y),f.z);}
float fd(vec3 p){float a=.5,s=0.;for(int i=0;i<6;i++){s+=a*n3(p);p=p*2.03+1.7;a*=.52;}return s/1.02;}
vec3 tone(vec3 c){c=max(c,0.);return pow(clamp(c*(2.51*c+.03)/(c*(2.43*c+.59)+.14),0.,1.),vec3(1./2.2));}
float el(vec3 p,vec3 r){float k=length(p/r),j=length(p/(r*r));return k*(k-1.)/j;}
`;

/** Where the parts are, as in encounters.json but with y up, and how high each is. */
const PARTS = {
  comb: { pylon: [0.44, 0.6], hangars: [[0.6, 0], [-0.6, 0]], top: 0.3, heart: 0.34 },
  crown: { pylon: [0.64, 0.64], hangars: [[0.78, 0], [-0.78, 0]], top: 0.16, heart: 0.2 },
  husk: { pylon: [0.52, 0.72], hangars: [[0.73, 0.06], [-0.75, -0.03]], top: 0.3, heart: 0.5 },
};

const BODIES = {
  // A mountain of wax and flesh, full of cells.
  comb: `float a=atan(p.y,p.x),l=length(p.xy);vec3 c=p;c.xy+=.022*vec2(sin(p.y*9.+p.x*4.),sin(p.x*8.+2.));
float d=(length(p*vec3(1.,1.,2.1))-.93-.07*cos(a*6.)-.10*(n3(p*3.1+4.)-.5))*.55;
vec2 id;float e=cells(c.xy/.080,id)*.080,o=h2(id+.3),in1=smoothstep(.009,.026,e)*smoothstep(.34,.44,l),open=step(.34,o),free=smoothstep(.20,.26,parts(p.xy));
m=vec4(d+.060*in1*open*free-.014*in1*(1.-open)*free,.62*(1.-in1)*smoothstep(.36,.46,l)*free,in1*open*step(.60,o)*free*1.1,0.);`,
  // A ring of flesh with a crown of blades.
  crown: `float a=atan(p.y,p.x),l=length(p.xy);m=vec4(length(vec2(l-.56,p.z*1.05))-.175-.022*sin(a*9.+1.)-.03*(n3(p*6.)-.5),0.,0.,0.);m.x*=.8;
F(hn(vec3(abs(p.xy),p.z),vec3(.44,.44,-.02),vec3(PY,.0),.120,.075),.08)F(hn(vec3(abs(p.x),p.yz),vec3(.55,0,-.06),vec3(.80,0,-.06),.16,.14),.08)
for(int k=0;k<3;k++){float f=float(k),g=k<2?.3142:.2618,i=floor(a/g+.5*f),b=a+.5*f*g-(i+.5)*g,far=clamp((parts(vec2(cos(a-b),sin(a-b))*.86)-.14)*7.,0.,1.);vec3 v=vec3(l*cos(b),l*sin(b),p.z);
if(k<2){float z=(f<.5?1.20:1.00)+.07*sin(i*2.7),s=clamp((l-.62)/(z-.62),0.,1.);v.y-=.07*s*s*sin(i*1.7+f);if(far>.5)G(hn(v,vec3(.64,0,.05-.10*f),vec3(z,0,.10-.16*f),.062-.014*f,.005),smoothstep(.24,.55,s),.07)}
else{G(hn(v,vec3(.45,0,.10),vec3(.33,0,.30),.040,.026),smoothstep(.42,.36,l),.05)G(hn(v,vec3(.33,0,.30),vec3(.15,0,.34+.04*sin(i*3.)),.027,.005),.95,.02)}}
{float g=.5236,i=floor(a/g),b=a-(i+.5)*g;vec3 v=vec3(l*cos(b),l*sin(b),p.z);F((length(vec2(v.y-.02*sin(l*30.+i),v.z+.10))-.030)*.8+max(l-.5,0.),.07)L(length(v-vec3(.56+.03*sin(i*2.),0,.165))-.040-.014*sin(i*2.3),.03)}`,
  // A dead moon that the Hive has burst out of.
  husk: `vec3 q=p*vec3(1.,1.06,1.35);float l=length(p.xy),a=atan(p.y,p.x),n=fd(p*2.6+3.),d=length(q)-.78-.26*(n-.5)-.05*(fd(p*9.)-.5);d=max(d,-(length(p-vec3(0.,0.,.66))-.36));d=max(d,-(length(p-vec3(.95,-.72,.3))-.40));m=vec4(d*.6,0.,0.,-1.);
float v=abs(n3(p*2.3+7.)-.5)+.22*abs(n3(p*5.5+2.)-.5);F(max(d-.050+v*.62,-.3)*.5,.035)F((length(vec2(l-.38-.02*sin(a*7.),p.z-.44))-.075-.014*sin(a*11.))*.8,.09)
for(int k=0;k<7;k++){float f=float(k),t=a-f*.8976-.3-.55*(l-.5)-.16*sin(l*9.+f);t=mod(t+3.1416,6.2832)-3.1416;float o=clamp((l-.36)/(.66+.12*sin(f*2.3)),0.,1.);F((length(vec2(l*t,p.z-.50+.62*o*o))-mix(.085,.012,o)*(1.+.10*sin(l*46.)))*.5+max(l-1.02-.12*sin(f*2.3),0.)*.7+max(.30-l,0.),.05)}`,
};

/** Mouths, eyes and arms around the edge, which make a stronghold a horror. */
const WILD = {
  comb: `{float g=.5712;for(int k=0;k<2;k++){float f=float(k),t=a+(.55-.15*f)*max(l-.8,0.)+.10*sin(l*11.+f*2.)+f*.3,i=floor(t/g),z=1.16+.11*h1(i+3.+f*9.),b=t-(i+.5)*g,o=clamp((l-.75)/(z-.75),0.,1.);F((length(vec2(l*sin(b),p.z+.06+.10*f-.10*o))-mix(.090,.007,pow(o,.8))*(1.+.10*sin(l*60.)))*.55+max(l-z,0.)*.8+max(.6-l,0.),.06)}}
Y3(vec3(.10,.60,.325),.085)Y3(vec3(-.13,-.63,.300),.070)Y3(vec3(.30,.38,.375),.044)Y3(vec3(-.35,.34,.370),.050)Y3(vec3(-.28,-.40,.360),.036)Y3(vec3(.16,-.52,.345),.042)Y3(vec3(.36,-.36,.365),.030)Y3(vec3(-.06,.74,.255),.036)`,
  crown: `Y3(vec3(.16,.545,.175),.060)Y3(vec3(-.17,-.54,.175),.060)Y3(vec3(-.13,.57,.165),.038)Y3(vec3(.15,-.57,.165),.038)Y3(vec3(.50,.27,.175),.042)Y3(vec3(-.50,-.27,.175),.042)Y3(vec3(-.48,.27,.175),.030)Y3(vec3(.49,-.28,.175),.030)`,
  husk: `Y3(vec3(.10,.47,.505),.075)Y3(vec3(-.20,-.43,.500),.064)Y3(vec3(.40,-.24,.500),.048)Y3(vec3(-.41,.24,.500),.052)Y3(vec3(-.08,.46,.510),.034)Y3(vec3(.02,-.48,.500),.036)`,
};

const KIT = `
float hx(vec2 p){p=abs(p);return max(dot(p,vec2(.5,.8660254)),p.x);}
// The way to the nearest wall between cells.
float cells(vec2 p,out vec2 id){const vec2 s=vec2(1,1.7320508);vec4 c=floor(vec4(p,p-vec2(.5,.8660254))/s.xyxy)+.5;vec4 h=vec4(p-c.xy*s,p-(c.zw+.5)*s);bool k=dot(h.xy,h.xy)<dot(h.zw,h.zw);id=k?c.xy:c.zw+.5;return .5-hx(k?h.xy:h.zw);}
// A mouth of size s that opens upwards, with two rings of teeth and fire in its throat.
vec4 maw(vec4 m,vec3 p,float s,float lit){p/=s;float l=length(p.xy),a=atan(p.y,p.x);m=S(m,vec4((length(vec2(l-.42,p.z))-.120-.018*sin(a*11.)-.02*sin(a*3.+1.))*s*.9,0.,0.,0.),.09*s);float h=length(p-vec3(0,0,.10))-.36;m=vec4(max(m.x,-h*s),m.yzw);
m=S(m,vec4((length((p+vec3(0,0,.24))*vec3(1.,1.,1.2))-.25)*s,0.,lit,0.),.05*s);
for(int k=0;k<2;k++){float f=float(k),g=.3696,i=floor(a/g+.5*f),b=a+.5*f*g-(i+.5)*g;vec3 q=vec3(l*cos(b),l*sin(b),p.z);m=S(m,vec4(hn(q,vec3(.41-.06*f,0,.08-.14*f),vec3(.16+.06*sin(i*2.6+f),.02,.17-.22*f),.046,.005)*s,smoothstep(.39,.30,l),0.,0.),.03*s);}return m;}
#define Y3(c,r) m=S(m,vec4(length(p-c)-r,0.,1.,0.),.012);PUP(c,r)
float parts(vec2 p){return min(min(length(p-H1),length(p-H2)),length(abs(p)-PY));}
// What is left of a destroyed part: a torn stump.
float torn(vec3 p,float z){return p.z-z-.09*(n3(p*16.)-.5)-.04*(n3(p*45.)-.5);}
vec4 pylon(vec4 m,vec3 p){vec2 i=sign(p.xy);p.xy=abs(p.xy)-PY;float n=i.x*1.3+i.y*2.1;vec3 q=p;q.xy+=.018*vec2(sin(p.z*13.+n),cos(p.z*11.+n))*smoothstep(1.0,.6,p.z);float l=length(q.xy),a=atan(q.y,q.x)+.9*p.z;vec4 b=vec4(1.);
#if DEAD
b=vec4(max((l-.088-.016*sin(a*5.))*.7,torn(p,TOP+.12)),0.,0.,0.);
#else
b=vec4(max((l-mix(.118,.050,smoothstep(TOP-.1,.86,p.z))-.010*sin(a*5.))*.7,p.z-.86),0.,0.,0.);b=S(b,vec4(length(p-vec3(0,0,.95))-.088,0.,1.,0.),.05);
float g=1.2566,j=floor(a/g),c=a-(j+.5)*g;vec3 v=vec3(l*cos(c),l*sin(c),p.z);b=S(b,vec4(min(hn(v,vec3(.03,0,.74),vec3(.135,0,.90),.040,.026),hn(v,vec3(.135,0,.90),vec3(.055,.02,1.07),.026,.004)),smoothstep(.88,.97,p.z),0.,0.),.035);
v.y=abs(v.y);b=S(b,vec4(hn(v,vec3(.10,0,TOP+.16),vec3(.245,0,TOP-.10),.032,.018),0.,0.,0.),.06);
#endif
return S(m,b,.08);}
vec4 hangar(vec4 m,vec3 p,vec2 c){p.xy-=c;p.z-=TOP+.03;
#if DEAD
float l=length(p.xy);m=S(m,vec4(max((length(vec2(l-.17,p.z))-.060)*.8,torn(p,.02)),0.,0.,0.),.05);m.x=max(m.x,.17-length(p*vec3(1.,1.,.8)-vec3(0,0,.05)));return m;
#else
return maw(m,p,.44,1.);
#endif
}
// How near the fire is, from the heart and from every part that stands.
float fire(vec3 p){float k=1./(1.+dot(p-vec3(0,0,HZ),p-vec3(0,0,HZ))*9.);
#if !DEAD
float d=min(min(length(p-vec3(H1,TOP)),length(p-vec3(H2,TOP))),length(vec3(abs(p.xy)-PY,min(0.,p.z-TOP)))+.03);k=max(k,1./(1.+d*d*26.));
#endif
return k;}
`;

function swap(text, from, to) {
  if (!text.includes(from)) throw Error(`hive-hulls.ts no longer has: ${from}`);
  return text.replace(from, () => to);
}

export function strongholdShader(look, dead) {
  const { pylon, hangars, top, heart } = PARTS[look];
  const vec = (v) => `vec2(${v.map((n) => n.toFixed(3))})`;
  let skin = SURFACE;
  // Many more steps than a phone could take.
  skin = swap(skin, 'i<90', 'i<420');
  skin = swap(skin, 't+=m.x*.9', 't+=min(m.x*.75,.09)');
  skin = swap(skin, 'if(m.x<.003)', 'if(m.x<.0009)');
  skin = swap(skin, 't=3.-.85-1.4*abs(st)', 't=1.7');
  skin = swap(skin, 'i<14', 'i<110');
  skin = swap(skin, 'clamp(d,.025,.11)', 'clamp(d*.8,.006,.05)');
  skin = swap(skin, 'so.z+L.z*s>.75', 'so.z+L.z*s>1.2');
  skin = swap(skin, 'core=1./(1.+pow(distance(q,CORE)*CR,2.))', 'core=fire(p),rock=smoothstep(-.3,-.7,m.w)');
  skin = swap(skin, 'vec3 e=mix(RED,HOT,core)', `{vec3 g=mix(vec3(.055,.050,.055),vec3(.20,.175,.165),fd(p*4.+1.));b=mix(b,g*(.7+.5*n3(p*60.)),rock);n=normalize(n+rock*.35*(vec3(n3(p*34.),n3(p*34.+9.),n3(p*34.+18.))-.5));}
float burnt=0.;
#if DEAD
burnt=smoothstep(.25,.05,parts(p.xy)+.10*(fd(p*9.)-.5));b*=1.-.85*burnt;
#endif
vn*=1.-rock;vg*=1.-rock;v2*=1.-rock;thin*=1.-rock;
vec3 e=(1.-burnt)*mix(RED,HOT,core)`);
  skin = swap(skin, 'gl_FragColor=vec4(tone(c+e),1.)*', 'e+=HOT*1.3*burnt*smoothstep(.64,.80,n3(p*23.))*smoothstep(.4,.7,n3(p*7.+4.));gl_FragColor=vec4(tone(c+e),1.)*');
  return `${NOISE}#define DEAD ${dead}
#define HOT vec3(1.,.30,.05)
#define RED vec3(1.,.08,.05)
#define DS 3.4
#define FW (2.*Q/R.y)
#define PY ${vec(pylon)}
#define H1 ${vec(hangars[0])}
#define H2 ${vec(hangars[1])}
#define TOP ${top.toFixed(3)}
#define HZ ${heart.toFixed(3)}
${HELPERS}${KIT}vec4 map(vec3 p){vec4 m;
${BODIES[look]}
L(length(p-vec3(0,0,HZ))-.200-.010*sin(p.x*31.)*sin(p.y*29.),.05)
${look === 'crown' ? '' : `{float g=.5712,i=floor(a/g),b=a-(i+.5)*g;vec3 v=vec3(l*cos(b),l*sin(b),p.z-HZ);G(hn(v,vec3(.34,0,.02),vec3(.25,0,.24),.046,.030),smoothstep(.02,.16,v.z),.06)G(hn(v,vec3(.25,0,.24),vec3(.07+.03*sin(i*2.),0,.29),.030,.005),.95,.02)}`}
${WILD[look]}
m=hangar(m,p,H1);m=hangar(m,p,H2);m=pylon(m,p);
return m;}
${skin}`;
}
