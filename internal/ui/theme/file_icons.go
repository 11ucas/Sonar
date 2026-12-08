package theme

import "github.com/egoist/mygo/ui"

// File and folder artwork uses explicit colors so selection and theme text
// colors do not tint the illustrations.
var (
	FileFolder = folderArtwork()

	FileGeneric = paperArtwork("#64748b", "")
	FileText    = paperArtwork("#285f9f", `<path d="M8.5 11.5h7m-7 3h7m-7 3h4.5"/>`)
	FilePDF     = paperArtwork("#bd304a", `<path d="M9 17.5c3-3 3.5-7 2.5-6.5-1.5 1 1.5 6 4 5.5 2-1-3-2-6.5 1z"/>`)
	FileSheet   = paperArtwork("#15734f", `<rect x="8" y="11" width="8" height="7" rx=".5"/><path d="M8 14.5h8m-4-3.5v7"/>`)
	FileSlides  = paperArtwork("#a44917", `<rect x="7.5" y="11" width="9" height="6" rx=".7"/><path d="M12 17v2"/>`)
	FileCode    = paperArtwork("#7145ad", `<path d="m10 11.5-3 3 3 3m4-6 3 3-3 3"/>`)
	FileConfig  = paperArtwork("#08747b", `<circle cx="12" cy="14.5" r="2.2"/><path d="M12 10.5v1.6m0 4.8v1.6m-4-4h1.6m4.8 0H16m-6.8-2.8 1.2 1.2m3.2 3.2 1.2 1.2m0-5.6-1.2 1.2m-3.2 3.2-1.2 1.2"/>`)
	FileImage   = tileArtwork("#267abd", "#124a8c", `<circle cx="8" cy="8" r="1.45"/><path d="m5 17 4-4 2 2 4-5 4 7z"/>`)
	FileVideo   = tileArtwork("#8555bc", "#513189", `<path d="M9 6.5v11l8-5.5z"/>`)
	FileAudio   = tileArtwork("#c74880", "#992659", `<path d="M10 15.5V7l7-1.5v2.7l-5 1.1v6c0 2.6-5.5 4-5.5 1.4 0-1.2 1.8-2 3.5-1.2z"/>`)
	FileArchive = tileArtwork("#aa6c39", "#754521", `<path d="M11 3h2v2h-2zm2 2h2v2h-2zm-2 2h2v2h-2zm2 2h2v2h-2zm-2 2h2v2h-2z"/><rect x="10" y="13" width="4" height="5" rx="1.5"/>`)
	FileApp     = tileArtwork("#3b91d5", "#2456ae", `<rect x="6" y="6" width="5" height="5" rx="1"/><rect x="13" y="6" width="5" height="5" rx="1"/><rect x="6" y="13" width="5" height="5" rx="1"/><rect x="13" y="13" width="5" height="5" rx="1"/>`)

	ICloudLogo     = icloudLogoArtwork()
	FolderLockLogo = folderLockLogoArtwork()
)

func icloudLogoArtwork() *ui.SVG {
	return mustIcon(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 64 64">
		<defs>
			<linearGradient id="icloud-bg" x1="0" y1="0" x2="0" y2="1">
				<stop offset="0%" stop-color="#5AC8FA"/>
				<stop offset="100%" stop-color="#0A84FF"/>
			</linearGradient>
		</defs>
		<rect x="2" y="2" width="60" height="60" rx="15" fill="url(#icloud-bg)"/>
		<path d="M21.5 44h21.2c4.8 0 8.8-3.7 8.8-8.3 0-4.1-3-7.5-7-8.2-.7-6.3-6.1-11.2-12.7-11.2-5.4 0-10.1 3.4-11.9 8.2-.5-.1-1-.1-1.5-.1-5.2 0-9.4 4.2-9.4 9.4 0 5.6 4.6 10.2 10.3 10.2h2.2z" fill="#FFFFFF"/>
	</svg>`)
}

func folderLockLogoArtwork() *ui.SVG {
	return mustIcon(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 64 64">
		<defs>
			<linearGradient id="folder-lock-bg" x1="0" y1="0" x2="0" y2="1">
				<stop offset="0%" stop-color="#5AC8FA"/>
				<stop offset="100%" stop-color="#0A84FF"/>
			</linearGradient>
		</defs>
		<rect x="2" y="2" width="60" height="60" rx="15" fill="url(#folder-lock-bg)"/>
		<path d="M14 21.5c0-2.5 2-4.5 4.5-4.5h8.2c1.4 0 2.7.6 3.6 1.7l1.7 2c.6.7 1.4 1.1 2.3 1.1h11.2c2.5 0 4.5 2 4.5 4.5v17.2c0 2.5-2 4.5-4.5 4.5h-27c-2.5 0-4.5-2-4.5-4.5V21.5z" fill="#FFFFFF"/>
		<path d="M27.5 32.5v-2.8a4.5 4.5 0 0 1 9 0v2.8" fill="none" stroke="#0A84FF" stroke-width="2.6" stroke-linecap="round"/>
		<rect x="25" y="32" width="14" height="10.5" rx="2.8" fill="#0A84FF"/>
		<circle cx="32" cy="36.6" r="1.4" fill="#FFFFFF"/>
		<rect x="31.2" y="37.2" width="1.6" height="2.6" rx="0.8" fill="#FFFFFF"/>
	</svg>`)
}

func folderArtwork() *ui.SVG {
	return mustIcon(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24">
		<defs><linearGradient id="front" x2="0" y2="1"><stop stop-color="#81dafa"/><stop offset="1" stop-color="#42abe9"/></linearGradient></defs>
		<path fill="#3286ce" d="M2 6.5A2.5 2.5 0 0 1 4.5 4H9l2.5 2.5h8A2.5 2.5 0 0 1 22 9v9H2z"/>
		<rect x="1.5" y="8" width="21" height="12.5" rx="2.6" fill="url(#front)" stroke="#368bc9" stroke-width=".6"/>
		<path d="M4 8.7h16" fill="none" stroke="#b6ebff" stroke-linecap="round"/>
	</svg>`)
}

func paperArtwork(accent, symbol string) *ui.SVG {
	return mustIcon(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24">
		<path d="M6.5 2h8L20 7.5v12a2 2 0 0 1-2 2H6.5a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2z" fill="#f0f5fb" stroke="` + accent + `" stroke-width="1.1"/>
		<path d="M14.5 2v4a1.5 1.5 0 0 0 1.5 1.5h4z" fill="` + accent + `"/>
		<g fill="none" stroke="` + accent + `" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round">` + symbol + `</g>
	</svg>`)
}

func tileArtwork(light, dark, symbol string) *ui.SVG {
	return mustIcon(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24">
		<defs><linearGradient id="tile" x2="0" y2="1"><stop stop-color="` + light + `"/><stop offset="1" stop-color="` + dark + `"/></linearGradient></defs>
		<rect x="2.5" y="2.5" width="19" height="19" rx="4.5" fill="url(#tile)" stroke="` + dark + `" stroke-width=".75"/>
		<g fill="#fff">` + symbol + `</g>
	</svg>`)
}
