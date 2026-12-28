import json, re, sys
import mock_gen as G  # the first-round generator (android/design/mock_gen.py)
G.DUO.update(
 building='<path opacity=".42" d="M3.6 21V6.4a2 2 0 0 1 1.4-1.9l6-1.9a2 2 0 0 1 2.6 1.9V21z"/><path d="M14.8 9.4h3.6a2 2 0 0 1 2 2V21h-5.6z"/><rect x="6.2" y="7.6" width="2.2" height="2.2" rx=".6"/><rect x="9.6" y="7.6" width="2.2" height="2.2" rx=".6"/><rect x="6.2" y="11.6" width="2.2" height="2.2" rx=".6"/><rect x="9.6" y="11.6" width="2.2" height="2.2" rx=".6"/>',
 device='<rect opacity=".42" x="5.6" y="2.4" width="12.8" height="19.2" rx="3.2"/><rect x="10.9" y="7.6" width="2.2" height="8.8" rx="1.1"/><rect x="7.6" y="10.9" width="8.8" height="2.2" rx="1.1"/>',
 router='<path opacity=".42" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" d="M7 12V5M17 12V5"/><circle opacity=".42" cx="7" cy="4.6" r="1.8"/><circle opacity=".42" cx="17" cy="4.6" r="1.8"/><path fill-rule="evenodd" d="M5.6 11.6h12.8a3 3 0 0 1 3 3v3.2a3 3 0 0 1-3 3H5.6a3 3 0 0 1-3-3v-3.2a3 3 0 0 1 3-3zM6.4 16.2a1.3 1.3 0 1 0 2.6 0a1.3 1.3 0 1 0-2.6 0zM10.4 16.2a1.3 1.3 0 1 0 2.6 0a1.3 1.3 0 1 0-2.6 0z"/>',
 bell='<path d="M5.8 16.4v-5a6.2 6.2 0 0 1 12.4 0v5l1.5 2a.7.7 0 0 1-.6 1.1H4.9a.7.7 0 0 1-.6-1.1z"/><path opacity=".42" d="M9.2 20.3h5.6a2.8 2.8 0 0 1-5.6 0z"/><rect opacity=".42" x="10.9" y="2.2" width="2.2" height="3.6" rx="1.1"/>',
 ticket='<path opacity=".42" d="M2.6 8a2.6 2.6 0 0 1 2.6-2.6h13.6A2.6 2.6 0 0 1 21.4 8v1.8a2.2 2.2 0 0 0 0 4.4V16a2.6 2.6 0 0 1-2.6 2.6H5.2A2.6 2.6 0 0 1 2.6 16v-1.8a2.2 2.2 0 0 0 0-4.4z"/><rect x="13.6" y="7.2" width="2.2" height="2.6" rx="1.1"/><rect x="13.6" y="10.7" width="2.2" height="2.6" rx="1.1"/><rect x="13.6" y="14.2" width="2.2" height="2.6" rx="1.1"/><rect x="5.6" y="10.9" width="5" height="2.2" rx="1.1"/>',
 sliders='<rect opacity=".42" x="2.8" y="5.4" width="18.4" height="2.2" rx="1.1"/><rect opacity=".42" x="2.8" y="10.9" width="18.4" height="2.2" rx="1.1"/><rect opacity=".42" x="2.8" y="16.4" width="18.4" height="2.2" rx="1.1"/><circle cx="8.4" cy="6.5" r="3"/><circle cx="15.8" cy="12" r="3"/><circle cx="10" cy="17.5" r="3"/>',
 wrench='<circle opacity=".42" cx="8" cy="8" r="5.6"/><circle cx="8" cy="8" r="2.2" fill="none" stroke="currentColor" stroke-width="0"/><rect x="10.4" y="8.2" width="3.6" height="14" rx="1.8" transform="rotate(-45 12.2 12.2)"/>',
 info='<rect opacity=".42" x="2.8" y="2.8" width="18.4" height="18.4" rx="5.4"/><circle cx="12" cy="7.6" r="1.6"/><rect x="10.6" y="10.6" width="2.8" height="7.4" rx="1.4"/>',
 check='<circle opacity=".42" cx="12" cy="12" r="9.6"/><path fill="none" stroke="currentColor" stroke-width="2.6" stroke-linecap="round" stroke-linejoin="round" d="M7.4 12.4l3.2 3.2 6-6.8"/>',
 sync='<path opacity=".42" fill="none" stroke="currentColor" stroke-width="2.6" stroke-linecap="round" d="M4.4 13.4a7.8 7.8 0 0 0 14 3.2"/><path fill="none" stroke="currentColor" stroke-width="2.6" stroke-linecap="round" d="M19.6 10.6a7.8 7.8 0 0 0-14-3.2"/><path d="M3.6 3.6l.6 5.4 5.2-1.400z"/><path opacity=".42" d="M20.4 20.4l-.6-5.4-5.2 1.400z"/>',
 power='<path opacity=".42" fill="none" stroke="currentColor" stroke-width="2.8" stroke-linecap="round" d="M7 6.800a8 8 0 1 0 10 0"/><rect x="10.6" y="2.4" width="2.8" height="10" rx="1.4"/>',
 map='<path opacity=".42" d="M3 6.200l5.600-2.200 6.800 2.400L21 4.200v13.600l-5.600 2.200-6.800-2.400L3 19.800z"/><path d="M12 6.400a3.600 3.600 0 0 1 3.600 3.600c0 2.600-3.600 6-3.600 6s-3.600-3.400-3.600-6A3.600 3.600 0 0 1 12 6.400z"/>',
 out='<rect opacity=".42" x="3" y="3" width="11" height="18" rx="3"/><path fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round" d="M10 12h10.400M17 8.400l3.600 3.600-3.600 3.600"/>')
for k in list(G.DUO): G.DUO[k]=re.sub(r'(\d\.\d)00(?=\D)',r'\1',G.DUO[k])
duo=G.duo; label=G.label; pill=G.pill; topbar=G.topbar; ic=G.ic; screen=G.screen
def isdark(T): return T["bg"]=="#0A1316"
def sh(T): return "box-shadow: 0 0 0 1px rgba(140,200,200,.16), inset 0 1px 0 rgba(255,255,255,.07), 0 10px 24px rgba(0,0,0,.5)" if isdark(T) else "box-shadow: 0 0 0 1px rgba(14,42,48,.06), 0 2px 4px rgba(14,42,48,.06), 0 10px 26px rgba(14,42,48,.10)"
def card(T,inner,extra=""): return f'<div style="background: {T["s1"]}; border-radius: 24px; padding: 16px; {sh(T)}; {extra}">{inner}</div>'
def chip(T,t,on=False):
    bg,fg=(G.navcolors(T) if on else (T["s1"],T["ink"]))
    return f'<button type="button" style="height: 38px; padding: 0 14px; border-radius: 99px; border: 0; font: 500 14px Outfit, system-ui, sans-serif; white-space: nowrap; color: {fg}; background: {bg}; {"" if on else sh(T)}">{t}</button>'
def badge(T,k,tone="teal"): return f'<span style="flex: none; width: 46px; height: 46px; border-radius: 99px; display: grid; place-items: center; background: {T[tone+"bg"]}; color: {T[tone]}">{duo(k,24)}</span>'
def path(p):
    d=f"M{p[0][0]:.1f} {p[0][1]:.1f}"
    for (x0,y0),(x1,y1) in zip(p,p[1:]):
        mx=(x0+x1)/2; d+=f"C{mx:.1f} {y0:.1f} {mx:.1f} {y1:.1f} {x1:.1f} {y1:.1f}"
    return d
def chart(T,a,ymax,ticks,xl,b=None,col=None,h=150,step=False):
    col=col or T["teal"]; W=326; L=34; R=6; top=8; bot=22; pw=W-L-R; ph=h-top-bot
    X=lambda i,n:L+i*pw/(n-1); Y=lambda v:top+ph-(v/ymax)*ph
    s=f'<svg width="100%" viewBox="0 0 {W} {h}" style="display: block" aria-hidden="true" font-family="Outfit, system-ui, sans-serif" font-size="10.5" fill="{T["mut"]}">'
    for t in ticks: s+=f'<path d="M{L} {Y(t):.1f}H{W-R}" stroke="{T["track"]}" stroke-width="1"/><text x="{L-6}" y="{Y(t)+3.5:.1f}" text-anchor="end">{t}</text>'
    for i,t in enumerate(xl): s+=f'<text x="{X(i,len(xl)):.1f}" y="{h-5}" text-anchor="{"start" if i==0 else "end" if i==len(xl)-1 else "middle"}">{t}</text>'
    pa=[(X(i,len(a)),Y(v)) for i,v in enumerate(a)]
    if step:
        d=f"M{pa[0][0]:.1f} {pa[0][1]:.1f}"+"".join(f"H{x:.1f}V{y:.1f}" for x,y in pa[1:])
    else: d=path(pa)
    s+=f'<path d="{d}L{W-R} {top+ph}L{L} {top+ph}Z" fill="{col}" fill-opacity=".13"/><path d="{d}" fill="none" stroke="{col}" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round"/>'
    if b: s+=f'<path d="{path([(X(i,len(b)),Y(v)) for i,v in enumerate(b)])}" fill="none" stroke="{T["gold"]}" stroke-width="2.2" stroke-linecap="round" stroke-dasharray="0.5 5"/>'
    return s+'</svg>'
DASH='stroke-dasharray="0.5 5"'
def legend(T,items): return '<div style="display: flex; gap: 16px; margin-top: 8px; font-size: 12px; color: '+T["mut"]+'">'+"".join(f'<span style="display: inline-flex; align-items: center; gap: 6px"><svg width="22" height="6" aria-hidden="true"><path d="M1 3h20" stroke="{c}" stroke-width="2.4" stroke-linecap="round" {DASH if dot else ""}/></svg>{n}</span>' for n,c,dot in items)+'</div>'
def big(T,val,unit,col=None,sz=30): return f'<div style="font-size: {sz}px; font-weight: 600; line-height: 1.05; color: {col or T["ink"]}; font-variant-numeric: tabular-nums">{val}<span style="font-size: 13px; font-weight: 500; color: {T["mut"]}; margin-left: 4px">{unit}</span></div>'
def sect(T,title,summary,open_=True):
    ch=f'<svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="{T["mut"]}" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true" style="transform: rotate({0 if open_ else -90}deg)"><path d="M6 9l6 6 6-6"/></svg>'
    return f'<button type="button" aria-expanded="{"true" if open_ else "false"}" style="display: flex; align-items: center; gap: 8px; width: 100%; height: 48px; padding: 0 4px; border: 0; background: transparent; color: {T["ink"]}; font: 600 18px Outfit, system-ui, sans-serif; text-align: left"><span style="flex: 1">{title}</span><span style="font-size: 13px; font-weight: 500; color: {T["mut"]}">{summary}</span>{ch}</button>'
XL=["18:00","20:00","22:00","00:00"]
DN=[62,71,84,96,118,131,126,139,122,108,97,105]; UP=[14,16,19,21,26,30,28,33,29,24,22,23]
UPT=[100,100,100,100,50,100,100,100,100,100,100,100]; LAT=[19,18,22,18,17,24,31,22,18,21,18,18]
def home(T,rev=True,net=True):
    b=topbar(T,"Home",f'<span style="color: {T["good"]}">●</span> All routers')
    b+='<div style="padding: 6px 16px 0; display: flex; flex-direction: column; gap: 10px">'
    b+=sect(T,"Revenue","" if rev else "KES 4,500 today",rev)
    if rev:
        rc=lambda n,v,s:card(T,f'{label(n,T["mut"])}<div style="margin-top: 8px">{big(T,v,"",T["gold"],28)}</div><div style="margin-top: 6px; font-size: 13px; color: {T["mut"]}">{s}</div>',"flex: 1; min-width: 0; height: 112px; box-sizing: border-box")
        kes=f'<span style="font-size: 13px; font-weight: 500; color: {T["mut"]}; margin-right: 4px">KES</span>'
        b+=f'<div style="display: flex; gap: 12px">{rc("Today",kes+"4,500","Yesterday 6,000")}{rc("This month",kes+"61,500","November 58,000")}</div>'
    b+=sect(T,"Network performance","" if net else "105 Mbps · 18 ms",net)
    if net:
        b+=card(T,f'<div style="display: flex; justify-content: space-between; align-items: flex-start">{label("Throughput, all uplinks",T["mut"])}<span style="font-size: 11px; color: {T["mut"]}">Mbps</span></div><div style="display: flex; align-items: baseline; gap: 14px; margin: 6px 0 8px">{big(T,"105","Mbps down",None,32)}<span style="font-size: 14px; color: {T["mut"]}; font-variant-numeric: tabular-nums">23 up</span></div>{chart(T,DN,150,[0,50,100,150],XL,UP)}{legend(T,[("Download",T["teal"],False),("Upload",T["gold"],True)])}')
        b+=card(T,f'<div style="display: flex; justify-content: space-between; align-items: flex-start">{label("Uptime, all routers",T["mut"])}{pill(T,"2 of 2 up","good")}</div><div style="margin: 6px 0 8px">{big(T,"99.2","% last 6 hours")}</div>{chart(T,UPT,100,[0,50,100],XL,None,T["good"],118,True)}')
        b+=card(T,f'<div style="display: flex; justify-content: space-between; align-items: flex-start">{label("Latency, average",T["mut"])}{pill(T,"Stable","good")}</div><div style="margin: 6px 0 8px">{big(T,"18","ms")}</div>{chart(T,LAT,40,[0,20,40],XL,None,T["teal"],118)}')
    b+=sect(T,"Needs attention","2",True)
    att=[("2 houses end tomorrow","gold"),("1 unmatched payment","gold")]
    b+=card(T,"".join(f'<a href="#" style="display: flex; align-items: center; gap: 12px; min-height: 48px; text-decoration: none; color: inherit; {"border-top: 1px solid "+T["line"] if i else ""}"><span style="width: 8px; height: 8px; border-radius: 99px; background: {T[t]}"></span><span style="flex: 1; font-size: 15px; font-weight: 500">{a}</span>{ic("chev",T["mut"],18)}</a>' for i,(a,t) in enumerate(att)),"padding: 2px 16px")+'</div>'
    return b
def network(T):
    b=topbar(T,"Network",f'<span style="color: {T["good"]}">●</span> All routers')
    b+=f'<div style="padding: 6px 16px 0; display: flex; flex-direction: column; gap: 12px"><div style="display: flex; gap: 8px">{chip(T,"Routers",True)}{chip(T,"Live")}{chip(T,"Map")}</div>'
    rows=[("MGOneCentral","RB5009 · RouterOS 7.16","Online","good","84.2","21.0","22 houses","up 12 d 4 h"),("Riverside Court","hEX S · RouterOS 7.15","Online","good","21.0","2.4","4 houses","up 3 d 9 h"),("Kileleshwa Flats","L009 · RouterOS 7.16","Offline","bad","—","—","0 houses","down 14 min")]
    for n,m,s,t,d,u,c,up in rows:
        b+=card(T,f'<div style="display: flex; align-items: center; gap: 12px">{badge(T,"router","teal" if t=="good" else "bad")}<span style="flex: 1; min-width: 0"><span style="display: block; font-size: 17px; font-weight: 600; white-space: nowrap; overflow: hidden; text-overflow: ellipsis">{n}</span><span style="display: block; font-size: 13px; color: {T["mut"]}">{m}</span></span>{pill(T,s,t)}</div><div style="display: flex; gap: 18px; margin-top: 12px; font-size: 13px; color: {T["mut"]}; font-variant-numeric: tabular-nums"><span><b style="font-size: 15px; font-weight: 600; color: {T["teal"]}">↓ {d}</b> Mbps</span><span><b style="font-size: 15px; font-weight: 600; color: {T["gold"]}">↑ {u}</b> Mbps</span><span style="margin-left: auto">{c} · {up}</span></div>')
    return b+'</div>'
def customers(T):
    b=topbar(T,"Customers",f'<span style="color: {T["good"]}">●</span> MGOneCentral')
    b+=f'''<div style="padding: 6px 16px 0; display: flex; flex-direction: column; gap: 12px"><label style="display: flex; align-items: center; gap: 10px; height: 52px; padding: 0 16px; border-radius: 99px; background: {T["s1"]}; {sh(T)}">{ic("search",T["mut"],20)}<input type="search" aria-label="Search customers" placeholder="House, name, phone, MAC or code" style="flex: 1; min-width: 0; border: 0; outline: 0; background: transparent; font: 400 15px Outfit, system-ui, sans-serif; color: {T["ink"]}"></label><div style="display: flex; gap: 8px">{chip(T,"All 27",True)}{chip(T,"Active 22")}{chip(T,"Expired 3")}{chip(T,"New 2")}</div>'''
    rows=[("Sample Customer","MGOne · House 101 · AAA111","Monthly 80 Mbps","until 23 Dec, 21:45 · 21 d","Active","good"),("Second Customer","MGOne · House 103 · BBB222","Monthly 40 Mbps","until 23 Dec, 20:31 · 21 d","Active","good"),("Amina Hassan","MGOne · House 304 · K2P7QX","Monthly 40 Mbps","ended 28 Nov","Expired","gold"),("Otieno Odhiambo","MGOne · House 102 · T8M3RC","Monthly 80 Mbps","suspended 30 Nov","Suspended","bad"),("Njeri Mwangi","MGOne · House 511 · W4H6ZB","No plan yet","added today","New","teal")]
    for n,l1,pl,ex,s,t in rows:
        b+=card(T,f'<div style="display: flex; align-items: center; gap: 10px"><span style="flex: 1; min-width: 0; font-size: 17px; font-weight: 600; white-space: nowrap; overflow: hidden; text-overflow: ellipsis">{n}</span>{pill(T,s,t)}</div><div style="margin-top: 4px; font-size: 13px; color: {T["mut"]}">{l1}</div><div style="display: flex; justify-content: space-between; gap: 10px; margin-top: 8px; font-size: 13px; font-variant-numeric: tabular-nums"><span style="font-weight: 500">{pl}</span><span style="color: {T["mut"]}">{ex}</span></div>',"padding: 14px 16px")
    return b+'</div>'
def more(T):
    b=topbar(T,"More",f'<span style="color: {T["good"]}">●</span> MGOneCentral')
    b+='<div style="padding: 6px 16px 0; display: flex; flex-direction: column; gap: 10px">'
    def rows(items):
        out=""
        for i,(k,a,s,tone) in enumerate(items):
            out+=f'<a href="#" style="display: flex; align-items: center; gap: 14px; min-height: 66px; text-decoration: none; color: inherit; {"border-top: 1px solid "+T["line"] if i else ""}">{badge(T,k,tone)}<span style="flex: 1; min-width: 0"><span style="display: block; font-size: 16px; font-weight: 600; color: {T["bad"] if tone=="bad" else T["ink"]}">{a}</span><span style="display: block; font-size: 13px; color: {T["mut"]}; white-space: nowrap; overflow: hidden; text-overflow: ellipsis">{s}</span></span>{ic("chev",T["mut"],18)}</a>'
        return card(T,out,"padding: 2px 16px")
    b+=label("Router actions · MGOneCentral",T["mut"],"margin: 8px 4px 0")
    b+=rows([("wrench","Setup and checks","Router checks and fixes","teal"),("info","Router page","Status, setup steps and reset","teal"),("check","Recheck","Read every check again","teal"),("sync","Resync","Re-apply every customer","teal"),("power","Reboot","Type the router name to confirm","bad")])
    b+=label("Manage",T["mut"],"margin: 8px 4px 0")
    b+=rows([("router","Equipment","Routers, OLTs and ONUs","teal"),("building","Apartments","Buildings, houses, caretaker","teal"),("bell","Alerts","1 open","gold"),("sliders","Settings","Account, security, theme","teal")])
    return b+'</div>'
def wrap(T,body,navkey,h=844):
    return f'<div style="position: relative; width: 390px; height: {h}px; box-sizing: border-box; background: {T["bg"]}; color: {T["ink"]}; {G.F}; display: flex; flex-direction: column; overflow: hidden"><div style="flex: 1; min-height: 0; overflow: hidden; display: flex; flex-direction: column; padding-bottom: 96px; box-sizing: border-box">{body}</div>{G.nav(T,navkey)}</div>'
D=G.theme(True); L=G.theme(False)
HH=1250
S=[("V2Home","Home v2, dark",wrap(D,home(D),"home",HH),True,HH),("V2HomeLight","Home v2, light",wrap(L,home(L),"home",HH),False,HH),("V2HomeFolded","Home v2, sections folded",wrap(D,home(D,False,False),"home"),True,844),("V2Network","Network v2: Routers first",wrap(D,network(D),"net"),True,844),("V2Customers","Customers v2",wrap(D,customers(D),"people"),True,844),("V2CustomersLight","Customers v2, light",wrap(L,customers(L),"people"),False,844),("V2More","More v2: new icons",wrap(D,more(D),"more"),True,844)]
if __name__=="__main__":
    m=json.load(open('blobs.json'))
    for name,title,html,dark,h in S:
        if sys.argv[1]=="preview":
            x=html.replace(G.MARK,"mark.svg" if dark else "mark-light.svg")
            open(f'prev-{name}.html','w').write(f'<!doctype html><html><head><meta charset="utf-8"><style>@font-face{{font-family:Outfit;font-weight:100 900;src:url(outfit.woff2)}}body{{margin:0}}</style></head><body>{x}</body></html>')
        else:
            x=html.replace(G.MARK,m["mark"] if dark else m["marklight"])
            open(f'project/{name}.dc.html','w').write(f'''<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<title>{title}</title>
<script src="./support.js"></script>
</head>
<body>
<x-dc>
<helmet>
<link href="https://fonts.googleapis.com/css2?family=Outfit:wght@400;500;600&display=swap" rel="stylesheet">
<style>
body{{margin:0}}
</style>
</helmet>
{x}
</x-dc>
<script type="text/x-dc" data-dc-script data-props='{{"$preview":{{"width":390,"height":{h}}}}}'>
class Component extends DCLogic {{
renderVals() {{
return {{}};
}}
}}
</script>
</body>
</html>
''')
    if sys.argv[1]=="dc":
        c=json.load(open('project/canvas.json')); x=0
        for name,title,_,_,h in S:
            f=name+".dc.html"; c["boards"][f]={"x":x,"y":960,"w":390,"h":h,"title":title,"radius":28}; x+=470
            if f not in c["order"]: c["order"].append(f)
        json.dump(c,open('project/canvas.json','w'))
    print([(n,h) for n,_,_,_,h in S])
