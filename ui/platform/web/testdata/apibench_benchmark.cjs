const fs = require('node:fs');
const http = require('node:http');
const path = require('node:path');
const { chromium } = require(process.env.PLAYWRIGHT_MODULE || 'playwright-core');
const root = path.resolve(process.argv[2] || 'apibench/web/dist');
const output = process.argv[3];
const stations = Array.from({length: 300}, (_, i) => ({id: 'perf-'+i, name: 'Station '+i,
  summary: '模型中转服务，支持流式首字测试与每日签到。', url: 'https://example.com/'+i,
  tags: ['每日签到', '注册送额度', '邀请送额度'], dailyMin: .1, dailyMax: .3,
  signupCredit: 1, inviteCredit: 2, unit: '美元'}));
(async () => {
  const server = http.createServer((req, res) => {
    const url = new URL(req.url, 'http://localhost').pathname;
    if (url === '/stations.json') { res.setHeader('Content-Type','application/json'); res.end(JSON.stringify({format:'apibench-stations',version:1,stations})); return; }
    const file = url === '/' ? 'index.html' : url === '/goed.js' ? 'goed.js' : null;
    if (!file) {res.writeHead(404);res.end();return;}
    res.setHeader('Content-Type',file.endsWith('.js')?'application/javascript':'text/html');
    fs.createReadStream(path.join(root,file)).pipe(res);
  });
  await new Promise(resolve=>server.listen(0,'127.0.0.1',resolve));
  let browser;
  try {
    browser = await chromium.launch({headless:true, ...(process.env.CHROME_PATH ? {executablePath:process.env.CHROME_PATH} : {})});
    const results = [];
    for (const width of [390, 1280]) {
      const page = await browser.newPage({viewport:{width,height:844},isMobile:width<500,hasTouch:true});
      const errors = []; page.on('pageerror', e=>errors.push(e.message));
      await page.addInitScript(() => {
        window.samples=[]; window.collect=false; window.texts=[];
        const counts=window.counts={};
        for(const name of ['measureText','fillText','setTransform','save','restore','fillRect']) {
          const orig=CanvasRenderingContext2D.prototype[name];
          CanvasRenderingContext2D.prototype[name]=function(...args) {
            counts[name]=(counts[name]||0)+1;
            if(name==='fillText') window.texts.push(String(args[0]));
            return orig.apply(this,args);
          };
        }
        const orig=Element.prototype.getBoundingClientRect;
        Element.prototype.getBoundingClientRect=function(...args){counts.bounds=(counts.bounds||0)+1;return orig.apply(this,args);};
        const raf=window.requestAnimationFrame.bind(window);
        window.nativeRAF=raf;
        window.requestAnimationFrame=callback=>raf(timestamp=>{
          const before={...counts}, start=performance.now(); callback(timestamp);
          if(window.collect) window.samples.push({ms:performance.now()-start,...Object.fromEntries(Object.entries(counts).map(([k,v])=>[k,v-(before[k]||0)]))});
        });
      });
      await page.goto(`http://127.0.0.1:${server.address().port}`);
      try { await page.waitForFunction(()=>window.texts.includes('Station 0') && window.texts.some(t=>t.includes('已自动加载'))); }
      catch(e) { console.log({errors,texts:await page.evaluate(()=>window.texts.slice(-120))});throw e; }
      const result=await page.evaluate(async()=>{
        const canvas=document.getElementById('app');
        const scroll=async(n)=>{for(let i=0;i<n;i++) {await new Promise(window.nativeRAF); canvas.dispatchEvent(new WheelEvent('wheel',{clientX:widthFor(),clientY:500,deltaY:30,deltaMode:0,bubbles:true,cancelable:true}));}};
        function widthFor(){return innerWidth<500?180:600;}
        await scroll(25); window.collect=true; await scroll(180); await new Promise(window.nativeRAF); window.collect=false;
        const samples=window.samples, sorted=samples.map(s=>s.ms).sort((a,b)=>a-b);
        const sum=k=>samples.reduce((s,v)=>s+(v[k]||0),0)/samples.length;
        return {frames:samples.length,p50:sorted[Math.floor(sorted.length*.5)],p95:sorted[Math.floor(sorted.length*.95)],mean:sum('ms'),measureText:sum('measureText'),fillText:sum('fillText'),setTransform:sum('setTransform'),bounds:sum('bounds'),heap:performance.memory?.usedJSHeapSize};
      });
      results.push({width,...result,errors}); await page.close();
    }
    console.log(JSON.stringify(results,null,2)); if(output)fs.writeFileSync(output,JSON.stringify(results,null,2));
  } finally {if(browser)await browser.close();server.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
