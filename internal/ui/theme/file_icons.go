package theme

import "github.com/egoist/mygo/ui"

// File and folder artwork uses explicit colors so selection and theme text
// colors do not tint the illustrations. The icons follow a macOS-style
// visual language: white folded pages with gradient type badges, a blue
// gradient folder, a zippered archive page, and a soft-glass application
// tile. They use only shapes, gradients, clip paths and transforms, so
// MyGo's SVG renderer draws every icon without unsupported filters.
var (
	FileFolder = mustIcon(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 128 128">
  <defs>
    <linearGradient id="fld-back" x1="0" y1="0" x2="0" y2="1">
      <stop offset="0" stop-color="#5FC6FC"/>
      <stop offset="1" stop-color="#1F85E3"/>
    </linearGradient>
    <linearGradient id="fld-front" x1="0" y1="0" x2="0" y2="1">
      <stop offset="0" stop-color="#A6E8FF"/>
      <stop offset=".5" stop-color="#59BFF7"/>
      <stop offset="1" stop-color="#2998EA"/>
    </linearGradient>
    <radialGradient id="fld-drop" cx=".5" cy=".5" r=".5">
      <stop offset="0" stop-color="#0F2742" stop-opacity=".24"/>
      <stop offset=".6" stop-color="#0F2742" stop-opacity=".10"/>
      <stop offset="1" stop-color="#0F2742" stop-opacity="0"/>
    </radialGradient>
    <clipPath id="fld-clip">
      <path d="M10 48 Q10 38 20 38 H108 Q118 38 118 48 V92 Q118 106 104 106 H24 Q10 106 10 92 Z"/>
    </clipPath>
  </defs>
  <ellipse cx="64" cy="103.5" rx="54" ry="7.5" fill="url(#fld-drop)"/>
  <path d="M12 36 Q12 22 26 22 H48 Q55 22 59.5 27.5 L63 32 H100 Q114 32 114 46 V90 Q114 104 100 104 H26 Q12 104 12 90 Z" fill="url(#fld-back)"/>
  <path d="M10 48 Q10 38 20 38 H108 Q118 38 118 48 V92 Q118 106 104 106 H24 Q10 106 10 92 Z" fill="url(#fld-front)" stroke="#2D91DC" stroke-opacity=".38" stroke-width="1.5"/>
  <g clip-path="url(#fld-clip)">
    <path d="M0 38 H128 V50 Q82 63 0 52 Z" fill="#FFFFFF" opacity=".20"/>
    <path d="M32 38 H58 L34 106 H24 Q10 106 10 92 V48 Q10 38 20 38 Z" fill="#FFFFFF" opacity=".10"/>
  </g>
  <path d="M22 43.5 H106" fill="none" stroke="#E9FAFF" stroke-opacity=".75" stroke-width="2.2" stroke-linecap="round"/>
</svg>`)

	FileGeneric = mustIcon(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 128 128">
  <defs>
    <linearGradient id="gen-page" x1="0" y1="0" x2="0" y2="1">
      <stop offset="0" stop-color="#FFFFFF"/>
      <stop offset=".58" stop-color="#F3F7FC"/>
      <stop offset="1" stop-color="#E6EEF8"/>
    </linearGradient>
    <linearGradient id="gen-fold" x1="0" y1="0" x2="1" y2="1">
      <stop offset="0" stop-color="#ECF2F9"/>
      <stop offset="1" stop-color="#C7D5E5"/>
    </linearGradient>
    <linearGradient id="gen-tile" x1="0" y1="0" x2="0" y2="1">
      <stop offset="0" stop-color="#9AA8BC"/>
      <stop offset="1" stop-color="#586A82"/>
    </linearGradient>
    <radialGradient id="gen-drop" cx=".5" cy=".5" r=".5">
      <stop offset="0" stop-color="#0F2742" stop-opacity=".20"/>
      <stop offset=".62" stop-color="#0F2742" stop-opacity=".09"/>
      <stop offset="1" stop-color="#0F2742" stop-opacity="0"/>
    </radialGradient>
    <radialGradient id="gen-tileDrop" cx=".5" cy=".5" r=".5">
      <stop offset="0" stop-color="#0B2545" stop-opacity=".28"/>
      <stop offset=".65" stop-color="#0B2545" stop-opacity=".10"/>
      <stop offset="1" stop-color="#0B2545" stop-opacity="0"/>
    </radialGradient>
  </defs>
  <ellipse cx="64" cy="117.5" rx="42" ry="5.5" fill="url(#gen-drop)"/>
  <path d="M26 18 Q26 10 34 10 H78 L102 34 V108 Q102 116 94 116 H34 Q26 116 26 108 Z" fill="url(#gen-page)" stroke="#C9D5E3" stroke-width="1.25"/>
  <path d="M78 10 V26 Q78 34 86 34 H102 Z" fill="url(#gen-fold)" stroke="#B7C7D9" stroke-width="1.1" stroke-linejoin="round"/>
  <ellipse cx="64" cy="105.5" rx="26" ry="5" fill="url(#gen-tileDrop)"/>
  <rect x="38" y="52" width="52" height="52" rx="14" fill="url(#gen-tile)"/>
  <rect x="38.75" y="52.75" width="50.5" height="50.5" rx="13.25" fill="none" stroke="#FFFFFF" stroke-opacity=".38" stroke-width="1.5"/>
    <path d="M50 68.5 H78 M50 78 H78 M50 87.5 H69" fill="none" stroke="#FFFFFF" stroke-width="4.4" stroke-linecap="round"/>
</svg>`)

	FileText = mustIcon(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 128 128">
  <defs>
    <linearGradient id="txt-page" x1="0" y1="0" x2="0" y2="1">
      <stop offset="0" stop-color="#FFFFFF"/>
      <stop offset=".58" stop-color="#F3F7FC"/>
      <stop offset="1" stop-color="#E6EEF8"/>
    </linearGradient>
    <linearGradient id="txt-fold" x1="0" y1="0" x2="1" y2="1">
      <stop offset="0" stop-color="#ECF2F9"/>
      <stop offset="1" stop-color="#C7D5E5"/>
    </linearGradient>
    <linearGradient id="txt-tile" x1="0" y1="0" x2="0" y2="1">
      <stop offset="0" stop-color="#69B8FF"/>
      <stop offset="1" stop-color="#2E73E5"/>
    </linearGradient>
    <radialGradient id="txt-drop" cx=".5" cy=".5" r=".5">
      <stop offset="0" stop-color="#0F2742" stop-opacity=".20"/>
      <stop offset=".62" stop-color="#0F2742" stop-opacity=".09"/>
      <stop offset="1" stop-color="#0F2742" stop-opacity="0"/>
    </radialGradient>
    <radialGradient id="txt-tileDrop" cx=".5" cy=".5" r=".5">
      <stop offset="0" stop-color="#0B2545" stop-opacity=".28"/>
      <stop offset=".65" stop-color="#0B2545" stop-opacity=".10"/>
      <stop offset="1" stop-color="#0B2545" stop-opacity="0"/>
    </radialGradient>
  </defs>
  <ellipse cx="64" cy="117.5" rx="42" ry="5.5" fill="url(#txt-drop)"/>
  <path d="M26 18 Q26 10 34 10 H78 L102 34 V108 Q102 116 94 116 H34 Q26 116 26 108 Z" fill="url(#txt-page)" stroke="#C9D5E3" stroke-width="1.25"/>
  <path d="M78 10 V26 Q78 34 86 34 H102 Z" fill="url(#txt-fold)" stroke="#B7C7D9" stroke-width="1.1" stroke-linejoin="round"/>
  <ellipse cx="64" cy="105.5" rx="26" ry="5" fill="url(#txt-tileDrop)"/>
  <rect x="38" y="52" width="52" height="52" rx="14" fill="url(#txt-tile)"/>
  <rect x="38.75" y="52.75" width="50.5" height="50.5" rx="13.25" fill="none" stroke="#FFFFFF" stroke-opacity=".38" stroke-width="1.5"/>
    <path d="M50 68 H78 M64 68 V91" fill="none" stroke="#FFFFFF" stroke-width="5.4" stroke-linecap="round"/>
</svg>`)

	FilePDF = mustIcon(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 128 128">
  <defs>
    <linearGradient id="pdf-page" x1="0" y1="0" x2="0" y2="1">
      <stop offset="0" stop-color="#FFFFFF"/>
      <stop offset=".58" stop-color="#F3F7FC"/>
      <stop offset="1" stop-color="#E6EEF8"/>
    </linearGradient>
    <linearGradient id="pdf-fold" x1="0" y1="0" x2="1" y2="1">
      <stop offset="0" stop-color="#ECF2F9"/>
      <stop offset="1" stop-color="#C7D5E5"/>
    </linearGradient>
    <linearGradient id="pdf-tile" x1="0" y1="0" x2="0" y2="1">
      <stop offset="0" stop-color="#F26359"/>
      <stop offset="1" stop-color="#C92732"/>
    </linearGradient>
    <radialGradient id="pdf-drop" cx=".5" cy=".5" r=".5">
      <stop offset="0" stop-color="#0F2742" stop-opacity=".20"/>
      <stop offset=".62" stop-color="#0F2742" stop-opacity=".09"/>
      <stop offset="1" stop-color="#0F2742" stop-opacity="0"/>
    </radialGradient>
    <radialGradient id="pdf-tileDrop" cx=".5" cy=".5" r=".5">
      <stop offset="0" stop-color="#0B2545" stop-opacity=".28"/>
      <stop offset=".65" stop-color="#0B2545" stop-opacity=".10"/>
      <stop offset="1" stop-color="#0B2545" stop-opacity="0"/>
    </radialGradient>
  </defs>
  <ellipse cx="64" cy="117.5" rx="42" ry="5.5" fill="url(#pdf-drop)"/>
  <path d="M26 18 Q26 10 34 10 H78 L102 34 V108 Q102 116 94 116 H34 Q26 116 26 108 Z" fill="url(#pdf-page)" stroke="#C9D5E3" stroke-width="1.25"/>
  <path d="M78 10 V26 Q78 34 86 34 H102 Z" fill="url(#pdf-fold)" stroke="#B7C7D9" stroke-width="1.1" stroke-linejoin="round"/>
  <ellipse cx="64" cy="105.5" rx="26" ry="5" fill="url(#pdf-tileDrop)"/>
  <rect x="38" y="52" width="52" height="52" rx="14" fill="url(#pdf-tile)"/>
  <rect x="38.75" y="52.75" width="50.5" height="50.5" rx="13.25" fill="none" stroke="#FFFFFF" stroke-opacity=".38" stroke-width="1.5"/>
    <g fill="none" stroke="#FFFFFF" stroke-width="3.6" stroke-linecap="round" stroke-linejoin="round">
      <path d="M47 88.5 V68.5"/>
      <path d="M47 70.2 H51.5 Q55.7 70.2 55.7 74.2 Q55.7 78.2 51.5 78.2 H47"/>
      <path d="M61 88.5 V68.5"/>
      <path d="M61 70.2 H64.8 Q70.6 70.2 70.6 78.5 Q70.6 86.8 64.8 86.8 H61"/>
      <path d="M76.3 88.5 V68.5"/>
      <path d="M76.3 70.2 H83.5 M76.3 78.3 H81.5"/>
    </g>
</svg>`)

	FileSheet = mustIcon(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 128 128">
  <defs>
    <linearGradient id="sht-page" x1="0" y1="0" x2="0" y2="1">
      <stop offset="0" stop-color="#FFFFFF"/>
      <stop offset=".58" stop-color="#F3F7FC"/>
      <stop offset="1" stop-color="#E6EEF8"/>
    </linearGradient>
    <linearGradient id="sht-fold" x1="0" y1="0" x2="1" y2="1">
      <stop offset="0" stop-color="#ECF2F9"/>
      <stop offset="1" stop-color="#C7D5E5"/>
    </linearGradient>
    <linearGradient id="sht-tile" x1="0" y1="0" x2="0" y2="1">
      <stop offset="0" stop-color="#45D085"/>
      <stop offset="1" stop-color="#129056"/>
    </linearGradient>
    <radialGradient id="sht-drop" cx=".5" cy=".5" r=".5">
      <stop offset="0" stop-color="#0F2742" stop-opacity=".20"/>
      <stop offset=".62" stop-color="#0F2742" stop-opacity=".09"/>
      <stop offset="1" stop-color="#0F2742" stop-opacity="0"/>
    </radialGradient>
    <radialGradient id="sht-tileDrop" cx=".5" cy=".5" r=".5">
      <stop offset="0" stop-color="#0B2545" stop-opacity=".28"/>
      <stop offset=".65" stop-color="#0B2545" stop-opacity=".10"/>
      <stop offset="1" stop-color="#0B2545" stop-opacity="0"/>
    </radialGradient>
  </defs>
  <ellipse cx="64" cy="117.5" rx="42" ry="5.5" fill="url(#sht-drop)"/>
  <path d="M26 18 Q26 10 34 10 H78 L102 34 V108 Q102 116 94 116 H34 Q26 116 26 108 Z" fill="url(#sht-page)" stroke="#C9D5E3" stroke-width="1.25"/>
  <path d="M78 10 V26 Q78 34 86 34 H102 Z" fill="url(#sht-fold)" stroke="#B7C7D9" stroke-width="1.1" stroke-linejoin="round"/>
  <ellipse cx="64" cy="105.5" rx="26" ry="5" fill="url(#sht-tileDrop)"/>
  <rect x="38" y="52" width="52" height="52" rx="14" fill="url(#sht-tile)"/>
  <rect x="38.75" y="52.75" width="50.5" height="50.5" rx="13.25" fill="none" stroke="#FFFFFF" stroke-opacity=".38" stroke-width="1.5"/>
    <g fill="none" stroke="#FFFFFF" stroke-linejoin="round">
      <rect x="49" y="65.5" width="30" height="25" rx="3.6" stroke-width="3.2"/>
      <path d="M49 73.8 H79 M49 82.2 H79 M64 65.5 V90.5" stroke-width="2.8"/>
    </g>
</svg>`)

	FileSlides = mustIcon(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 128 128">
  <defs>
    <linearGradient id="sld-page" x1="0" y1="0" x2="0" y2="1">
      <stop offset="0" stop-color="#FFFFFF"/>
      <stop offset=".58" stop-color="#F3F7FC"/>
      <stop offset="1" stop-color="#E6EEF8"/>
    </linearGradient>
    <linearGradient id="sld-fold" x1="0" y1="0" x2="1" y2="1">
      <stop offset="0" stop-color="#ECF2F9"/>
      <stop offset="1" stop-color="#C7D5E5"/>
    </linearGradient>
    <linearGradient id="sld-tile" x1="0" y1="0" x2="0" y2="1">
      <stop offset="0" stop-color="#FFB43F"/>
      <stop offset="1" stop-color="#E77710"/>
    </linearGradient>
    <radialGradient id="sld-drop" cx=".5" cy=".5" r=".5">
      <stop offset="0" stop-color="#0F2742" stop-opacity=".20"/>
      <stop offset=".62" stop-color="#0F2742" stop-opacity=".09"/>
      <stop offset="1" stop-color="#0F2742" stop-opacity="0"/>
    </radialGradient>
    <radialGradient id="sld-tileDrop" cx=".5" cy=".5" r=".5">
      <stop offset="0" stop-color="#0B2545" stop-opacity=".28"/>
      <stop offset=".65" stop-color="#0B2545" stop-opacity=".10"/>
      <stop offset="1" stop-color="#0B2545" stop-opacity="0"/>
    </radialGradient>
  </defs>
  <ellipse cx="64" cy="117.5" rx="42" ry="5.5" fill="url(#sld-drop)"/>
  <path d="M26 18 Q26 10 34 10 H78 L102 34 V108 Q102 116 94 116 H34 Q26 116 26 108 Z" fill="url(#sld-page)" stroke="#C9D5E3" stroke-width="1.25"/>
  <path d="M78 10 V26 Q78 34 86 34 H102 Z" fill="url(#sld-fold)" stroke="#B7C7D9" stroke-width="1.1" stroke-linejoin="round"/>
  <ellipse cx="64" cy="105.5" rx="26" ry="5" fill="url(#sld-tileDrop)"/>
  <rect x="38" y="52" width="52" height="52" rx="14" fill="url(#sld-tile)"/>
  <rect x="38.75" y="52.75" width="50.5" height="50.5" rx="13.25" fill="none" stroke="#FFFFFF" stroke-opacity=".38" stroke-width="1.5"/>
    <rect x="47" y="64" width="34" height="21" rx="3.2" fill="#FFFFFF"/>
    <path d="M60.5 69.5 V79.5 L70.5 74.5 Z" fill="#EE8518"/>
    <path d="M64 85 V92 M54 92.5 H74" fill="none" stroke="#FFFFFF" stroke-width="3.4" stroke-linecap="round"/>
</svg>`)

	FileCode = mustIcon(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 128 128">
  <defs>
    <linearGradient id="cod-page" x1="0" y1="0" x2="0" y2="1">
      <stop offset="0" stop-color="#FFFFFF"/>
      <stop offset=".58" stop-color="#F3F7FC"/>
      <stop offset="1" stop-color="#E6EEF8"/>
    </linearGradient>
    <linearGradient id="cod-fold" x1="0" y1="0" x2="1" y2="1">
      <stop offset="0" stop-color="#ECF2F9"/>
      <stop offset="1" stop-color="#C7D5E5"/>
    </linearGradient>
    <linearGradient id="cod-tile" x1="0" y1="0" x2="0" y2="1">
      <stop offset="0" stop-color="#8172F5"/>
      <stop offset="1" stop-color="#4636CE"/>
    </linearGradient>
    <radialGradient id="cod-drop" cx=".5" cy=".5" r=".5">
      <stop offset="0" stop-color="#0F2742" stop-opacity=".20"/>
      <stop offset=".62" stop-color="#0F2742" stop-opacity=".09"/>
      <stop offset="1" stop-color="#0F2742" stop-opacity="0"/>
    </radialGradient>
    <radialGradient id="cod-tileDrop" cx=".5" cy=".5" r=".5">
      <stop offset="0" stop-color="#0B2545" stop-opacity=".28"/>
      <stop offset=".65" stop-color="#0B2545" stop-opacity=".10"/>
      <stop offset="1" stop-color="#0B2545" stop-opacity="0"/>
    </radialGradient>
  </defs>
  <ellipse cx="64" cy="117.5" rx="42" ry="5.5" fill="url(#cod-drop)"/>
  <path d="M26 18 Q26 10 34 10 H78 L102 34 V108 Q102 116 94 116 H34 Q26 116 26 108 Z" fill="url(#cod-page)" stroke="#C9D5E3" stroke-width="1.25"/>
  <path d="M78 10 V26 Q78 34 86 34 H102 Z" fill="url(#cod-fold)" stroke="#B7C7D9" stroke-width="1.1" stroke-linejoin="round"/>
  <ellipse cx="64" cy="105.5" rx="26" ry="5" fill="url(#cod-tileDrop)"/>
  <rect x="38" y="52" width="52" height="52" rx="14" fill="url(#cod-tile)"/>
  <rect x="38.75" y="52.75" width="50.5" height="50.5" rx="13.25" fill="none" stroke="#FFFFFF" stroke-opacity=".38" stroke-width="1.5"/>
    <g fill="none" stroke="#FFFFFF" stroke-linecap="round" stroke-linejoin="round">
      <path d="M55 68 L45 78 L55 88" stroke-width="5"/>
      <path d="M73 68 L83 78 L73 88" stroke-width="5"/>
      <path d="M68.5 65.5 L59.5 90.5" stroke-width="4.5"/>
    </g>
</svg>`)

	FileConfig = mustIcon(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 128 128">
  <defs>
    <linearGradient id="cfg-page" x1="0" y1="0" x2="0" y2="1">
      <stop offset="0" stop-color="#FFFFFF"/>
      <stop offset=".58" stop-color="#F3F7FC"/>
      <stop offset="1" stop-color="#E6EEF8"/>
    </linearGradient>
    <linearGradient id="cfg-fold" x1="0" y1="0" x2="1" y2="1">
      <stop offset="0" stop-color="#ECF2F9"/>
      <stop offset="1" stop-color="#C7D5E5"/>
    </linearGradient>
    <linearGradient id="cfg-tile" x1="0" y1="0" x2="0" y2="1">
      <stop offset="0" stop-color="#35C7BD"/>
      <stop offset="1" stop-color="#0C8C92"/>
    </linearGradient>
    <radialGradient id="cfg-drop" cx=".5" cy=".5" r=".5">
      <stop offset="0" stop-color="#0F2742" stop-opacity=".20"/>
      <stop offset=".62" stop-color="#0F2742" stop-opacity=".09"/>
      <stop offset="1" stop-color="#0F2742" stop-opacity="0"/>
    </radialGradient>
    <radialGradient id="cfg-tileDrop" cx=".5" cy=".5" r=".5">
      <stop offset="0" stop-color="#0B2545" stop-opacity=".28"/>
      <stop offset=".65" stop-color="#0B2545" stop-opacity=".10"/>
      <stop offset="1" stop-color="#0B2545" stop-opacity="0"/>
    </radialGradient>
  </defs>
  <ellipse cx="64" cy="117.5" rx="42" ry="5.5" fill="url(#cfg-drop)"/>
  <path d="M26 18 Q26 10 34 10 H78 L102 34 V108 Q102 116 94 116 H34 Q26 116 26 108 Z" fill="url(#cfg-page)" stroke="#C9D5E3" stroke-width="1.25"/>
  <path d="M78 10 V26 Q78 34 86 34 H102 Z" fill="url(#cfg-fold)" stroke="#B7C7D9" stroke-width="1.1" stroke-linejoin="round"/>
  <ellipse cx="64" cy="105.5" rx="26" ry="5" fill="url(#cfg-tileDrop)"/>
  <rect x="38" y="52" width="52" height="52" rx="14" fill="url(#cfg-tile)"/>
  <rect x="38.75" y="52.75" width="50.5" height="50.5" rx="13.25" fill="none" stroke="#FFFFFF" stroke-opacity=".38" stroke-width="1.5"/>
    <g fill="#FFFFFF">
      <path d="M46 66.5 H82 M46 78 H82 M46 89.5 H82" fill="none" stroke="#FFFFFF" stroke-width="3.6" stroke-linecap="round"/>
      <circle cx="73" cy="66.5" r="5.2"/>
      <circle cx="56" cy="78" r="5.2"/>
      <circle cx="68" cy="89.5" r="5.2"/>
    </g>
</svg>`)

	FileImage = mustIcon(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 128 128">
  <defs>
    <linearGradient id="img-page" x1="0" y1="0" x2="0" y2="1">
      <stop offset="0" stop-color="#FFFFFF"/>
      <stop offset=".58" stop-color="#F3F7FC"/>
      <stop offset="1" stop-color="#E6EEF8"/>
    </linearGradient>
    <linearGradient id="img-fold" x1="0" y1="0" x2="1" y2="1">
      <stop offset="0" stop-color="#ECF2F9"/>
      <stop offset="1" stop-color="#C7D5E5"/>
    </linearGradient>
    <linearGradient id="img-tile" x1="0" y1="0" x2="0" y2="1">
      <stop offset="0" stop-color="#74D8FF"/>
      <stop offset="1" stop-color="#2E7CF0"/>
    </linearGradient>
    <radialGradient id="img-drop" cx=".5" cy=".5" r=".5">
      <stop offset="0" stop-color="#0F2742" stop-opacity=".20"/>
      <stop offset=".62" stop-color="#0F2742" stop-opacity=".09"/>
      <stop offset="1" stop-color="#0F2742" stop-opacity="0"/>
    </radialGradient>
    <radialGradient id="img-tileDrop" cx=".5" cy=".5" r=".5">
      <stop offset="0" stop-color="#0B2545" stop-opacity=".28"/>
      <stop offset=".65" stop-color="#0B2545" stop-opacity=".10"/>
      <stop offset="1" stop-color="#0B2545" stop-opacity="0"/>
    </radialGradient>
  </defs>
  <ellipse cx="64" cy="117.5" rx="42" ry="5.5" fill="url(#img-drop)"/>
  <path d="M26 18 Q26 10 34 10 H78 L102 34 V108 Q102 116 94 116 H34 Q26 116 26 108 Z" fill="url(#img-page)" stroke="#C9D5E3" stroke-width="1.25"/>
  <path d="M78 10 V26 Q78 34 86 34 H102 Z" fill="url(#img-fold)" stroke="#B7C7D9" stroke-width="1.1" stroke-linejoin="round"/>
  <ellipse cx="64" cy="105.5" rx="26" ry="5" fill="url(#img-tileDrop)"/>
  <rect x="38" y="52" width="52" height="52" rx="14" fill="url(#img-tile)"/>
  <rect x="38.75" y="52.75" width="50.5" height="50.5" rx="13.25" fill="none" stroke="#FFFFFF" stroke-opacity=".38" stroke-width="1.5"/>
    <circle cx="55" cy="69.5" r="4.6" fill="#FFFFFF"/>
    <path d="M44.5 93.5 L56 79 L63.5 86 L73 74.5 L84.5 93.5 Z" fill="#FFFFFF" stroke="#FFFFFF" stroke-width="2" stroke-linejoin="round"/>
</svg>`)

	FileVideo = mustIcon(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 128 128">
  <defs>
    <linearGradient id="vid-page" x1="0" y1="0" x2="0" y2="1">
      <stop offset="0" stop-color="#FFFFFF"/>
      <stop offset=".58" stop-color="#F3F7FC"/>
      <stop offset="1" stop-color="#E6EEF8"/>
    </linearGradient>
    <linearGradient id="vid-fold" x1="0" y1="0" x2="1" y2="1">
      <stop offset="0" stop-color="#ECF2F9"/>
      <stop offset="1" stop-color="#C7D5E5"/>
    </linearGradient>
    <linearGradient id="vid-tile" x1="0" y1="0" x2="0" y2="1">
      <stop offset="0" stop-color="#3E4A5E"/>
      <stop offset="1" stop-color="#151B25"/>
    </linearGradient>
    <radialGradient id="vid-drop" cx=".5" cy=".5" r=".5">
      <stop offset="0" stop-color="#0F2742" stop-opacity=".20"/>
      <stop offset=".62" stop-color="#0F2742" stop-opacity=".09"/>
      <stop offset="1" stop-color="#0F2742" stop-opacity="0"/>
    </radialGradient>
    <radialGradient id="vid-tileDrop" cx=".5" cy=".5" r=".5">
      <stop offset="0" stop-color="#0B2545" stop-opacity=".28"/>
      <stop offset=".65" stop-color="#0B2545" stop-opacity=".10"/>
      <stop offset="1" stop-color="#0B2545" stop-opacity="0"/>
    </radialGradient>
  </defs>
  <ellipse cx="64" cy="117.5" rx="42" ry="5.5" fill="url(#vid-drop)"/>
  <path d="M26 18 Q26 10 34 10 H78 L102 34 V108 Q102 116 94 116 H34 Q26 116 26 108 Z" fill="url(#vid-page)" stroke="#C9D5E3" stroke-width="1.25"/>
  <path d="M78 10 V26 Q78 34 86 34 H102 Z" fill="url(#vid-fold)" stroke="#B7C7D9" stroke-width="1.1" stroke-linejoin="round"/>
  <ellipse cx="64" cy="105.5" rx="26" ry="5" fill="url(#vid-tileDrop)"/>
  <rect x="38" y="52" width="52" height="52" rx="14" fill="url(#vid-tile)"/>
  <rect x="38.75" y="52.75" width="50.5" height="50.5" rx="13.25" fill="none" stroke="#FFFFFF" stroke-opacity=".38" stroke-width="1.5"/>
    <path d="M57 67.2 Q57 64.7 59.2 66 L77.2 76.5 Q79.6 78 77.2 79.5 L59.2 90 Q57 91.3 57 88.8 Z" fill="#FFFFFF"/>
</svg>`)

	FileAudio = mustIcon(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 128 128">
  <defs>
    <linearGradient id="aud-page" x1="0" y1="0" x2="0" y2="1">
      <stop offset="0" stop-color="#FFFFFF"/>
      <stop offset=".58" stop-color="#F3F7FC"/>
      <stop offset="1" stop-color="#E6EEF8"/>
    </linearGradient>
    <linearGradient id="aud-fold" x1="0" y1="0" x2="1" y2="1">
      <stop offset="0" stop-color="#ECF2F9"/>
      <stop offset="1" stop-color="#C7D5E5"/>
    </linearGradient>
    <linearGradient id="aud-tile" x1="0" y1="0" x2="0" y2="1">
      <stop offset="0" stop-color="#FF7C9F"/>
      <stop offset="1" stop-color="#DB2D62"/>
    </linearGradient>
    <radialGradient id="aud-drop" cx=".5" cy=".5" r=".5">
      <stop offset="0" stop-color="#0F2742" stop-opacity=".20"/>
      <stop offset=".62" stop-color="#0F2742" stop-opacity=".09"/>
      <stop offset="1" stop-color="#0F2742" stop-opacity="0"/>
    </radialGradient>
    <radialGradient id="aud-tileDrop" cx=".5" cy=".5" r=".5">
      <stop offset="0" stop-color="#0B2545" stop-opacity=".28"/>
      <stop offset=".65" stop-color="#0B2545" stop-opacity=".10"/>
      <stop offset="1" stop-color="#0B2545" stop-opacity="0"/>
    </radialGradient>
  </defs>
  <ellipse cx="64" cy="117.5" rx="42" ry="5.5" fill="url(#aud-drop)"/>
  <path d="M26 18 Q26 10 34 10 H78 L102 34 V108 Q102 116 94 116 H34 Q26 116 26 108 Z" fill="url(#aud-page)" stroke="#C9D5E3" stroke-width="1.25"/>
  <path d="M78 10 V26 Q78 34 86 34 H102 Z" fill="url(#aud-fold)" stroke="#B7C7D9" stroke-width="1.1" stroke-linejoin="round"/>
  <ellipse cx="64" cy="105.5" rx="26" ry="5" fill="url(#aud-tileDrop)"/>
  <rect x="38" y="52" width="52" height="52" rx="14" fill="url(#aud-tile)"/>
  <rect x="38.75" y="52.75" width="50.5" height="50.5" rx="13.25" fill="none" stroke="#FFFFFF" stroke-opacity=".38" stroke-width="1.5"/>
    <g fill="#FFFFFF">
      <path d="M58 68 V86 M74 64.5 V82.5" fill="none" stroke="#FFFFFF" stroke-width="4.2" stroke-linecap="round"/>
      <path d="M58 67.8 L74 64.3" fill="none" stroke="#FFFFFF" stroke-width="5.4" stroke-linecap="round"/>
      <ellipse cx="54.4" cy="87.4" rx="6" ry="4.5" transform="rotate(-18 54.4 87.4)"/>
      <ellipse cx="70.4" cy="83.9" rx="6" ry="4.5" transform="rotate(-18 70.4 83.9)"/>
    </g>
</svg>`)

	FileArchive = mustIcon(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 128 128">
  <defs>
    <linearGradient id="arc-page" x1="0" y1="0" x2="0" y2="1">
      <stop offset="0" stop-color="#FFFFFF"/>
      <stop offset=".58" stop-color="#F3F7FC"/>
      <stop offset="1" stop-color="#E6EEF8"/>
    </linearGradient>
    <linearGradient id="arc-fold" x1="0" y1="0" x2="1" y2="1">
      <stop offset="0" stop-color="#ECF2F9"/>
      <stop offset="1" stop-color="#C7D5E5"/>
    </linearGradient>
    <linearGradient id="arc-metal" x1="0" y1="0" x2="0" y2="1">
      <stop offset="0" stop-color="#F5F8FC"/>
      <stop offset=".5" stop-color="#C8D4E2"/>
      <stop offset="1" stop-color="#8C9DB3"/>
    </linearGradient>
    <linearGradient id="arc-tab" x1="0" y1="0" x2="0" y2="1">
      <stop offset="0" stop-color="#E7EEF6"/>
      <stop offset="1" stop-color="#94A5BA"/>
    </linearGradient>
    <radialGradient id="arc-drop" cx=".5" cy=".5" r=".5">
      <stop offset="0" stop-color="#0F2742" stop-opacity=".20"/>
      <stop offset=".62" stop-color="#0F2742" stop-opacity=".09"/>
      <stop offset="1" stop-color="#0F2742" stop-opacity="0"/>
    </radialGradient>
    <radialGradient id="arc-zipDrop" cx=".5" cy=".5" r=".5">
      <stop offset="0" stop-color="#1B2A3F" stop-opacity=".24"/>
      <stop offset=".7" stop-color="#1B2A3F" stop-opacity=".08"/>
      <stop offset="1" stop-color="#1B2A3F" stop-opacity="0"/>
    </radialGradient>
  </defs>
  <ellipse cx="64" cy="117.5" rx="42" ry="5.5" fill="url(#arc-drop)"/>
  <path d="M26 18 Q26 10 34 10 H78 L102 34 V108 Q102 116 94 116 H34 Q26 116 26 108 Z" fill="url(#arc-page)" stroke="#C9D5E3" stroke-width="1.25"/>
  <path d="M78 10 V26 Q78 34 86 34 H102 Z" fill="url(#arc-fold)" stroke="#B7C7D9" stroke-width="1.1" stroke-linejoin="round"/>
  <ellipse cx="64" cy="104.5" rx="15" ry="8" fill="url(#arc-zipDrop)"/>
  <rect x="59" y="20" width="10" height="8" rx="2.6" fill="#7C8DA3"/>
    <rect x="57.5" y="29.0" width="13" height="3.1" rx="1.55" fill="#627288"/>
    <rect x="57.5" y="34.3" width="13" height="3.1" rx="1.55" fill="#627288"/>
    <rect x="57.5" y="39.6" width="13" height="3.1" rx="1.55" fill="#627288"/>
    <rect x="57.5" y="44.9" width="13" height="3.1" rx="1.55" fill="#627288"/>
    <rect x="57.5" y="50.2" width="13" height="3.1" rx="1.55" fill="#627288"/>
    <rect x="57.5" y="55.5" width="13" height="3.1" rx="1.55" fill="#627288"/>
    <rect x="57.5" y="60.8" width="13" height="3.1" rx="1.55" fill="#627288"/>
    <rect x="57.5" y="66.1" width="13" height="3.1" rx="1.55" fill="#627288"/>
    <rect x="57.5" y="71.4" width="13" height="3.1" rx="1.55" fill="#627288"/>
  <rect x="55" y="80" width="18" height="15" rx="4.5" fill="url(#arc-metal)" stroke="#6F8096" stroke-width="1.25"/>
  <circle cx="64" cy="87.5" r="2.3" fill="#4B5C72"/>
  <rect x="59" y="94" width="10" height="17.5" rx="5" fill="url(#arc-tab)" stroke="#6F8096" stroke-width="1.15"/>
</svg>`)

	FileApp = mustIcon(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 128 128">
  <defs>
    <linearGradient id="app2-bg" x1=".12" y1="0" x2=".88" y2="1">
      <stop offset="0" stop-color="#62D0FF"/>
      <stop offset=".32" stop-color="#2E9CFA"/>
      <stop offset=".68" stop-color="#1C66E9"/>
      <stop offset="1" stop-color="#143DC0"/>
    </linearGradient>
    <radialGradient id="app2-sheen" cx=".5" cy=".5" r=".5">
      <stop offset="0" stop-color="#FFFFFF" stop-opacity=".62"/>
      <stop offset=".45" stop-color="#FFFFFF" stop-opacity=".20"/>
      <stop offset="1" stop-color="#FFFFFF" stop-opacity="0"/>
    </radialGradient>
    <radialGradient id="app2-under" cx=".5" cy=".5" r=".5">
      <stop offset="0" stop-color="#7FD8FF" stop-opacity=".38"/>
      <stop offset="1" stop-color="#7FD8FF" stop-opacity="0"/>
    </radialGradient>
    <radialGradient id="app2-drop" cx=".5" cy=".5" r=".5">
      <stop offset="0" stop-color="#081F57" stop-opacity=".32"/>
      <stop offset=".62" stop-color="#081F57" stop-opacity=".14"/>
      <stop offset="1" stop-color="#081F57" stop-opacity="0"/>
    </radialGradient>
    <linearGradient id="app2-tile" x1="0" y1="0" x2="0" y2="1">
      <stop offset="0" stop-color="#FFFFFF"/>
      <stop offset=".62" stop-color="#F7FBFF"/>
      <stop offset="1" stop-color="#DDEDFF"/>
    </linearGradient>
    <clipPath id="app2-clip"><path d="M118.00 62.00 L117.99 76.49 L117.95 81.01 L117.88 84.27 L117.79 86.92 L117.68 89.18 L117.53 91.17 L117.37 92.95 L117.17 94.58 L116.95 96.07 L116.70 97.45 L116.42 98.74 L116.12 99.95 L115.79 101.08 L115.43 102.14 L115.04 103.15 L114.62 104.10 L114.17 104.99 L113.69 105.84 L113.18 106.65 L112.64 107.41 L112.07 108.13 L111.46 108.81 L110.81 109.46 L110.13 110.07 L109.41 110.64 L108.65 111.18 L107.84 111.69 L106.99 112.17 L106.10 112.62 L105.15 113.04 L104.14 113.43 L103.08 113.79 L101.95 114.12 L100.74 114.42 L99.45 114.70 L98.07 114.95 L96.58 115.17 L94.95 115.37 L93.17 115.53 L91.18 115.68 L88.92 115.79 L86.27 115.88 L83.01 115.95 L78.49 115.99 L64.00 116.00 L49.51 115.99 L44.99 115.95 L41.73 115.88 L39.08 115.79 L36.82 115.68 L34.83 115.53 L33.05 115.37 L31.42 115.17 L29.93 114.95 L28.55 114.70 L27.26 114.42 L26.05 114.12 L24.92 113.79 L23.86 113.43 L22.85 113.04 L21.90 112.62 L21.01 112.17 L20.16 111.69 L19.35 111.18 L18.59 110.64 L17.87 110.07 L17.19 109.46 L16.54 108.81 L15.93 108.13 L15.36 107.41 L14.82 106.65 L14.31 105.84 L13.83 104.99 L13.38 104.10 L12.96 103.15 L12.57 102.14 L12.21 101.08 L11.88 99.95 L11.58 98.74 L11.30 97.45 L11.05 96.07 L10.83 94.58 L10.63 92.95 L10.47 91.17 L10.32 89.18 L10.21 86.92 L10.12 84.27 L10.05 81.01 L10.01 76.49 L10.00 62.00 L10.01 47.51 L10.05 42.99 L10.12 39.73 L10.21 37.08 L10.32 34.82 L10.47 32.83 L10.63 31.05 L10.83 29.42 L11.05 27.93 L11.30 26.55 L11.58 25.26 L11.88 24.05 L12.21 22.92 L12.57 21.86 L12.96 20.85 L13.38 19.90 L13.83 19.01 L14.31 18.16 L14.82 17.35 L15.36 16.59 L15.93 15.87 L16.54 15.19 L17.19 14.54 L17.87 13.93 L18.59 13.36 L19.35 12.82 L20.16 12.31 L21.01 11.83 L21.90 11.38 L22.85 10.96 L23.86 10.57 L24.92 10.21 L26.05 9.88 L27.26 9.58 L28.55 9.30 L29.93 9.05 L31.42 8.83 L33.05 8.63 L34.83 8.47 L36.82 8.32 L39.08 8.21 L41.73 8.12 L44.99 8.05 L49.51 8.01 L64.00 8.00 L78.49 8.01 L83.01 8.05 L86.27 8.12 L88.92 8.21 L91.18 8.32 L93.17 8.47 L94.95 8.63 L96.58 8.83 L98.07 9.05 L99.45 9.30 L100.74 9.58 L101.95 9.88 L103.08 10.21 L104.14 10.57 L105.15 10.96 L106.10 11.38 L106.99 11.83 L107.84 12.31 L108.65 12.82 L109.41 13.36 L110.13 13.93 L110.81 14.54 L111.46 15.19 L112.07 15.87 L112.64 16.59 L113.18 17.35 L113.69 18.16 L114.17 19.01 L114.62 19.90 L115.04 20.85 L115.43 21.86 L115.79 22.92 L116.12 24.05 L116.42 25.26 L116.70 26.55 L116.95 27.93 L117.17 29.42 L117.37 31.05 L117.53 32.83 L117.68 34.82 L117.79 37.08 L117.88 39.73 L117.95 42.99 L117.99 47.51 Z"/></clipPath>
    <clipPath id="app2-top"><rect x="0" y="0" width="128" height="61"/></clipPath>
    <clipPath id="app2-bottom"><rect x="0" y="61" width="128" height="67"/></clipPath>
  </defs>
  <ellipse cx="64" cy="118" rx="46" ry="6" fill="url(#app2-drop)"/>
  <path d="M118.00 62.00 L117.99 76.49 L117.95 81.01 L117.88 84.27 L117.79 86.92 L117.68 89.18 L117.53 91.17 L117.37 92.95 L117.17 94.58 L116.95 96.07 L116.70 97.45 L116.42 98.74 L116.12 99.95 L115.79 101.08 L115.43 102.14 L115.04 103.15 L114.62 104.10 L114.17 104.99 L113.69 105.84 L113.18 106.65 L112.64 107.41 L112.07 108.13 L111.46 108.81 L110.81 109.46 L110.13 110.07 L109.41 110.64 L108.65 111.18 L107.84 111.69 L106.99 112.17 L106.10 112.62 L105.15 113.04 L104.14 113.43 L103.08 113.79 L101.95 114.12 L100.74 114.42 L99.45 114.70 L98.07 114.95 L96.58 115.17 L94.95 115.37 L93.17 115.53 L91.18 115.68 L88.92 115.79 L86.27 115.88 L83.01 115.95 L78.49 115.99 L64.00 116.00 L49.51 115.99 L44.99 115.95 L41.73 115.88 L39.08 115.79 L36.82 115.68 L34.83 115.53 L33.05 115.37 L31.42 115.17 L29.93 114.95 L28.55 114.70 L27.26 114.42 L26.05 114.12 L24.92 113.79 L23.86 113.43 L22.85 113.04 L21.90 112.62 L21.01 112.17 L20.16 111.69 L19.35 111.18 L18.59 110.64 L17.87 110.07 L17.19 109.46 L16.54 108.81 L15.93 108.13 L15.36 107.41 L14.82 106.65 L14.31 105.84 L13.83 104.99 L13.38 104.10 L12.96 103.15 L12.57 102.14 L12.21 101.08 L11.88 99.95 L11.58 98.74 L11.30 97.45 L11.05 96.07 L10.83 94.58 L10.63 92.95 L10.47 91.17 L10.32 89.18 L10.21 86.92 L10.12 84.27 L10.05 81.01 L10.01 76.49 L10.00 62.00 L10.01 47.51 L10.05 42.99 L10.12 39.73 L10.21 37.08 L10.32 34.82 L10.47 32.83 L10.63 31.05 L10.83 29.42 L11.05 27.93 L11.30 26.55 L11.58 25.26 L11.88 24.05 L12.21 22.92 L12.57 21.86 L12.96 20.85 L13.38 19.90 L13.83 19.01 L14.31 18.16 L14.82 17.35 L15.36 16.59 L15.93 15.87 L16.54 15.19 L17.19 14.54 L17.87 13.93 L18.59 13.36 L19.35 12.82 L20.16 12.31 L21.01 11.83 L21.90 11.38 L22.85 10.96 L23.86 10.57 L24.92 10.21 L26.05 9.88 L27.26 9.58 L28.55 9.30 L29.93 9.05 L31.42 8.83 L33.05 8.63 L34.83 8.47 L36.82 8.32 L39.08 8.21 L41.73 8.12 L44.99 8.05 L49.51 8.01 L64.00 8.00 L78.49 8.01 L83.01 8.05 L86.27 8.12 L88.92 8.21 L91.18 8.32 L93.17 8.47 L94.95 8.63 L96.58 8.83 L98.07 9.05 L99.45 9.30 L100.74 9.58 L101.95 9.88 L103.08 10.21 L104.14 10.57 L105.15 10.96 L106.10 11.38 L106.99 11.83 L107.84 12.31 L108.65 12.82 L109.41 13.36 L110.13 13.93 L110.81 14.54 L111.46 15.19 L112.07 15.87 L112.64 16.59 L113.18 17.35 L113.69 18.16 L114.17 19.01 L114.62 19.90 L115.04 20.85 L115.43 21.86 L115.79 22.92 L116.12 24.05 L116.42 25.26 L116.70 26.55 L116.95 27.93 L117.17 29.42 L117.37 31.05 L117.53 32.83 L117.68 34.82 L117.79 37.08 L117.88 39.73 L117.95 42.99 L117.99 47.51 Z" fill="url(#app2-bg)"/>
  <g clip-path="url(#app2-clip)">
    <ellipse cx="36" cy="14" rx="66" ry="36" fill="url(#app2-sheen)" transform="rotate(-14 36 14)"/>
    <ellipse cx="64" cy="118" rx="48" ry="17" fill="url(#app2-under)"/>
  </g>
  <g clip-path="url(#app2-top)">
    <path d="M116.30 62.00 L116.29 76.03 L116.25 80.41 L116.19 83.57 L116.10 86.13 L115.99 88.32 L115.85 90.25 L115.69 91.98 L115.50 93.55 L115.28 95.00 L115.04 96.34 L114.77 97.59 L114.48 98.75 L114.16 99.85 L113.81 100.88 L113.43 101.85 L113.03 102.77 L112.59 103.64 L112.13 104.46 L111.63 105.24 L111.11 105.98 L110.55 106.68 L109.96 107.34 L109.34 107.96 L108.68 108.55 L107.98 109.11 L107.24 109.63 L106.46 110.13 L105.64 110.59 L104.77 111.03 L103.85 111.43 L102.88 111.81 L101.85 112.16 L100.75 112.48 L99.59 112.77 L98.34 113.04 L97.00 113.28 L95.55 113.50 L93.98 113.69 L92.25 113.85 L90.32 113.99 L88.13 114.10 L85.57 114.19 L82.41 114.25 L78.03 114.29 L64.00 114.30 L49.97 114.29 L45.59 114.25 L42.43 114.19 L39.87 114.10 L37.68 113.99 L35.75 113.85 L34.02 113.69 L32.45 113.50 L31.00 113.28 L29.66 113.04 L28.41 112.77 L27.25 112.48 L26.15 112.16 L25.12 111.81 L24.15 111.43 L23.23 111.03 L22.36 110.59 L21.54 110.13 L20.76 109.63 L20.02 109.11 L19.32 108.55 L18.66 107.96 L18.04 107.34 L17.45 106.68 L16.89 105.98 L16.37 105.24 L15.87 104.46 L15.41 103.64 L14.97 102.77 L14.57 101.85 L14.19 100.88 L13.84 99.85 L13.52 98.75 L13.23 97.59 L12.96 96.34 L12.72 95.00 L12.50 93.55 L12.31 91.98 L12.15 90.25 L12.01 88.32 L11.90 86.13 L11.81 83.57 L11.75 80.41 L11.71 76.03 L11.70 62.00 L11.71 47.97 L11.75 43.59 L11.81 40.43 L11.90 37.87 L12.01 35.68 L12.15 33.75 L12.31 32.02 L12.50 30.45 L12.72 29.00 L12.96 27.66 L13.23 26.41 L13.52 25.25 L13.84 24.15 L14.19 23.12 L14.57 22.15 L14.97 21.23 L15.41 20.36 L15.87 19.54 L16.37 18.76 L16.89 18.02 L17.45 17.32 L18.04 16.66 L18.66 16.04 L19.32 15.45 L20.02 14.89 L20.76 14.37 L21.54 13.87 L22.36 13.41 L23.23 12.97 L24.15 12.57 L25.12 12.19 L26.15 11.84 L27.25 11.52 L28.41 11.23 L29.66 10.96 L31.00 10.72 L32.45 10.50 L34.02 10.31 L35.75 10.15 L37.68 10.01 L39.87 9.90 L42.43 9.81 L45.59 9.75 L49.97 9.71 L64.00 9.70 L78.03 9.71 L82.41 9.75 L85.57 9.81 L88.13 9.90 L90.32 10.01 L92.25 10.15 L93.98 10.31 L95.55 10.50 L97.00 10.72 L98.34 10.96 L99.59 11.23 L100.75 11.52 L101.85 11.84 L102.88 12.19 L103.85 12.57 L104.77 12.97 L105.64 13.41 L106.46 13.87 L107.24 14.37 L107.98 14.89 L108.68 15.45 L109.34 16.04 L109.96 16.66 L110.55 17.32 L111.11 18.02 L111.63 18.76 L112.13 19.54 L112.59 20.36 L113.03 21.23 L113.43 22.15 L113.81 23.12 L114.16 24.15 L114.48 25.25 L114.77 26.41 L115.04 27.66 L115.28 29.00 L115.50 30.45 L115.69 32.02 L115.85 33.75 L115.99 35.68 L116.10 37.87 L116.19 40.43 L116.25 43.59 L116.29 47.97 Z" fill="none" stroke="#FFFFFF" stroke-opacity=".58" stroke-width="1.6"/>
  </g>
  <g clip-path="url(#app2-bottom)">
    <path d="M116.30 62.00 L116.29 76.03 L116.25 80.41 L116.19 83.57 L116.10 86.13 L115.99 88.32 L115.85 90.25 L115.69 91.98 L115.50 93.55 L115.28 95.00 L115.04 96.34 L114.77 97.59 L114.48 98.75 L114.16 99.85 L113.81 100.88 L113.43 101.85 L113.03 102.77 L112.59 103.64 L112.13 104.46 L111.63 105.24 L111.11 105.98 L110.55 106.68 L109.96 107.34 L109.34 107.96 L108.68 108.55 L107.98 109.11 L107.24 109.63 L106.46 110.13 L105.64 110.59 L104.77 111.03 L103.85 111.43 L102.88 111.81 L101.85 112.16 L100.75 112.48 L99.59 112.77 L98.34 113.04 L97.00 113.28 L95.55 113.50 L93.98 113.69 L92.25 113.85 L90.32 113.99 L88.13 114.10 L85.57 114.19 L82.41 114.25 L78.03 114.29 L64.00 114.30 L49.97 114.29 L45.59 114.25 L42.43 114.19 L39.87 114.10 L37.68 113.99 L35.75 113.85 L34.02 113.69 L32.45 113.50 L31.00 113.28 L29.66 113.04 L28.41 112.77 L27.25 112.48 L26.15 112.16 L25.12 111.81 L24.15 111.43 L23.23 111.03 L22.36 110.59 L21.54 110.13 L20.76 109.63 L20.02 109.11 L19.32 108.55 L18.66 107.96 L18.04 107.34 L17.45 106.68 L16.89 105.98 L16.37 105.24 L15.87 104.46 L15.41 103.64 L14.97 102.77 L14.57 101.85 L14.19 100.88 L13.84 99.85 L13.52 98.75 L13.23 97.59 L12.96 96.34 L12.72 95.00 L12.50 93.55 L12.31 91.98 L12.15 90.25 L12.01 88.32 L11.90 86.13 L11.81 83.57 L11.75 80.41 L11.71 76.03 L11.70 62.00 L11.71 47.97 L11.75 43.59 L11.81 40.43 L11.90 37.87 L12.01 35.68 L12.15 33.75 L12.31 32.02 L12.50 30.45 L12.72 29.00 L12.96 27.66 L13.23 26.41 L13.52 25.25 L13.84 24.15 L14.19 23.12 L14.57 22.15 L14.97 21.23 L15.41 20.36 L15.87 19.54 L16.37 18.76 L16.89 18.02 L17.45 17.32 L18.04 16.66 L18.66 16.04 L19.32 15.45 L20.02 14.89 L20.76 14.37 L21.54 13.87 L22.36 13.41 L23.23 12.97 L24.15 12.57 L25.12 12.19 L26.15 11.84 L27.25 11.52 L28.41 11.23 L29.66 10.96 L31.00 10.72 L32.45 10.50 L34.02 10.31 L35.75 10.15 L37.68 10.01 L39.87 9.90 L42.43 9.81 L45.59 9.75 L49.97 9.71 L64.00 9.70 L78.03 9.71 L82.41 9.75 L85.57 9.81 L88.13 9.90 L90.32 10.01 L92.25 10.15 L93.98 10.31 L95.55 10.50 L97.00 10.72 L98.34 10.96 L99.59 11.23 L100.75 11.52 L101.85 11.84 L102.88 12.19 L103.85 12.57 L104.77 12.97 L105.64 13.41 L106.46 13.87 L107.24 14.37 L107.98 14.89 L108.68 15.45 L109.34 16.04 L109.96 16.66 L110.55 17.32 L111.11 18.02 L111.63 18.76 L112.13 19.54 L112.59 20.36 L113.03 21.23 L113.43 22.15 L113.81 23.12 L114.16 24.15 L114.48 25.25 L114.77 26.41 L115.04 27.66 L115.28 29.00 L115.50 30.45 L115.69 32.02 L115.85 33.75 L115.99 35.68 L116.10 37.87 L116.19 40.43 L116.25 43.59 L116.29 47.97 Z" fill="none" stroke="#0B2B8C" stroke-opacity=".36" stroke-width="1.6"/>
  </g>
  <rect x="38.95" y="39.15" width="22.1" height="22.1" rx="6.8999999999999995" fill="#062A8F" opacity=".13"/>
  <rect x="38.75" y="38.25" width="21.5" height="21.5" rx="6.6" fill="#062A8F" opacity=".20"/>
  <rect x="38.75" y="36.75" width="21.5" height="21.5" rx="6.6" fill="url(#app2-tile)"/>
  <path d="M43.25 38.15 H55.75" fill="none" stroke="#FFFFFF" stroke-opacity=".72" stroke-width=".8" stroke-linecap="round"/>
  <rect x="67.95" y="39.15" width="22.1" height="22.1" rx="6.8999999999999995" fill="#062A8F" opacity=".13"/>
  <rect x="67.75" y="38.25" width="21.5" height="21.5" rx="6.6" fill="#062A8F" opacity=".20"/>
  <rect x="67.75" y="36.75" width="21.5" height="21.5" rx="6.6" fill="url(#app2-tile)"/>
  <path d="M72.25 38.15 H84.75" fill="none" stroke="#FFFFFF" stroke-opacity=".72" stroke-width=".8" stroke-linecap="round"/>
  <rect x="38.95" y="68.15" width="22.1" height="22.1" rx="6.8999999999999995" fill="#062A8F" opacity=".13"/>
  <rect x="38.75" y="67.25" width="21.5" height="21.5" rx="6.6" fill="#062A8F" opacity=".20"/>
  <rect x="38.75" y="65.75" width="21.5" height="21.5" rx="6.6" fill="url(#app2-tile)"/>
  <path d="M43.25 67.15 H55.75" fill="none" stroke="#FFFFFF" stroke-opacity=".72" stroke-width=".8" stroke-linecap="round"/>
  <rect x="67.95" y="68.15" width="22.1" height="22.1" rx="6.8999999999999995" fill="#062A8F" opacity=".13"/>
  <rect x="67.75" y="67.25" width="21.5" height="21.5" rx="6.6" fill="#062A8F" opacity=".20"/>
  <rect x="67.75" y="65.75" width="21.5" height="21.5" rx="6.6" fill="url(#app2-tile)"/>
  <path d="M72.25 67.15 H84.75" fill="none" stroke="#FFFFFF" stroke-opacity=".72" stroke-width=".8" stroke-linecap="round"/>
</svg>`)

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
