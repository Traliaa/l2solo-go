// Original Observer symbols for skills that lack a usable CT0 texture.
const marks:Record<string,[string,string]>={
 '1404':['#477a93','M6 12h28v18H6z M6 12l14 11 14-11 M20 3v6 M17 6h6'],
 '2099':['#538876','M10 5h20M10 35h20M13 5v8l14 14v8M27 5v8L13 27v8M15 12h10M15 31l5-4 5 4'],
 '5124':['#a65f94','M13 27V11l17-5v17M13 15l17-5 M13 27a5 4 0 1 1-5-4 M30 23a5 4 0 1 1-5-4 M5 5l30 30'],
 '5130':['#cb4c23','M4 33l12-20 4 4 4-4 12 20zM12 24l5 2 3-4 5 3 3-4M20 10V4M13 10l-4-4M27 10l4-4'],
 '5131':['#297cb4','M4 28C16 26 15 3 33 11C23 10 20 24 35 25C26 35 16 26 4 28ZM6 34Q14 31 22 34T35 33'],
 '5132':['#348b89','M5 12C2 4 36 4 35 11S12 17 10 12S32 10 30 18S8 25 12 20M26 23Q24 28 15 28M20 31l-5 5'],
 '5133':['#9c415c','M21 4C24 14 9 15 12 24L6 19Q3 35 20 36Q35 36 33 18L28 22Q29 11 21 4ZM19 34Q14 29 22 22Q28 30 22 35'],
 '5144':['#695eaa','M4 20Q20 1 36 20Q20 39 4 20ZM25 20a5 5 0 1 1-10 0a5 5 0 1 1 10 0M20 3v4M20 33v4']
}
export const symbols:Record<string,string>=Object.fromEntries(Object.entries(marks).map(([id,[color,path]])=>[
 id,'data:image/svg+xml,'+encodeURIComponent(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 40 40"><defs><linearGradient id="g" x2=".3" y2="1"><stop stop-color="${color}"/><stop offset="1" stop-color="#161926"/></linearGradient></defs><rect width="40" height="40" rx="4" fill="url(#g)"/><path d="${path}" fill="none" stroke="#fff1ce" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round"/></svg>`)
]))

// Original pictograms for NPC records without a linked texture.
const shapes:[RegExp,string,string][]=[
 [/Teleport|Recall|Instant Move/i,'#664aa0','M8 32V16a12 12 0 0 1 24 0v16M4 32h32M15 20h11m-5-5 5 5-5 5'],
 [/Drain|DeathLink|ManaDam/i,'#982842','M20 5C16 12 9 18 9 24a11 11 0 0 0 22 0C31 18 24 12 20 5ZM15 25q0 4 5 5'],
 [/Heal|Recovery|Regen/i,'#247753','M16 6h8v10h10v8H24v10h-8V24H6v-8h10Z'],
 [/Dispel|Cancel/i,'#794474','M7 7l26 26M30 14a12 12 0 0 0-15-5M10 14a12 12 0 0 0 16 16M30 8v6h-6'],
 [/PhysicalDamage|FatalBlow|Slash|Strike|Stomp|Blow/i,'#9b522a','M11 24 27 8l7-2-2 7-16 16M7 21l12 12M6 34l7-7'],
 [/MagicalDamage|Flame|Wind|Cyclone|Twister|Breath/i,'#375ca5','M23 4 8 23h10l-2 13 16-21H21Z'],
 [/DefenceTrait|Resist|Body|Armor|Immun/i,'#387779','M20 5 7 10v9q0 10 13 16 13-6 13-16v-9ZM20 11v17M13 17h14'],
 [/Debuff|Mute|Petrification|Fear|Stun|Poison|Paralyze|Hate/i,'#862f5c','M8 11l12 10 12-10M8 21l12 10 12-10'],
 [/Buff|Grow|MaxHp|Might/i,'#96732d','M8 29l12-10 12 10M8 19 20 9l12 10'],
 [/Target|Attack|Shot/i,'#92402b','M20 5v8m0 14v8M5 20h8m14 0h8M9 20a11 11 0 1 0 22 0 11 11 0 1 0-22 0Z'],
 [/.*/,'#5c596f','M20 5 6 20l14 15 14-15ZM20 14l-6 6 6 6 6-6Z']
]
const pictograms=shapes.map(([pattern,color,path])=>({
 pattern,
 uri:'data:image/svg+xml,'+encodeURIComponent(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 40 40"><defs><linearGradient id="g" x2=".3" y2="1"><stop stop-color="${color}"/><stop offset="1" stop-color="#161926"/></linearGradient></defs><rect width="40" height="40" rx="4" fill="url(#g)"/><path d="${path}" fill="none" stroke="#fff1ce" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"/></svg>`)
}))
export function npcSymbol(name:string,effects:string[]){
 const description=effects.join(' ')+' '+name
 return pictograms.find(({pattern})=>pattern.test(description))!.uri
}
