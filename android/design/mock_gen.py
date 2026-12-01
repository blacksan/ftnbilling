import math, json
MARK="__MARK__"; LOCK="__LOCK__"
def theme(dark=True):
    return dict(bg="#0A1316",s1="#111D21",s2="#172A2F",line="rgba(255,255,255,.07)",ink="#EAF3F2",mut="#8CA5A8",teal="#5CC8C2",tealbg="rgba(92,200,194,.14)",gold="#F4B43A",goldbg="rgba(244,180,58,.14)",good="#5BD69B",goodbg="rgba(91,214,155,.14)",bad="#FF8A7A",badbg="rgba(255,138,122,.14)",on="#06282A",track="rgba(255,255,255,.08)") if dark else \
           dict(bg="#F2F6F6",s1="#FFFFFF",s2="#E8F0F0",line="rgba(14,42,48,.08)",ink="#0E2A30",mut="#567075",teal="#1B8380",tealbg="rgba(27,131,128,.10)",gold="#A86B00",goldbg="rgba(227,154,20,.16)",good="#1B7A4B",goodbg="rgba(27,122,75,.10)",bad="#B3382A",badbg="rgba(179,56,42,.09)",on="#FFFFFF",track="rgba(14,42,48,.08)")
F="font-family: 'Outfit', system-ui, sans-serif"
ICON=dict(home="M4 11l8-7 8 7v8a1 1 0 0 1-1 1h-4v-6h-6v6H5a1 1 0 0 1-1-1z",net="M12 4v5M6 20v-4h12v4M12 9v4M6 16v-3h12v3M10 4h4M4 20h4M16 20h4",people="M9 11a3.5 3.5 0 1 0 0-7 3.5 3.5 0 0 0 0 7zM2.5 20c.6-3.6 3.2-5.5 6.5-5.5s5.9 1.9 6.5 5.5M16 4.6a3.5 3.5 0 0 1 0 6.6M18 14.8c1.9.7 3.1 2.5 3.5 5.2",pay="M3 7h18v11H3zM3 11h18M7 15h4",more="M4 7h16M4 12h16M4 17h16",bell="M6 16V11a6 6 0 0 1 12 0v5l1.5 2h-15zM10 20a2 2 0 0 0 4 0",chev="M9 6l6 6-6 6",down="M12 5v13M6 13l6 6 6-6",up="M12 19V6M6 11l6-6 6 6",search="M11 18a7 7 0 1 0 0-14 7 7 0 0 0 0 14zM20 20l-4-4",plus="M12 5v14M5 12h14",bolt="M13 3L5 13h6l-1 8 8-10h-6z",back="M15 6l-6 6 6 6",finger="M8 11a4 4 0 0 1 8 0v2M12 11v6M5 14v-3a7 7 0 0 1 14 0v5M8 15v2M16 15v3")
def ic(n,c,sz=22,sw=1.8): return f'<svg width="{sz}" height="{sz}" viewBox="0 0 24 24" fill="none" stroke="{c}" stroke-width="{sw}" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="{ICON[n]}"/></svg>'
def label(t,c,extra=""): return f'<div style="font-size: 11px; font-weight: 600; letter-spacing: 0.09em; text-transform: uppercase; color: {c}; {extra}">{t}</div>'
def card(T,inner,extra=""): return f'<div style="background: {T["s1"]}; border-radius: 24px; padding: 16px; {extra}">{inner}</div>'
def ring(T,pct,val,unit,name,col):
    r=30; C=2*math.pi*r
    return card(T,f'''<div style="display: flex; align-items: center; gap: 14px"><svg width="76" height="76" viewBox="0 0 76 76" role="img" aria-label="{name} {val}{unit}"><circle cx="38" cy="38" r="{r}" fill="none" stroke="{T["track"]}" stroke-width="8"/><circle cx="38" cy="38" r="{r}" fill="none" stroke="{col}" stroke-width="8" stroke-linecap="round" stroke-dasharray="{C*pct/100:.1f} {C:.1f}" transform="rotate(-90 38 38)"/></svg><div>{label(name,T["mut"])}<div style="margin-top: 4px; font-size: 28px; font-weight: 600; line-height: 1; color: {T["ink"]}; font-variant-numeric: tabular-nums">{val}<span style="font-size: 14px; font-weight: 500; color: {T["mut"]}; margin-left: 2px">{unit}</span></div></div></div>''',"flex: 1; min-width: 0")
def curve(T,vals,col,w=326,h=66,fill=True,second=None,col2=None):
    def pts(v):
        mx=max(vals+(second or []))*1.1
        return [(i*w/(len(v)-1), h-4-(x/mx)*(h-10)) for i,x in enumerate(v)]
    def path(p):
        d=f"M{p[0][0]:.1f} {p[0][1]:.1f}"
        for (x0,y0),(x1,y1) in zip(p,p[1:]):
            mx=(x0+x1)/2; d+=f"C{mx:.1f} {y0:.1f} {mx:.1f} {y1:.1f} {x1:.1f} {y1:.1f}"
        return d
    p=pts(vals); d=path(p)
    s=f'<svg width="100%" viewBox="0 0 {w} {h}" preserveAspectRatio="none" style="display: block; height: {h}px" aria-hidden="true">'
    for gy in (h*.25,h*.5,h*.75): s+=f'<path d="M0 {gy:.0f}H{w}" stroke="{T["track"]}" stroke-width="1"/>'
    if fill: s+=f'<path d="{d}L{w} {h}L0 {h}Z" fill="{col}" fill-opacity=".13"/>'
    s+=f'<path d="{d}" fill="none" stroke="{col}" stroke-width="2.5" stroke-linecap="round"/>'
    if second: s+=f'<path d="{path(pts(second))}" fill="none" stroke="{col2}" stroke-width="2" stroke-linecap="round" stroke-dasharray="1 5"/>'
    s+=f'<circle cx="{p[-1][0]-3:.1f}" cy="{p[-1][1]:.1f}" r="4" fill="{col}"/></svg>'
    return s
def stat(T,name,val,unit="",sub="",tone=None):
    col=T[tone] if tone else T["ink"]
    return card(T,f'''{label(name,T["mut"])}<div style="margin-top: 8px; font-size: 26px; font-weight: 600; line-height: 1.05; color: {col}; font-variant-numeric: tabular-nums">{val}<span style="font-size: 13px; font-weight: 500; color: {T["mut"]}; margin-left: 4px">{unit}</span></div>'''+(f'<div style="margin-top: 6px; font-size: 13px; color: {T["mut"]}">{sub}</div>' if sub else ""),"min-width: 0")
def pill(T,t,tone): return f'<span style="display: inline-flex; align-items: center; gap: 6px; padding: 4px 10px; border-radius: 99px; font-size: 12px; font-weight: 600; color: {T[tone]}; background: {T[tone+"bg"]}"><span style="width: 6px; height: 6px; border-radius: 99px; background: {T[tone]}"></span>{t}</span>'
def topbar(T,title,sub=None,back=False,mark=True):
    dark=T["bg"]=="#0A1316"
    left=(f'<button type="button" aria-label="Back" style="width: 52px; height: 52px; border: 0; border-radius: 99px; background: {T["bg"]}; display: grid; place-items: center; flex: none">{ic("back",T["ink"])}</button>' if back else f'<span style="width: 52px; height: 52px; display: grid; place-items: center; flex: none"><img src="{MARK}" alt="" style="width: 38px; height: 38px; display: block"></span>')
    bell=f'<button type="button" aria-label="Alerts, 1 open" style="position: relative; width: 52px; height: 52px; border: 0; border-radius: 99px; background: {T["bg"]}; display: grid; place-items: center; flex: none">{ic("bell",T["ink"])}<span style="position: absolute; top: 13px; right: 14px; width: 9px; height: 9px; border-radius: 99px; background: {T["gold"]}"></span></button>'
    mid=f'<div style="flex: 1; min-width: 0; text-align: center"><div style="font-size: 18px; font-weight: 600; line-height: 1.2; color: {T["ink"]}; white-space: nowrap; overflow: hidden; text-overflow: ellipsis">{title}</div>'+(f'<div style="font-size: 12px; line-height: 1.3; color: {T["mut"]}; white-space: nowrap; overflow: hidden; text-overflow: ellipsis">{sub}</div>' if sub else "")+'</div>'
    return f'<header style="flex: none; margin: 14px 16px 6px; height: 68px; box-sizing: border-box; padding: 8px; display: flex; align-items: center; gap: 8px; border-radius: 99px; background: {"#1A2D32" if dark else "#FFFFFF"}; box-shadow: 0 12px 32px {"rgba(0,0,0,.45)" if dark else "rgba(14,42,48,.16)"}">{left}{mid}{bell}</header>'
DUO=dict(
 home='<path fill-rule="evenodd" d="M10.6 3.1a2.1 2.1 0 0 1 2.8 0l7 6.2c.5.4.7 1 .7 1.6V19a2.2 2.2 0 0 1-2.2 2.2H5.1A2.2 2.2 0 0 1 2.9 19v-8.1c0-.6.2-1.2.7-1.6zM9.6 21.2h4.8v-5.4a2.4 2.4 0 0 0-4.8 0z"/><path opacity=".42" d="M9.6 21.2h4.8v-5.4a2.4 2.4 0 0 0-4.8 0z"/>',
 net='<path fill-rule="evenodd" d="M7.2 2.6h9.6a4.6 4.6 0 0 1 4.6 4.6v9.6a4.6 4.6 0 0 1-4.6 4.6H7.2a4.6 4.6 0 0 1-4.6-4.6V7.2a4.6 4.6 0 0 1 4.6-4.6zM6.4 7.4h11.2v7h-2.2v2h-1.7v1.6h-3.4v-1.6H8.6v-2H6.4z"/><path opacity=".42" fill-rule="evenodd" d="M6.4 7.4h11.2v7h-2.2v2h-1.7v1.6h-3.4v-1.6H8.6v-2H6.4zM8.5 8.9v2.5h1v-2.5zm2 0v2.5h1v-2.5zm2 0v2.5h1v-2.5zm2 0v2.5h1v-2.5z"/>',
 people='<g opacity=".42"><circle cx="16.4" cy="8.4" r="3.2"/><path d="M11 20.2c.4-3.4 2.5-5.4 5.4-5.4s5 2 5.4 5.4a.8.8 0 0 1-.8.8h-9.2a.8.8 0 0 1-.8-.8z"/></g><circle cx="8.8" cy="7.8" r="3.7"/><path d="M2.1 20.1C2.6 16.2 5.2 14 8.8 14s6.2 2.2 6.7 6.1a.8.8 0 0 1-.8.9H2.9a.8.8 0 0 1-.8-.9z"/>',
 pay='<rect opacity=".42" x="2.4" y="4" width="19.2" height="16" rx="3.4"/><rect x="2.4" y="7.8" width="19.2" height="3.4"/><rect x="5.6" y="14.4" width="5.6" height="2.8" rx="1.4"/>',
 more='<rect x="2.8" y="2.8" width="8" height="8" rx="2.6"/><rect x="2.8" y="13.2" width="8" height="8" rx="2.6"/><rect x="13.2" y="13.2" width="8" height="8" rx="2.6"/><circle opacity=".42" cx="17.2" cy="6.8" r="4.2"/>')
NAV=[("home","Home"),("net","Network"),("people","Customers"),("pay","Payments"),("more","More")]
def duo(k,sz=28): return f'<svg width="{sz}" height="{sz}" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true" style="flex: none">{DUO[k]}</svg>'
EASE="cubic-bezier(.2,.8,.2,1)"
def navbar(T,items):
    dark=T["bg"]=="#0A1316"
    bar=f'position: absolute; left: 16px; right: 16px; bottom: 18px; height: 68px; box-sizing: border-box; padding: 8px; display: flex; align-items: center; justify-content: space-between; border-radius: 99px; background: {"#1A2D32" if dark else "#FFFFFF"}; box-shadow: 0 12px 32px {"rgba(0,0,0,.45)" if dark else "rgba(14,42,48,.16)"}'
    return f'<nav aria-label="Main" style="{bar}">'+"".join(items)+'</nav>'
def navcolors(T):
    dark=T["bg"]=="#0A1316"
    return (T["teal"],T["on"]) if dark else ("#0E2A30","#FFFFFF")
def nav(T,active):
    bg,fg=navcolors(T); items=[]
    for k,n in NAV:
        on=k==active
        items.append(f'<a href="#" aria-label="{n}" style="display: flex; align-items: center; height: 52px; padding: 0 {16 if on else 10}px; border-radius: 99px; text-decoration: none; background: {bg if on else "transparent"}; color: {fg if on else T["mut"]}">{duo(k)}'+(f'<span style="margin-left: 8px; font-size: 15px; font-weight: 600; white-space: nowrap">{n}</span>' if on else "")+'</a>')
    return navbar(T,items)
PROTO=[False]
def screen(T,body,navkey=None,w=390,h=844):
    inner=f'<div style="flex: 1; min-height: 0; overflow: hidden; display: flex; flex-direction: column; padding-bottom: {96 if navkey else 0}px; box-sizing: border-box">{body}</div>'
    if PROTO[0]: return inner
    return f'<div style="position: relative; width: {w}px; height: {h}px; box-sizing: border-box; background: {T["bg"]}; color: {T["ink"]}; {F}; display: flex; flex-direction: column; overflow: hidden">{inner}{nav(T,navkey) if navkey else ""}</div>'
def chip(T,t,on=False): return f'<button type="button" style="height: 36px; padding: 0 14px; border-radius: 99px; border: 0; font: 500 14px Outfit, system-ui, sans-serif; white-space: nowrap; color: {T["on"] if on else T["ink"]}; background: {T["teal"] if on else T["s1"]}">{t}</button>'
DOWN=[22,30,26,41,38,52,47,63,58,74,69,84]; UP=[8,9,7,12,11,14,12,17,15,19,18,21]
def home(T):
    b=topbar(T,"Home","Lavington Heights · RB5009")
    b+=f'<div style="padding: 6px 16px 0; display: flex; flex-direction: column; gap: 12px">'
    b+=card(T,f'''<div style="display: flex; justify-content: space-between; align-items: flex-start">{label("Throughput",T["mut"])}{pill(T,"WAN up","good")}</div>
<div style="display: flex; align-items: baseline; gap: 14px; margin: 6px 0 10px"><div style="font-size: 44px; font-weight: 600; line-height: 1; letter-spacing: -0.02em; font-variant-numeric: tabular-nums">84.2<span style="font-size: 16px; font-weight: 500; color: {T["mut"]}; margin-left: 4px">Mbps</span></div><div style="display: flex; align-items: center; gap: 4px; font-size: 14px; color: {T["mut"]}; font-variant-numeric: tabular-nums">{ic("up",T["gold"],16,2.2)}21.0 Mbps</div></div>{curve(T,DOWN,T["teal"],second=UP,col2=T["gold"])}''',"padding: 18px 16px 12px")
    b+=f'<div style="display: flex; gap: 12px">{ring(T,23,"23","%","CPU",T["teal"])}{ring(T,41,"41","%","Memory",T["gold"])}</div>'
    b+=f'<div style="display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 12px">{stat(T,"Online houses","24","of 27")}{stat(T,"Revenue today","4,500","KES","Month KES 61,500","gold")}{stat(T,"Expiring soon","3","in 7 days")}{stat(T,"Tunnel","18","ms","Uptime 12 d 4 h")}</div>'
    att=[("2 houses end tomorrow","gold"),("1 unmatched payment","gold")]
    b+=card(T,"".join(f'<a href="#" style="display: flex; align-items: center; gap: 12px; min-height: 48px; text-decoration: none; color: inherit; {"border-top: 1px solid "+T["line"] if i else ""}"><span style="width: 8px; height: 8px; border-radius: 99px; background: {T[t]}"></span><span style="flex: 1; font-size: 15px; font-weight: 500">{a}</span>{ic("chev",T["mut"],18)}</a>' for i,(a,t) in enumerate(att)),"padding: 2px 16px")+'</div>'
    return screen(T,b,"home")
def router(T,tab=False):
    b=topbar(T,"Network","Lavington Heights · RB5009 · RouterOS 7.16") if tab else topbar(T,"Lavington Heights","RB5009 · RouterOS 7.16",back=True)
    b+=f'<div style="padding: 6px 16px 0; display: flex; flex-direction: column; gap: 12px"><div style="display: flex; gap: 8px">{chip(T,"Live",True)}{chip(T,"1 hour")}{chip(T,"24 hours")}{chip(T,"7 days")}</div>'
    b+=f'<div style="display: flex; gap: 12px">{ring(T,23,"23","%","CPU",T["teal"])}{ring(T,41,"41","%","Memory",T["gold"])}</div>'
    b+=card(T,f'''<div style="display: flex; justify-content: space-between">{label("Download",T["mut"])}<div style="font-size: 13px; color: {T["mut"]}">Up 21.0 Mbps</div></div><div style="font-size: 30px; font-weight: 600; margin: 4px 0 8px; font-variant-numeric: tabular-nums">84.2<span style="font-size: 14px; font-weight: 500; color: {T["mut"]}; margin-left: 4px">Mbps</span></div>{curve(T,DOWN,T["teal"],h=54)}''')
    b+=card(T,f'''<div style="display: flex; justify-content: space-between">{label("Latency",T["mut"])}{pill(T,"Stable","good")}</div><div style="font-size: 30px; font-weight: 600; margin: 4px 0 8px; font-variant-numeric: tabular-nums">18<span style="font-size: 14px; font-weight: 500; color: {T["mut"]}; margin-left: 4px">ms</span></div>{curve(T,[19,18,22,18,17,24,19,18,18,21,18,18],T["gold"],h=40,fill=False)}''')
    rows=[("WAN","Up","good"),("Tunnel to server","Connected","good")]
    inner="".join(f'<div style="display: flex; justify-content: space-between; align-items: center; min-height: 44px; {"border-top: 1px solid "+T["line"] if i else ""}"><span style="font-size: 15px; color: {T["mut"]}">{a}</span>'+(pill(T,v,t) if t else f'<span style="font-size: 15px; font-weight: 600; font-variant-numeric: tabular-nums">{v}</span>')+'</div>' for i,(a,v,t) in enumerate(rows))
    b+=card(T,inner,"padding: 4px 16px")+'</div>'
    return screen(T,b,"net")
def customers(T):
    b=topbar(T,"Customers","27 houses · 24 online")
    b+=f'''<div style="padding: 6px 16px 0; display: flex; flex-direction: column; gap: 12px"><label style="display: flex; align-items: center; gap: 10px; height: 52px; padding: 0 16px; border-radius: 99px; background: {T["s1"]}">{ic("search",T["mut"],20)}<span style="position: absolute; width: 1px; height: 1px; overflow: hidden">Search customers</span><input type="search" placeholder="Search house, name or phone" style="flex: 1; min-width: 0; border: 0; outline: 0; background: transparent; font: 400 15px Outfit, system-ui, sans-serif; color: {T["ink"]}"></label><div style="display: flex; gap: 8px">{chip(T,"All 27",True)}{chip(T,"Active 22")}{chip(T,"Expiring 3")}{chip(T,"Ended 2")}</div>'''
    rows=[("B4","Wanjiru Kamau","Home 10 · until 31 Dec","Active","good"),("A1","Otieno Odhiambo","Home 20 · until 28 Dec","Active","good"),("C2","Amina Hassan","Home 10 · ends in 2 days","Expiring","gold"),("B1","Kiptoo Cheruiyot","Week 10 · ends tomorrow","Expiring","gold"),("D3","Njeri Mwangi","Home 10 · ended 28 Nov","Ended","bad"),("A4","Mutua Musyoka","Home 20 · until 19 Dec","Active","good"),("C5","Achieng Owino","Home 10 · until 22 Dec","Active","good")]
    inner="".join(f'''<a href="#" style="display: flex; align-items: center; gap: 14px; min-height: 68px; text-decoration: none; color: inherit; {"border-top: 1px solid "+T["line"] if i else ""}"><span style="flex: none; width: 44px; height: 44px; border-radius: 14px; display: grid; place-items: center; background: {T["s2"]}; font-size: 15px; font-weight: 600; color: {T["ink"]}">{h}</span><span style="flex: 1; min-width: 0"><span style="display: block; font-size: 16px; font-weight: 500; white-space: nowrap; overflow: hidden; text-overflow: ellipsis">{n}</span><span style="display: block; font-size: 13px; color: {T["mut"]}">{p}</span></span>{pill(T,s,t)}</a>''' for i,(h,n,p,s,t) in enumerate(rows))
    b+=card(T,inner,"padding: 2px 16px")+'</div>'
    b+=f'<div style="margin-top: auto; display: flex; justify-content: flex-end; padding: 0 16px 14px"><button type="button" style="display: flex; align-items: center; gap: 8px; height: 56px; padding: 0 22px; border: 0; border-radius: 20px; background: {T["teal"]}; color: {T["on"]}; font: 600 15px Outfit, system-ui, sans-serif">{ic("plus",T["on"],20,2.2)}Add customer</button></div>'
    return screen(T,b,"people")
def payments(T):
    b=topbar(T,"Payments","December 2026")
    days=[("Tue",3000),("Wed",5500),("Thu",2500),("Fri",7000),("Sat",9000),("Sun",6500),("Mon",4500)]; mx=9000
    bars="".join(f'<div style="flex: 1; display: flex; flex-direction: column; align-items: center; gap: 6px"><div style="width: 100%; height: {int(v/mx*74)}px; border-radius: 8px; background: {T["gold"] if i==6 else T["track"]}"></div><span style="font-size: 11px; color: {T["mut"]}">{d}</span></div>' for i,(d,v) in enumerate(days))
    b+=f'<div style="padding: 6px 16px 0; display: flex; flex-direction: column; gap: 12px">'
    b+=card(T,f'''{label("Received today",T["mut"])}<div style="display: flex; align-items: baseline; justify-content: space-between; margin: 6px 0 14px"><div style="font-size: 40px; font-weight: 600; line-height: 1; letter-spacing: -0.02em; color: {T["gold"]}; font-variant-numeric: tabular-nums"><span style="font-size: 15px; font-weight: 500; color: {T["mut"]}; margin-right: 6px">KES</span>4,500</div><div style="font-size: 13px; color: {T["mut"]}">Month 61,500</div></div><div style="display: flex; align-items: flex-end; gap: 8px; height: 98px">{bars}</div>''',"padding: 18px 16px 14px")
    b+=f'<div style="display: flex; gap: 8px">{chip(T,"All",True)}{chip(T,"M-Pesa")}{chip(T,"Vouchers")}{chip(T,"Unmatched 1")}</div>'
    rows=[("B4 · Wanjiru Kamau","M-Pesa · SLA4X7QP2M · 8:14 pm","1,500","good","Matched"),("A1 · Otieno Odhiambo","M-Pesa · SLA2K9RT6C · 5:02 pm","2,500","good","Matched"),("Unknown account 0722…318","M-Pesa · SLA1B3ZW8H · 2:47 pm","500","gold","Unmatched"),("C5 · Achieng Owino","Voucher · ODIN-7KQ2 · 11:20 am","—","good","Redeemed")]
    inner="".join(f'''<a href="#" style="display: flex; align-items: center; gap: 12px; min-height: 72px; text-decoration: none; color: inherit; {"border-top: 1px solid "+T["line"] if i else ""}"><span style="flex: 1; min-width: 0"><span style="display: block; font-size: 15px; font-weight: 500; white-space: nowrap; overflow: hidden; text-overflow: ellipsis">{a}</span><span style="display: block; font-size: 12px; color: {T["mut"]}; white-space: nowrap; overflow: hidden; text-overflow: ellipsis">{m}</span></span><span style="text-align: right; flex: none"><span style="display: block; font-size: 16px; font-weight: 600; font-variant-numeric: tabular-nums">{v}</span><span style="font-size: 12px; font-weight: 600; color: {T[t]}">{s}</span></span></a>''' for i,(a,m,v,t,s) in enumerate(rows))
    b+=card(T,inner,"padding: 2px 16px")+'</div>'
    return screen(T,b,"pay")
def more(T):
    b=topbar(T,"More","odin.co.ke · signed in as admin")
    groups=[[("Routers","2 online"),("Apartments","1 building · 27 houses"),("New devices","3 waiting")],[("Vouchers",""),("Equipment","1 OLT · 24 ONUs"),("Alerts","1 open")],[("Settings",""),("Sign out","")]]
    b+='<div style="padding: 6px 16px 0; display: flex; flex-direction: column; gap: 12px">'
    for g in groups:
        b+=card(T,"".join(f'<a href="#" style="display: flex; align-items: center; gap: 12px; min-height: 56px; text-decoration: none; color: inherit; {"border-top: 1px solid "+T["line"] if i else ""}"><span style="flex: 1; font-size: 16px; font-weight: 500">{a_}</span><span style="font-size: 13px; color: {T["mut"]}">{v}</span>{ic("chev",T["mut"],18)}</a>' for i,(a_,v) in enumerate(g)),"padding: 2px 16px")
    return screen(T,b+'</div>',"more")
def proto(T):
    PROTO[0]=True
    bodies=[home(T),router(T,True),customers(T),payments(T),more(T)]
    PROTO[0]=False
    layers="".join(f'<div style="position: absolute; inset: 0; display: flex; flex-direction: column; transition: transform .42s {EASE}, opacity .3s ease; transform: {{{{t{i}}}}}; opacity: {{{{o{i}}}}}; pointer-events: {{{{e{i}}}}}">{b}</div>' for i,b in enumerate(bodies))
    items=[f'<button type="button" onClick="{{{{ go{i} }}}}" aria-label="{n}" style="display: flex; align-items: center; height: 52px; border: 0; border-radius: 99px; cursor: pointer; font: 600 15px Outfit, system-ui, sans-serif; transition: background-color .32s ease, color .32s ease, padding .42s {EASE}; padding: {{{{p{i}}}}}; background-color: {{{{b{i}}}}}; color: {{{{c{i}}}}}">{duo(k)}<span style="overflow: hidden; white-space: nowrap; transition: max-width .42s {EASE}, opacity .28s ease, margin-left .42s {EASE}; max-width: {{{{w{i}}}}}; opacity: {{{{l{i}}}}}; margin-left: {{{{m{i}}}}}">{n}</span></button>' for i,(k,n) in enumerate(NAV)]
    return f'<div style="position: relative; width: 390px; height: 844px; box-sizing: border-box; background: {T["bg"]}; color: {T["ink"]}; {F}; overflow: hidden">{layers}{navbar(T,items)}</div>'
def login(T):
    fld=lambda l,v,t="text":f'<label style="display: block; font-size: 13px; font-weight: 500; color: {T["mut"]}; text-align: left">{l}<input type="{t}" value="{v}" style="display: block; width: 100%; box-sizing: border-box; margin-top: 6px; height: 56px; padding: 0 18px; border: 0; border-radius: 18px; background: {T["s1"]}; color: {T["ink"]}; font: 500 16px Outfit, system-ui, sans-serif"></label>'
    b=f'''<div style="flex: 1; display: flex; flex-direction: column; justify-content: center; padding: 0 28px; gap: 16px; text-align: center"><img src="{LOCK}" alt="Odin Connect" style="width: 190px; height: 235px; display: block; margin: 0 auto 6px"><div><div style="font-size: 24px; font-weight: 600">Admin sign-in</div><div style="font-size: 14px; color: {T["mut"]}; margin-top: 4px">odin.co.ke</div></div>{fld("User name","admin")}{fld("Password","password123","password")}<button type="button" style="height: 56px; border: 0; border-radius: 18px; background: {T["teal"]}; color: {T["on"]}; font: 600 16px Outfit, system-ui, sans-serif">Sign in</button><button type="button" style="display: flex; align-items: center; justify-content: center; gap: 8px; height: 48px; border: 0; background: transparent; color: {T["teal"]}; font: 500 15px Outfit, system-ui, sans-serif">{ic("finger",T["teal"],20)}Unlock with fingerprint</button></div>'''
    return screen(T,b)
D=theme(True); L=theme(False)
PROTO_LOGIC="""class Component extends DCLogic {
constructor(props) {
super(props);
this.state = { tab: 0 };
}
renderVals() {
var t = this.state.tab, self = this, v = {};
for (var i = 0; i < 5; i++) {
var on = i === t;
v['t' + i] = on ? 'translateX(0px)' : (i < t ? 'translateX(-390px)' : 'translateX(390px)');
v['o' + i] = on ? 1 : 0;
v['e' + i] = on ? 'auto' : 'none';
v['p' + i] = on ? '0 16px' : '0 10px';
v['b' + i] = on ? '%s' : 'rgba(0,0,0,0)';
v['c' + i] = on ? '%s' : '%s';
v['w' + i] = on ? '110px' : '0px';
v['l' + i] = on ? 1 : 0;
v['m' + i] = on ? '8px' : '0px';
v['go' + i] = (function (n) { return function () { self.setState({ tab: n }); }; })(i);
}
return v;
}
}""" % (D["teal"], D["on"], D["mut"])
SCREENS=[("Prototype","Tap-through prototype",proto(D),True),("More","More — dark",more(D),True),("Main","Home — dark",home(D),True),("Router","Router monitor — dark",router(D),True),("Customers","Customers — dark",customers(D),True),("Payments","Payments — dark",payments(D),True),("SignIn","Sign-in — dark",login(D),True),("HomeLight","Home — light",home(L),False)]
if __name__=="__main__":
    import sys
    mode=sys.argv[1]
    for name,title,html,dark in SCREENS:
        if mode=="preview":
            h=html.replace(MARK,"mark.svg" if dark else "mark-light.svg").replace(LOCK,"lock.svg")
            open(f'prev-{name}.html','w').write(f'<!doctype html><html><head><meta charset="utf-8"><style>@font-face{{font-family:Outfit;font-weight:100 900;src:url(outfit.woff2)}}body{{margin:0}}</style></head><body>{h}</body></html>')
        else:
            m=json.load(open('blobs.json'))
            h=html.replace(MARK,m["mark"] if dark else m["marklight"]).replace(LOCK,m["lock"])
            logic=PROTO_LOGIC if name=='Prototype' else 'class Component extends DCLogic {\nrenderVals() {\nreturn {};\n}\n}'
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
{h}
</x-dc>
<script type="text/x-dc" data-dc-script data-props='{{"$preview":{{"width":390,"height":844}}}}'>
{logic}
</script>
</body>
</html>
''')
    print([ (n,len(h)) for n,_,h,_ in SCREENS])
