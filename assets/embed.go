// Package assets embeds the offline guide sources. They are never served as public files.
package assets

import _ "embed"

//go:embed guide/guide.html
var GuideHTML string

//go:embed guide/guide.css
var GuideCSS string

//go:embed guide/guide.js
var guideJS string

//go:embed guide/editor.js
var editorJS string

var GuideJS = editorJS + "\n" + guideJS
