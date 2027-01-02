package main

import "github.com/egoist/mygo/ui"

func phoneIcon(body string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24">` + body + `</svg>`))
}

var phoneIcons = map[string]*ui.SVG{
	"home": phoneIcon(`
        <path d="M3.1 13.2V11a8.9 8.9 0 0 1 17.8 0v3.5" fill="none" stroke="currentColor" stroke-width="1.95" stroke-linecap="round" stroke-linejoin="round"/>
        <path d="M6.4 19.6a4.3 4.3 0 1 1 .3-8.6 5.6 5.6 0 0 1 10.8 1.1 3.8 3.8 0 1 1 .4 7.5Z" fill="none" stroke="currentColor" stroke-width="1.95" stroke-linecap="round" stroke-linejoin="round"/>
        <path d="M9 15.4v.9M12 13.5v3M15 15v1.2" fill="none" stroke="currentColor" stroke-width="1.45" stroke-linecap="round" stroke-linejoin="round"/>`),
	"shuffle": phoneIcon(`
        <path d="M5.4 15.7C2 10.1 6.2 3.2 12 3.2c2 0 3.7.6 5 1.6M19 8.6c2.8 6.1-1.1 12.1-7 12.1-2.1 0-4.1-.8-5.5-2.1" fill="none" stroke="currentColor" stroke-width="1.95" stroke-linecap="round" stroke-linejoin="round"/>
        <path d="M8 9.4C-1.2 15.7-.5 21.1 9.6 16.8c5.2-2.2 13.9-9.3 12-11.1-.7-.7-2.7-.3-5.1.7" fill="none" stroke="currentColor" stroke-width="1.65" stroke-linecap="round" stroke-linejoin="round"/>
        <circle cx="12" cy="11.3" r="2" fill="currentColor"/>`),
	"library": phoneIcon(`
        <path d="M3 4v16M7.4 4v16" fill="none" stroke="currentColor" stroke-width="2.5" stroke-linecap="round" stroke-linejoin="round"/>
        <path d="M10.8 5.8 16.9 4Q18.1 3.6 18.5 5L22 17.9Q22.3 19 21 19.4L15.2 21Q14 21.4 13.6 20L10 7.3Q9.7 6.1 10.8 5.8Z" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round"/>
        <circle cx="16.1" cy="12.5" r="1.75" fill="currentColor"/>`),
	"search": phoneIcon(`
        <path d="M18.7 10.7a8 8 0 1 1-16 0 8 8 0 1 1 16 0M16.5 16.5l5 5" fill="none" stroke="currentColor" stroke-width="2.1" stroke-linecap="round" stroke-linejoin="round"/>
        <circle cx="10.7" cy="10.7" r="1.65" fill="currentColor"/>
        <path d="M6.4 10.7a4.3 4.3 0 0 1 4.3-4.3" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"/>`),
	"play": phoneIcon(`
        <path d="M5 5Q5 1 8.3 3L20 10.2Q23 12 20 13.8L8.3 21Q5 23 5 19Z" fill="currentColor"/>`),
	"pause": phoneIcon(`
        <rect x="5" y="3" width="5" height="18" rx="2" fill="currentColor"/>
        <rect x="14" y="3" width="5" height="18" rx="2" fill="currentColor"/>`),
	"next": phoneIcon(`
        <path d="M3 5Q3 2 5.6 3.6L16 10.4Q18.1 12 16 13.6L5.6 20.4Q3 22 3 19Z" fill="currentColor"/>
        <rect x="18.3" y="3.1" width="3.2" height="17.8" rx="1.6" fill="currentColor"/>`),
	"queue": phoneIcon(`
        <path d="M3 5h18M3 11h9M3 17h6M18 18V10l3.5 1.3" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"/>
        <circle cx="15.4" cy="18" r="3.5" fill="currentColor"/>`),
}
