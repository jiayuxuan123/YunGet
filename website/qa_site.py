"""Offline route/asset/anchor and download-data contract tests for the generated site."""
from html.parser import HTMLParser
from pathlib import Path
from urllib.parse import urlsplit, urljoin, unquote
from collections import Counter
import copy
import sys
from content import SITE, FACTS
from transit import download

root = Path(sys.argv[1] if len(sys.argv)>1 else 'docs').resolve()
pages = [q['path'] for q in SITE['pages']]
errors = []
checks = 0
def need(cond, msg):
    global checks
    checks += 1
    if not cond: errors.append(msg)

class Doc(HTMLParser):
    def __init__(self, f):
        super().__init__(); self.nodes=[]; self.form=0; self.inputs=[]; self.feed(f.read_text(encoding='utf8'))
    def handle_starttag(self,t,attrs):
        a=dict(attrs); self.nodes.append((t,a)); self.form+=t=='form'
        if a.get('id')=='share-input': self.inputs.append((a,self.form))
    def handle_endtag(self,t):
        if t=='form': self.form=max(self.form-1,0)

need(len(pages)==25 and len(set(pages))==25,'25 unique declared routes, plus 404')
need(len(list(root.rglob('*.html')))==26,'26 generated HTML')
docs={}
for rel in [*pages,'404.html']:
    f=root/rel; need(f.is_file(),'missing '+rel)
    if not f.is_file(): continue
    d=docs[rel]=Doc(f); ids=Counter(a['id'] for _,a in d.nodes if a.get('id'))
    need(all(n==1 for n in ids.values()),f'{rel}: duplicate IDs')
    need(sum(t=='h1' for t,a in d.nodes)==1,f'{rel}: H1')
    need(any(t=='html' and a.get('lang') for t,a in d.nodes),f'{rel}: lang')
    need(any(t=='meta' and a.get('name','').lower()=='viewport' for t,a in d.nodes),f'{rel}: viewport')
    need(any(t=='link' and a.get('rel')=='canonical' for t,a in d.nodes),f'{rel}: canonical')
for rel,d in docs.items():
    for t,a in d.nodes:
        for k in (('href',) if t in ('a','link') else ('src','data-light-src','data-dark-src') if t in ('img','script','source') else ('action',) if t=='form' else ()):
            u=a.get(k) or ''; p=urlsplit(u)
            if p.netloc or p.scheme or not u: continue
            for mount in ('/','/YunGet/'):
                to=urlsplit(urljoin('https://qa.invalid'+mount+rel,u)); pth=unquote(to.path)
                need(pth.startswith(mount),f'{rel} escapes {mount}: {u}')
                if not pth.startswith(mount):continue
                ix=pth[len(mount):]; f=(root/ix).resolve()
                need(f.is_relative_to(root),f'{rel}: outside root {u}')
                if not f.is_relative_to(root):continue
                if f.is_dir(): f=f/'index.html'
                need(f.is_file(),f'{rel}: missing {u} under {mount}')
                dst=docs.get(f.relative_to(root).as_posix()); frag=unquote(to.fragment)
                if dst and frag and not frag.startswith(':~:'):
                    need(any(b.get('id')==frag or (tag=='a' and b.get('name')==frag) for tag,b in dst.nodes),f'{rel}: missing fragment {u}')

home=docs.get('index.html'); need(home is not None,'home')
if home:
    need(len(home.inputs)==1,'exactly one resolver')
    need(all(n==0 and not a.get('name') and not a.get('form') for a,n in home.inputs),'resolver must not submit share data natively')
    hrefs=[a.get('href','') for t,a in home.nodes if t=='a']
    need(any('download/' in h for h in hrefs),'download route')
    need(any('docs/guide/' in h for h in hrefs),'guide route')
    vals={a.get('value') for t,a in home.nodes if t=='option'}
    need({'yunget-3','yunget-blue','rune-obsidian','editorial-ink','yunget-paper'}<=vals,'baseline skins lost')
    need(any('data-theme-toggle' in a for t,a in home.nodes),'theme missing')
    need(any('data-workflow-demo' in a for t,a in home.nodes),'workflow missing')
    need(sum('data-transfer-step' in a for t,a in home.nodes)==4,'four transfer steps')
    need(any(t=='details' and 'mobile-nav-fallback' in a.get('class','') for t,a in home.nodes),'native mobile menu fallback missing')

actual = download(FACTS, lambda k: '/'+k+'/')
for a in FACTS['latest'].get('assets',[]):
    if len(a.get('sha256') or '')==64:
        need(a['sha256'] in actual,'complete digest missing: '+a['name'])
def item(name, digest='a'*64):
    return dict(name=name, size=1048576, url='https://github.com/jiayuxuan123/YunGet/releases/download/vTEST/'+name, sha256=digest)
def test(fixture, contains, absent=()):
    f=copy.deepcopy(FACTS);f['apks']=fixture.get('apks',[]);f['win_installers']=fixture.get('win',[]);f['win_portables']=fixture.get('portable',[])
    f['latest']['assets']=sum((f['apks'], f['win_installers'], f['win_portables'], fixture.get('extra',[])), [])
    f['latest']['prerelease']=fixture.get('pre',False)
    s=download(f,lambda k:'/'+k+'/')
    for text in contains: need(text in s,'download case missing '+text)
    for text in absent: need(text not in s,'download case unexpectedly has '+text)
test({'win':[item('YunGet-vTEST-x64-Setup.exe')]}, ['暂无 Android 安装包','YunGet-vTEST-x64-Setup.exe'])
test({'apks':[item('app-arm64-v8a-release.apk')]}, ['没有通用 APK','Android ARM64'], ['Android 通用包 ·'])
test({'portable':[item('YunGet-vTEST-windows-x64-portable.zip')],'win':[item('yunget-cli.exe')]}, ['便携版 ZIP'], ['<strong>Windows x64 安装版</strong>'])
test({'apks':[item('app-weird-release.apk','x'*64)],'pre':True}, ['请核对架构','预发布','未提供'], ['x'*64])
test({'extra':[item('sample.ygdp'),item('delta-manifest.json')]}, ['差分包仅用于兼容','sample.ygdp','delta-manifest.json'])
test({}, ['暂无 Android 安装包','暂无 Windows 安装包','未列出差分附件'])
for e in sorted(set(errors)):print('FAIL',e)
print(f'checked {len(docs)} HTML files; {checks} assertions; {len(set(errors))} distinct failures')
sys.exit(bool(errors))
