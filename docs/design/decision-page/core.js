const D = window.DATA;
const NOW = new Date(D.asOf + 'T20:00:00');
const CK = {'24h':24,'7d':168,'28d':672};
const CKS = ['24h','7d','28d'];
const PLAT = {youtube:'YouTube',tiktok:'TikTok',instagram:'Instagram'};
const posts = [];
D.pieces.forEach(pc => (pc.posts||[]).forEach(p => { p.piece = pc; p.t = new Date(p.published); posts.push(p); }));
const pieceById = Object.fromEntries(D.pieces.map(p => [p.id, p]));
const ageH = p => (NOW - p.t) / 36e5;

const PER = {followsPerView:'follows',commentsPerView:'comments',savesPerView:'saves',sharesPerView:'shares',likesPerView:'likes',profileVisitsPerView:'profileVisits'};
const MLABEL = {views:'views',followsPerView:'follows / view',commentsPerView:'comments / view',savesPerView:'saves / view',sharesPerView:'shares / view',likesPerView:'likes / view',profileVisitsPerView:'profile visits / view',hold3s:'3-second hold',fyShare:'For You share',searchShare:'search share',completion:'completion',avgWatchS:'avg watch s'};
const LEAD = {growth:['views','followsPerView','hold3s','fyShare'],trust:['savesPerView','sharesPerView','commentsPerView','completion'],sales:['profileVisitsPerView','commentsPerView']};
const ALL = ['views','followsPerView','commentsPerView','savesPerView','sharesPerView','likesPerView','profileVisitsPerView','hold3s','fyShare','searchShare','completion','avgWatchS'];
const BENCH = {commentsPerView:{v:.01,who:'Maria ~1%'},followsPerView:{v:.02,who:'Lana ~2%'},hold3s:{v:.5,who:'Lana ≥50%'},fyShare:{v:.7,who:'Lana >70%'},searchShare:{v:.05,who:'Lana ≥5%'},completion:{v:.4,who:'Lana 40–50% (≤30s)'}};
const leadOf = pc => LEAD[pc.labels && pc.labels.job] || ['views','followsPerView','commentsPerView'];

function val(o, m){
  if (!o) return null;
  if (o[m] != null) return o[m];
  if (PER[m] && o[PER[m]] != null && o.views) return o[PER[m]] / o.views;
  return null;
}
// Observation at a check-in. Falls back to a later "latest" read (marked approx) only for history.
function obsAt(p, ck, allowApprox){
  if (p.obs && p.obs[ck]) return {o:p.obs[ck], approx:false};
  if (allowApprox && p.latest && (p.latest.readAgeH ?? ageH(p)) >= CK[ck]) return {o:p.latest, approx:true};
  return null;
}
const med = a => { const s=[...a].sort((x,y)=>x-y), n=s.length; return n ? (n%2 ? s[(n-1)/2] : (s[n/2-1]+s[n/2])/2) : null; };
const bcache = {};
function baseline(platform, ck, m, excludeBatch){
  const key = [platform,ck,m,excludeBatch].join('|');
  if (bcache[key]) return bcache[key];
  const cands = posts.filter(p => p.platform===platform && (!excludeBatch || p.piece.batch!==excludeBatch)).sort((a,b)=>b.t-a.t);
  let vals=[], approx=0;
  for (const p of cands){
    if (vals.length>=30) break;
    const r = obsAt(p, ck, true); if(!r) continue;
    const v = val(r.o, m); if (v==null) continue;
    vals.push(v); if (r.approx) approx++;
  }
  return bcache[key] = {med:med(vals), n:vals.length, approx};
}
function multiple(p, ck, m){
  const r = obsAt(p, ck, false); if (!r) return {state: ageH(p) < CK[ck] ? 'not yet' : 'not read'};
  const v = val(r.o, m); if (v==null) return {state:'not read'};
  const b = baseline(p.platform, ck, m, p.piece.batch);
  return {v, m, b, x: b.med ? v/b.med : null, zeroBase: b.med===0, readAgeH: r.o.readAgeH, late: r.o.readAgeH > CK[ck]*1.5};
}
// formatting
const fmtN = n => n==null?'–': n>=1e6?(n/1e6).toFixed(1)+'M': n>=1e4?Math.round(n/1e3)+'k': n>=1e3?(n/1e3).toFixed(1)+'k': String(Math.round(n));
const fmtV = (m,v) => v==null?'–': m==='views'?fmtN(v): m==='avgWatchS'?v.toFixed(1)+'s': (v*100).toFixed(v<.1?1:0)+'%';
const fmtX = x => x==null?'–': (x>=10?Math.round(x):x.toFixed(1))+'×';
// blue above 1×, yellow below; luminance carries the size
function mstyle(x){
  if (x==null) return '';
  const t = Math.max(-1, Math.min(1, Math.log2(x)/2));
  if (Math.abs(t) < .08) return 'background:#eceef2;color:#1b1d22';
  if (t > 0){ const l = 92 - t*58; return `background:hsl(215,70%,${l}%);color:${l<55?'#fff':'#0d2a55'}`; }
  const l = 88 + t*48; return `background:hsl(45,95%,${l}%);color:${l<52?'#fff':'#4a3200'}`;
}
const mchip = r => r.state ? `<span class="m nr">${r.state}</span>` : r.zeroBase ? `<span class="m" style="background:#eceef2;color:#5d6470;font-weight:400" title="Baseline is 0, so no Multiple">${fmtV(r.m,r.v)}</span>` : `<span class="m" style="${mstyle(r.x)}" title="${r.late?'Read late, at '+Math.round(r.readAgeH)+'h. ':''}${fmtN(r.v)} vs baseline ${r.b.med!=null?r.b.med.toPrecision(3):'–'} (n=${r.b.n}${r.b.approx?', '+r.b.approx+' from later reads':''})">${fmtX(r.x)}${r.late?'<sup title="read late">*</sup>':''}</span>`;
const legend = () => `<span class="legend">* read late (past 1.5× the Check-in age) · below <span class="m" style="${mstyle(.25)}">0.25×</span><span class="m" style="${mstyle(.5)}">0.5×</span><span class="m" style="${mstyle(1)}">1×</span><span class="m" style="${mstyle(2)}">2×</span><span class="m" style="${mstyle(4)}">4×</span> above Baseline</span>`;
const fmtD = d => new Date(String(d).length===10?d+'T12:00:00':d).toLocaleDateString('en-US',{month:'short',day:'numeric'});
const pieceTitle = pc => pc.title || pc.id;

// ---------- derived: checkout, batches, due items ----------
function checkout(){
  const c = D.checkout || {daily:[]};
  const days = (c.daily||[]).filter(d => d.date >= (c.since||''));
  const total = days.reduce((s,d)=>s+(d.visits||0),0);
  const perDay = days.length ? total/days.length : 0;
  const last=days.length?days[days.length-1].date:null; const gap=last?Math.round((new Date(D.asOf)-new Date(last))/864e5):0;
  return {...c, days, total, gap, perDay, toGo: (c.goal||1000)-total, daysAtPace: perDay ? Math.ceil(((c.goal||1000)-total)/perDay) : null};
}
function batchPosts(b){ return posts.filter(p => p.piece.batch===b.id); }
function batchState(b, ck){
  const ps = batchPosts(b); const reached = ps.filter(p => ageH(p) >= CK[ck]); const read = reached.filter(p => obsAt(p,ck,false));
  const last = ps.reduce((mx,p)=>p.t>mx?p.t:mx, new Date(0));
  return {ps, reached:reached.length, read:read.length, total:ps.length, allAt:new Date(+last + CK[ck]*36e5)};
}
function dueItems(){
  const out=[];
  for (const b of D.batches||[]) for (const ck of CKS){
    const s = batchState(b, ck); if (!s.total) continue;
    const hrs = (NOW - s.allAt)/36e5;
    if (s.reached===s.total && hrs < 24*5) out.push({kind:'batch', b, ck, s, when:s.allAt, status:'due'});
    else if (s.reached < s.total && s.reached>0) out.push({kind:'batch', b, ck, s, when:s.allAt, status:'filling'});
    else if (s.reached===0 && -hrs < 24*8) out.push({kind:'batch', b, ck, s, when:s.allAt, status:'upcoming'});
  }
  for (const pc of D.pieces) if (pc.packaging && pc.packaging.format!=='short') for (const p of pc.posts.filter(p=>p.platform==='youtube')) for (const ck of ['7d','28d']){
    const hrs = ageH(p) - CK[ck];
    if (hrs>=0 && hrs<24*5) out.push({kind:'pack', pc, p, ck, when:new Date(+p.t+CK[ck]*36e5), status:'due'});
    else if (hrs<0 && hrs>-24*8) out.push({kind:'pack', pc, p, ck, when:new Date(+p.t+CK[ck]*36e5), status:'upcoming'});
  }
  const order={due:0,filling:1,upcoming:2};
  return out.sort((a,b)=>order[a.status]-order[b.status] || a.when-b.when);
}
const dueTitle = d => d.kind==='batch' ? `${d.b.name||d.b.id} · Batch read at ${d.ck}` : `Packaging read · ${pieceTitle(d.pc)} at ${d.ck}`;
const dueSub = d => d.kind==='batch'
  ? (d.status==='due' ? `all ${d.s.total} Posts past ${d.ck} · ${d.s.read} read` : d.status==='filling' ? `${d.s.reached} of ${d.s.total} Posts past ${d.ck} · complete ${fmtD(d.when)}` : `opens ${fmtD(d.when)}`)
  : (d.status==='due' ? `reached ${fmtD(d.when)}` : `opens ${fmtD(d.when)}`);

// medians of multiples for a set of posts on one metric
function medX(ps, ck, m){ const xs = ps.map(p=>multiple(p,ck,m)).filter(r=>r.x!=null).map(r=>r.x); return {x:med(xs), n:xs.length}; }
function labelGroups(ck){
  const dims=['job','topic','format','look','opening','cta']; const out=[];
  for (const dim of dims){
    const g={};
    for (const p of posts){ const v=p.piece.labels&&p.piece.labels[dim]; if(!v) continue; (g[v]=g[v]||[]).push(p); }
    for (const [v,ps] of Object.entries(g)){
      const r = medX(ps, ck, 'views'); const f = medX(ps, ck, 'followsPerView');
      out.push({dim, v, n:ps.length, views:r, follows:f});
    }
  }
  return out;
}

// ---------- shared: checkout sparkline ----------

// ---------- flow shared by every look: C's one-question-at-a-time ----------
function steps(){
  const s=[];
  for (const d of dueItems().filter(d=>d.status!=='upcoming')){
    if (d.kind==='batch'){ s.push({type:'posts', d}); s.push({type:'labels', d}); }
    else s.push({type:'pack', d});
  }
  s.push({type:'home'});
  return s;
}
const METRICS = ['views','followsPerView','commentsPerView','savesPerView','sharesPerView','likesPerView','profileVisitsPerView'];
function postsFor(d, m){
  const ps = batchPosts(d.b);
  const rows = ps.map(p=>({p, r:multiple(p,d.ck,m)}));
  return rows.sort((a,b)=>(b.r.x??-1)-(a.r.x??-1));
}
function metricsFor(d){ return d.ck==='24h' ? ['views'] : readable(batchPosts(d.b), d.ck, METRICS); }
function groupsFor(d){
  const ck = d.ck, m = ck==='24h' ? 'views' : 'views';
  const dims=['job','topic','format','look','opening','cta']; const out=[];
  for (const dim of dims){ const g={};
    for (const p of posts){ const v=p.piece.labels&&p.piece.labels[dim]; if(v) (g[v]=g[v]||[]).push(p); }
    for (const [v,ps] of Object.entries(g)){ const r=medX(ps,ck,'views'); const f=ck==='24h'?null:medX(ps,ck,'followsPerView'); out.push({dim,v,n:ps.length,views:r,follows:f}); }
  }
  return out.sort((a,b)=>a.dim.localeCompare(b.dim)||b.n-a.n);
}
const readable = (ps, ck, ms) => ms.filter(m => ps.some(p => multiple(p,ck,m).v!=null));
const stops = x => { const s=Math.round(Math.log2(x)*3)/3, w=Math.trunc(s), f=Math.round(Math.abs(s-w)*3); const fr=['','⅓','⅔'][f]; return (s>0?'+':s<0?'−':'±')+(Math.abs(w)||(fr?'':'0'))+fr; };
const stepTitle = st => st.type==='home' ? 'Nothing else due' : st.type==='pack' ? `Change the title or thumbnail of “${pieceTitle(st.d.pc)}”?` : st.type==='posts' ? `${st.d.b.name||st.d.b.id} at ${st.d.ck}: which Posts worked?` : `${st.d.b.name||st.d.b.id} at ${st.d.ck}: which Labels keep working?`;
const upcoming = () => dueItems().filter(d=>d.status==='upcoming');

// ---------- shared: piece page (Posts × Check-ins) ----------
function piecePage(pc){
  const lead = leadOf(pc);
  const rows = pc.posts.map(p => `<tr><th style="min-width:90px">${PLAT[p.platform]}<div class="faint small">${fmtD(p.published)}${p.lengthS?' · '+p.lengthS+'s':''}</div>${p.url?`<a class="small" href="${p.url}" target="_blank">open</a>`:''}</th>${CKS.map(ck=>{
    const ms = ck==='24h'?['views']:[...lead, ...ALL.filter(m=>!lead.includes(m))];
    const cells = ms.map(m=>{const r=multiple(p,ck,m); if(r.state==='not read' && m!=='views' && !lead.includes(m)) return ''; return `<div class="metric-row ${lead.includes(m)?'lead':''}"><span>${MLABEL[m]} <span class="mute num">${r.v!=null?fmtV(m,r.v):''}</span>${BENCH[m]&&r.v!=null?` <span class="faint small" title="Benchmark, not a judgement">· ${BENCH[m].who}</span>`:''}</span>${mchip(r)}</div>`}).join('');
    return `<td>${cells}</td>`}).join('')}</tr>`).join('');
  const lab = pc.labels ? Object.entries(pc.labels).filter(([k,v])=>v).map(([k,v])=>`<span class="pill">${k}: ${v}</span>`).join(' ') : '';
  const pk = pc.packaging ? `<h3 style="margin-top:18px">Packaging</h3><p class="num">${fmtN(pc.packaging.impressions)} impressions · ${pc.packaging.ctr!=null?(pc.packaging.ctr*100).toFixed(1)+'% CTR':'CTR not read'} · ${pc.packaging.avdS!=null?pc.packaging.avdS+'s avg view':'avg view not read'}${pc.packaging.homeImpressions!=null?' · '+fmtN(pc.packaging.homeImpressions)+' from Home':''}</p>` : '';
  const b = (D.batches||[]).find(b=>b.id===pc.batch);
  return `<div style="display:flex;justify-content:space-between;align-items:start"><div><div class="mute small">Piece${b?' · Batch '+(b.name||b.id):' · no Batch'}</div><h2>${pieceTitle(pc)}</h2></div><button onclick="closeDrawer()">Close</button></div>
  <p>${lab}${pc.tactic?`<br><span class="mute">Tactic:</span> ${pc.tactic}`:''}</p>
  <p class="small mute">Job leads: ${lead.map(m=>MLABEL[m]).join(' · ')}. Each Multiple is against that Platform's Baseline (median of its last 30 Posts at the same Check-in, this Batch left out). Hover a Multiple for the raw numbers.</p>
  <div style="overflow:auto"><table class="pp-grid"><tr><th></th>${CKS.map(c=>`<th>${c}</th>`).join('')}</tr>${rows}</table></div>${pk}
  <h3 style="margin-top:18px">Calls mentioning this Piece</h3><p class="faint">None yet.</p><p>${legend()}</p>`;
}
function openPiece(id){ const d=document.getElementById('drawer'); d.innerHTML=piecePage(pieceById[id]); d.classList.add('open'); }
function closeDrawer(){ document.getElementById('drawer').classList.remove('open'); }
const pieceLink = pc => `<a onclick="openPiece('${pc.id}')">${pieceTitle(pc)}</a>`;
const callBox = (ctx) => `<textarea placeholder="Call for ${ctx}: what worked, what didn't, what to repeat. Name the metric that moved you."></textarea><div style="margin-top:6px;display:flex;gap:8px"><button class="pri" onclick="this.textContent='Saved (prototype: not kept)'">Save Call</button><span class="faint small" style="align-self:center">dated, kept with the numbers shown</span></div>`;
function recentPieces(n=10){ return [...D.pieces].filter(pc=>pc.posts.length).sort((a,b)=>Math.max(...b.posts.map(p=>+new Date(p.published)))-Math.max(...a.posts.map(p=>+new Date(p.published)))).slice(0,n); }
