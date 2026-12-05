package handler

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"testing"
)

func TestResizeBrandingLogoPreservesAspectRatio(t *testing.T) {
	source := encodeTestPNG(t, image.NewRGBA(image.Rect(0, 0, 4, 2)))
	for _, test := range []struct {
		width, height int
	}{{width: 200, height: 100}, {width: 50, height: 25}} {
		resized, err := ResizeBrandingLogo(source, test.width)
		if err != nil {
			t.Fatal(err)
		}
		decoded, err := png.Decode(bytes.NewReader(resized))
		if err != nil {
			t.Fatal(err)
		}
		if decoded.Bounds().Dx() != test.width || decoded.Bounds().Dy() != test.height {
			t.Errorf("resized logo dimensions = %v, want %dx%d", decoded.Bounds(), test.width, test.height)
		}
	}
	if _, err := ResizeBrandingLogo(source, 100); err == nil {
		t.Fatal("unsupported logo width was accepted")
	}
}

func TestResizeBrandingFaviconFitsTransparentSquare(t *testing.T) {
	sourceImage := image.NewRGBA(image.Rect(0, 0, 4, 2))
	for y := 0; y < 2; y++ {
		for x := 0; x < 4; x++ {
			sourceImage.Set(x, y, color.RGBA{R: 255, A: 255})
		}
	}
	resized, err := ResizeBrandingFavicon(encodeTestPNG(t, sourceImage), 32)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := png.Decode(bytes.NewReader(resized))
	if err != nil {
		t.Fatal(err)
	}
	if decoded.Bounds().Dx() != 32 || decoded.Bounds().Dy() != 32 {
		t.Fatalf("favicon dimensions = %v, want 32x32", decoded.Bounds())
	}
	if alpha := color.NRGBA64Model.Convert(decoded.At(16, 0)).(color.NRGBA64).A; alpha != 0 {
		t.Errorf("letterbox pixel alpha = %d, want transparent", alpha)
	}
	if alpha := color.NRGBA64Model.Convert(decoded.At(16, 8)).(color.NRGBA64).A; alpha == 0 {
		t.Error("fitted image pixel is transparent")
	}
	for _, size := range []int{16, 32, 48, 180, 192, 512} {
		if _, err := ResizeBrandingFavicon(encodeTestPNG(t, sourceImage), size); err != nil {
			t.Errorf("favicon size %d failed: %v", size, err)
		}
	}
	if _, err := ResizeBrandingFavicon(encodeTestPNG(t, sourceImage), 64); err == nil {
		t.Fatal("unsupported favicon size was accepted")
	}
}

func TestResizeBrandingOpenGraphCoversAndCenterCrops(t *testing.T) {
	sourceImage := image.NewRGBA(image.Rect(0, 0, 10, 2))
	for y := 0; y < 2; y++ {
		for x := 0; x < 10; x++ {
			switch {
			case x < 3:
				sourceImage.Set(x, y, color.RGBA{B: 255, A: 255})
			case x > 6:
				sourceImage.Set(x, y, color.RGBA{G: 255, A: 255})
			default:
				sourceImage.Set(x, y, color.RGBA{R: 255, A: 255})
			}
		}
	}
	resized, err := ResizeBrandingOpenGraph(encodeTestPNG(t, sourceImage))
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := png.Decode(bytes.NewReader(resized))
	if err != nil {
		t.Fatal(err)
	}
	if decoded.Bounds().Dx() != ogImageWidth || decoded.Bounds().Dy() != ogImageHeight {
		t.Fatalf("OpenGraph dimensions = %v, want %dx%d", decoded.Bounds(), ogImageWidth, ogImageHeight)
	}
	center := color.NRGBA64Model.Convert(decoded.At(ogImageWidth/2, ogImageHeight/2)).(color.NRGBA64)
	if center.R < center.G || center.R < center.B {
		t.Errorf("center-cropped color = %#v, want central red area", center)
	}
}

func TestResizeBrandingRejectsUnsupportedAndUnsafeInputs(t *testing.T) {
	for _, source := range [][]byte{nil, []byte("<svg/>"), encodeTestPNG(t, image.NewRGBA(image.Rect(0, 0, maxBrandingImageSide+1, 1)))} {
		if _, err := ResizeBrandingLogo(source, 200); err == nil {
			t.Error("unsupported or oversized branding source was accepted")
		}
	}
}

func TestResizeBrandingSVGGeneratesRasterVariants(t *testing.T) {
	source := []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="10" height="5" viewBox="0 0 10 5"><rect x="0" y="0" width="10" height="5" fill="#ff0000"/></svg>`)
	for _, test := range []struct {
		name   string
		resize func([]byte) ([]byte, error)
		width  int
		height int
	}{
		{name: "logo", resize: func(source []byte) ([]byte, error) { return ResizeBrandingLogo(source, 200) }, width: 200, height: 100},
		{name: "favicon", resize: func(source []byte) ([]byte, error) { return ResizeBrandingFavicon(source, 32) }, width: 32, height: 32},
		{name: "OpenGraph", resize: ResizeBrandingOpenGraph, width: ogImageWidth, height: ogImageHeight},
	} {
		t.Run(test.name, func(t *testing.T) {
			resized, err := test.resize(source)
			if err != nil {
				t.Fatal(err)
			}
			decoded, err := png.Decode(bytes.NewReader(resized))
			if err != nil {
				t.Fatal(err)
			}
			if got := decoded.Bounds().Size(); got.X != test.width || got.Y != test.height {
				t.Fatalf("rasterized SVG dimensions = %v, want %dx%d", got, test.width, test.height)
			}
			center := color.NRGBA64Model.Convert(decoded.At(test.width/2, test.height/2)).(color.NRGBA64)
			if center.R < 60000 || center.G > 10000 || center.B > 10000 {
				t.Errorf("rasterized SVG center pixel = %#v, want red", center)
			}
		})
	}
}

func TestResizeBrandingRejectsActiveOrExternalSVGContent(t *testing.T) {
	for _, source := range []string{
		`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10"><script>alert(1)</script></svg>`,
		`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10" onload="alert(1)"><path d="M0 0"/></svg>`,
		`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10"><image href="https://example.com/track"/></svg>`,
		`<!DOCTYPE svg [<!ENTITY x "boom">]><svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10"/>`,
	} {
		if _, err := ResizeBrandingFavicon([]byte(source), 32); err == nil {
			t.Errorf("unsafe SVG was accepted: %s", source)
		}
	}
}

func TestResizeBrandingDecodesHighestResolutionPNGICOEntry(t *testing.T) {
	small := encodeTestPNG(t, image.NewRGBA(image.Rect(0, 0, 16, 16)))
	large := encodeTestPNG(t, image.NewRGBA(image.Rect(0, 0, 32, 32)))
	source := buildTestICO(small, large)
	resized, err := ResizeBrandingLogo(source, 200)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := png.Decode(bytes.NewReader(resized))
	if err != nil {
		t.Fatal(err)
	}
	if decoded.Bounds().Dy() != 200 {
		t.Fatalf("logo generated from selected ICO entry has height %d, want 200", decoded.Bounds().Dy())
	}
}

func TestResizeBrandingDecodesClassic24BitDIBICO(t *testing.T) {
	source := buildTestDIBICO(3, 2, 24)
	dib := source[22:]
	xorStride := 12
	// The helper writes logical coordinates into bottom-up DIB row storage.
	setDIBPixel(dib, 3, 2, 24, 0, 0, color.RGBA{R: 255, A: 255})
	setDIBPixel(dib, 3, 2, 24, 1, 0, color.RGBA{R: 255, A: 255})
	setDIBPixel(dib, 3, 2, 24, 2, 0, color.RGBA{R: 255, A: 255})
	setDIBPixel(dib, 3, 2, 24, 0, 1, color.RGBA{G: 255, A: 255})
	setDIBPixel(dib, 3, 2, 24, 1, 1, color.RGBA{G: 255, A: 255})
	setDIBPixel(dib, 3, 2, 24, 2, 1, color.RGBA{G: 255, A: 255})
	maskStart := 40 + xorStride*2
	// The AND mask marks logical top-row pixel 1 transparent.
	dib[maskStart+4] = 0x40

	decoded, err := decodeBrandingRaster(source)
	if err != nil {
		t.Fatal(err)
	}
	if got := color.NRGBA64Model.Convert(decoded.At(0, 0)).(color.NRGBA64); got.R < 250 || got.G > 5 || got.A != 65535 {
		t.Errorf("top-row color = %#v, want opaque red", got)
	}
	if got := color.NRGBA64Model.Convert(decoded.At(0, 1)).(color.NRGBA64); got.G < 250 || got.R > 5 || got.A != 65535 {
		t.Errorf("bottom-row color = %#v, want opaque green", got)
	}
	if got := color.NRGBA64Model.Convert(decoded.At(1, 0)).(color.NRGBA64).A; got != 0 {
		t.Errorf("AND mask alpha = %d, want transparent", got)
	}
	resized, err := ResizeBrandingFavicon(source, 16)
	if err != nil {
		t.Fatalf("resizing classic DIB ICO: %v", err)
	}
	if _, err := png.Decode(bytes.NewReader(resized)); err != nil {
		t.Fatalf("resized DIB ICO is not PNG: %v", err)
	}
}

func TestResizeBrandingDecodesClassic32BitDIBICOAlpha(t *testing.T) {
	source := buildTestDIBICO(2, 1, 32)
	dib := source[22:]
	setDIBPixel(dib, 2, 1, 32, 0, 0, color.RGBA{B: 255, A: 128})
	setDIBPixel(dib, 2, 1, 32, 1, 0, color.RGBA{R: 255, A: 0})
	maskStart := 40 + 8
	// The AND mask marks the second logical pixel transparent.
	dib[maskStart] = 0x40
	decoded, err := decodeBrandingRaster(source)
	if err != nil {
		t.Fatal(err)
	}
	first := color.NRGBA64Model.Convert(decoded.At(0, 0)).(color.NRGBA64)
	second := color.NRGBA64Model.Convert(decoded.At(1, 0)).(color.NRGBA64)
	if first.A < 32000 || first.A > 33500 {
		t.Errorf("32-bit alpha channel = %d, want approximately 50%%", first.A)
	}
	if second.A != 0 {
		t.Errorf("32-bit AND mask alpha = %d, want transparent", second.A)
	}
}

func TestResizeBrandingRejectsUnsupportedClassicDIBICO(t *testing.T) {
	source := buildTestDIBICO(1, 1, 8)
	_, err := ResizeBrandingLogo(source, 200)
	if err == nil || !bytes.Contains([]byte(err.Error()), []byte("supported 24/32-bit BI_RGB")) {
		t.Fatalf("unsupported DIB ICO error = %v", err)
	}
}

func buildTestICO(entries ...[]byte) []byte {
	count := len(entries)
	headerSize := 6 + count*16
	var totalSize int
	for _, entry := range entries {
		totalSize += len(entry)
	}
	output := make([]byte, headerSize+totalSize)
	binary.LittleEndian.PutUint16(output[2:4], 1)
	binary.LittleEndian.PutUint16(output[4:6], uint16(count))
	offset := headerSize
	for index, entry := range entries {
		start := 6 + index*16
		dimensions, _, _ := image.DecodeConfig(bytes.NewReader(entry))
		output[start], output[start+1] = byte(dimensions.Width), byte(dimensions.Height)
		binary.LittleEndian.PutUint16(output[start+4:start+6], 1)
		binary.LittleEndian.PutUint16(output[start+6:start+8], 32)
		binary.LittleEndian.PutUint32(output[start+8:start+12], uint32(len(entry)))
		binary.LittleEndian.PutUint32(output[start+12:start+16], uint32(offset))
		copy(output[offset:], entry)
		offset += len(entry)
	}
	return output
}

func buildTestDIBICO(width, height, bitsPerPixel int) []byte {
	xorStride := ((width*bitsPerPixel + 31) / 32) * 4
	andStride := ((width + 31) / 32) * 4
	dib := make([]byte, 40+xorStride*height+andStride*height)
	binary.LittleEndian.PutUint32(dib[0:4], 40)
	binary.LittleEndian.PutUint32(dib[4:8], uint32(width))
	binary.LittleEndian.PutUint32(dib[8:12], uint32(height*2))
	binary.LittleEndian.PutUint16(dib[12:14], 1)
	binary.LittleEndian.PutUint16(dib[14:16], uint16(bitsPerPixel))
	binary.LittleEndian.PutUint32(dib[20:24], uint32(xorStride*height))
	output := make([]byte, 22+len(dib))
	binary.LittleEndian.PutUint16(output[2:4], 1)
	binary.LittleEndian.PutUint16(output[4:6], 1)
	output[6], output[7] = byte(width), byte(height)
	binary.LittleEndian.PutUint16(output[10:12], 1)
	binary.LittleEndian.PutUint16(output[12:14], uint16(bitsPerPixel))
	binary.LittleEndian.PutUint32(output[14:18], uint32(len(dib)))
	binary.LittleEndian.PutUint32(output[18:22], 22)
	copy(output[22:], dib)
	return output
}

func setDIBPixel(dib []byte, width, height, bitsPerPixel, x, y int, value color.RGBA) {
	bytesPerPixel := bitsPerPixel / 8
	xorStride := ((width*bitsPerPixel + 31) / 32) * 4
	row := height - 1 - y
	offset := 40 + row*xorStride + x*bytesPerPixel
	dib[offset], dib[offset+1], dib[offset+2] = value.B, value.G, value.R
	if bitsPerPixel == 32 {
		dib[offset+3] = value.A
	}
}

func encodeTestPNG(t *testing.T, source image.Image) []byte {
	t.Helper()
	var output bytes.Buffer
	if err := png.Encode(&output, source); err != nil {
		t.Fatal(err)
	}
	return output.Bytes()
}
