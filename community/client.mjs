import {socialScript} from './social-client.mjs';
export const script = String.raw`const state = {
  session: null, admin: false, config: null, view: '', revision: 0, filter: '', mine: false,
  feedback: [], page: 0, more: false, feedbackBusy: false, feedbackDraft: {},
  chat: [], chatBusy: false, chatDraft: '', unread: 0, chatTimer: null, chatFollow: true, resizingChat: false,
  replyDrafts: new Map(), announcements: [], adminAnnouncements: [], announcementDraft: null,
  adminPolicies: [], policyKillSwitch: false, policySimResult: null, policySimDraft: {platform:'android', version:'', seed:''},
  remoteConfig: null, remoteConfigRevision: 0, remoteConfigHistory: [], remoteConfigSimResult: null, remoteConfigSimDraft: {platform:'windows', version:'27.01.01', seed:'demo'},
  modalRevision: 0, modalBack: null, widget: null, challenge: null, challengeRevision: 0, theme: 'system',
};
const app = document.getElementById('app');
const modal = document.getElementById('modal');
const toastEl = document.getElementById('toast');
const isAdminPage = location.pathname.startsWith('/admin');
const labels = {new:'待处理', planned:'已计划', working:'处理中', resolved:'已解决', closed:'已关闭', bug:'问题', idea:'建议', question:'提问', other:'其他', yunget:'云取', turbodl:'TurboDL', optional:'可选提醒', warn:'风险警告', restrict:'部分限制', block:'强制阻断', retire:'停止支持', all:'全部平台', android:'Android', windows:'Windows'};
const paths = {
  plus:'M12 5v14M5 12h14', close:'m6 6 12 12M18 6 6 18',
  arrow:'m5 12 7-7 7 7M12 5v14', refresh:'M20 7v5h-5M4 17v-5h5M6.1 7a7 7 0 0 1 11.7-2L20 8M4 16l2.2 3A7 7 0 0 0 18 17',
  chat:'M21 11.5a8.3 8.3 0 0 1-.9 3.8 8.5 8.5 0 0 1-7.6 4.7 8.3 8.3 0 0 1-3.8-.9L3 21l1.9-5.7a8.3 8.3 0 0 1-.9-3.8 8.5 8.5 0 0 1 4.7-7.6 8.3 8.3 0 0 1 3.8-.9h.5a8.5 8.5 0 0 1 8 8v.5Z',
  idea:'M9 18h6M10 21h4M8.1 13.8a6 6 0 1 1 7.8 0C15 14.5 15 16 15 16H9s0-1.5-.9-2.2Z',
  bug:'M8 10h8v7a4 4 0 0 1-8 0v-7ZM9 10V8a3 3 0 0 1 6 0v2M5 12h3M16 12h3M5 17h3M16 17h3M8 5l2 2M16 5l-2 2',
  help:'M9.1 9a3 3 0 0 1 5.8 1c0 2-3 3-3 3M12 17h.01M22 12a10 10 0 1 1-20 0 10 10 0 0 1 20 0Z',
  note:'M8 3H5a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h14a2 2 0 0 0 2-2V5a2 2 0 0 0-2-2h-3M8 3h8v4H8V3ZM8 12h8M8 16h5',
  lock:'M7 11V7a5 5 0 0 1 10 0v4M5 11h14v10H5V11ZM12 15v2',
  sun:'M12 3v2M12 19v2M3 12h2M19 12h2M5.6 5.6 7 7M17 17l1.4 1.4M5.6 18.4 7 17M17 7l1.4-1.4M16 12a4 4 0 1 1-8 0 4 4 0 0 1 8 0Z',
  moon:'M20.8 13a9 9 0 1 1-9.8-9.8A7 7 0 0 0 20.8 13Z',
  system:'M3 4h18v13H3V4ZM8 21h8M12 17v4',
};
const esc = value => String(value == null ? '' : value).replace(/[&<>"']/g, ch => ({'&':'&amp;', '<':'&lt;', '>':'&gt;', '"':'&quot;', "'":'&#39;'}[ch]));
const icon = (name, extra='') => '<svg class="icon '+extra+'" viewBox="0 0 24 24" aria-hidden="true"><path d="'+(paths[name] || paths.note)+'"/></svg>';
const dateText = value => new Date(value * 1000).toLocaleString('zh-CN', {month:'2-digit', day:'2-digit', hour:'2-digit', minute:'2-digit', hour12:false});
const status = value => '<span class="status status-'+esc(value)+'">'+esc(labels[value] || value)+'</span>';
function toast(message) {
  toastEl.textContent=message; toastEl.hidden=false;
  clearTimeout(toast.timer); toast.timer=setTimeout(()=>toastEl.hidden=true, 3000);
}
async function request(path, options={}) {
  const controller=new AbortController(); const timer=setTimeout(()=>controller.abort(), 15000);
  try {
    const headers=new Headers(options.headers || {});
    if (options.body) headers.set('Content-Type', 'application/json');
    headers.set('Accept', 'application/json');
    const response=await fetch(path, {...options, headers, credentials:'same-origin', signal:controller.signal});
    const body=await response.json().catch(()=>({}));
    if (!response.ok) { const error=new Error(body.error || '请求失败，请稍后重试'); error.status=response.status; throw error; }
    return body;
  } catch(error) {
    if (error.name==='AbortError') throw new Error('连接超时，请重试。已填写的内容仍然保留。');
    throw error;
  } finally { clearTimeout(timer); }
}
function write(path, body, key=crypto.randomUUID(), method='POST') {
  return request(path, {method, headers:{'Idempotency-Key':key}, body:JSON.stringify(body)});
}
function showFormError(form, error) {
  let target=form.querySelector('.inline-error');
  if (!target) { target=document.createElement('p'); target.className='inline-error'; target.setAttribute('role','alert'); form.append(target); }
  target.textContent=error.message || '提交失败，请重试'; target.hidden=false;
  target.scrollIntoView({block:'nearest'});
}
function clearChallenge() {
  state.challengeRevision++;
  if (state.widget) { try { state.widget.reset(); state.widget.remove(); } catch {} }
  state.widget=null; state.challenge=null;
}
let challengeLibrary;
function loadChallengeLibrary() {
  if (challengeLibrary) return challengeLibrary;
  const script=state.config?.verification?.script;
  if(typeof script!=='string' || !script.startsWith('/verification/'))return Promise.reject(new Error('验证服务暂不可用'));
  let timer;
  challengeLibrary=Promise.race([
    import(script).then(()=>customElements.whenDefined('altcha-widget')),
    new Promise((_resolve,reject)=>{timer=setTimeout(()=>reject(new Error('验证资源加载超时，请点击重新验证')),12000);}),
  ]).catch(error=>{challengeLibrary=null;throw error;}).finally(()=>clearTimeout(timer));
  return challengeLibrary;
}
async function mountChallenge() {
  clearChallenge(); const revision=state.modalRevision;const attempt=state.challengeRevision;
  const target=modal.querySelector('.verification-wrap'); const note=modal.querySelector('.verification-status');
  if (!target) return;
  const current=()=>revision===state.modalRevision && attempt===state.challengeRevision && modal.open && target.isConnected;
  const report=message=>{if(note && current())note.textContent=message;};
  if (state.config?.verification?.provider!=='altcha') { report('验证服务暂不可用，请刷新页面'); return; }
  report('正在加载验证…');
  try {
    await loadChallengeLibrary();
    if (!current()) return;
    const widget=document.createElement('altcha-widget');
    widget.setAttribute('challenge',state.config.verification.challengeUrl+'?scope='+encodeURIComponent(target.dataset.scope));
    widget.setAttribute('language','zh-cn');widget.setAttribute('workers','1');widget.setAttribute('auto','off');
    widget.addEventListener('load',()=>{
      if(!current())return;
      widget.configure({minDuration:0,timeout:20000,workers:1,humanInteractionSignature:false,auto:'off'});
      widget.verify();
    });
    widget.addEventListener('verified',event=>{if(current() && event.detail?.payload){state.challenge=event.detail.payload;report('验证通过，可以提交');}});
    widget.addEventListener('statechange',event=>{
      if(!current())return;
      if(event.detail?.state==='verifying'){state.challenge=null;report('正在验证，请稍候…');}
      if(event.detail?.state==='expired'){state.challenge=null;report('验证已过期，请重新验证');}
      if(event.detail?.state==='error'){state.challenge=null;report('验证未完成，请点击重新验证');}
    });
    state.widget=widget;target.replaceChildren(widget);
  } catch(error) { report(error.message); }
}
function challengeMarkup(scope) {
  return '<div class="verification-wrap" data-scope="'+scope+'"></div><p class="verification-status" role="status"></p><button type="button" class="button button-quiet" data-retry-challenge>重新验证</button>';
}
function hideModal() {
  state.modalRevision++; state.modalBack=null; clearChallenge();
  if(modal.open)modal.close();
}
function dismissModal() {
  const back=state.modalBack; hideModal(); if(back)back();
}
function openModal(title, content, {back=null}={}) {
  clearChallenge(); state.modalRevision++; state.modalBack=back;
  modal.innerHTML='<div class="dialog-layout"><header class="dialog-head"><h2 id="modal-title">'+esc(title)+'</h2><button type="button" class="icon-button" aria-label="关闭" data-dismiss>'+icon('close')+'</button></header><div class="dialog-content">'+content+'</div></div>';
  if(!modal.open)modal.showModal();
  modal.querySelector('.dialog-content').scrollTop=0;
  modal.querySelector('[data-dismiss]').focus({preventScroll:true});
}
modal.addEventListener('cancel', event=>{event.preventDefault(); dismissModal();});
modal.addEventListener('click',event=>{
  if(event.target.closest('[data-dismiss]'))dismissModal();
  if(event.target.closest('[data-retry-challenge]'))mountChallenge();
  if(event.target===modal && !modal.querySelector('form'))dismissModal();
});
function updateIdentity() {
  const button=document.getElementById('identity');
  button.textContent=state.session?.nickname || (state.admin?'开发者':'设置昵称');
  button.dataset.guest=String(!state.session && !state.admin);
  button.setAttribute('aria-label',state.session?'修改社区昵称':'设置社区昵称');
  document.querySelectorAll('.admin-only').forEach(node=>{node.hidden=!state.admin;});
  const hint=document.getElementById('chat-identity');
  if(hint)hint.textContent=state.session?'以 '+state.session.nickname+' 发送':'无需开发者登录，首次发送时设置昵称';
}
function openIdentity(continuation=null, back=null) {
  const nickname=(state.session?.nickname || '').replace(/·[a-f0-9]{4}$/, '');
  openModal('设置社区昵称', '<form id="identity-form"><p class="form-note">普通用户只需昵称。开发者登录仅用于管理后台。</p><div class="field"><label for="nickname">昵称</label><input id="nickname" name="nickname" maxlength="24" required autocomplete="nickname" placeholder="想让大家怎么称呼你" value="'+esc(nickname)+'"></div>'+challengeMarkup('session')+'<div class="form-actions"><button type="submit" class="button button-primary">保存昵称</button></div></form>',{back});
  mountChallenge();
  document.getElementById('identity-form').onsubmit=async event=>{
    event.preventDefault(); const form=event.currentTarget;
    if(!state.challenge){showFormError(form,new Error('请先完成人机验证'));return;}
    const button=form.querySelector('[type=submit]'); button.disabled=true;
    const revision=state.modalRevision;
    try {
      const result=await write('/api/session',{nickname:form.elements.namedItem('nickname').value,challenge:state.challenge});
      const {recoveryCode,...identity}=result;state.session=identity;updateIdentity();
      if(revision!==state.modalRevision)return;
      hideModal();if(recoveryCode){offerRecovery(recoveryCode,continuation);return;}if(continuation)continuation();else toast('昵称已保存');
    } catch(error){if(revision===state.modalRevision){showFormError(form,error);mountChallenge();}}
    finally {button.disabled=false;}
  };
}
function verifyAction(action) {
  if(!state.session && !action.admin){openIdentity(()=>verifyAction(action),action.back);return;}
  const preview=String(action.preview ?? action.body?.body ?? '').slice(0,300);
  openModal(action.title,'<form id="verify-form"><p class="form-note">'+esc(action.admin?'确认后保存。':'验证后即可发送，已填写的内容仍然保留。')+'</p>'+(preview?'<div class="action-preview">'+esc(preview)+'</div>':'')+(action.admin?'':challengeMarkup(action.path.includes('/account/')?'session':(action.path.endsWith('/replies')||action.path.endsWith('/comments'))?'reply':action.path==='/api/chat'?'chat':'feedback'))+'<div class="form-actions"><button type="button" class="button" data-dismiss>返回修改</button><button class="button button-primary" type="submit">'+esc(action.title)+'</button></div></form>',{back:action.back});
  if(!action.admin)mountChallenge();
  document.getElementById('verify-form').onsubmit=async event=>{
    event.preventDefault();const form=event.currentTarget;
    if(!action.admin && !state.challenge){showFormError(form,new Error('请先完成人机验证'));return;}
    const button=form.querySelector('[type=submit]');button.disabled=true;
    const revision=state.modalRevision;
    try {
      const result=await write(action.path,{...action.body,challenge:state.challenge},action.key);
      if(revision===state.modalRevision)hideModal();
      await action.done(result); toast(action.success);
    } catch(error) {
      if(revision!==state.modalRevision)return;
      if(error.status===401 && !action.admin){state.session=null;updateIdentity();openIdentity(()=>verifyAction(action),action.back);return;}
      showFormError(form,error); if(!action.admin)mountChallenge();
    } finally {button.disabled=false;}
  };
  if(action.autoSubmit){const revision=state.modalRevision,started=Date.now();const timer=setInterval(()=>{
    if(!modal.open||revision!==state.modalRevision||Date.now()-started>25000){clearInterval(timer);return;}
    if(action.admin||state.challenge){clearInterval(timer);const form=document.getElementById('verify-form');if(!form||form.querySelector('[type=submit]').disabled)return;if(form.requestSubmit)form.requestSubmit();else form.dispatchEvent(new Event('submit',{cancelable:true}));}
  },120);}
}
function field(name,label,options={}) {
  return '<div class="field '+(options.full?'full':'')+'"><label for="'+name+'">'+label+'</label><input id="'+name+'" name="'+name+'" '+(options.required?'required':'')+' maxlength="'+(options.max || 100)+'" '+(options.min?'minlength="'+options.min+'"':'')+' placeholder="'+esc(options.placeholder || '')+'"></div>';
}
const FAQ_LOCAL_KEY='yunget_faq_quiz_passed_v1';
const FAQ_FALLBACK_HIGHLIGHTS=[
  {title:'为什么下载慢 / 115 只显示 2/2 连接？',body:'限速来自网盘服务器对普通账号的出口限制，客户端无法突破硬上限；115 风控极严，客户端主动锁定 2 连接防断链；盲目开 512 线程易触发 429/503 或拖慢解析，建议 16~64 线程。'},
  {title:'123 云盘提示「流量包不足 / 限流」怎么办？',body:'这是 123 服务端对该账号/IP 的每日免费流量配额限制，任何客户端无法绕过。可在云盘页添加多账号切换备用号、等待次日刷新或官方购包。'},
  {title:'为什么不改包名防其他应用检测？',body:'更改 Android 包名（com.yunget.app）会导致老用户无法覆盖升级、.ygdp 增量更新失效并丢失本地账号和任务，正式版不会更改包名。'},
  {title:'锁屏密码/指纹修改后所有网盘掉登录？',body:'Android Keystore 在锁屏凭据变更时会自动销毁旧加密密钥。建议提前使用「导出网盘认证」或 WebDAV 加密备份，发生后导入或重登即可。'},
  {title:'更新卡住、下不动或提示校验失败？',body:'GitHub 直连易丢包，请在更新弹窗切换下方「国内镜像源」重试；小版本优先 .ygdp 增量包，异常会自动回退完整包。'},
  {title:'已在 v2.8.9 / v2.8.10 修复的高频问题（请先升级）',body:'大文件换链「无法校验原生断点」、迅雷 HTTP 400、天翼登录半屏/400、123 平板白屏崩溃（新增账密直登）、蓝奏加密 0KB、移动云盘下载无权限、Windows 增量更新失败。'},
];
let faqGateTimer=0;
function isFaqQuizPassed(){
  if(state.admin)return true;
  if(state.session?.faqQuizPassed){try{localStorage.setItem(FAQ_LOCAL_KEY,'1');}catch{}return true;}
  try{return localStorage.getItem(FAQ_LOCAL_KEY)==='1';}catch{return false;}
}
function markFaqQuizPassedLocal(){
  if(state.session)state.session.faqQuizPassed=true;
  try{localStorage.setItem(FAQ_LOCAL_KEY,'1');}catch{}
}
async function openFaqQuizModal(onPassed=null){
  if(!state.session&&!state.admin){
    openIdentity(()=>openFaqQuizModal(onPassed));
    toast('请先设置社区昵称，答题通过后将永久绑定到你的社区账号');
    return;
  }
  openModal('常见问题答题认证','<p class="form-note">正在从 180 题库随机抽取 18 题…</p>');
  const revision=state.modalRevision;
  try{
    const exam=await request('/api/faq-quiz/start');
    if(revision!==state.modalRevision)return;
    const total=exam.questions.length;
    const qHtml=exam.questions.map((q,idx)=>'<article class="faq-quiz-card"><h4>'+(idx+1)+'. '+esc(q.prompt)+(q.timely?'<span class="faq-quiz-tag">版本时效</span>':'')+'</h4><div class="faq-quiz-opts">'+q.options.map((opt,oi)=>'<label class="faq-quiz-opt"><input type="radio" name="q_'+esc(q.id)+'" value="'+oi+'"><span>'+String.fromCharCode(65+oi)+'. '+esc(opt)+'</span></label>').join('')+'</div></article>').join('');
    openModal('常见问题答题认证（通过后永久免弹窗）',
      '<form id="faq-quiz-form"><div class="faq-quiz-meta"><span>题库 '+esc(String(exam.bankSize))+' 题 · 随机抽 '+total+' 题 · 同主题最多 2 题 · 答对 '+esc(String(exam.passScore))+' 题即通过</span><strong id="faq-quiz-progress">已答 0 / '+total+'</strong></div>'
      +'<div class="faq-quiz-list">'+qHtml+'</div>'
      +'<p class="form-error" role="alert"></p>'
      +'<div class="form-actions"><a class="button" href="https://yunget.yunl.us.ci/docs/faq/" target="_blank" rel="noopener">翻看完整 FAQ</a><button class="button button-primary" type="submit">提交答卷</button></div></form>');
    const form=document.getElementById('faq-quiz-form');
    const prog=document.getElementById('faq-quiz-progress');
    const countAnswered=()=>{
      let n=0;
      for(const q of exam.questions){if(form.querySelector('input[name="q_'+CSS.escape(q.id)+'"]:checked'))n++;}
      prog.textContent='已答 '+n+' / '+total;
      return n;
    };
    form.onchange=countAnswered;
    form.onsubmit=async event=>{
      event.preventDefault();
      const answers={};
      let answered=0;
      for(const q of exam.questions){
        const checked=form.querySelector('input[name="q_'+CSS.escape(q.id)+'"]:checked');
        if(checked){answers[q.id]=Number(checked.value);answered++;}
      }
      if(answered<total){showFormError(form,new Error('还有 '+(total-answered)+' 题未作答，请全部完成后提交'));return;}
      const btn=form.querySelector('[type=submit]');btn.disabled=true;btn.textContent='正在判分…';
      try{
        const res=await write('/api/faq-quiz/submit',{examToken:exam.examToken,answers});
        if(res.passed){markFaqQuizPassedLocal();}
        const wrongHtml=(res.wrongItems||[]).length?'<div class="faq-wrong-list">'+res.wrongItems.map(w=>'<article class="faq-wrong-card"><strong>'+esc(w.prompt)+'</strong><div>你的选择：'+esc(w.yourOption)+'</div><div>正确答案：'+esc(w.correctOption)+'</div><div class="muted">解析：'+esc(w.explanation)+'</div></article>').join('')+'</div>':'';
        openModal(res.passed?'恭喜通过常见问题答题认证':'暂未通过（差一点点）',
          '<div class="faq-quiz-summary"><strong>本次得分：'+res.score+' / '+res.total+'（及格线 '+res.passScore+' 题）</strong><p class="form-note">'+(res.passed?'认证已永久生效！今后发帖与提交反馈不再弹出 5 秒常见问题提示。':'查看下方错题解析后可立即重新随机抽题挑战，也可先阅读官网 FAQ 再来。')+'</p></div>'
          +wrongHtml
          +'<div class="form-actions">'+(res.passed?(onPassed?'<button class="button button-primary" id="faq-quiz-continue" type="button">继续刚才的操作</button>':'<button class="button button-primary" data-dismiss type="button">完成</button>'):'<button class="button" data-dismiss type="button">稍后再说</button><button class="button button-primary" id="faq-quiz-retry" type="button">重新随机抽题</button>')+'</div>');
        const cont=document.getElementById('faq-quiz-continue');
        if(cont)cont.onclick=()=>{hideModal();onPassed();};
        const retry=document.getElementById('faq-quiz-retry');
        if(retry)retry.onclick=()=>openFaqQuizModal(onPassed);
        if(res.passed&&state.view==='feedback')loadFeedback().catch(()=>{});
      }catch(error){showFormError(form,error);btn.disabled=false;btn.textContent='提交答卷';}
    };
  }catch(error){
    if(revision===state.modalRevision)openModal('无法开始答题','<p class="form-note">'+esc(error.message)+'</p><div class="form-actions"><button class="button" data-dismiss type="button">关闭</button></div>');
  }
}
function withFaqGate(actionLabel,proceed){
  if(isFaqQuizPassed()){proceed();return;}
  clearInterval(faqGateTimer);
  const itemsHtml=FAQ_FALLBACK_HIGHLIGHTS.map(item=>'<article class="faq-gate-item"><strong>'+esc(item.title)+'</strong><p>'+esc(item.body)+'</p></article>').join('');
  openModal(actionLabel+'前必看 · 常见问题速查',
    '<p class="form-note">以下均为平台硬限制或新版已修复的高频重复问题，请花 5 秒核对；通过 18 题常见问题认证即可<strong>永久免弹窗</strong>。</p>'
    +'<div class="faq-gate-list">'+itemsHtml+'</div>'
    +'<div class="form-actions"><a class="button" href="https://yunget.yunl.us.ci/docs/faq/" target="_blank" rel="noopener">查看完整 FAQ</a><button class="button" id="faq-gate-quiz" type="button">参加答题（通过免弹窗）</button><button class="button button-primary" id="faq-gate-go" type="button" disabled>请先阅读 (5s)</button></div>');
  const revision=state.modalRevision;
  const goBtn=document.getElementById('faq-gate-go');
  const quizBtn=document.getElementById('faq-gate-quiz');
  let remain=5;
  faqGateTimer=setInterval(()=>{
    if(!modal.open||revision!==state.modalRevision){clearInterval(faqGateTimer);return;}
    remain-=1;
    if(remain<=0){
      clearInterval(faqGateTimer);
      goBtn.disabled=false;
      goBtn.textContent='已知晓，继续'+actionLabel;
    }else{
      goBtn.textContent='请先阅读 ('+remain+'s)';
    }
  },1000);
  goBtn.onclick=()=>{clearInterval(faqGateTimer);hideModal();proceed();};
  quizBtn.onclick=()=>{clearInterval(faqGateTimer);openFaqQuizModal(proceed);};
}
function captureFeedback(form) {
  const data=new FormData(form);state.feedbackDraft=Object.fromEntries(data);state.feedbackDraft.private=data.has('private');
}
function openFeedbackComposer() {
  openModal('写反馈','<form id="feedback-form"><div class="form-grid"><div class="field"><label for="product">产品</label><select id="product" name="product"><option value="yunget">云取 YunGet</option><option value="turbodl">TurboDL</option></select></div><div class="field"><label for="category">类型</label><select id="category" name="category"><option value="bug">问题</option><option value="idea">建议</option><option value="question">提问</option><option value="other">其他</option></select></div>'+field('title','标题',{full:true,required:true,min:3,placeholder:'一句话说明问题或想法'})+'<div class="field full"><label for="body">详细说明</label><textarea id="body" name="body" minlength="5" maxlength="6000" required placeholder="发生了什么？希望如何改进？"></textarea></div>'+field('app_version','版本 <span class="optional">（选填）</span>',{max:32,placeholder:'例如 2.7.28'})+'<label class="check-row"><input type="checkbox" name="private">仅我和开发者可见</label></div><p class="surface-note">'+icon('lock')+'请勿填写密码、Cookie 或带签名的私有链接。</p><div class="form-actions"><span class="draft-hint">关闭后保留本次草稿</span><button class="button button-primary" type="submit">下一步</button></div></form>');
  const form=document.getElementById('feedback-form');
  for(const [name,value] of Object.entries(state.feedbackDraft)){
    const input=form.elements.namedItem(name);if(input){if(input.type==='checkbox')input.checked=Boolean(value);else input.value=value;}
  }
  form.oninput=()=>captureFeedback(form);form.onchange=()=>captureFeedback(form);
  form.onsubmit=event=>{
    event.preventDefault();captureFeedback(form);
    verifyAction({title:'提交反馈',preview:state.feedbackDraft.title,path:'/api/feedback',body:{...state.feedbackDraft},key:crypto.randomUUID(),back:openFeedbackComposer,success:'反馈已提交',done:async()=>{state.feedbackDraft={};state.filter='';state.mine=false;if(state.view==='feedback')await loadFeedback();}});
  };
}
function viewHead(title,copy,actions='') {
  return '<section class="view-head"><div><h1>'+esc(title)+'</h1><p>'+esc(copy)+'</p></div>'+actions+'</section>';
}
function feedbackRow(item) {
  const categoryIcon=item.category==='idea'?'idea':item.category==='question'?'help':item.category==='bug'?'bug':'note';
  return '<button type="button" class="feedback-row" data-thread="'+esc(item.id)+'"><span class="row-heading"><span class="category-label">'+icon(categoryIcon)+esc(labels[item.product] || item.product)+' · '+esc(labels[item.category] || item.category)+'</span>'+status(item.status)+'</span><span class="feedback-title">'+esc(item.title)+'</span><span class="feedback-excerpt">'+esc(item.body)+'</span><span class="feedback-meta"><span>'+esc(item.nickname)+'</span><time>'+dateText(item.updated_at)+'</time>'+(item.private?'<span>仅本人和开发者可见</span>':'')+'</span></button>';
}
async function loadFeedback(append=false) {
  const revision=state.revision;const filter=state.filter;const mine=state.mine;const page=append?state.page+1:0;
  const params=new URLSearchParams({page:String(page)});if(filter)params.set('status',filter);if(mine)params.set('mine','1');
  const result=await request('/api/feedback?'+params);
  if(revision!==state.revision || filter!==state.filter || mine!==state.mine)return;
  state.feedback=append?state.feedback.concat(result.items):result.items;state.page=page;state.more=result.more;
  if(append){app.querySelector('.feedback-list').insertAdjacentHTML('beforeend',result.items.map(feedbackRow).join(''));app.querySelector('.load-more')?.remove();if(state.more)app.insertAdjacentHTML('beforeend',moreButton());return;}
  const quizPassed=isFaqQuizPassed();
  const faqBanner='<div class="faq-gate-banner'+(quizPassed?' is-passed':'')+'"><span>'+(quizPassed?'✓ 已通过常见问题认证，发帖与反馈永久免 5 秒弹窗。':'提交反馈前建议先查常见问题（含不可绕过限速/123 流量包与已修复清单）；通过 18 题认证可永久免弹窗。')+'</span><span><a class="button" href="https://yunget.yunl.us.ci/docs/faq/" target="_blank" rel="noopener">常见问题汇总</a> '+(quizPassed?'':'<button class="button button-primary" type="button" data-action="faq-quiz">去答题免弹窗</button>')+'</span></div>';
  app.innerHTML=viewHead('反馈与建议','问题有记录，进展随时看。','<button class="button button-primary" type="button" data-action="compose">'+icon('plus')+'写反馈</button>')
    +faqBanner
    +'<div class="filter-row" aria-label="筛选反馈">'+[['','全部'],['new','待处理'],['working','处理中'],['resolved','已解决']].map(([key,label])=>'<button class="chip" type="button" data-filter="'+key+'" aria-pressed="'+(!state.mine && key===state.filter)+'">'+label+'</button>').join('')+'<button class="chip" type="button" data-action="mine" aria-pressed="'+state.mine+'">我的反馈</button></div>'
    +'<div class="feedback-list">'+(state.feedback.length?state.feedback.map(feedbackRow).join(''):'<div class="empty">'+icon('chat','empty-icon')+'<h2>这里还没有反馈</h2><p>遇到问题或有新想法，欢迎告诉我们。</p><button class="button" data-action="compose" type="button">写一条反馈</button></div>')+'</div>'
    +'<p class="surface-note">无需开发者登录，首次提交时设置昵称即可。</p>'+(state.more?moreButton():'');
}
function moreButton(){return '<div class="load-more"><button type="button" class="button" data-action="more">加载更多</button></div>';}
let threadRequest=0;
async function openThread(id) {
  const current=++threadRequest;
  try {
    const admin=state.admin;const payload=await request((admin?'/admin/api/feedback/':'/api/feedback/')+id);
    if(current!==threadRequest)return;
    const item=payload.item;const replies=payload.replies || [];
    openModal(item.title,'<div class="feedback-meta">'+status(item.status)+'<span>'+esc(labels[item.product])+' · '+esc(labels[item.category])+'</span><span>'+esc(item.nickname)+'</span><time>'+dateText(item.created_at)+'</time>'+(item.private?'<span>仅本人和开发者可见</span>':'')+'</div><div class="thread-body">'+esc(item.body)+'</div>'
      +(item.app_version?'<p class="form-note">版本 '+esc(item.app_version)+'</p>':'')
      +(admin?'<div class="admin-controls"><label for="thread-status">处理状态</label><select id="thread-status">'+['new','planned','working','resolved','closed'].map(key=>'<option value="'+key+'" '+(item.status===key?'selected':'')+'>'+labels[key]+'</option>').join('')+'</select><label class="check-row"><input id="thread-hidden" type="checkbox" '+(item.hidden?'checked':'')+'>隐藏</label><button class="button" type="button" id="save-thread">保存状态</button></div>':'')
      +'<h3>回复'+(replies.length?' · '+replies.length:'')+'</h3>'+replies.map(reply=>'<article class="reply"><header><strong>'+esc(reply.nickname)+'</strong>'+(reply.developer?'<span class="developer-badge">开发者</span>':'')+'<time>'+dateText(reply.created_at)+'</time>'+(admin?'<button type="button" class="button button-quiet" data-hide-reply="'+esc(reply.id)+'">隐藏</button>':'')+'</header><p>'+esc(reply.body)+'</p></article>').join('')
      +'<form id="reply-form" class="reply-form"><div class="field"><label for="reply">补充或回复</label><textarea id="reply" name="body" required maxlength="3000" placeholder="补充信息，或回复这条反馈"></textarea></div><div class="form-actions"><button class="button button-primary" type="submit">发送回复</button></div></form>');
    const form=document.getElementById('reply-form');form.elements.namedItem('body').value=state.replyDrafts.get(id) || '';
    form.oninput=()=>state.replyDrafts.set(id,form.elements.namedItem('body').value);
    form.onsubmit=event=>{
      event.preventDefault();const body=form.elements.namedItem('body').value;state.replyDrafts.set(id,body);
      verifyAction({title:'发送回复',preview:body,path:(admin?'/admin/api/feedback/':'/api/feedback/')+id+'/replies',body:{body},key:crypto.randomUUID(),admin,back:()=>openThread(id),success:'回复已发送',done:async()=>{state.replyDrafts.delete(id);await openThread(id);}});
    };
    if(admin){
      document.getElementById('save-thread').onclick=async event=>{
        const button=event.currentTarget;button.disabled=true;
        try {await write('/admin/api/feedback/'+id,{status:document.getElementById('thread-status').value,hidden:document.getElementById('thread-hidden').checked},undefined,'PATCH');hideModal();await loadView();toast('处理状态已更新');}catch(error){toast(error.message);}finally{button.disabled=false;}
      };
      modal.querySelectorAll('[data-hide-reply]').forEach(button=>button.onclick=async()=>{try{await write('/admin/api/replies/'+button.dataset.hideReply,{hidden:true},undefined,'PATCH');await openThread(id);}catch(error){toast(error.message);}});
    }
  }catch(error){toast(error.message);}
}
function announcementText(body) {
  // Escape before adding the small, deliberately limited link syntax.
  return esc(body).replace(/\[([^\]\n]+)\]\((https:\/\/[^\s<>]+)\)/g,(_all,label,url)=>'<a href="'+url+'" rel="noopener noreferrer">'+label+'</a>');
}
async function loadAnnouncements() {
  const revision=state.revision;const result=await request('/api/announcements');
  if(revision!==state.revision)return;
  state.announcements=result.items;
  app.innerHTML=viewHead('公告','版本更新与维护消息。','<button type="button" class="icon-button" aria-label="刷新公告" data-action="refresh">'+icon('refresh')+'</button>')+'<div class="announcement-list">'+(result.items.length?result.items.map(item=>'<article class="announcement-card"><div class="feedback-meta"><span class="status">'+(item.pinned?'置顶':item.important?'重要':'公告')+'</span><time>'+esc(item.date)+'</time></div><h2>'+esc(item.title)+'</h2><div class="announcement-body">'+announcementText(item.body)+'</div></article>').join(''):'<div class="empty">暂时没有公告。</div>')+'</div>';
}
function atChatEnd() {
  const log=document.getElementById('chat-log');return !log || log.scrollHeight-log.scrollTop-log.clientHeight<64;
}
function scrollChatEnd() {
  const log=document.getElementById('chat-log');if(!log)return;
  log.scrollTop=log.scrollHeight;state.chatFollow=true;state.unread=0;const button=document.getElementById('chat-new');if(button)button.hidden=true;
}
function messageMarkup(item) {
  const mine=item.nickname===state.session?.nickname;
  return '<article class="chat-message '+(mine?'mine':'')+'" data-message="'+esc(item.id)+'"><span class="avatar" aria-hidden="true">'+esc(Array.from(item.nickname || '访')[0])+'</span><div><header class="message-meta"><strong>'+esc(item.nickname)+'</strong><time>'+dateText(item.created_at)+'</time></header><p class="message-bubble">'+esc(item.body)+'</p></div></article>';
}
function renderChat() {
  app.innerHTML='<section class="chat-view"><header class="chat-heading"><div><h1>社区闲聊</h1><p>具体问题请发到反馈，方便持续跟进。</p></div><button class="icon-button" type="button" data-action="refresh-chat" aria-label="刷新消息">'+icon('refresh')+'</button></header><div id="chat-log" class="chat-log" role="log" aria-label="聊天消息" aria-live="off">'+(state.chat.length?state.chat.map(messageMarkup).join(''):'<div class="empty" id="chat-empty">'+icon('chat','empty-icon')+'<h2>聊聊使用体验</h2><p>消息会在这里显示。</p></div>')+'</div><button id="chat-new" class="chat-new" type="button" hidden>查看新消息</button><form id="chat-form" class="chat-compose"><p id="chat-error" class="chat-error" hidden role="status"></p><div class="compose-row"><textarea id="chat-body" name="body" maxlength="500" rows="1" required aria-label="消息" placeholder="说点什么…"></textarea><button class="button button-primary send-button" type="submit" aria-label="发送消息">'+icon('arrow')+'</button></div><div class="compose-note"><span id="chat-identity"></span><span id="chat-count">0 / 500</span></div></form></section>';
  const input=document.getElementById('chat-body');input.value=state.chatDraft;updateChatInput();updateIdentity();
  input.oninput=()=>{state.chatDraft=input.value;updateChatInput();};
  input.onkeydown=event=>{if(event.ctrlKey && event.key==='Enter' && !event.isComposing){event.preventDefault();document.getElementById('chat-form').requestSubmit();}};
  document.getElementById('chat-form').onsubmit=event=>{
    event.preventDefault();state.chatDraft=input.value;
    if(!state.chatDraft.trim())return;
    verifyAction({title:'发送消息',preview:state.chatDraft,path:'/api/chat',body:{body:state.chatDraft},key:crypto.randomUUID(),back:null,success:'消息已发送',done:async()=>{state.chatDraft='';if(state.view==='chat'){input.value='';updateChatInput();await pollChat();scrollChatEnd();}}});
  };
  document.getElementById('chat-new').onclick=scrollChatEnd;
  document.getElementById('chat-log').onscroll=()=>{
    if(!state.resizingChat)state.chatFollow=atChatEnd();
    if(atChatEnd()){state.unread=0;document.getElementById('chat-new').hidden=true;}
  };
  requestAnimationFrame(scrollChatEnd);
}
function updateChatInput() {
  const input=document.getElementById('chat-body');if(!input)return;
  input.style.height='46px';input.style.height=Math.min(116, Math.max(46,input.scrollHeight))+'px';
  document.getElementById('chat-count').textContent=input.value.length+' / 500';
  if(state.chatFollow)requestAnimationFrame(scrollChatEnd);
}
async function pollChat() {
  if(state.chatBusy || state.view!=='chat' || document.hidden)return;
  state.chatBusy=true;const revision=state.revision;
  try {
    const after=state.chat.at(-1)?.id || 0;const result=await request('/api/chat?after='+encodeURIComponent(after));
    if(revision!==state.revision || state.view!=='chat')return;
    const existing=new Set(state.chat.map(item=>item.id));const fresh=result.items.filter(item=>!existing.has(item.id));
    const log=document.getElementById('chat-log');const bottom=atChatEnd();
    if(fresh.length){
      document.getElementById('chat-empty')?.remove();state.chat.push(...fresh);
      log.insertAdjacentHTML('beforeend',fresh.map(messageMarkup).join(''));
      while(state.chat.length>180){
        state.chat.shift();const first=log.firstElementChild;const next=first?.nextElementSibling;
        const removed=next?next.offsetTop-first.offsetTop:first?.offsetHeight || 0;
        first?.remove();if(!bottom)log.scrollTop=Math.max(0,log.scrollTop-removed);
      }
      if(bottom)scrollChatEnd();
      else{state.unread+=fresh.length;const button=document.getElementById('chat-new');button.textContent=state.unread+' 条新消息 · 查看';button.hidden=false;}
    }
    document.getElementById('chat-error').hidden=true;
  } catch(error) {
    if(revision===state.revision && state.view==='chat'){const note=document.getElementById('chat-error');note.textContent='消息暂未同步，点击右上角刷新重试';note.hidden=false;}
  } finally {state.chatBusy=false;}
}
function policyDateText(ms) {
  const value = Number(ms || 0);
  if (!value) return '立即生效';
  return new Date(value).toLocaleString('zh-CN', {year:'numeric', month:'2-digit', day:'2-digit', hour:'2-digit', minute:'2-digit', hour12:false});
}
function toLocalDatetimeValue(ms) {
  const value = Number(ms || 0);
  if (!value) return '';
  const date = new Date(value - new Date().getTimezoneOffset() * 60000);
  return date.toISOString().slice(0, 16);
}
function renderPolicySimResult(sim) {
  if (!sim) return '';
  const v = sim.verdict || {};
  return '<div class="policy-sim-result"><div><strong>命中规则：</strong>'+(sim.matchedRuleId?esc(sim.matchedRuleId):'无命中（放行）')+' · <strong>裁决：</strong>'+esc(v.status || 'ok')+' · <strong>TTL：</strong>'+esc(v.ttlSeconds)+'s</div>'
    +(v.title?'<div><strong>标题：</strong>'+esc(v.title)+(v.targetVersion?'（目标 '+esc(v.targetVersion)+'）':'')+'</div>':'')
    +(v.message?'<div><strong>文案：</strong>'+esc(v.message)+'</div>':'')
    +(v.downloadUrl?'<div><strong>下载：</strong>'+esc(v.downloadUrl)+'</div>':'')+'</div>';
}
function renderPolicyItem(item) {
  const range = '['+(item.min_version || '*')+' ~ '+(item.max_version || '*')+']';
  return '<article class="admin-item"><header><div class="policy-badges"><strong>'+esc(item.id)+'</strong><span class="status status-'+esc(item.level)+'">'+esc(labels[item.level] || item.level)+'</span><span class="status '+(item.enabled?'status-resolved':'')+'">'+(item.enabled?'已启用':'已停用')+'</span>'+(item.withdraw_assets?'<span class="status status-warn">需撤包</span>':'')+'</div><span>'+esc(labels[item.platform] || item.platform)+' · '+esc(range)+'</span></header>'
    +'<p class="form-note">优先级 '+esc(item.priority)+' · 灰度 '+esc(item.rollout_percent)+'% · '+esc(policyDateText(item.effective_at))+(item.target_version?' · 目标 '+esc(item.target_version):'')+'</p>'
    +(item.title || item.message?'<p class="form-note"><strong>对外提示：</strong>'+esc(item.title || '（默认标题）')+(item.message?' — '+esc(item.message):'')+'</p>':'')
    +(item.internal_note?'<p class="form-note"><strong>内部备注：</strong>'+esc(item.internal_note)+'</p>':'')
    +'<div class="policy-actions"><button type="button" class="button" data-toggle-policy="'+esc(item.id)+'">'+(item.enabled?'停用':'启用')+'</button><button type="button" class="button" data-edit-policy="'+esc(item.id)+'">编辑</button><button type="button" class="button button-danger" data-delete-policy="'+esc(item.id)+'">删除</button></div></article>';
}
function defaultRemoteConfigDraft() {
  return {
    killSwitch: false, ttlSeconds: 1800,
    festiveSkin: {mode:'auto', startYmd:0, endYmd:0, badgeText:''},
    banner: {enabled:false, id:'', tone:'info', title:'', message:'', actionLabel:'', actionUrl:'', dismissible:true, platforms:['all'], minVersion:'', maxVersion:''},
    otaHotfix: {enabled:false, id:'', title:'', notes:'', rolloutPercent:100, silentCheck:true,
      windows:{baseVersion:'', targetVersion:'', deltaUrl:'', deltaSha256:'', deltaSize:0, targetSha256:'', targetSize:0, fullUrl:''},
      android:{baseVersion:'', targetVersion:'', deltaUrl:'', deltaSha256:'', deltaSize:0, targetSha256:'', targetSize:0, fullUrl:''}},
    mirrors: {githubPrefixes:[], pluginIndexMirror:''},
    providerTuning: {defaultThreads:0, retryMax:0, disabledProviders:[]},
    cloudTheme: {enabled:false, lightJson:'', darkJson:''},
  };
}
function renderRemoteConfigPanel() {
  const rc = state.remoteConfig || defaultRemoteConfigDraft();
  const fs = rc.festiveSkin || {};
  const bn = rc.banner || {};
  const hf = rc.otaHotfix || {};
  const hw = hf.windows || {};
  const ha = hf.android || {};
  const mr = rc.mirrors || {};
  const pt = rc.providerTuning || {};
  const ct = rc.cloudTheme || {};
  const histHtml = (state.remoteConfigHistory || []).length
    ? '<ul class="rc-history">'+state.remoteConfigHistory.map(h=>'<li><span><strong>rev #'+esc(h.revision)+'</strong> · '+esc(h.note || '常规保存')+' · '+esc(policyDateText(h.createdAt))+(h.killSwitch?' · <span class="status status-warn">总闸关闭</span>':'')+' · 节日:'+esc(h.festiveMode)+' · 热修:'+(h.hotfixEnabled?'开':'关')+'</span><button type="button" class="button" data-rc-rollback="'+esc(h.revision)+'">一键回滚</button></li>').join('')+'</ul>'
    : '<p class="form-note">暂无历史记录（首次保存后自动生成可回滚快照）。</p>';
  return '<section class="admin-panel rc-panel"><h2>云控中心与 OTA 热补丁 <span class="status">rev #'+esc(state.remoteConfigRevision)+'</span></h2>'
    +'<div class="policy-toolbar '+(rc.killSwitch?'is-kill-active':'')+'"><div class="policy-toolbar-copy"><strong>'+(rc.killSwitch?'全局总闸已开启：所有云控与热补丁已暂停':'云控正常运行中（Fail-Open 安全兜底）')+'</strong><p class="form-note">'+(rc.killSwitch?'客户端将立即退回默认本地行为，不展示横幅或热补丁。':'点选下方一键模板即可自动填好表单，无需手写 JSON；保存后约 30–120 秒内全端生效。')+'</p></div><button type="button" class="button '+(rc.killSwitch?'button-primary':'button-danger')+'" data-action="rc-toggle-kill">'+(rc.killSwitch?'恢复云控生效':'一键总闸关闭全部云控')+'</button></div>'
    +'<div class="rc-preset-row"><button type="button" class="button" data-rc-preset="newyear_day">🎆 2027 元旦限定</button><button type="button" class="button" data-rc-preset="spring">🧧 2027 春节限定</button><button type="button" class="button" data-rc-preset="auto">✨ 恢复节日自动</button><button type="button" class="button" data-rc-preset="hotfix_tpl">🩹 OTA 热补丁模板</button></div>'
    +'<form id="rc-form">'
    +'<div class="rc-section"><h3>1. 节日主题装扮</h3><div class="rc-grid">'
    +'<div class="field"><label for="rc-fest-mode">装扮模式</label><select id="rc-fest-mode" name="festMode"><option value="auto">自动（元旦/春节窗口自动切换）</option><option value="force_newyear_day">强制开启 · 2027 元旦（晨曦曜蓝·香槟金）</option><option value="force_newyear">强制开启 · 2027 春节（故宫朱砂·鎏金）</option><option value="force_off">强制关闭全部节日主题</option></select></div>'
    +'<div class="field"><label for="rc-fest-badge">徽章文字（留空用默认）</label><input id="rc-fest-badge" name="festBadge" maxlength="24" placeholder="如 2027 元旦 / 岁启新春" value="'+esc(fs.badgeText || '')+'"></div>'
    +'<div class="field"><label for="rc-fest-start">自定义开始日期（YYYYMMDD，0=默认）</label><input id="rc-fest-start" name="festStart" type="number" min="0" max="29991231" value="'+esc(fs.startYmd || 0)+'"></div>'
    +'<div class="field"><label for="rc-fest-end">自定义结束日期（YYYYMMDD，0=默认）</label><input id="rc-fest-end" name="festEnd" type="number" min="0" max="29991231" value="'+esc(fs.endYmd || 0)+'"></div>'
    +'</div></div>'
    +'<div class="rc-section"><h3>2. 客户端顶部公告横幅</h3><div class="rc-grid">'
    +'<label class="check-row"><input id="rc-bn-enabled" name="bnEnabled" type="checkbox" '+(bn.enabled?'checked':'')+'>启用顶部横幅</label>'
    +'<label class="check-row"><input id="rc-bn-dismiss" name="bnDismiss" type="checkbox" '+(bn.dismissible!==false?'checked':'')+'>允许用户点击关闭</label>'
    +'<div class="field"><label for="rc-bn-id">横幅 ID（改 ID 后已关闭用户会重新看到）</label><input id="rc-bn-id" name="bnId" maxlength="64" placeholder="如 bn_newyear_2027" value="'+esc(bn.id || '')+'"></div>'
    +'<div class="field"><label for="rc-bn-tone">视觉风格</label><select id="rc-bn-tone" name="bnTone"><option value="info">普通提示（蓝/灰）</option><option value="festive">节日庆典（香槟金）</option><option value="warn">重要提醒（琥珀黄）</option></select></div>'
    +'<div class="field"><label for="rc-bn-title">横幅标题</label><input id="rc-bn-title" name="bnTitle" maxlength="80" placeholder="如 2027 元旦快乐" value="'+esc(bn.title || '')+'"></div>'
    +'<div class="field"><label for="rc-bn-platform">目标平台</label><select id="rc-bn-platform" name="bnPlatform"><option value="all">全部平台</option><option value="windows">仅 Windows</option><option value="android">仅 Android</option></select></div>'
    +'<div class="field full"><label for="rc-bn-msg">横幅正文</label><input id="rc-bn-msg" name="bnMsg" maxlength="300" placeholder="简短一句说明（不超过 300 字）" value="'+esc(bn.message || '')+'"></div>'
    +'<div class="field"><label for="rc-bn-act-label">按钮文案（可选）</label><input id="rc-bn-act-label" name="bnActLabel" maxlength="24" placeholder="如 查看详情" value="'+esc(bn.actionLabel || '')+'"></div>'
    +'<div class="field"><label for="rc-bn-act-url">跳转地址（仅 https:// 公网域名）</label><input id="rc-bn-act-url" name="bnActUrl" maxlength="500" placeholder="https://yunget.yunl.us.ci/" value="'+esc(bn.actionUrl || '')+'"></div>'
    +'<div class="field"><label for="rc-bn-min">最低适用版本（可选）</label><input id="rc-bn-min" name="bnMin" maxlength="32" value="'+esc(bn.minVersion || '')+'"></div>'
    +'<div class="field"><label for="rc-bn-max">最高适用版本（可选）</label><input id="rc-bn-max" name="bnMax" maxlength="32" value="'+esc(bn.maxVersion || '')+'"></div>'
    +'</div></div>'
    +'<div class="rc-section"><h3>3. OTA 差分热补丁（复用现有 .ygdp 差分替换链路）</h3><div class="rc-grid">'
    +'<label class="check-row"><input id="rc-hf-enabled" name="hfEnabled" type="checkbox" '+(hf.enabled?'checked':'')+'>启用 OTA 热补丁下发</label>'
    +'<label class="check-row"><input id="rc-hf-silent" name="hfSilent" type="checkbox" '+(hf.silentCheck!==false?'checked':'')+'>静默后台检测（不打断下载）</label>'
    +'<div class="field"><label for="rc-hf-id">热补丁 ID</label><input id="rc-hf-id" name="hfId" maxlength="64" placeholder="如 hf_270101_a" value="'+esc(hf.id || '')+'"></div>'
    +'<div class="field"><label for="rc-hf-rollout">灰度放量比例（0–100%）</label><input id="rc-hf-rollout" name="hfRollout" type="number" min="0" max="100" value="'+esc(hf.rolloutPercent ?? 100)+'"></div>'
    +'<div class="field full"><label for="rc-hf-title">用户可见标题</label><input id="rc-hf-title" name="hfTitle" maxlength="100" placeholder="如 修复解析偶发超时问题（小补丁）" value="'+esc(hf.title || '')+'"></div>'
    +'<div class="field full"><label for="rc-hf-notes">修复说明</label><textarea id="rc-hf-notes" name="hfNotes" maxlength="1000" placeholder="一句话告诉用户修了什么">'+esc(hf.notes || '')+'</textarea></div>'
    +'<div class="rc-subbox"><h4>Windows 热补丁包</h4><div class="rc-grid">'
    +'<div class="field"><label>基线版本（精确匹配）</label><input name="hwBase" maxlength="32" placeholder="27.01.01" value="'+esc(hw.baseVersion || '')+'"></div>'
    +'<div class="field"><label>目标版本</label><input name="hwTarget" maxlength="32" placeholder="27.01.02" value="'+esc(hw.targetVersion || '')+'"></div>'
    +'<div class="field full"><label>差分包 HTTPS 地址</label><input name="hwDeltaUrl" maxlength="500" value="'+esc(hw.deltaUrl || '')+'"></div>'
    +'<div class="field full"><label>差分包 SHA-256（64位小写 hex）</label><input name="hwDeltaSha" maxlength="64" value="'+esc(hw.deltaSha256 || '')+'"></div>'
    +'<div class="field"><label>差分包字节数</label><input name="hwDeltaSize" type="number" min="0" value="'+esc(hw.deltaSize || 0)+'"></div>'
    +'<div class="field"><label>目标文件字节数</label><input name="hwTargetSize" type="number" min="0" value="'+esc(hw.targetSize || 0)+'"></div>'
    +'<div class="field full"><label>目标文件 SHA-256（可选）</label><input name="hwTargetSha" maxlength="64" value="'+esc(hw.targetSha256 || '')+'"></div>'
    +'<div class="field full"><label>全量回退 HTTPS 地址（可选）</label><input name="hwFullUrl" maxlength="500" value="'+esc(hw.fullUrl || '')+'"></div>'
    +'</div></div>'
    +'<div class="rc-subbox"><h4>Android 热补丁包</h4><div class="rc-grid">'
    +'<div class="field"><label>基线版本（精确匹配）</label><input name="haBase" maxlength="32" placeholder="27.01.01" value="'+esc(ha.baseVersion || '')+'"></div>'
    +'<div class="field"><label>目标版本</label><input name="haTarget" maxlength="32" placeholder="27.01.02" value="'+esc(ha.targetVersion || '')+'"></div>'
    +'<div class="field full"><label>差分包 HTTPS 地址</label><input name="haDeltaUrl" maxlength="500" value="'+esc(ha.deltaUrl || '')+'"></div>'
    +'<div class="field full"><label>差分包 SHA-256（64位小写 hex）</label><input name="haDeltaSha" maxlength="64" value="'+esc(ha.deltaSha256 || '')+'"></div>'
    +'<div class="field"><label>差分包字节数</label><input name="haDeltaSize" type="number" min="0" value="'+esc(ha.deltaSize || 0)+'"></div>'
    +'<div class="field"><label>目标文件字节数</label><input name="haTargetSize" type="number" min="0" value="'+esc(ha.targetSize || 0)+'"></div>'
    +'<div class="field full"><label>目标文件 SHA-256（可选）</label><input name="haTargetSha" maxlength="64" value="'+esc(ha.targetSha256 || '')+'"></div>'
    +'<div class="field full"><label>全量回退 HTTPS 地址（可选）</label><input name="haFullUrl" maxlength="500" value="'+esc(ha.fullUrl || '')+'"></div>'
    +'</div></div></div></div>'
    +'<div class="rc-section"><h3>4. 镜像加速与默认调度</h3><div class="rc-grid">'
    +'<div class="field full"><label for="rc-mr-prefixes">GitHub 加速前缀（每行一个公网 https:// 地址）</label><textarea id="rc-mr-prefixes" name="mrPrefixes" rows="2" placeholder="https://ghfast.top/">'+esc((mr.githubPrefixes || []).join('\n'))+'</textarea></div>'
    +'<div class="field"><label for="rc-mr-plugin">插件索引镜像地址（可选）</label><input id="rc-mr-plugin" name="mrPlugin" maxlength="500" value="'+esc(mr.pluginIndexMirror || '')+'"></div>'
    +'<div class="field"><label for="rc-ttl">客户端缓存 TTL（秒，60–86400）</label><input id="rc-ttl" name="ttlSeconds" type="number" min="60" max="86400" value="'+esc(rc.ttlSeconds || 1800)+'"></div>'
    +'<div class="field"><label for="rc-pt-threads">默认下载线程数（0=不覆盖）</label><input id="rc-pt-threads" name="ptThreads" type="number" min="0" max="64" value="'+esc(pt.defaultThreads || 0)+'"></div>'
    +'<div class="field"><label for="rc-pt-retry">默认最大重试（0=不覆盖）</label><input id="rc-pt-retry" name="ptRetry" type="number" min="0" max="10" value="'+esc(pt.retryMax || 0)+'"></div>'
    +'<div class="field full"><label for="rc-pt-disabled">临时熔断停用的网盘标识（逗号分隔，如 provider.demo）</label><input id="rc-pt-disabled" name="ptDisabled" maxlength="500" value="'+esc((pt.disabledProviders || []).join(', '))+'"></div>'
    +'</div></div>'
    +'<details class="rc-details"><summary>5. 高级选填：云端日常主题微调（JSON，仅非节日且用户未自定义时生效）</summary><div class="rc-grid">'
    +'<label class="check-row full"><input name="ctEnabled" type="checkbox" '+(ct.enabled?'checked':'')+'>启用云端主题 JSON 覆写</label>'
    +'<div class="field"><label>浅色令牌 JSON</label><textarea name="ctLight" rows="4" placeholder="{}">'+esc(ct.lightJson || '')+'</textarea></div>'
    +'<div class="field"><label>深色令牌 JSON</label><textarea name="ctDark" rows="4" placeholder="{}">'+esc(ct.darkJson || '')+'</textarea></div>'
    +'</div></details>'
    +'<div class="rc-save-bar"><input id="rc-note" name="note" maxlength="200" placeholder="变更备注（如：开启 2027 元旦限定主题）"><button type="button" class="button" data-action="rc-simulate">模拟客户端下发</button><button type="submit" class="button button-primary">保存并立即生效</button></div>'
    +'</form>'
    +'<div id="rc-sim-output">'+(state.remoteConfigSimResult?'<pre class="rc-pre">'+esc(JSON.stringify(state.remoteConfigSimResult,null,2))+'</pre>':'')+'</div>'
    +'<div class="rc-section"><h3>历史版本与一键回滚</h3>'+histHtml+'</div>'
    +'</section>';
}
function readRemoteConfigForm(form) {
  const f = name => form.elements.namedItem(name);
  return {
    killSwitch: Boolean(state.remoteConfig?.killSwitch),
    ttlSeconds: Number(f('ttlSeconds').value || 1800),
    festiveSkin: {
      mode: f('festMode').value,
      startYmd: Number(f('festStart').value || 0),
      endYmd: Number(f('festEnd').value || 0),
      badgeText: f('festBadge').value.trim(),
    },
    banner: {
      enabled: f('bnEnabled').checked,
      id: f('bnId').value.trim(),
      tone: f('bnTone').value,
      title: f('bnTitle').value.trim(),
      message: f('bnMsg').value.trim(),
      actionLabel: f('bnActLabel').value.trim(),
      actionUrl: f('bnActUrl').value.trim(),
      dismissible: f('bnDismiss').checked,
      platforms: [f('bnPlatform').value],
      minVersion: f('bnMin').value.trim(),
      maxVersion: f('bnMax').value.trim(),
    },
    otaHotfix: {
      enabled: f('hfEnabled').checked,
      id: f('hfId').value.trim(),
      title: f('hfTitle').value.trim(),
      notes: f('hfNotes').value.trim(),
      rolloutPercent: Number(f('hfRollout').value || 0),
      silentCheck: f('hfSilent').checked,
      windows: {
        baseVersion: f('hwBase').value.trim(), targetVersion: f('hwTarget').value.trim(),
        deltaUrl: f('hwDeltaUrl').value.trim(), deltaSha256: f('hwDeltaSha').value.trim(),
        deltaSize: Number(f('hwDeltaSize').value || 0), targetSize: Number(f('hwTargetSize').value || 0),
        targetSha256: f('hwTargetSha').value.trim(), fullUrl: f('hwFullUrl').value.trim(),
      },
      android: {
        baseVersion: f('haBase').value.trim(), targetVersion: f('haTarget').value.trim(),
        deltaUrl: f('haDeltaUrl').value.trim(), deltaSha256: f('haDeltaSha').value.trim(),
        deltaSize: Number(f('haDeltaSize').value || 0), targetSize: Number(f('haTargetSize').value || 0),
        targetSha256: f('haTargetSha').value.trim(), fullUrl: f('haFullUrl').value.trim(),
      },
    },
    mirrors: {
      githubPrefixes: f('mrPrefixes').value.split(/\r?\n/).map(s=>s.trim()).filter(Boolean),
      pluginIndexMirror: f('mrPlugin').value.trim(),
    },
    providerTuning: {
      defaultThreads: Number(f('ptThreads').value || 0),
      retryMax: Number(f('ptRetry').value || 0),
      disabledProviders: f('ptDisabled').value.split(/[,\s]+/).map(s=>s.trim()).filter(Boolean),
    },
    cloudTheme: {
      enabled: f('ctEnabled').checked,
      lightJson: f('ctLight').value.trim(),
      darkJson: f('ctDark').value.trim(),
    },
  };
}
function applyRemoteConfigPreset(preset) {
  const form = document.getElementById('rc-form');
  if (!form) return;
  const f = name => form.elements.namedItem(name);
  const note = document.getElementById('rc-note');
  if (preset === 'newyear_day') {
    f('festMode').value = 'force_newyear_day';
    f('festBadge').value = '2027 元旦';
    f('bnEnabled').checked = true;
    f('bnId').value = 'bn_newyear_day_2027';
    f('bnTone').value = 'festive';
    f('bnTitle').value = '2027 元旦快乐';
    f('bnMsg').value = '新年限定「晨曦曜蓝 · 香槟鎏金」主题已开启，可在设置中随时切换回默认外观。';
    if (note) note.value = '一键切换：2027 元旦限定主题与贺卡横幅';
    toast('已填入 2027 元旦模板，点「保存并立即生效」即可发布');
  } else if (preset === 'spring') {
    f('festMode').value = 'force_newyear';
    f('festBadge').value = '岁启新春';
    f('bnEnabled').checked = true;
    f('bnId').value = 'bn_spring_2027';
    f('bnTone').value = 'festive';
    f('bnTitle').value = '新春佳节快乐';
    f('bnMsg').value = '春节限定「故宫朱砂 · 鎏金宣纸」主题已开启，祝你新年下载顺遂。';
    if (note) note.value = '一键切换：2027 春节限定主题';
    toast('已填入 2027 春节模板，点「保存并立即生效」即可发布');
  } else if (preset === 'auto') {
    f('festMode').value = 'auto';
    f('festBadge').value = '';
    f('festStart').value = '0';
    f('festEnd').value = '0';
    f('bnEnabled').checked = false;
    if (note) note.value = '恢复节日自动窗口并关闭横幅';
    toast('已恢复自动模式，点「保存并立即生效」即可发布');
  } else if (preset === 'hotfix_tpl') {
    f('hfEnabled').checked = true;
    f('hfId').value = 'hf_270101_a';
    f('hfRollout').value = '10';
    f('hfTitle').value = '发现快速热修复补丁';
    f('hfNotes').value = '修复偶发稳定性问题，建议升级（支持差分秒级替换）。';
    if (!f('hwBase').value) f('hwBase').value = '27.01.01';
    if (!f('haBase').value) f('haBase').value = '27.01.01';
    if (note) note.value = '预填 OTA 热补丁模板（10% 灰度）';
    f('hwDeltaUrl').focus();
    toast('已预填热补丁模板，请补全补丁 URL、SHA-256 与字节大小后保存');
  }
}
async function loadAdmin() {
  const revision=state.revision;
  const [feedback,announcements,messages,policies,rcState]=await Promise.all([
    request('/admin/api/feedback'),request('/admin/api/announcements'),request('/admin/api/chat'),
    request('/admin/api/version-policies'),request('/admin/api/remote-config').catch(()=>null),
  ]);
  if(revision!==state.revision)return;
  state.adminAnnouncements=announcements.items;
  state.adminPolicies=policies.items || [];
  state.policyKillSwitch=Boolean(policies.globalKillSwitch);
  if(rcState){
    state.remoteConfig=rcState.config || defaultRemoteConfigDraft();
    state.remoteConfigRevision=Number(rcState.revision || 0);
    state.remoteConfigHistory=rcState.history || [];
  }
  const policyHtml='<section class="admin-panel policy-panel"><h2>版本策略</h2>'
    +'<div class="policy-toolbar '+(state.policyKillSwitch?'is-kill-active':'')+'"><div class="policy-toolbar-copy"><strong>'+(state.policyKillSwitch?'全局放行已开启（紧急回滚模式）':'策略引擎正常运行中')+'</strong><p class="form-note">'+(state.policyKillSwitch?'所有客户端版本直接返回 ok（TTL 300s），服务端拦截已暂停。':'开启后将立即绕过所有版本策略并放行全部客户端。')+'</p></div><button type="button" class="button '+(state.policyKillSwitch?'button-primary':'button-danger')+'" data-action="toggle-kill-switch">'+(state.policyKillSwitch?'关闭全局放行（恢复策略）':'开启全局放行（紧急回滚）')+'</button></div>'
    +'<form id="policy-sim-form" class="policy-sim"><div class="field"><label for="sim-platform">模拟平台</label><select id="sim-platform" name="platform"><option value="android" '+(state.policySimDraft.platform==='android'?'selected':'')+'>Android</option><option value="windows" '+(state.policySimDraft.platform==='windows'?'selected':'')+'>Windows</option><option value="all" '+(state.policySimDraft.platform==='all'?'selected':'')+'>全部平台</option></select></div><div class="field"><label for="sim-version">版本号</label><input id="sim-version" name="version" required maxlength="32" placeholder="如 2.7.50" value="'+esc(state.policySimDraft.version)+'"></div><div class="field"><label for="sim-seed">灰度 Seed（选填）</label><input id="sim-seed" name="seed" maxlength="64" placeholder="设备匿名标识" value="'+esc(state.policySimDraft.seed)+'"></div><button class="button" type="submit">模拟试跑</button></form>'
    +'<div id="policy-sim-output">'+renderPolicySimResult(state.policySimResult)+'</div>'
    +'<div class="policy-actions"><button class="button button-primary" type="button" data-action="new-policy">'+icon('plus')+'新建策略</button></div>'
    +(state.adminPolicies.length?state.adminPolicies.map(renderPolicyItem).join(''):'<p class="form-note">暂无版本策略规则。</p>')
    +'</section>';
  app.innerHTML=viewHead('开发者后台','管理云控、热补丁、版本策略、社区与公告。','<div class="admin-tools"><a class="button" href="#feed">社区与帖子</a><a class="button" href="/admin/analytics">匿名统计</a><a class="button" href="#chat">旧闲聊</a><a class="button" href="/">公开社区</a></div>')+'<div class="admin-grid">'+renderRemoteConfigPanel()+policyHtml+'<section class="admin-panel"><h2>反馈队列</h2>'+(feedback.items.length?feedback.items.map(feedbackRow).join(''):'<p class="form-note">暂无反馈。</p>')+'</section><section class="admin-panel"><h2>公告管理</h2><button class="button button-primary" data-action="new-announcement">'+icon('plus')+'新建公告</button>'+announcements.items.map(item=>'<article class="admin-item"><header><strong>'+esc(item.title)+'</strong><span>'+esc(item.date)+'</span></header><p class="form-note">'+(item.published?'已发布':'草稿')+(item.pinned?' · 置顶':'')+'</p><button class="button" data-edit-announcement="'+esc(item.id)+'">编辑</button></article>').join('')+'</section><section class="admin-panel"><h2>闲聊管理</h2>'+messages.items.map(item=>'<article class="admin-item"><header><strong>'+esc(item.nickname)+'</strong><time>'+dateText(item.created_at)+'</time></header><p class="thread-body">'+esc(item.body)+'</p><button type="button" class="button" data-moderate-message="'+esc(item.id)+'" data-hidden="'+String(Boolean(item.hidden))+'">'+(item.hidden?'恢复显示':'隐藏消息')+'</button></article>').join('')+'</section></div>';
  const rcForm=document.getElementById('rc-form');
  if(rcForm){
    const rcCur=state.remoteConfig || defaultRemoteConfigDraft();
    rcForm.elements.namedItem('festMode').value=rcCur.festiveSkin?.mode || 'auto';
    rcForm.elements.namedItem('bnTone').value=rcCur.banner?.tone || 'info';
    rcForm.elements.namedItem('bnPlatform').value=(rcCur.banner?.platforms && rcCur.banner.platforms[0]) || 'all';
    rcForm.onsubmit=async event=>{
      event.preventDefault();
      const btn=rcForm.querySelector('[type=submit]');btn.disabled=true;
      try{
        const payload={config:readRemoteConfigForm(rcForm),note:(document.getElementById('rc-note')?.value || '').trim()};
        const res=await write('/admin/api/remote-config',payload);
        state.remoteConfig=res.config;state.remoteConfigRevision=res.revision;state.remoteConfigHistory=res.history || [];
        await loadAdmin();toast('云控配置已保存（rev #'+res.revision+'）');
      }catch(error){toast(error.message);}finally{btn.disabled=false;}
    };
  }
  const simForm=document.getElementById('policy-sim-form');
  if(simForm){
    simForm.oninput=simForm.onchange=()=>{state.policySimDraft={platform:simForm.elements.namedItem('platform').value,version:simForm.elements.namedItem('version').value,seed:simForm.elements.namedItem('seed').value};};
    simForm.onsubmit=async event=>{
      event.preventDefault();
      const btn=simForm.querySelector('[type=submit]');btn.disabled=true;
      try{
        state.policySimDraft={platform:simForm.elements.namedItem('platform').value,version:simForm.elements.namedItem('version').value,seed:simForm.elements.namedItem('seed').value};
        state.policySimResult=await write('/admin/api/version-policies/simulate',state.policySimDraft);
        document.getElementById('policy-sim-output').innerHTML=renderPolicySimResult(state.policySimResult);
      }catch(error){toast(error.message);}finally{btn.disabled=false;}
    };
  }
}
function openPolicyEditor(item=null) {
  const cur=item || {id:'',enabled:true,platform:'all',level:'warn',min_version:'',max_version:'',priority:100,rollout_percent:100,effective_at:0,withdraw_assets:false,target_version:'',title:'',message:'',download_url:'',internal_note:''};
  openModal(item?'编辑版本策略':'新建版本策略','<form id="policy-form"><div class="form-grid">'
    +'<div class="field"><label for="pol-id">策略 ID <span class="optional">（新建可留空自动生成）</span></label><input id="pol-id" name="id" maxlength="64" '+(item?'readonly ':'')+'placeholder="如 retire-2-7-50" value="'+esc(cur.id)+'"></div>'
    +'<div class="field"><label for="pol-platform">目标平台</label><select id="pol-platform" name="platform"><option value="all">全部平台</option><option value="android">Android</option><option value="windows">Windows</option></select></div>'
    +'<div class="field"><label for="pol-level">策略等级</label><select id="pol-level" name="level"><option value="optional">optional · 可选提醒</option><option value="warn">warn · 风险警告</option><option value="restrict">restrict · 部分限制</option><option value="block">block · 强制阻断</option><option value="retire">retire · 停止支持</option></select></div>'
    +'<div class="field"><label for="pol-priority">优先级 <span class="optional">（越大越优先）</span></label><input id="pol-priority" name="priority" type="number" min="-10000" max="10000" value="'+esc(cur.priority)+'"></div>'
    +'<div class="field"><label for="pol-min">最低版本 <span class="optional">（含）</span></label><input id="pol-min" name="min_version" maxlength="32" placeholder="如 2.0.0" value="'+esc(cur.min_version)+'"></div>'
    +'<div class="field"><label for="pol-max">最高版本 <span class="optional">（含）</span></label><input id="pol-max" name="max_version" maxlength="32" placeholder="如 2.7.55" value="'+esc(cur.max_version)+'"></div>'
    +'<div class="field"><label for="pol-rollout">灰度比例（0–100%）</label><input id="pol-rollout" name="rollout_percent" type="number" min="0" max="100" value="'+esc(cur.rollout_percent)+'"></div>'
    +'<div class="field"><label for="pol-effective">定时生效 <span class="optional">（留空立即生效）</span></label><input id="pol-effective" name="effective_local" type="datetime-local" value="'+esc(toLocalDatetimeValue(cur.effective_at))+'"></div>'
    +'<label class="check-row"><input name="enabled" type="checkbox" '+(cur.enabled?'checked':'')+'>启用此策略</label>'
    +'<label class="check-row"><input name="withdraw_assets" type="checkbox" '+(cur.withdraw_assets?'checked':'')+'>标记官网撤下旧包</label>'
    +'</div><p class="policy-section-title">对外提示文案（返回给客户端，留空则使用默认安全文案）</p><div class="form-grid">'
    +'<div class="field"><label for="pol-target">建议升级版本</label><input id="pol-target" name="target_version" maxlength="32" placeholder="如 2.8.0" value="'+esc(cur.target_version)+'"></div>'
    +'<div class="field"><label for="pol-url">下载页地址 <span class="optional">（https://）</span></label><input id="pol-url" name="download_url" maxlength="300" placeholder="https://yunget.yunl.us.ci/download/" value="'+esc(cur.download_url)+'"></div>'
    +'<div class="field full"><label for="pol-title">提示标题</label><input id="pol-title" name="title" maxlength="120" placeholder="发现重要安全修复更新" value="'+esc(cur.title)+'"></div>'
    +'<div class="field full"><label for="pol-msg">提示正文</label><textarea id="pol-msg" name="message" maxlength="1000" placeholder="留空将自动使用对应等级的默认安全文案">'+esc(cur.message)+'</textarea></div>'
    +'</div><p class="policy-section-title">内部审计备注（仅后台可见，绝不返回公开接口）</p><div class="form-grid">'
    +'<div class="field full"><label for="pol-note">内部备注</label><textarea id="pol-note" name="internal_note" maxlength="1000" placeholder="记录风险原因、关联工单或撤包操作记录">'+esc(cur.internal_note)+'</textarea></div>'
    +'</div><div class="form-actions"><button type="button" class="button" data-dismiss>取消</button><button class="button button-primary" type="submit">保存策略</button></div></form>');
  const form=document.getElementById('policy-form');
  form.elements.namedItem('platform').value=cur.platform || 'all';
  form.elements.namedItem('level').value=cur.level || 'warn';
  form.onsubmit=async event=>{
    event.preventDefault();
    const btn=form.querySelector('[type=submit]');btn.disabled=true;
    const effectiveStr=form.elements.namedItem('effective_local').value;
    const effectiveAt=effectiveStr?Date.parse(effectiveStr):0;
    if(effectiveStr && !Number.isFinite(effectiveAt)){showFormError(form,new Error('生效时间格式无效'));btn.disabled=false;return;}
    const payload={
      ...(form.elements.namedItem('id').value.trim()?{id:form.elements.namedItem('id').value.trim()}:{}),
      enabled:form.elements.namedItem('enabled').checked,
      platform:form.elements.namedItem('platform').value,
      level:form.elements.namedItem('level').value,
      priority:Number(form.elements.namedItem('priority').value),
      min_version:form.elements.namedItem('min_version').value.trim(),
      max_version:form.elements.namedItem('max_version').value.trim(),
      rollout_percent:Number(form.elements.namedItem('rollout_percent').value),
      effective_at:effectiveAt,
      withdraw_assets:form.elements.namedItem('withdraw_assets').checked,
      target_version:form.elements.namedItem('target_version').value.trim(),
      download_url:form.elements.namedItem('download_url').value.trim(),
      title:form.elements.namedItem('title').value.trim(),
      message:form.elements.namedItem('message').value.trim(),
      internal_note:form.elements.namedItem('internal_note').value.trim(),
    };
    try{await write('/admin/api/version-policies',payload);hideModal();await loadAdmin();toast('策略已保存');}
    catch(error){showFormError(form,error);}finally{btn.disabled=false;}
  };
}
function openAnnouncementEditor(item=null) {
  const saved=state.announcementDraft;
  if(item)state.announcementDraft={...item};else if(saved?.id)state.announcementDraft=null;
  const draft=state.announcementDraft || {date:new Date().toISOString().slice(0,10),published:true};
  openModal(item?'编辑公告':'新建公告','<form id="announcement-form"><div class="form-grid">'+field('announcement-title','标题',{full:true,required:true,max:120})+'<div class="field full"><label for="announcement-body">正文</label><textarea id="announcement-body" name="body" maxlength="10000" required></textarea></div><div class="field"><label for="announcement-date">日期</label><input type="date" id="announcement-date" name="date" required></div><label class="check-row"><input name="pinned" type="checkbox">置顶</label><label class="check-row"><input name="important" type="checkbox">重要</label><label class="check-row"><input name="published" type="checkbox">公开</label></div><div class="form-actions"><button class="button button-primary" type="submit">保存公告</button></div></form>');
  const form=document.getElementById('announcement-form');form.elements.namedItem('announcement-title').value=draft.title || '';form.elements.namedItem('body').value=draft.body || '';form.elements.namedItem('date').value=draft.date;
  for(const key of ['pinned','important','published'])form.elements.namedItem(key).checked=Boolean(draft[key]);
  const capture=()=>({...(draft.id?{id:draft.id}:{}),title:form.elements.namedItem('announcement-title').value,body:form.elements.namedItem('body').value,date:form.elements.namedItem('date').value,...Object.fromEntries(['pinned','important','published'].map(key=>[key,form.elements.namedItem(key).checked]))});
  form.oninput=form.onchange=()=>{state.announcementDraft=capture();};
  form.onsubmit=async event=>{
    event.preventDefault();state.announcementDraft=capture();const button=form.querySelector('[type=submit]');button.disabled=true;
    try{await write('/admin/api/announcements',state.announcementDraft);state.announcementDraft=null;hideModal();await loadAdmin();toast('公告已保存');}catch(error){showFormError(form,error);}finally{button.disabled=false;}
  };
}
async function loadView() {
  if(state.view==='feedback')return loadFeedback();
  if(state.view==='announcements')return loadAnnouncements();
  if(state.view==='chat'){renderChat();return pollChat();}
  if(state.view==='admin')return loadAdmin();
}
function routeView() {
  const hash=location.hash.slice(1);if(hash.startsWith('post/'))return 'post';return ['feed','feedback','announcements','chat','notifications','profile','mine'].includes(hash)?hash:isAdminPage?'admin':location.pathname==='/notifications'?'notifications':location.pathname==='/profile'?'profile':location.pathname==='/chat'?'chat':'feed';
}
async function switchView(view) {
  state.revision++;threadRequest++;state.view=view;hideModal();
  clearInterval(state.chatTimer);state.chatTimer=null;
  document.body.classList.toggle('chat-mode',view==='chat');
  document.querySelectorAll('[data-view]').forEach(button=>{if(button.dataset.view===view)button.setAttribute('aria-current','page');else button.removeAttribute('aria-current');});
  app.innerHTML='<div class="loading" role="status">正在载入…</div>';app.scrollTop=0;
  const revision=state.revision;
  try{await loadView();}catch(error){if(revision===state.revision){app.innerHTML='<div class="empty"><h2>暂时无法载入</h2><p>'+esc(error.message)+'</p><button class="button" type="button" data-action="refresh">重试</button></div>';}}
  if(view==='chat' && revision===state.revision)state.chatTimer=setInterval(()=>{if(!document.hidden && !modal.open)pollChat();},20000);
}
app.addEventListener('click',async event=>{
  const target=event.target.closest('button');if(!target)return;
  try {
    if(target.hasAttribute('data-thread'))return openThread(target.dataset.thread);
    if(target.hasAttribute('data-filter')){state.mine=false;state.filter=target.dataset.filter;await loadFeedback();return;}
    if(target.hasAttribute('data-edit-announcement'))return openAnnouncementEditor(state.adminAnnouncements.find(item=>item.id===target.dataset.editAnnouncement));
    if(target.hasAttribute('data-edit-policy'))return openPolicyEditor(state.adminPolicies.find(item=>item.id===target.dataset.editPolicy));
    if(target.hasAttribute('data-toggle-policy')){
      const item=state.adminPolicies.find(x=>x.id===target.dataset.togglePolicy);if(!item)return;
      target.disabled=true;
      try{await write('/admin/api/version-policies',{...item,enabled:!item.enabled});await loadAdmin();toast(item.enabled?'策略已停用':'策略已启用');}finally{target.disabled=false;}
      return;
    }
    if(target.hasAttribute('data-delete-policy')){
      const id=target.dataset.deletePolicy;
      if(!confirm('确认删除策略 '+id+'？'))return;
      target.disabled=true;
      try{await request('/admin/api/version-policies/'+encodeURIComponent(id),{method:'DELETE'});await loadAdmin();toast('策略已删除');}finally{target.disabled=false;}
      return;
    }
    if(target.hasAttribute('data-rc-preset')){applyRemoteConfigPreset(target.dataset.rcPreset);return;}
    if(target.hasAttribute('data-rc-rollback')){
      const rev=Number(target.dataset.rcRollback);
      if(!confirm('确认将云控配置回滚至 rev #'+rev+'？'))return;
      target.disabled=true;
      try{await write('/admin/api/remote-config/rollback',{revision:rev});await loadAdmin();toast('已回滚至 rev #'+rev);}finally{target.disabled=false;}
      return;
    }
    if(target.hasAttribute('data-moderate-message')){target.disabled=true;try{await write('/admin/api/messages/'+target.dataset.moderateMessage,{hidden:target.dataset.hidden!=='true'},undefined,'PATCH');await loadAdmin();}finally{target.disabled=false;}return;}
    const action=target.dataset.action;
    if(action==='rc-toggle-kill'){
      target.disabled=true;
      try{const next=!Boolean(state.remoteConfig?.killSwitch);await write('/admin/api/remote-config/kill-switch',{enabled:next},undefined,'PATCH');await loadAdmin();toast(next?'已开启云控全局总闸（全部暂停）':'已恢复云控生效');}finally{target.disabled=false;}
      return;
    }
    if(action==='rc-simulate'){
      const form=document.getElementById('rc-form');if(!form)return;
      const platform=prompt('模拟平台（windows / android / all）',state.remoteConfigSimDraft.platform || 'windows');if(!platform)return;
      const version=prompt('模拟客户端版本号（如 27.01.01）',state.remoteConfigSimDraft.version || '27.01.01') || '';
      const seed=prompt('模拟灰度 Seed（可选）',state.remoteConfigSimDraft.seed || 'demo') || '';
      state.remoteConfigSimDraft={platform,version,seed};
      target.disabled=true;
      try{
        state.remoteConfigSimResult=await write('/admin/api/remote-config/simulate',{platform,version,seed,config:readRemoteConfigForm(form)});
        document.getElementById('rc-sim-output').innerHTML='<pre class="rc-pre">'+esc(JSON.stringify(state.remoteConfigSimResult,null,2))+'</pre>';
      }finally{target.disabled=false;}
      return;
    }
    if(action==='compose')withFaqGate('提交反馈',openFeedbackComposer);
    if(action==='faq-quiz')openFaqQuizModal();
    if(action==='refresh')await switchView(state.view);
    if(action==='refresh-chat'){await pollChat();}
    if(action==='new-announcement')openAnnouncementEditor();
    if(action==='new-policy')openPolicyEditor();
    if(action==='toggle-kill-switch'){
      target.disabled=true;
      try{const next=!state.policyKillSwitch;await write('/admin/api/version-policies/kill-switch',{enabled:next},undefined,'PATCH');await loadAdmin();toast(next?'已开启全局放行（紧急回滚）':'已关闭全局放行');}finally{target.disabled=false;}
    }
    if(action==='mine'){
      if(!state.session){openIdentity(()=>{state.mine=true;state.filter='';loadFeedback().catch(error=>toast(error.message));});return;}
      state.mine=true;state.filter='';await loadFeedback();
    }
    if(action==='more'){if(state.feedbackBusy)return;state.feedbackBusy=true;target.disabled=true;try{await loadFeedback(true);}finally{state.feedbackBusy=false;target.disabled=false;}}
  } catch(error){toast(error.message);}
});
document.querySelectorAll('[data-view]').forEach(button=>button.onclick=()=>{const view=button.dataset.view;if(location.hash==='#'+view)switchView(view);else location.hash=view;});
window.addEventListener('hashchange',()=>switchView(routeView()));
document.getElementById('identity').onclick=()=>{
  if(state.admin){openModal('开发者','<p class="form-note">管理公告、反馈状态与消息。</p><div class="form-actions"><button class="button button-primary" id="open-admin" type="button">进入后台</button></div>');document.getElementById('open-admin').onclick=()=>switchView('admin');}
  else openIdentity();
};
function updateTheme() {
  if(state.theme==='system')document.documentElement.removeAttribute('data-theme');else document.documentElement.dataset.theme=state.theme;
  const button=document.getElementById('theme');const names={system:'跟随系统',light:'浅色',dark:'深色'};
  button.innerHTML=icon(state.theme==='light'?'sun':state.theme==='dark'?'moon':'system');
  button.setAttribute('aria-label','主题：'+names[state.theme]+'，点击切换');button.title='主题：'+names[state.theme];
}
try{const saved=localStorage.getItem('yunget-community-theme');if(['system','light','dark'].includes(saved))state.theme=saved;}catch{}
document.getElementById('theme').onclick=()=>{
  state.theme={system:'light',light:'dark',dark:'system'}[state.theme];updateTheme();
  try{localStorage.setItem('yunget-community-theme',state.theme);}catch{}
  if(modal.querySelector('.verification-wrap'))mountChallenge();
};
updateTheme();
function fitViewport() {
  // Remember intent before line wrapping changes the scroll height on rotation.
  const follow=state.chatFollow;const viewport=window.visualViewport;
  state.resizingChat=true;
  if(!viewport || viewport.scale===1){
    document.documentElement.style.setProperty('--viewport-height',(viewport?.height || innerHeight)+'px');
    document.documentElement.style.setProperty('--viewport-top',(viewport?.offsetTop || 0)+'px');
  }
  requestAnimationFrame(()=>{
    if(state.view==='chat' && follow)scrollChatEnd();
    requestAnimationFrame(()=>{state.resizingChat=false;});
  });
}
window.visualViewport?.addEventListener('resize',fitViewport);
window.visualViewport?.addEventListener('scroll',()=>{if(modal.open)fitViewport();});
window.addEventListener('resize',fitViewport);fitViewport();
document.addEventListener('visibilitychange',()=>{if(!document.hidden && state.view==='chat')pollChat();});
async function init() {
  try {
    const [config,session]=await Promise.all([request('/api/config'),request('/api/session')]);state.config=config;
    state.session=session.nickname?session:null;
    if(isAdminPage){await request('/admin/api/session');state.admin=true;}
    updateIdentity();await switchView(routeView());
  } catch(error){app.innerHTML='<div class="empty"><h1>社区暂未连接</h1><p>'+esc(error.message)+'</p><button type="button" id="retry-init" class="button">重新连接</button></div>';document.getElementById('retry-init').onclick=init;}
}
init();
`+socialScript;
