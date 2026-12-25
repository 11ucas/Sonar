//go:build darwin

package mainwin

import (
	"fmt"
	"runtime"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/egoist/mygo/ui"
)

const (
	cfStringEncodingUTF8 = 0x08000100
	kCFNumberSInt32Type  = 3
	kCFURLPOSIXPathStyle = 0
)

type imageIOAPI struct {
	cfRelease                      func(uintptr)
	cfStringCreateWithCString      func(uintptr, string, uint32) uintptr
	cfURLCreateWithFileSystemPath  func(uintptr, uintptr, int32, bool) uintptr
	cfNumberCreate                 func(uintptr, int, *int32) uintptr
	cfDictionaryCreate             func(uintptr, *uintptr, *uintptr, int, uintptr, uintptr) uintptr
	cfDataCreate                   func(uintptr, *byte, int) uintptr
	cfDataCreateMutable            func(uintptr, int) uintptr
	cfDataGetBytePtr               func(uintptr) *byte
	cfDataGetLength                func(uintptr) int
	cgSourceCreateWithURL          func(uintptr, uintptr) uintptr
	cgSourceCreateWithData         func(uintptr, uintptr, uintptr) uintptr
	cgSourceCreateThumbnailAtIndex func(uintptr, uintptr, uintptr) uintptr
	cgDestCreateWithData           func(uintptr, uintptr, uintptr, uintptr) uintptr
	cgDestAddImage                 func(uintptr, uintptr, uintptr)
	cgDestFinalize                 func(uintptr) bool
	keyAlways                      uintptr
	keyMaxPixelSize                uintptr
	keyTransform                   uintptr
	boolTrue                       uintptr
	keyCallbacks                   uintptr
	valueCallbacks                 uintptr
}

var loadImageIO = sync.OnceValues(func() (imageIOAPI, error) {
	cf, err := purego.Dlopen("/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation", purego.RTLD_LAZY|purego.RTLD_LOCAL)
	if err != nil {
		return imageIOAPI{}, err
	}
	imageIO, err := purego.Dlopen("/System/Library/Frameworks/ImageIO.framework/ImageIO", purego.RTLD_LAZY|purego.RTLD_LOCAL)
	if err != nil {
		return imageIOAPI{}, err
	}
	var api imageIOAPI
	for _, symbol := range []struct {
		lib  uintptr
		name string
		dst  any
	}{
		{cf, "CFRelease", &api.cfRelease},
		{cf, "CFStringCreateWithCString", &api.cfStringCreateWithCString},
		{cf, "CFURLCreateWithFileSystemPath", &api.cfURLCreateWithFileSystemPath},
		{cf, "CFNumberCreate", &api.cfNumberCreate},
		{cf, "CFDictionaryCreate", &api.cfDictionaryCreate},
		{cf, "CFDataCreate", &api.cfDataCreate},
		{cf, "CFDataCreateMutable", &api.cfDataCreateMutable},
		{cf, "CFDataGetBytePtr", &api.cfDataGetBytePtr},
		{cf, "CFDataGetLength", &api.cfDataGetLength},
		{imageIO, "CGImageSourceCreateWithURL", &api.cgSourceCreateWithURL},
		{imageIO, "CGImageSourceCreateWithData", &api.cgSourceCreateWithData},
		{imageIO, "CGImageSourceCreateThumbnailAtIndex", &api.cgSourceCreateThumbnailAtIndex},
		{imageIO, "CGImageDestinationCreateWithData", &api.cgDestCreateWithData},
		{imageIO, "CGImageDestinationAddImage", &api.cgDestAddImage},
		{imageIO, "CGImageDestinationFinalize", &api.cgDestFinalize},
	} {
		addr, err := purego.Dlsym(symbol.lib, symbol.name)
		if err != nil {
			return imageIOAPI{}, err
		}
		purego.RegisterFunc(symbol.dst, addr)
	}
	for _, constant := range []struct {
		lib  uintptr
		name string
		dst  *uintptr
	}{
		{imageIO, "kCGImageSourceCreateThumbnailFromImageAlways", &api.keyAlways},
		{imageIO, "kCGImageSourceThumbnailMaxPixelSize", &api.keyMaxPixelSize},
		{imageIO, "kCGImageSourceCreateThumbnailWithTransform", &api.keyTransform},
		{cf, "kCFBooleanTrue", &api.boolTrue},
	} {
		addr, err := purego.Dlsym(constant.lib, constant.name)
		if err != nil {
			return imageIOAPI{}, err
		}
		*constant.dst = *(*uintptr)(unsafe.Pointer(addr))
	}
	keyCallbacks, err := purego.Dlsym(cf, "kCFTypeDictionaryKeyCallBacks")
	if err != nil {
		return imageIOAPI{}, err
	}
	valueCallbacks, err := purego.Dlsym(cf, "kCFTypeDictionaryValueCallBacks")
	if err != nil {
		return imageIOAPI{}, err
	}
	api.keyCallbacks = keyCallbacks
	api.valueCallbacks = valueCallbacks
	return api, nil
})

// imageIOEncodeThumbnail asks macOS ImageIO for a thumbnail of source and
// encodes it to PNG so the regular bitmap decoder only ever sees the
// downsampled size.
func imageIOEncodeThumbnail(api imageIOAPI, source uintptr, maxSide int) ([]byte, error) {
	var refs []uintptr
	releaseAll := func() {
		for i := len(refs) - 1; i >= 0; i-- {
			if refs[i] != 0 {
				api.cfRelease(refs[i])
			}
		}
	}
	defer releaseAll()
	retain := func(ref uintptr) uintptr {
		if ref != 0 {
			refs = append(refs, ref)
		}
		return ref
	}

	maxPixel := int32(maxSide)
	number := retain(api.cfNumberCreate(0, kCFNumberSInt32Type, &maxPixel))
	if number == 0 {
		return nil, fmt.Errorf("create thumbnail size")
	}
	keys := []uintptr{api.keyAlways, api.keyMaxPixelSize, api.keyTransform}
	values := []uintptr{api.boolTrue, number, api.boolTrue}
	options := retain(api.cfDictionaryCreate(0, &keys[0], &values[0], len(keys), api.keyCallbacks, api.valueCallbacks))
	if options == 0 {
		return nil, fmt.Errorf("create ImageIO options")
	}
	thumb := retain(api.cgSourceCreateThumbnailAtIndex(source, 0, options))
	if thumb == 0 {
		return nil, fmt.Errorf("decode image thumbnail")
	}

	output := retain(api.cfDataCreateMutable(0, 0))
	if output == 0 {
		return nil, fmt.Errorf("create image output buffer")
	}
	uti := retain(api.cfStringCreateWithCString(0, "public.png", cfStringEncodingUTF8))
	if uti == 0 {
		return nil, fmt.Errorf("create PNG type")
	}
	dest := retain(api.cgDestCreateWithData(output, uti, 1, 0))
	if dest == 0 {
		return nil, fmt.Errorf("create image destination")
	}
	api.cgDestAddImage(dest, thumb, 0)
	if !api.cgDestFinalize(dest) {
		return nil, fmt.Errorf("encode image thumbnail")
	}
	ptr := api.cfDataGetBytePtr(output)
	length := api.cfDataGetLength(output)
	if ptr == nil || length <= 0 {
		return nil, fmt.Errorf("empty image thumbnail output")
	}
	out := make([]byte, length)
	copy(out, unsafe.Slice(ptr, length))
	return out, nil
}

// imageIOThumbnailPNG asks macOS ImageIO to decode and downsample the image
// file directly to at most maxSide pixels.
func imageIOThumbnailPNG(path string, maxSide int) ([]byte, error) {
	if maxSide <= 0 {
		return nil, fmt.Errorf("invalid thumbnail size")
	}
	api, err := loadImageIO()
	if err != nil {
		return nil, err
	}
	var refs []uintptr
	releaseAll := func() {
		for i := len(refs) - 1; i >= 0; i-- {
			if refs[i] != 0 {
				api.cfRelease(refs[i])
			}
		}
	}
	defer releaseAll()
	retain := func(ref uintptr) uintptr {
		if ref != 0 {
			refs = append(refs, ref)
		}
		return ref
	}

	cfPath := retain(api.cfStringCreateWithCString(0, path, cfStringEncodingUTF8))
	if cfPath == 0 {
		return nil, fmt.Errorf("create image path string")
	}
	url := retain(api.cfURLCreateWithFileSystemPath(0, cfPath, kCFURLPOSIXPathStyle, false))
	if url == 0 {
		return nil, fmt.Errorf("create image file URL")
	}
	source := retain(api.cgSourceCreateWithURL(url, 0))
	if source == 0 {
		return nil, fmt.Errorf("open image source")
	}
	return imageIOEncodeThumbnail(api, source, maxSide)
}

// imageIOThumbnailPNGData is imageIOThumbnailPNG for image bytes already read
// from any provider (local or remote), used by the native image preview.
func imageIOThumbnailPNGData(data []byte, maxSide int) ([]byte, error) {
	if maxSide <= 0 || len(data) == 0 {
		return nil, fmt.Errorf("invalid thumbnail input")
	}
	api, err := loadImageIO()
	if err != nil {
		return nil, err
	}
	cfData := api.cfDataCreate(0, unsafe.SliceData(data), len(data))
	if cfData == 0 {
		return nil, fmt.Errorf("create image data")
	}
	source := api.cgSourceCreateWithData(0, cfData, 0)
	api.cfRelease(cfData)
	if source == 0 {
		return nil, fmt.Errorf("open image source")
	}
	defer api.cfRelease(source)
	out, err := imageIOEncodeThumbnail(api, source, maxSide)
	runtime.KeepAlive(data)
	return out, err
}

func decodeThumbnailFile(path string, maxSide, origW, origH int) (*ui.Bitmap, error) {
	// Small images can be decoded directly without an ImageIO PNG roundtrip.
	if origW > 0 && origH > 0 && origW <= maxSide && origH <= maxSide {
		return decodeGenericThumbnailFile(path, maxSide, origW, origH)
	}
	if data, err := imageIOThumbnailPNG(path, maxSide); err == nil && len(data) > 0 {
		if bmp, err := ui.DecodeBitmapScaled(data, maxSide); err == nil {
			return bmp, nil
		}
	}
	return decodeGenericThumbnailFile(path, maxSide, origW, origH)
}
