// Package pdfnative provides a pure-Go PDF rendering and text inspection
// engine backed by PDFium compiled to WebAssembly and run with wazero.
//
// It is designed to back a native PDF preview: documents can be opened from a
// local file or progressively streamed over an HTTP Range URL, pages can be
// rendered to opaque RGBA images, and text, search matches and outlines can be
// extracted.
package pdfnative

import "errors"

var (
	// ErrPasswordRequired is returned by Engine.Open when the document is
	// encrypted and no password was supplied.
	ErrPasswordRequired = errors.New("pdfnative: password required")

	// ErrInvalidPassword is returned by Engine.Open when a non-empty password
	// was supplied but PDFium rejected it.
	ErrInvalidPassword = errors.New("pdfnative: invalid password")
)

var (
	errEngineClosed   = errors.New("pdfnative: engine is closed")
	errDocumentClosed = errors.New("pdfnative: document is closed")
)
