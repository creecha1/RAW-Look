import {createRequire} from 'module';import {spawn} from 'child_process';import fs from 'fs';import path from 'path';import assert from 'assert';
const {chromium}=createRequire('/')('playwright');
const [T,S,mode]=process.argv.slice(2),W=fs.mkdtempSync(T+'/run-'+mode+'-'),shoot=W+'/SSD/Shooting',bad=W+'/Schlecht';
fs.mkdirSync(shoot,{recursive:true});fs.mkdirSync(bad);
const A4=S+'/Sony ILCE-7M4 (A7M4).ARW',A3=S+'/Sony ILCE-7M3 (A7M3).arw';
const N=mode==='flow'?6:24;for(let k=0;k<N;k++)fs.linkSync(k%6===4?A3:A4,`${shoot}/DSC${String(k+1).padStart(5,'0')}.ARW`);
fs.writeFileSync(shoot+'/DSC00002.JPG','paar');fs.writeFileSync(shoot+'/._DSC00001.ARW','x');
const p=spawn(T+'/bin/raw-look',['-no-open','-data',W+'/data'],{env:{...process.env,ARW_SIPS:T+'/bin/sips'}});let exited=false;p.on('exit',()=>exited=true);
const url=await new Promise(r=>p.stdout.once('data',d=>r(String(d).trim())));
const b=await chromium.launch(),pg=await b.newPage({viewport:{width:1512,height:900},deviceScaleFactor:2});
const errs=[];pg.on('pageerror',e=>errs.push(e.message));pg.on('console',m=>m.type()==='error'&&!m.text().includes('400 (Bad')&&errs.push(m.text()));pg.on('dialog',d=>{errs.push(d.message());d.dismiss()});
const txt=s=>pg.textContent(s),name=()=>txt('#name'),shot=n=>pg.screenshot({path:`${T}/${mode}-${n}.png`});
const wait=(f,a)=>pg.waitForFunction(f,a,{timeout:20000});
const big=()=>wait(()=>{const c=cache.get(files[i]);return c?.st.l===2});
try{
 assert.equal((await fetch(url.replace(/k=.*/,'k=x'))).status,403);
 await pg.goto(url);await shot('start');
 await pg.fill('#path',W+'/SSD');await pg.click('#pathform button');await pg.click('#sublist button');
 await wait(()=>cache.get(files[i])?.st.m===2);
 if(mode==='flow'){
  await big();await shot('bild');
  await pg.keyboard.press('ArrowLeft');await pg.keyboard.press('ArrowLeft');assert.equal(await name(),'DSC00003.ARW');
  await pg.keyboard.press('z');assert.equal(await name(),'DSC00002.ARW');await pg.keyboard.press('ArrowLeft');
  await pg.keyboard.press('ArrowRight');await pg.waitForTimeout(300);
  await pg.reload();await pg.fill('#path',shoot);await pg.click('#pathform button');await wait(()=>!viewer.hidden);
  assert.equal(await name(),'DSC00004.ARW');console.log('ok Stand nach Neuladen');
  await pg.keyboard.press('ArrowLeft');await pg.keyboard.press('ArrowLeft');await pg.keyboard.press('ArrowRight');
  await wait(()=>!sum.hidden);assert.equal(await txt('#sumh'),'4 schlecht, 2 gut');
  await pg.click('#grid button:nth-child(1)');await wait(()=>document.getElementById('extxt').textContent.includes('(1)')&&move.textContent.startsWith('3'));
  await pg.waitForTimeout(800);await shot('abschluss');
  // Ein Klick: Unterordner "aussortiert", danach alles wieder zurück
  await pg.click('#quick');await wait(()=>/aussortiert$/.test(sumh.textContent));
  assert.deepEqual(fs.readdirSync(shoot+'/aussortiert').sort(),['DSC00002.ARW','DSC00002.JPG','DSC00004.ARW','DSC00005.ARW']);await shot('fertig');
  await pg.click('#other');await pg.fill('#path',W+'/SSD');await pg.click('#pathform button');await wait(()=>!subs.hidden);
  assert.equal(await pg.locator('#sublist button').count(),1);await pg.click('#sublist button');await wait(()=>!sum.hidden);
  await pg.click('#undomove');await wait(()=>/zurückgelegt$/.test(sumh.textContent));assert(!fs.existsSync(shoot+'/aussortiert'));console.log('ok Aussortieren mit einem Klick');
  await pg.click('#more summary');await shot('anderer');
  await pg.click('#move');assert.match(await txt('#sumerr'),/Zielordner/);
  await pg.fill('#dest',shoot);await pg.click('#move');await wait(()=>/Fotoordner selbst/.test(sumerr.textContent));
  await pg.fill('#dest',bad);await pg.click('#move');await wait(()=>/verschoben$/.test(sumh.textContent));
  assert.deepEqual(fs.readdirSync(bad).sort(),['DSC00002.ARW','DSC00002.JPG','DSC00004.ARW','DSC00005.ARW']);
  assert.deepEqual(fs.readdirSync(shoot).filter(x=>x[0]!='.').sort(),['DSC00001.ARW','DSC00003.ARW','DSC00006.ARW']);console.log('ok Verschieben');
  await pg.click('#undomove');await wait(()=>/zurückgelegt$/.test(sumh.textContent));
  assert.equal(fs.readdirSync(bad).length,0);assert.equal(fs.readdirSync(shoot).length,8);console.log('ok Rückgängig');
  await pg.close();const t=Date.now();while(!exited&&Date.now()-t<10000)await new Promise(r=>setTimeout(r,100));assert(exited);console.log('ok beendet sich nach Fensterschluss');
 }else{
  await big();
  await pg.keyboard.press(' ');await pg.waitForTimeout(500);await shot('zoom');
  let z=await pg.evaluate(()=>({w:frame.getBoundingClientRect().width*devicePixelRatio,z:zoom}));assert(Math.abs(z.w-7008)<2,JSON.stringify(z));assert(Math.abs(z.z.x-.4717)<.01);
  await pg.mouse.move(700,400);await pg.mouse.down();await pg.mouse.move(600,350,{steps:4});await pg.mouse.up();
  assert(await pg.evaluate(x=>zoom&&zoom.x>x,z.z.x));console.log('ok 100 % am Fokuspunkt, Schieben');
  await pg.keyboard.press(' ');assert(await pg.evaluate(()=>!zoom));
  await pg.mouse.click(300,300);assert(await pg.evaluate(()=>zoom));await pg.keyboard.press('Escape');
  // Wischen mit Nachlauf: genau eine Bewertung je Wisch (mal 2: Playwright teilt durch deviceScaleFactor)
  const swipe=async(s,ds=[10,30,45,60,50,40,30,22,16,11,8,5,3,2,1])=>{for(const d of ds){await pg.mouse.wheel(s*d*2,0);await pg.waitForTimeout(12)}};
  await swipe(-1);assert.equal(await name(),'DSC00002.ARW');await swipe(1);assert.equal(await name(),'DSC00003.ARW');
  await swipe(-1);assert.equal(await name(),'DSC00004.ARW');
  assert.deepEqual(await pg.evaluate(()=>votes),{'DSC00001.ARW':true,'DSC00002.ARW':false,'DSC00003.ARW':true});console.log('ok Wischen links/rechts');
  // Zu kurz: keine Bewertung. Lang, kräftig, mit zittrigem Nachlauf: genau eine.
  const count=()=>pg.evaluate(()=>Object.keys(votes).length);
  await pg.waitForTimeout(300);await swipe(1,[10,25,40,35,20,8,2]);await pg.waitForTimeout(250);assert.equal(await count(),3,'kurz');
  assert.equal(await pg.evaluate(()=>drag),0);
  await swipe(1,[20,60,90,120,110,95,120,80,60,75,50,30,38,20,12,18,7,13,5,9,3,4,1]);await pg.waitForTimeout(250);assert.equal(await count(),4,'lang');
  await pg.keyboard.press('z');assert.equal(await name(),'DSC00004.ARW');console.log('ok ein Wisch, ein Bild');
  await pg.mouse.move(800,400);await pg.mouse.down();await pg.mouse.move(700,400,{steps:3});await pg.waitForTimeout(80);await shot('wisch');assert(await pg.evaluate(()=>drag===-100&&+sb.style.opacity>.5),'Ziehen nicht sichtbar');await pg.mouse.move(560,400);await pg.mouse.up();assert.equal(await name(),'DSC00005.ARW');
  // Hochformat, kleine Vorschau -> Entwicklung
  await wait(()=>cache.get(files[i])?.st.m===2&&cache.get(files[i]).meta);await pg.waitForTimeout(200);await pg.keyboard.press('f');await shot('hoch');
  assert(await pg.evaluate(()=>{const c=cache.get(files[i]);return c.meta.h>c.meta.w&&c.m.naturalHeight>c.m.naturalWidth}));
  await pg.keyboard.press(' ');await big();assert.deepEqual(await pg.evaluate(()=>{const l=cache.get(files[i]).l;return[l.naturalWidth,l.naturalHeight]}),[4000,6000]);console.log('ok Hochformat + Entwicklung');
  await pg.keyboard.press(' ');await pg.keyboard.press('f');
  // Tempo: Zeit bis das nächste Bild sichtbar ist
  const ts=[];for(let k=0;k<15;k++){ts.push(await pg.evaluate(async()=>{const t=performance.now();vote(true);while(!frame.querySelector('img'))await new Promise(r=>setTimeout(r,1));await new Promise(r=>requestAnimationFrame(r));return performance.now()-t}));await pg.waitForTimeout(250)}
  ts.sort((a,b)=>a-b);console.log('Bildwechsel ms Median',ts[7].toFixed(0),'max',ts[14].toFixed(0));
 }
 assert.deepEqual(errs,[]);console.log('ok',mode);
}catch(e){console.log('FEHLER',mode,e.message,errs);await shot('fehler').catch(()=>{});process.exitCode=1}
finally{await b.close();if(!exited)p.kill()}
