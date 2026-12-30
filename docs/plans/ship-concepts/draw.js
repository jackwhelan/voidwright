// Draws the concept pictures in a browser, by putting the shapes of hulls.js into the ship shader of the game. Run it with render.mjs.
import {shaderSource,OBJECT_KINDS,PLANET_KINDS} from '../../../src/client-view/art/shaders.ts';
import {SHIPS,EXTRA} from './hulls.js';
const cv=document.createElement('canvas'),gl=cv.getContext('webgl',{premultipliedAlpha:true,preserveDrawingBuffer:true,antialias:false});
gl.bindBuffer(gl.ARRAY_BUFFER,gl.createBuffer());gl.bufferData(gl.ARRAY_BUFFER,new Float32Array([-1,-1,3,-1,-1,3]),gl.STATIC_DRAW);gl.enableVertexAttribArray(0);gl.vertexAttribPointer(0,2,gl.FLOAT,false,0,0);
const progs={};
function prog(key,fs){if(progs[key])return progs[key];const p=gl.createProgram();for(const[t,s]of[[gl.VERTEX_SHADER,'attribute vec2 a;void main(){gl_Position=vec4(a,0.,1.);}'],[gl.FRAGMENT_SHADER,fs]]){const h=gl.createShader(t);gl.shaderSource(h,s);gl.compileShader(h);if(!gl.getShaderParameter(h,gl.COMPILE_STATUS))throw Error(key+': '+gl.getShaderInfoLog(h));gl.attachShader(p,h);}gl.bindAttribLocation(p,0,'a');gl.linkProgram(p);if(!gl.getProgramParameter(p,gl.LINK_STATUS))throw Error(key+gl.getProgramInfoLog(p));return progs[key]=p;}
function shipFs(s){let src=shaderSource('object',OBJECT_KINDS.indexOf('vesper'));const need=(a,b)=>{const o=src;src=src.replace(a,typeof b==='string'?()=>b:b);if(o===src)throw Error('no match '+a);};
 need(/#define ENGINE .*/,'#define ENGINE '+s.engine);need(/#define DS .*/,'#define DS '+s.ds.toFixed(2));
 need(/vec2 map\(vec3 p\)\{[\s\S]*?return m;\}/,EXTRA+'vec2 map(vec3 p){vec3 w=p;p.y=abs(p.y);vec2 m;\n'+s.shape+'\nreturn m;}');
 need(/ac=bd\(q\.x\+q\.y\*\.4[^\n]*/,s.paint);
 need(/i<64/,'i<220');need('m.x<.003','m.x<.0012');need('t+=m.x;','t+=m.x*.8;');
 src=src.replaceAll('q.x*30.','q.x*'+s.ws+'.');need('max(.010,FW*.6)','max('+(.30/s.ws).toFixed(4)+',FW*.6)');need('*34.,z=p.z*30.','*'+s.ws+'.,z=p.z*'+Math.round(s.ws*.9)+'.');
 const f=(42/s.ws);need('smoothstep(.026,.012,d)*1.5+exp(-d*26.)*.5',`smoothstep(${(.022*f+.004).toFixed(4)},${(.010*f+.002).toFixed(4)},d)*1.5+exp(-d*${(26/f).toFixed(1)})*.5`);
 return src;}
const hex=h=>[1,3,5].map(i=>parseInt(h.slice(i,i+2),16)/255);
function run(p,w,h,q,c,v,t){cv.width=w;cv.height=h;gl.viewport(0,0,w,h);gl.useProgram(p);const u=n=>gl.getUniformLocation(p,n);gl.uniform2f(u('R'),w,h);gl.uniform1f(u('Q'),q);gl.uniform1f(u('T'),t);gl.uniform3fv(u('C'),c);gl.uniform2fv(u('V'),v);gl.clearColor(0,0,0,0);gl.clear(gl.COLOR_BUFFER_BIT);gl.drawArrays(gl.TRIANGLES,0,3);const o=document.createElement('canvas');o.width=w;o.height=h;o.getContext('2d').drawImage(cv,0,0);return o;}
/** Draws ship so that one model unit is `u` px; returns canvas at 2x. */
function ship(id,u,head,tilt,w,h){const s=SHIPS[id];const fs=s?shipFs(s):shaderSource('object',OBJECT_KINDS.indexOf(id));return run(prog(id,fs),Math.round(w*2),Math.round(h*2),h/2/u,hex('#38d6ff'),[head,tilt],0);}
function sky(w,h,seed){return run(prog('sky',shaderSource('sky',0)),w,h,1,[seed,seed*2.3,seed*.7],[1,0],0);}
const F='"DejaVu Sans",sans-serif';
function page(w,h,seed){const c=document.createElement('canvas');c.width=w;c.height=h;const x=c.getContext('2d');x.imageSmoothingQuality='high';x.fillStyle='#05080d';x.fillRect(0,0,w,h);x.globalAlpha=.55;x.drawImage(sky(w,h,seed),0,0);x.globalAlpha=1;return[c,x];}
function put(x,id,cx,cy,u,head,tilt,w,h){x.drawImage(ship(id,u,head,tilt,w,h),cx-w/2,cy-h/2,w,h);}
function text(x,s,px,py,size,col='#e8f1f6',al='left',wt=''){x.font=`${wt} ${size}px ${F}`;x.fillStyle=col;x.textAlign=al;x.fillText(s,px,py);}
window.draw={
 one(id){const s=SHIPS[id],[c,x]=page(1600,1960,s.len*.13);const mid=(s.span[0]+s.span[1])/2;
  const wide=id==='haven'||id==='leviathan';put(x,id,800,650,wide?445:520,HEAD,TILT,1600,1100);
  put(x,id,800-mid*380,1530,380,0,0,1580,740);
  text(x,s.name,60,90,54,'#fff','left','bold');text(x,`${s.cls}, ${s.len} long`,60,134,28,'#9fc4d6');text(x,'From above, as in the game',60,1925,24,'#9fc4d6');
  return c.toDataURL('image/jpeg',.86);},
 scale(){const [c,x]=page(2600,2720,3.3);const px=4.6;const at=(id,cx,cy,len)=>{const s=SHIPS[id],span=s?s.span[1]-s.span[0]:2.35,u=len*px/span,mid=s?(s.span[0]+s.span[1])/2:0;put(x,id,cx-mid*u,cy,u,0,0,u*3.1,u*2.4);};
  const pl=run(prog('planet',shaderSource('planet',PLANET_KINDS.indexOf('Ocean World'))),1500,1500,1.34,[2,5,1],[-.6,.8],2);const pr=80*px;x.globalAlpha=1;x.drawImage(pl,2170-pr*1.34,620-pr*1.34,pr*2.68,pr*2.68);
  const L=(n,sub,cx,cy)=>{text(x,n,cx,cy,32,'#fff','center','bold');text(x,sub,cx,cy+34,23,'#9fc4d6','center');};
  text(x,'To scale, from above',60,80,44,'#fff','left','bold');
  at('leviathan',870,660,340);L('Leviathan','Flagship, 340',870,1230);L('An average planet','160 wide',2170,1060);
  at('monolith',620,1690,220);L('Monolith','Capital ship, 220',620,2000);at('haven',1800,1690,230);L('Haven','Capital ship, 230',1800,2090);
  at('rampart',360,2370,120);L('Rampart','Cruiser, 120',360,2625);at('caravan',1010,2370,130);L('Caravan','Cruiser, 130',1010,2625);
  at('halberd',1550,2370,70);L('Halberd','Frigate, 70',1550,2625);at('auger',1970,2370,74);L('Auger','Frigate, 74',1970,2625);at('kestrel',2350,2370,39);L('Kestrel',"Today's ship, 39",2350,2625);
  return c.toDataURL('image/jpeg',.86);}
};
let HEAD=-.55,TILT=.85;
