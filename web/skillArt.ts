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
