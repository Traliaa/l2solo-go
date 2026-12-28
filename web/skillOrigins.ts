// Primary skill IDs are resolved against the loaded CT0 learning trees.
// A comparison is deliberately separate from an actual cast relationship.
type Origin = {
 kind:'channel'|'field'|'parallel'|'unassigned'
 related?:string
 name?:string
 point?:number
 c4?:boolean
}

const origins:Record<string,Origin>={
 '165':{kind:'unassigned',c4:true},
 '332':{kind:'unassigned',related:'1372',name:'Expand Inventory',c4:true},
 '333':{kind:'unassigned',related:'1370',name:'Expand Trade',c4:true},
 '444':{kind:'unassigned',related:'42',name:'Sweeper'},
 '1373':{kind:'unassigned',c4:true},
 '1404':{kind:'unassigned',related:'1403',name:'Summon Friend'},
 '5104':{kind:'channel',related:'426',name:'Battle Force'},
 '5105':{kind:'channel',related:'427',name:'Spell Force'},
 '5130':{kind:'parallel',related:'1419',name:'Volcano',point:13025},
 '5131':{kind:'parallel',related:'1421',name:'Raging Waves',point:13026},
 '5132':{kind:'parallel',related:'1420',name:'Cyclone',point:13027},
 '5133':{kind:'parallel',related:'1423',name:'Gehenna',point:13029},
 '5134':{kind:'field',related:'1424',name:'Anti-Summoning Field',point:13030},
 '5145':{kind:'field',related:'1422',name:'Day of Doom',point:13028}
}
for(let id=1316;id<=1319;id++){
 origins[id]={kind:'unassigned',related:'1315',name:'Fishing Expertise',c4:true}
}
const symbols=['Defense','Noise','Resistance','Honor','Energy','the Sniper','the Assassin']
symbols.forEach((suffix,n)=>{
 origins[5123+n]={kind:'field',related:String(454+n),name:'Symbol of '+suffix,point:13018+n}
})

export function skillOrigin(code:string):Origin|undefined{
 return origins[code]
}
