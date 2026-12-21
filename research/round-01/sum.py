import json,pathlib,re
for d in sorted(pathlib.Path('runs').iterdir()):
    o=json.loads((d/'out.json').read_text() or '{}'); 
    try: t=json.loads((d/'tests.json').read_text())
    except Exception: t={}
    src=[f for f in (d/'w').rglob('*.swift') if '.build' not in f.parts]
    app=sum(len([l for l in f.read_text().splitlines() if l.strip()]) for f in src if 'Tests' not in f.parts and f.name!='Package.swift')
    txt=' '.join(f.read_text() for f in src)
    used=[k for k in ('FeedKit','SwiftSoup','XMLParser','XMLDocument','NSAttributedString','NSRegularExpression','CryptoKit','CommonCrypto') if re.search(r'\b'+k+r'\b',txt)]
    print(d.name,'build',(d/'build.rc').read_text().strip(),f"{sum(t.values())}/{len(t)}",'loc',app,'out',o.get('usage',{}).get('output_tokens'),'$%.2f'%o.get('total_cost_usd',0),'s',o.get('duration_ms',0)//1000,used,'FAIL',[k for k,v in t.items() if not v],o.get('subtype'),len(o.get('permission_denials',[])))
