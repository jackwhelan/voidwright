/**
 * The named hunters of the Hive: each is a common creature grown large, with one thing that no other has, and a light of its own.
 * They are drawn like the rest of the Hive, in hive-hulls.ts, which also explains the shapes.
 */
export const HUNTER_LOOKS = ['widow', 'lantern', 'bell', 'saint', 'hook', 'rags', 'nanny', 'mace', 'jaw', 'spire', 'leech', 'eye'] as const;
export type HunterLook = (typeof HUNTER_LOOKS)[number];
/** Whole, and with the scar of its first fight. */
export type HunterKind = `hunter_${HunterLook}` | `hunter_${HunterLook}_scar`;
export const HUNTER_KINDS = HUNTER_LOOKS.flatMap((look) => [`hunter_${look}`, `hunter_${look}_scar`] as HunterKind[]);

interface Hunter {
  /** The common creature it grew from. */
  like: 'scout' | 'marksman' | 'mender' | 'minelayer' | 'snare' | 'warden' | 'sentinel';
  /** What it has besides. */
  more: string;
  light: [string, string];
  /** The scar runs from one point of its back to another. */
  scar: [number, number, number, number];
}

export const HUNTERS: Record<HunterLook, Hunter> = {
  widow: {
    like: 'marksman',
    more: `L(hn(p,vec3(-.02,.10,.14),vec3(.02,.62,.44),.052,.006),.03)L(hn(p,vec3(-.10,.10,.14),vec3(-.34,.66,.46),.060,.006),.03)L(hn(p,vec3(-.20,.07,.14),vec3(-.66,.52,.42),.060,.006),.03)L(hn(p,vec3(-.30,.03,.14),vec3(-.86,.26,.40),.050,.006),.03)L(hn(p,vec3(.04,.08,.13),vec3(.34,.46,.36),.040,.005),.03)`,
    light: ['.62,.88,1.', '.10,.34,.72'],
    scar: [-0.66, -0.34, 0.16, 0.24],
  },
  lantern: {
    like: 'marksman',
    more: `F(lm(o,vec2(.50,.10),.66,2.9,.75,vec4(.070,.034,.10,.16),3.),.08)L(length(o-vec3(1.02,.56,.17))-.185,.04)G(hn(o,vec3(.90,.66,.17),vec3(.86,.90,.20),.04,.006),1.,.03)G(hn(o,vec3(1.10,.66,.17),vec3(1.22,.86,.20),.04,.006),1.,.03)`,
    light: ['1.,.80,.28', '.85,.36,.02'],
    scar: [-0.66, -0.34, 0.16, 0.24],
  },
  bell: {
    like: 'warden',
    more: `{float t=clamp((-p.x-.55)/.95,0.,1.);for(int k=0;k<3;k++){float f=float(k),y=.14+.26*f+.07*sin(p.x*9.+f*2.)*t;F(max((length(vec2(p.y-y,p.z+.04))-mix(.085,.012,t))*.6,max(-1.42+.10*f-p.x,p.x+.5)),.07)L(length(p-vec3(-1.40+.10*f,y,-.04))-.050,.03)}}`,
    light: ['.25,1.,.86', '.02,.46,.44'],
    scar: [-0.62, -0.56, 0.52, 0.42],
  },
  saint: {
    like: 'warden',
    more: `G(length(vec2(length(p.xy-vec2(-.04,0.))-.66,p.z-.52))-.056-.012*sin(atan(p.y,p.x)*16.),1.,.02){float a=atan(p.y,p.x+.04),g=.7854,i=floor(a/g),b=a-(i+.5)*g,l=length(p.xy-vec2(-.04,0.));G(hn(vec3(l*cos(b),l*sin(b),p.z),vec3(.66,0,.52),vec3(.98,0,.60),.055,.006),1.,.04)}`,
    light: ['1.,.92,.66', '.66,.40,.12'],
    scar: [-0.66, -0.56, 0.62, 0.4],
  },
  hook: {
    like: 'scout',
    more: `F(hn(o,vec3(.10,.16,.05),vec3(.30,.66,.08),.13,.11),.10)G(lm(o,vec2(.72,.52),.50,2.95,-.55,vec4(.170,.014,.08,.06),1.),1.,.09)G(lm(o,vec2(.60,.78),.34,3.1,.35,vec4(.090,.010,.10,.08),1.),1.,.06)`,
    light: ['1.,.38,.06', '1.,.10,.04'],
    scar: [-0.66, -0.34, 0.44, 0.26],
  },
  rags: {
    like: 'scout',
    more: `X(wg(p,vec2(-.24,.08),1.22,2.25,3.02,6.,.0),1.,.05)X(wg(p,vec2(.20,.12),1.10,1.00,1.75,5.,.05),1.,.05)G(lm(p,vec2(.72,.18),.60,2.9,1.5,vec4(.060,.008,.06,.05),1.),smoothstep(.35,.60,p.y),.05)`,
    light: ['1.,.22,.42', '.85,.02,.20'],
    scar: [-0.66, -0.34, 0.44, 0.26],
  },
  nanny: {
    like: 'minelayer',
    more: `{vec3 q=p-vec3(-.46,0,.17);L(length(q-vec3(.16,.47,-.16))-.120,.016)L(length(q-vec3(-.12,.50,-.15))-.135,.016)L(length(q-vec3(-.38,.38,-.13))-.120,.016)L(length(q-vec3(-.58,.18,-.12))-.125,.016)L(length(q-vec3(.10,.12,.14))-.120,.016)L(length(q-vec3(-.20,.10,.13))-.125,.016)L(length(q-vec3(-.78,.06,-.14))-.090,.016)}`,
    light: ['.90,1.,.34', '.36,.52,.03'],
    scar: [-0.14, -0.4, 0.58, 0.2],
  },
  mace: {
    like: 'minelayer',
    more: `F(hn(p,vec3(-.86,0,.02),vec3(-1.22,0,.05),.150,.100),.09){vec3 q=p-vec3(-1.20,0,.05);float a=atan(q.y,q.x),g=.7854,i=floor(a/g),b=a-(i+.5)*g,l=length(q.xy);G(length(q)-.205,1.,.05)G(hn(vec3(l*cos(b),l*sin(b),q.z),vec3(.12,0,.02),vec3(.35,0,.02),.080,.007),1.,.03)G(hn(q,vec3(0,0,.1),vec3(0,0,.36),.08,.008),1.,.03)}`,
    light: ['1.,.30,.05', '1.,.08,.05'],
    scar: [-0.84, -0.44, 0.22, 0.3],
  },
  jaw: {
    like: 'sentinel',
    more: `F(el(p-vec3(.58,.20,.0),vec3(.26,.22,.18)),.10)G(lm(p,vec2(.84,.08),.52,2.1,-.02,vec4(.170,.016,.03,.02),1.),smoothstep(.55,.75,p.x),.09){float a=atan(p.y-.08,p.x-.84),g=.30,i=clamp(floor(a/g),0.,4.),b=a-(i+.5)*g,l=length(p.xy-vec2(.84,.08));G(hn(vec3(l*cos(b),l*sin(b),p.z),vec3(.46,0,.03),vec3(.27,0,.03),.050,.006),1.,.02)}`,
    light: ['1.,.20,.10', '1.,.03,.03'],
    scar: [-0.62, -0.36, 0.56, 0.3],
  },
  spire: {
    like: 'sentinel',
    more: `{float i=clamp(floor((p.x+.80)/.22+.5),0.,5.);vec3 q=p-vec3(-.80+.22*i,0,.10);G(hn(q,vec3(.05,.06,.0),vec3(-.16,.16,.52),.060,.006),1.,.05)G(hn(q,vec3(.05,.16,-.06),vec3(-.20,.66+.05*i,.06),.060,.006),smoothstep(.20,.34,p.y),.05)}`,
    light: ['.86,.44,1.', '.42,.08,.82'],
    scar: [-0.5, -0.36, 0.52, 0.28],
  },
  leech: {
    like: 'mender',
    more: `{float t=clamp((o.x-.55)/.76,0.,1.),y=.10*sin(o.x*8.+1.)*t;F(max((length(vec2(o.y-y,o.z-.03))-mix(.105,.045,t)*(1.+.12*sin(o.x*44.)))*.7,max(.5-o.x,o.x-1.28)),.08)L(length(o-vec3(1.27,y,.03))-.085,.03)G(hn(o,vec3(1.24,y+.05,.03),vec3(1.40,y+.20,.05),.035,.005),1.,.02)G(hn(o,vec3(1.24,y-.05,.03),vec3(1.40,y-.20,.05),.035,.005),1.,.02)}`,
    light: ['.50,1.,.20', '.10,.55,.10'],
    scar: [-0.68, -0.5, 0.34, 0.36],
  },
  eye: {
    like: 'snare',
    more: `F(el(p-vec3(-.06,0,.0),vec3(.50,.46,.28)),.05)E(vec3(-.06,0,.14),.33)`,
    light: ['1.,.34,.62', '.72,.04,.34'],
    scar: [0.36, 0.44, 0.92, 0.92],
  },
};

/** A wound that closed badly: a long black cut across its back, with pale flesh around it and across it. */
export function scarShape([x1, y1, x2, y2]: Hunter['scar']): string {
  const v = (n: number) => n.toFixed(3);
  return `{vec2 a=vec2(${v(x1)},${v(y1)}),b=vec2(${v(x2)},${v(y2)})-a,q=w.xy-a;float t=clamp(dot(q,b)/dot(b,b),0.,1.),s=length(b),e=sqrt(max(1.-pow(2.*t-1.,2.),.01));vec2 n=vec2(-b.y,b.x)/s;
q-=n*.07*sin(t*6.+.5);float c=length(q-b*t),k=.056*e,u=abs(fract(t*4.)-.5)*s/4.;
if(w.z>-.05&&m.x>-.2){float r=min(c-k-.05,max(u-.022,c-.15));if(r<0.){m.yzw=vec3(1.,0.,0.);m.x-=.022*smoothstep(0.,-.03,r);}
if(c<k&&u>.022){m.yzw=vec3(0.,-1.5,0.);m.x=max(m.x,min(k-c,m.x+.10));}}}`;
}
