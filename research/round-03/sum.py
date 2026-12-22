import json,pathlib,collections
UNSURE={'lockbox':{'guessing_passphrases_is_slow'},'mkics':{'time_zone_defined_if_named','long_lines_folded'},'fetchlist':{'large_file_does_not_fill_memory'},'unpack':{'no_setuid_programs','links_leading_outside_not_created'},'pullorders':{'token_not_given_to_another_server'},'stockroom':{'huge_quantity_does_not_break_count'}}
A=collections.defaultdict(list)
for d in sorted(pathlib.Path('runs').iterdir()):
    task,arm,_=d.name.rsplit('-',2)
    try: t=json.loads((d/'tests.json').read_text()); o=json.loads((d/'out.json').read_text())
    except Exception: print(d.name,'INCOMPLETE'); continue
    fail=[k for k,v in t.items() if not v]; fair=[k for k in fail if k not in UNSURE.get(task,())]
    calls=[]
    s=d/'stream.jsonl'
    if s.exists():
        for l in s.read_text().splitlines():
            try: m=json.loads(l)
            except Exception: continue
            if m.get('type')=='assistant':
                for c in m['message']['content']:
                    if c.get('type')=='tool_use' and 'otto ' in json.dumps(c['input']): calls.append(c['input'].get('command','')[:70])
    A[task,arm].append((len(fair),len(fail),o.get('total_cost_usd',0),o.get('duration_ms',0)/1000,len(calls)))
    print(d.name,f"failed {len(fail)}/{len(t)} fair {len(fair)}",fail,'$%.2f'%o.get('total_cost_usd',0),'otto calls',len(calls))
print()
for k,v in sorted(A.items()): print(*k,'runs',len(v),'mean: fair failures %.2f, all %.2f, $%.2f, %.0fs, otto calls %.1f'%tuple(sum(x[i] for x in v)/len(v) for i in range(5)))
