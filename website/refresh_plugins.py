#!/usr/bin/env python3
"""Refresh the website official plugin snapshot explicitly; ordinary builds remain offline."""
from pathlib import Path
from datetime import datetime
import argparse,base64,hashlib,json,os,re,tempfile
from refresh_releases import gh_json
HERE=Path(__file__).resolve().parent
REPO='jiayuxuan123/YunGet-Plugins'

def validate(raw,expected_blob):
    actual=hashlib.sha1(b'blob '+str(len(raw)).encode()+b'\x00'+raw).hexdigest()
    if expected_blob!=actual:raise ValueError('GitHub blob digest mismatch')
    d=json.loads(raw)
    if d.get('schemaVersion')!=2 or (d.get('source') or {}).get('id')!='official-yunget':raise ValueError('Unexpected registry schema/source')
    date=datetime.fromisoformat(d['generatedAt'].replace('Z','+00:00'))
    if date.tzinfo is None:raise ValueError('Missing registry time zone')
    plugins=d.get('plugins')
    if not isinstance(plugins,list) or not plugins:raise ValueError('Empty catalog; refusing to overwrite')
    seen=set();total=0
    for p in plugins:
        ident=p.get('id','')
        if not isinstance(ident,str) or not re.fullmatch(r'[A-Za-z0-9._-]+',ident) or ident in seen:raise ValueError('Missing/duplicate plugin ID')
        seen.add(ident)
        if not isinstance(p.get('platforms'),list) or not isinstance(p.get('versions'),list) or not p['versions']:raise ValueError('Invalid platform/version data')
        for v in p['versions']:
            if not re.fullmatch(r'[A-Fa-f0-9]{64}',str(v.get('sha256') or '')):raise ValueError(f'{ident}: invalid SHA-256 field')
            if type(v.get('sizeBytes')) is not int or v['sizeBytes']<=0 or not str(v.get('downloadUrl','')).startswith('https://'):raise ValueError(f'{ident}: invalid asset metadata')
            total+=1
    return d,actual,total

def main():
    ap=argparse.ArgumentParser();ap.add_argument('--dry-run',action='store_true');ap.add_argument('--out',default=str(HERE/'data/plugins.json'));args=ap.parse_args()
    response=gh_json(f'repos/{REPO}/contents/plugins.json')
    if response.get('encoding')!='base64':raise ValueError('Expected GitHub base64 content')
    raw=base64.b64decode(''.join(response['content'].split()),validate=True)
    d,digest,versions=validate(raw,response['sha'])
    print(f"Official catalog {d['generatedAt']} · {len(d['plugins'])} entries · {versions} versions · git blob {digest}; no plugin signatures were independently checked")
    if args.dry_run:return
    dest=Path(args.out);dest.parent.mkdir(parents=True,exist_ok=True);tmp=None
    try:
        with tempfile.NamedTemporaryFile(dir=dest.parent,prefix='.plugins-',delete=False) as f:
            tmp=Path(f.name);f.write(raw);f.flush();os.fsync(f.fileno())
        os.replace(tmp,dest);tmp=None
    finally:
        if tmp is not None:tmp.unlink(missing_ok=True)

if __name__=='__main__':main()
