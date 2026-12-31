"""Page-scoped isometric visual motifs; illustrative, never measured data."""
from sitekit import esc
def _solid(x,y,w,h,dx=9,dy=-6,front='pv-front'):
    a,b=x+w,y+h
    return (f'<path class="pv-contact" d="M{x+4} {b+4}H{a+dx+3}L{a+dx+8} {b}H{x+9}Z"/>'
        f'<path class="pv-face-top" d="M{x} {y}L{x+dx} {y+dy}H{a+dx}L{a} {y}Z"/>'
        f'<path class="pv-face-side" d="M{a} {y}L{a+dx} {y+dy}V{b+dy}L{a} {b}Z"/>'
        f'<rect class="{front}" x="{x}" y="{y}" width="{w}" height="{h}" rx="3"/>'
        f'<path class="pv-specular" d="M{x+dx+3} {y+dy+1}H{a+dx-3}"/>')
def _line(x1,y1,x2,y2,cl='pv-rail'):
    return f'<path d="M{x1} {y1}L{x2} {y2}" class="{cl}"/>'
def visual(title):
    if title.startswith('下载云取'):
        kind,label='download','发行附件'
        art=('<g class="pv-layer pv-drift">'+''.join(_solid(39+i*18,104-i*19,83,54) for i in range(3))+'</g>'
             +'<path class="pv-circuit" d="M165 99H221"/><path class="pv-accent-stroke" d="M208 91l12 8-12 8"/>'
             +_solid(231,49,100,124,11,-8)+'<path class="pv-accent-stroke" d="M279 72v57m-19-19 19 19 19-19"/>'+_line(253,148,306,148))
    elif '插件与' in title or '按需扩展' in title:
        kind,label='plugins','宿主与扩展'
        art=_solid(136,66,111,97,13,-9)+'<path class="pv-rail" d="M152 91h79m-79 25h79m-79 25h79"/>'
        art+=''.join(f'<path class="pv-circuit" d="M{x2} {y2}L{x1} {y1}"/>' for x1,y1,x2,y2 in [(136,89,103,54),(136,132,103,165),(247,89,277,54),(247,132,277,165)])
        art+=''.join('<g class="pv-orbit">'+_solid(x,y,52,38)+f'<path class="pv-accent-stroke" d="M{x+17} {y+19}h18m-9-9v18"/></g>' for x,y in [(51,35),(51,145),(277,35),(277,145)])
    elif '文档' in title or '协议与隐私' in title or '边界与责任' in title:
        kind,label=('docs','文档目录') if '文档' in title else ('legal','许可与隐私')
        art='<g class="pv-layer pv-drift">'+''.join(_solid(65+i*15,65-i*12,179,126) for i in range(3))+''.join(_line(108,y,218 if i%2 else 245,y) for i,y in enumerate([65,84,103,122]))+'</g>'
        art+=(_solid(253,110,63,73)+'<path class="pv-accent-stroke" d="M266 143l12 12 22-24"/>') if kind=='legal' else (_solid(253,94,62,89)+''.join(_line(266,y,301,y) for y in [114,129,144,159]))
    elif '更新日志' in title or '发布记录' in title:
        kind,label='changelog','发行时间线'
        art='<path class="pv-circuit" d="M80 38V184"/>'
        for i,(y,w) in enumerate([(44,180),(109,146),(173,112)]):
            art+=f'<g class="pv-pulse" style="--pv-i:{i}"><circle cx="80" cy="{y}" r="7" class="pv-node"/>'+_solid(109,y-17,w,35)+_line(126,y,109+w-16,y)+'</g>'
    elif '社区' in title or '维护者' in title:
        kind,label='community','社区讨论'
        art='<g class="pv-drift">'+_solid(49,44,198,92,11,-8)+'<path class="pv-front" d="M83 135v19l27-19z"/>'+_line(68,72,225,72)+_line(68,95,174,95)+'</g>'
        art+='<g>'+_solid(157,115,161,70)+'<path class="pv-front" d="M285 185v19l-25-19z"/>'+_line(174,138,300,138)+_line(174,159,256,159)+'</g>'
    elif '开发者' in title or '编写一种能力' in title:
        kind,label='developers','开发工具'
        art=_solid(55,42,263,139,14,-10)+'<path class="pv-rail" d="M55 65h263"/><circle cx="72" cy="54" r="3" class="pv-node"/><circle cx="87" cy="54" r="3" class="pv-node"/><path class="pv-accent-stroke" d="M114 90l-21 26 21 26m70-52 21 26-21 26m-30-60-17 67"/>'
        art+=_solid(232,92,64,68)+''.join(_line(244,y,285 if i%2==0 else 275,y) for i,y in enumerate([108,123,139]))
    else:
        kind,label='support','自愿支持'
        art='<g class="pv-drift">'+_solid(105,47,158,130,12,-8)+'<path class="pv-accent-stroke" d="M184 142l-37-32a22 22 0 0 1 37-25 22 22 0 0 1 37 25z"/></g>'+_line(47,109,88,109)+_line(285,109,329,109)
    return (f'<div class="page-visual" data-pv="{kind}" aria-hidden="true"><span class="pv-caption">{esc(label)}</span>'
        '<svg viewBox="0 0 380 220" focusable="false"><path class="pv-grid" d="M20 20H360V200H20zM20 110H360M190 20V200"/>'+art+'</svg><span class="pv-corner">YUNGET</span></div>')

def feature_visual(i):
    """Small projected isometric constructions; one motif for each real capability."""
    def pt(x,y,z):
        return f'{140+(x-z)*31.5:.2f},{70+(x+z)*15.5-y*27:.2f}'
    def box(x,y,z,w,h,d,mark=False,cls=''):
        a,b,c,e=pt(x,y,z),pt(x+w,y,z),pt(x+w,y,z+d),pt(x,y,z+d)
        A,B,C,E=pt(x,y+h,z),pt(x+w,y+h,z),pt(x+w,y+h,z+d),pt(x,y+h,z+d)
        return (f'<g class="fv-box {cls}"><polygon class="fv-wall" points="{E} {C} {c} {e}"/><polygon class="fv-side" points="{B} {C} {c} {b}"/>'
                f'<polygon class="{"fv-mark" if mark else "fv-top"}" points="{A} {B} {C} {E}"/></g>')
    if i==0:
        art=(box(-1.9,-.05,-.6,3.8,.12,1.2,False)
             + ''.join(box(-1.75+k*.58,.08,-.45,.49,.17,.90,k<3,f'fv-bit fv-bit-{k}') for k in range(6))
             + '<path class="fv-link" d="M32 76 L85 99 L239 27"/><path class="fv-dash" d="M40 78 L85 99 L235 29"/>')
        label='RANGE / SEGMENTS'
    elif i==1:
        art=box(-1.25,-.05,-1.08,2.5,.15,2.16,False)+box(-.95,.10,-.8,1.9,.5,1.6,False,'fv-body')+box(-.76,.61,-.64,1.52,.10,1.28,True,'fv-shield')+'<path class="fv-outline" d="M124 45V36a16 16 0 0 1 32 0v9"/><path class="fv-outline" d="M121 48h38v24h-38z"/><path class="fv-accent" d="M140 55v8"/>'
        label='LOCAL / STORAGE'
    else:
        art=box(-1.7,-.02,-.72,3.4,.14,1.44,False)+box(-1.45,.14,-.56,.85,.28,1.12,False)+box(-.42,.14,-.56,.85,.28,1.12,True,'fv-insert')+box(.61,.14,-.56,.85,.28,1.12,False)+'<path class="fv-dash" d="M57 91 L140 112 L222 70"/>'
        label='PLUGIN / EXTENSION'
    return f'<div class="feature-visual" aria-hidden="true"><span>{label}</span><svg viewBox="0 0 280 135" focusable="false"><path class="fv-plane" d="M26 70L140 9 254 70 140 131z"/>{art}</svg></div>'
