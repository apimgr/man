package handler

import (
	"bytes"
	"encoding/binary"
	"encoding/xml"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"io"
	"math"
	"regexp"
	"strings"

	"github.com/srwiley/oksvg"
	"github.com/srwiley/rasterx"
	xdraw "golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

const (
	maxBrandingImageBytes  = 10 * 1024 * 1024
	maxBrandingImageSide   = 16384
	maxBrandingImagePixels = 32 * 1000 * 1000
	ogImageWidth           = 1200
	ogImageHeight          = 630
)

// ResizeBrandingLogo emits a PNG with the requested width and preserved aspect ratio.
func ResizeBrandingLogo(source []byte, width int) ([]byte, error) {
	if width != 50 && width != 200 {
		return nil, fmt.Errorf("unsupported logo width %d", width)
	}
	decoded, err := decodeBrandingRaster(source)
	if err != nil {
		return nil, err
	}
	bounds := decoded.Bounds()
	height := (bounds.Dy()*width + bounds.Dx()/2) / bounds.Dx()
	if height < 1 {
		height = 1
	}
	return scaleBrandingImage(decoded, image.Rect(0, 0, width, height))
}

// ResizeBrandingFavicon fits the source inside a transparent square without cropping.
func ResizeBrandingFavicon(source []byte, size int) ([]byte, error) {
	if !supportedFaviconSize(size) {
		return nil, fmt.Errorf("unsupported favicon size %d", size)
	}
	decoded, err := decodeBrandingRaster(source)
	if err != nil {
		return nil, err
	}
	bounds := decoded.Bounds()
	scale := min(float64(size)/float64(bounds.Dx()), float64(size)/float64(bounds.Dy()))
	width := max(1, int(float64(bounds.Dx())*scale+0.5))
	height := max(1, int(float64(bounds.Dy())*scale+0.5))
	x := (size - width) / 2
	y := (size - height) / 2
	canvas := image.NewRGBA(image.Rect(0, 0, size, size))
	xdraw.CatmullRom.Scale(canvas, image.Rect(x, y, x+width, y+height), decoded, bounds, draw.Over, nil)
	return encodeBrandingPNG(canvas)
}

// ResizeBrandingOpenGraph scales to cover and center-crops a 1200 by 630 PNG.
func ResizeBrandingOpenGraph(source []byte) ([]byte, error) {
	decoded, err := decodeBrandingRaster(source)
	if err != nil {
		return nil, err
	}
	bounds := decoded.Bounds()
	sourceWidth, sourceHeight := bounds.Dx(), bounds.Dy()
	sourceRatio := float64(sourceWidth) / float64(sourceHeight)
	targetRatio := float64(ogImageWidth) / float64(ogImageHeight)
	crop := bounds
	if sourceRatio > targetRatio {
		cropWidth := int(float64(sourceHeight)*targetRatio + 0.5)
		left := bounds.Min.X + (sourceWidth-cropWidth)/2
		crop.Min.X, crop.Max.X = left, left+cropWidth
	} else if sourceRatio < targetRatio {
		cropHeight := int(float64(sourceWidth)/targetRatio + 0.5)
		top := bounds.Min.Y + (sourceHeight-cropHeight)/2
		crop.Min.Y, crop.Max.Y = top, top+cropHeight
	}
	canvas := image.NewRGBA(image.Rect(0, 0, ogImageWidth, ogImageHeight))
	xdraw.CatmullRom.Scale(canvas, canvas.Bounds(), decoded, crop, draw.Over, nil)
	return encodeBrandingPNG(canvas)
}

func decodeBrandingRaster(source []byte) (image.Image, error) {
	if len(source) == 0 || len(source) > maxBrandingImageBytes {
		return nil, fmt.Errorf("branding image must be between 1 byte and %d bytes", maxBrandingImageBytes)
	}
	if isSVGImage(source) {
		return rasterizeBrandingSVG(source)
	}
	if isICOImage(source) {
		return decodeHighestResolutionICO(source)
	}
	config, format, err := image.DecodeConfig(bytes.NewReader(source))
	if err != nil {
		return nil, fmt.Errorf("decoding branding image header: %w", err)
	}
	if format != "png" && format != "jpeg" && format != "gif" && format != "webp" {
		return nil, fmt.Errorf("unsupported branding image format %q", format)
	}
	if config.Width < 1 || config.Height < 1 || config.Width > maxBrandingImageSide || config.Height > maxBrandingImageSide ||
		int64(config.Width)*int64(config.Height) > maxBrandingImagePixels {
		return nil, fmt.Errorf("branding image dimensions exceed the safe limit")
	}
	decoded, decodedFormat, err := image.Decode(bytes.NewReader(source))
	if err != nil {
		return nil, fmt.Errorf("decoding branding image: %w", err)
	}
	if decodedFormat != format {
		return nil, fmt.Errorf("branding image format changed while decoding")
	}
	return decoded, nil
}

var localSVGReference = regexp.MustCompile(`^url\(\s*#[A-Za-z_][A-Za-z0-9_.:-]*\s*\)$`)

func isSVGImage(source []byte) bool {
	trimmed := bytes.TrimSpace(source)
	return bytes.HasPrefix(trimmed, []byte("<svg")) || bytes.HasPrefix(trimmed, []byte("<?xml"))
}

func rasterizeBrandingSVG(source []byte) (image.Image, error) {
	if err := validateBrandingSVG(source); err != nil {
		return nil, err
	}
	icon, err := oksvg.ReadIconStream(bytes.NewReader(source))
	if err != nil {
		return nil, fmt.Errorf("decoding branding SVG: %w", err)
	}
	view := icon.ViewBox
	if !finitePositive(view.W) || !finitePositive(view.H) || view.W > maxBrandingImageSide || view.H > maxBrandingImageSide ||
		view.W*view.H > maxBrandingImagePixels || math.IsNaN(view.X) || math.IsNaN(view.Y) || math.IsInf(view.X, 0) || math.IsInf(view.Y, 0) {
		return nil, fmt.Errorf("branding SVG viewBox dimensions exceed the safe limit")
	}
	width := max(1, int(math.Round(view.W*4)))
	height := max(1, int(math.Round(view.H*4)))
	if width > maxBrandingImageSide || height > maxBrandingImageSide || int64(width)*int64(height) > maxBrandingImagePixels {
		scale := math.Min(float64(maxBrandingImageSide)/float64(width), float64(maxBrandingImageSide)/float64(height))
		scale = math.Min(scale, math.Sqrt(float64(maxBrandingImagePixels)/(float64(width)*float64(height))))
		width, height = max(1, int(float64(width)*scale)), max(1, int(float64(height)*scale))
	}
	canvas := image.NewNRGBA(image.Rect(0, 0, width, height))
	icon.SetTarget(0, 0, float64(width), float64(height))
	scanner := rasterx.NewScannerGV(width, height, canvas, canvas.Bounds())
	icon.Draw(rasterx.NewDasher(width, height, scanner), 1)
	scanner.Draw()
	return canvas, nil
}

func validateBrandingSVG(source []byte) error {
	decoder := xml.NewDecoder(bytes.NewReader(source))
	decoder.Strict = true
	depth, rootSeen := 0, false
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("invalid branding SVG XML: %w", err)
		}
		switch value := token.(type) {
		case xml.StartElement:
			if depth >= 64 || !allowedBrandingSVGElement(value.Name.Local) ||
				value.Name.Space != "" && value.Name.Space != "http://www.w3.org/2000/svg" {
				return fmt.Errorf("unsupported branding SVG element %q", value.Name.Local)
			}
			if depth == 0 {
				if rootSeen || value.Name.Local != "svg" {
					return fmt.Errorf("branding SVG must have one svg root")
				}
				rootSeen = true
			}
			for _, attr := range value.Attr {
				if attr.Name.Space != "" && attr.Name.Space != "xmlns" {
					return fmt.Errorf("unsupported branding SVG attribute namespace %q", attr.Name.Space)
				}
				if !allowedBrandingSVGAttribute(value.Name.Local, attr.Name.Local) || !safeBrandingSVGAttribute(attr.Value) {
					return fmt.Errorf("unsupported or unsafe branding SVG attribute %q", attr.Name.Local)
				}
			}
			depth++
		case xml.EndElement:
			depth--
			if depth < 0 {
				return fmt.Errorf("invalid branding SVG nesting")
			}
		case xml.Directive:
			return fmt.Errorf("branding SVG directives are not allowed")
		case xml.ProcInst:
			if !strings.EqualFold(value.Target, "xml") || rootSeen {
				return fmt.Errorf("branding SVG processing instructions are not allowed")
			}
		}
	}
	if !rootSeen || depth != 0 {
		return fmt.Errorf("branding SVG is missing a complete svg root")
	}
	return nil
}

func allowedBrandingSVGElement(name string) bool {
	switch name {
	case "svg", "g", "path", "rect", "circle", "ellipse", "line", "polyline", "polygon", "defs", "linearGradient", "radialGradient", "stop", "title", "desc":
		return true
	default:
		return false
	}
}

func allowedBrandingSVGAttribute(element, name string) bool {
	common := strings.Contains("|id|transform|fill|fill-rule|stroke|stroke-width|stroke-linecap|stroke-linejoin|stroke-dasharray|stroke-dashoffset|opacity|", "|"+name+"|")
	if common {
		return true
	}
	switch element {
	case "svg":
		return strings.Contains("|xmlns|version|viewBox|width|height|preserveAspectRatio|", "|"+name+"|")
	case "path":
		return name == "d"
	case "rect":
		return strings.Contains("|x|y|width|height|rx|ry|", "|"+name+"|")
	case "circle":
		return strings.Contains("|cx|cy|r|", "|"+name+"|")
	case "ellipse":
		return strings.Contains("|cx|cy|rx|ry|", "|"+name+"|")
	case "line":
		return strings.Contains("|x1|y1|x2|y2|", "|"+name+"|")
	case "polyline", "polygon":
		return name == "points"
	case "linearGradient":
		return strings.Contains("|x1|y1|x2|y2|gradientUnits|gradientTransform|spreadMethod|", "|"+name+"|")
	case "radialGradient":
		return strings.Contains("|cx|cy|r|fx|fy|gradientUnits|gradientTransform|spreadMethod|", "|"+name+"|")
	case "stop":
		return strings.Contains("|offset|stop-color|stop-opacity|", "|"+name+"|")
	default:
		return false
	}
}

func safeBrandingSVGAttribute(value string) bool {
	lower := strings.ToLower(value)
	if value == "http://www.w3.org/2000/svg" {
		return true
	}
	if strings.ContainsAny(value, "<>\x00") || strings.Contains(lower, "javascript:") || strings.Contains(lower, "data:") ||
		strings.Contains(lower, "http:") || strings.Contains(lower, "https:") || strings.Contains(lower, "expression(") {
		return false
	}
	if strings.Contains(lower, "url(") && !localSVGReference.MatchString(strings.TrimSpace(value)) {
		return false
	}
	return true
}

func finitePositive(value float64) bool {
	return value > 0 && !math.IsNaN(value) && !math.IsInf(value, 0)
}

func isICOImage(source []byte) bool {
	return len(source) >= 6 && binary.LittleEndian.Uint16(source[0:2]) == 0 &&
		binary.LittleEndian.Uint16(source[2:4]) == 1 && binary.LittleEndian.Uint16(source[4:6]) > 0
}

func decodeHighestResolutionICO(source []byte) (image.Image, error) {
	count := int(binary.LittleEndian.Uint16(source[4:6]))
	if count > 256 || len(source) < 6+count*16 {
		return nil, fmt.Errorf("invalid ICO directory")
	}
	var selected image.Image
	selectedArea := 0
	for index := 0; index < count; index++ {
		entry := source[6+index*16 : 6+(index+1)*16]
		length := uint64(binary.LittleEndian.Uint32(entry[8:12]))
		offset := uint64(binary.LittleEndian.Uint32(entry[12:16]))
		if length < 8 || offset > uint64(len(source)) || length > uint64(len(source))-offset {
			continue
		}
		data := source[offset : offset+length]
		decoded, err := decodeICOEntry(data)
		if err != nil {
			continue
		}
		area := decoded.Bounds().Dx() * decoded.Bounds().Dy()
		if area > selectedArea {
			selected = decoded
			selectedArea = area
		}
	}
	if selected == nil {
		return nil, fmt.Errorf("ICO has no decodable PNG or supported 24/32-bit BI_RGB entry")
	}
	return selected, nil
}

func decodeICOEntry(data []byte) (image.Image, error) {
	if bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")) {
		decoded, format, err := image.Decode(bytes.NewReader(data))
		if err != nil || format != "png" || !validBrandingDimensions(decoded.Bounds().Dx(), decoded.Bounds().Dy()) {
			return nil, fmt.Errorf("invalid PNG ICO entry")
		}
		return decoded, nil
	}
	return decodeICODIB(data)
}

func decodeICODIB(data []byte) (image.Image, error) {
	if len(data) < 40 || binary.LittleEndian.Uint32(data[:4]) < 40 {
		return nil, fmt.Errorf("unsupported ICO DIB header")
	}
	headerSize := uint64(binary.LittleEndian.Uint32(data[:4]))
	if headerSize > uint64(len(data)) {
		return nil, fmt.Errorf("truncated ICO DIB header")
	}
	widthValue := int32(binary.LittleEndian.Uint32(data[4:8]))
	heightValue := int32(binary.LittleEndian.Uint32(data[8:12]))
	planes := binary.LittleEndian.Uint16(data[12:14])
	bitsPerPixel := binary.LittleEndian.Uint16(data[14:16])
	compression := binary.LittleEndian.Uint32(data[16:20])
	if widthValue <= 0 || heightValue == 0 || planes != 1 || compression != 0 {
		return nil, fmt.Errorf("unsupported ICO DIB format")
	}
	if bitsPerPixel != 24 && bitsPerPixel != 32 {
		return nil, fmt.Errorf("classic ICO DIB supports only 24/32-bit BI_RGB entries")
	}
	width := int(widthValue)
	fullHeight := int64(heightValue)
	if fullHeight < 0 {
		fullHeight = -fullHeight
	}
	if fullHeight%2 != 0 {
		return nil, fmt.Errorf("invalid ICO DIB height")
	}
	height := int(fullHeight / 2)
	if !validBrandingDimensions(width, height) {
		return nil, fmt.Errorf("ICO DIB dimensions exceed the safe limit")
	}
	bytesPerPixel := int(bitsPerPixel / 8)
	xorStride := ((width*int(bitsPerPixel) + 31) / 32) * 4
	andStride := ((width + 31) / 32) * 4
	xorSize := uint64(xorStride) * uint64(height)
	andSize := uint64(andStride) * uint64(height)
	pixelStart := headerSize
	if pixelStart+xorSize > uint64(len(data)) {
		return nil, fmt.Errorf("truncated ICO DIB pixels")
	}
	maskStart := pixelStart + xorSize
	hasMask := maskStart+andSize <= uint64(len(data))
	image := image.NewNRGBA(image.Rect(0, 0, width, height))
	hasAlpha := false
	if bitsPerPixel == 32 {
		for y := 0; y < height && !hasAlpha; y++ {
			row := dibRow(y, height, heightValue > 0)
			start := int(pixelStart + uint64(row*xorStride))
			for x := 0; x < width; x++ {
				if data[start+x*bytesPerPixel+3] != 0 {
					hasAlpha = true
					break
				}
			}
		}
	}
	for y := 0; y < height; y++ {
		row := dibRow(y, height, heightValue > 0)
		start := int(pixelStart + uint64(row*xorStride))
		maskRowStart := int(maskStart + uint64(row*andStride))
		for x := 0; x < width; x++ {
			offset := start + x*bytesPerPixel
			alpha := uint8(255)
			if bitsPerPixel == 32 && hasAlpha {
				alpha = data[offset+3]
			}
			if hasMask && data[maskRowStart+x/8]&(1<<uint(7-x%8)) != 0 {
				alpha = 0
			}
			image.SetNRGBA(x, y, color.NRGBA{R: data[offset+2], G: data[offset+1], B: data[offset], A: alpha})
		}
	}
	return image, nil
}

func dibRow(y, height int, bottomUp bool) int {
	if bottomUp {
		return height - 1 - y
	}
	return y
}

func validBrandingDimensions(width, height int) bool {
	return width > 0 && height > 0 && width <= maxBrandingImageSide && height <= maxBrandingImageSide &&
		int64(width)*int64(height) <= maxBrandingImagePixels
}

func scaleBrandingImage(source image.Image, bounds image.Rectangle) ([]byte, error) {
	canvas := image.NewRGBA(bounds)
	xdraw.CatmullRom.Scale(canvas, bounds, source, source.Bounds(), draw.Over, nil)
	return encodeBrandingPNG(canvas)
}

func encodeBrandingPNG(image image.Image) ([]byte, error) {
	var output bytes.Buffer
	if err := png.Encode(&output, image); err != nil {
		return nil, fmt.Errorf("encoding resized branding image: %w", err)
	}
	return output.Bytes(), nil
}

func supportedFaviconSize(size int) bool {
	switch size {
	case 16, 32, 48, 180, 192, 512:
		return true
	default:
		return false
	}
}
