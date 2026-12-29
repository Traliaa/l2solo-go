import sys,json,subprocess
p=subprocess.Popen([sys.argv[1]],stdin=subprocess.PIPE,stdout=subprocess.PIPE,text=True)
def req(method,params,id=None):
 x=dict(jsonrpc="2.0",method=method,params=params)
 if id is not None:x['id']=id
 print(json.dumps(x),file=p.stdin,flush=True)
 if id is None:return
 r=json.loads(p.stdout.readline())
 assert r['id']==id,r
 return r
try:
 print(req("initialize",dict(protocolVersion="2025-06-18",capabilities={},clientInfo={"name":"smoke","version":"1"}),1)['result']['serverInfo'])
 req("notifications/initialized",{})
 tools=req("tools/list",{},2)['result']['tools']
 assert {x["name"] for x in tools}=={'l2_game_status','l2_panel_health','l2_panel_ready'}
 for i,t in enumerate(tools,3):
  assert t['annotations']['readOnlyHint']
  a=req("tools/call",dict(name=t["name"],arguments={}),i)
  print(t["name"],a['result']['content'])
  assert not a['result'].get('isError')
 for i,(name,args) in enumerate([('l2_restart',{}),('l2_game_status',{'url':'https://example.invalid/'})],10):
  r=req("tools/call",dict(name=name,arguments=args),i)
  assert 'error' in r or r['result'].get('isError')
 print('Negative checks OK')
finally:
 p.stdin.close()
 assert p.wait(timeout=5)==0
