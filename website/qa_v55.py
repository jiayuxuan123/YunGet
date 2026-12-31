#!/usr/bin/env python3
"""Offline contract checks for the V5.5 website candidate, not browser/device tests."""
from pathlib import Path
import json,hashlib
from html.parser import HTMLParser
from urllib.parse import urlsplit,unquote
from refresh_plugins import validate
ROOT=Path(__file__).resolve().parent.parent
OUT=ROOT/'docs'
class Page(HTMLParser):
    def __init__(self): super().__init__();self.ids=set();self.nodes=[]
    def handle_starttag(self,tag,attrs):
        d=dict(attrs);self.nodes.append((tag,d))
        if 'id' in d:self.ids.add(d['id'])
def check(cond,msg):
    if not cond: raise ValueError(msg)
def read(path):
    p=Page();p.feed((OUT/path).read_text(encoding='utf-8'));return p
topics=json.loads((OUT/'assets/site-topics.json').read_text())
check(len(topics)==202,'topic count')
paths=set()
for t in topics:
    p=urlsplit(t['path'])
    check(not p.scheme and not p.netloc and not p.path.startswith('/') and '..' not in Path(p.path).parts,'topic must stay in site')
    check(t['path'] not in paths,'duplicate topic')
    paths.add(t['path'])
    check(unquote(p.fragment) in read(p.path).ids,'missing '+t['path'])
print('202 real topic fragments verified')
p=read('index.html')
check(sum('data-provider-choice' in a for tag,a in p.nodes if tag=='button')==17,'provider choices')
check(sum('data-hs-scrub' in a for tag,a in p.nodes if tag=='input')==1,'timeline')
check(any('data-theme-maker' in a for tag,a in p.nodes),'theme workbench')
p=read('download/index.html')
options=[a for tag,a in p.nodes if tag=='option' and 'data-sha' in a]
check(len(options)==19,'verifier assets')
selected=[a for a in options if 'selected' in a]
check(len(selected)==1 and 'universal' in selected[0]['value'].lower(),'verifier default')
check(all(len(a['data-sha'])==64 and int(a['data-size'])>0 for a in options),'digest metadata')
p=read('plugins/index.html')
check(sum('data-pl-gate' in a for tag,a in p.nodes if tag=='button')==3,'permission gates')
check(sum('data-plugin-platforms' in a for _,a in p.nodes)==32,'official plugin entries')
p=read('community/index.html')
check(sum('data-report-field' in a for _,a in p.nodes)==5,'feedback fields')
for page in ('developers','changelog','community','support','legal'):
    p=read(page+'/index.html')
    check(any('route-map' in (a.get('class') or '').split() for _,a in p.nodes),'route map '+page)
raw=(ROOT/'website/data/plugins.json').read_bytes()
blob=hashlib.sha1(b'blob '+str(len(raw)).encode()+b'\0'+raw).hexdigest()
d,_,versions=validate(raw,blob)
check(len(d['plugins'])==32 and versions==61,'registry snapshot')
try: validate(raw+b' ',blob)
except ValueError: pass
else: raise ValueError('tampered blob accepted')
print('Provider controls, timeline, theme, 19 verifier options + default, 32 plugins, 5 route maps, community fields, 61 registry versions, tamper rejection PASS.')
